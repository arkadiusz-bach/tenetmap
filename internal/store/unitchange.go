package store

// Changing the model by services one element at a time. A writer names elements by address and sends only what it
// changes: the fields of an element, a new element with its place, a removal or a move. The server carries the
// operations out on the model as the map has it now and the result becomes a draft of the map, by the same road as a
// whole model (ProposeUnits), so the same checks hold and a person approves it.
//
// Two writers do not get in each other's way: the change names the revision its writer read the elements at, and it
// is refused only when one of the elements it touches was changed by an approved draft after that revision. The
// draft keeps its element operations (unit_operations), so a draft the map moved under is written again from them on
// the current model (Decide, rebase) instead of putting whole stored fields back.

import (
	"context"
	"regexp"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// UnitChangeMax limits the operations of one change.
const UnitChangeMax = 200

// UnitChange is a change of single elements of the model by services.
type UnitChange struct {
	Operations      any // the operations on elements, in order
	Reason          any // why, for the reviewer
	Expected        any // the revision the writer read the elements at
	TaskID          any // the task the change belongs to; nil without one
	ProposalID      any // a new version of this draft, with ExpectedVersion; nil for a new draft
	ExpectedVersion any
	UI              bool // from the owner's browser
	NeedTask        bool // refuse it without a task (ProposeArgs.NeedTask)
	Title           any  // the draft's short title (ProposeArgs.Title)
}

// newAddress is the form of the address of a new element: the letter of its kind, a dash and its id.
var newAddress = regexp.MustCompile(`^[uptfkxsw]-[A-Za-z0-9_.-]{1,110}$`)

// assumptionID is the form of the id of an assumption of a service.
var assumptionID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,60}$`)

// addressKinds are the kinds of elements by the first letter of their address.
var addressKinds = map[byte]string{'u': UnitService, 'p': UnitProcess, 't': UnitThread, 'f': UnitFunction, 'k': UnitStep,
	'x': UnitExchange, 's': UnitMeeting, 'w': UnitScenario}

// unitTexts are the fields of each kind that the map keeps as a name or a description, so they are texts; the first
// is the name.
var unitTexts = map[string][]string{UnitService: {"n"}, UnitProcess: {"n"}, UnitThread: {"n"}, UnitFunction: {"n"},
	UnitStep: {"n", "d"}, UnitScenario: {"n", "d"}, UnitAssumption: {"t"}, UnitExchange: {"pr", "w"},
	UnitMeeting: {"k", "t"}}

// namedKinds are the kinds that cannot be without a name; an exchange and a meeting point may have none.
var namedKinds = set(UnitService, UnitProcess, UnitThread, UnitFunction, UnitStep, UnitScenario, UnitAssumption)

// placedKinds are the kinds whose order under their parent a change sets; the others stand in the order they were
// added in.
var placedKinds = set(UnitFunction, UnitStep, UnitAssumption)

// recentChanges is what approved drafts changed on the map after a revision.
type recentChanges struct {
	since     int64
	element   map[string]int64        // element -> the newest revision that changed its own fields or its parent
	children  map[string]int64        // element -> the newest revision that added, removed or moved an element directly below it
	known     map[string]bool         // every id the map has or had
	revisions map[int64]bool          // the revisions after since the history tells about
	first     map[string]jsonval.Dict // element -> what it was at since: the "before" of the first change after since
}

// ownFields are the fields of a map element without the places the server keeps in its unit (i, o): those change
// when a neighbour comes or goes, and the element itself stays what it was.
func ownFields(d jsonval.Dict) jsonval.Dict {
	out := without(d)
	if unit, ok := out.Value("unit").(jsonval.Dict); ok {
		unit.Delete("i")
		unit.Delete("o")
	}
	return out
}

// placeOnly: a change of a map element that only moves it among its siblings.
func placeOnly(change jsonval.Dict) bool {
	before, _ := change.Value("before").(jsonval.Dict)
	after, _ := change.Value("after").(jsonval.Dict)
	return before != nil && after != nil && jsonval.Equal(ownFields(before), ownFields(after))
}

func changesAfter(data jsonval.Dict, since int64) *recentChanges {
	out := &recentChanges{since: since, element: map[string]int64{}, children: map[string]int64{}, known: map[string]bool{},
		revisions: map[int64]bool{}, first: map[string]jsonval.Dict{}}
	for _, table := range []string{"nodes", "edges"} {
		for _, item := range Dicts(List(data, table)) {
			out.known[Str(item, "id")] = true
		}
	}
	place := func(d jsonval.Dict) any {
		unit, _ := Get(d, "unit").(jsonval.Dict)
		return Get(unit, "i")
	}
	for _, event := range Dicts(List(data, "history")) {
		if event.Value("event") != "approved" {
			continue
		}
		revision := jsonval.IntOr(event.Value("revision"), 0)
		if revision > since {
			out.revisions[revision] = true
		}
		for _, change := range Dicts(anyList(event.Value("changes"))) {
			if change.Value("kind") == "task" {
				continue
			}
			id := Str(change, "id")
			out.known[id] = true
			if revision <= since {
				continue
			}
			before, _ := change.Value("before").(jsonval.Dict)
			after, _ := change.Value("after").(jsonval.Dict)
			if _, ok := out.first[id]; !ok {
				out.first[id] = before
			}
			was, is := Str(before, "parent"), Str(after, "parent")
			if !placeOnly(change) {
				out.element[id] = revision
			}
			if before == nil || after == nil || was != is || !jsonval.Equal(place(before), place(after)) {
				for _, parent := range []string{was, is} {
					if parent != "" {
						out.children[parent] = revision
					}
				}
			}
		}
	}
	return out
}

// unitEdit carries the operations of one change out on the model.
type unitEdit struct {
	ctx       context.Context
	model     jsonval.Dict
	tree      *unitTree
	recent    *recentChanges
	n         int             // the operation at work, from 1
	assigned  []any           // the addresses given to new steps: operation, address, title
	taken     map[string]bool // the same addresses
	steps     map[string]bool // the steps the model had before the change
	meetings  map[string]bool // the meeting points it had
	scenarios map[string]bool // the scenarios whose messages this change wrote
}

// opText is the text of a problem with one operation: its number, then the problem.
func opText(e *unitEdit, text string, params ...i18n.P) string {
	return t(e.ctx, "Operation {n}: {problem}", i18n.P{"n": e.n, "problem": t(e.ctx, text, params...)})
}

func opInvalid(e *unitEdit, text string, params ...i18n.P) error {
	return apperr.Invalidf(opText(e, text, params...))
}

func opConflict(e *unitEdit, text string, params ...i18n.P) error {
	return apperr.Conflictf(opText(e, text, params...))
}

func opNotFound(e *unitEdit, text string, params ...i18n.P) error {
	return apperr.NotFoundf(opText(e, text, params...))
}

// given: the operation names the field, with a value.
func given(op jsonval.Dict, field string) bool {
	v, has := op.Get(field)
	return has && v != nil
}

// find is the element an operation names by address.
func (e *unitEdit) find(address any, field string) (*unitRef, error) {
	name, ok := address.(string)
	if !ok || name == "" {
		return nil, opInvalid(e, "Give {field}, the address of an element of the System.", i18n.P{"field": field})
	}
	ref := e.tree.refs[plainAddress(name)]
	if ref == nil {
		return nil, opNotFound(e, "Element {id} not found.", i18n.P{"id": name})
	}
	return ref, nil
}

// stale refuses to touch a map element that an approved draft changed after the revision the writer read; with below
// also one whose elements directly under it came, went or moved since.
func (e *unitEdit) stale(node string, below bool) error {
	revision, changed := e.recent.element[node]
	if r, moved := e.recent.children[node]; below && moved && r > revision {
		revision, changed = r, true
	}
	if !changed {
		return nil
	}
	return opConflict(e, "Element {id} changed in revision {revision}, after revision {expected} that this change was "+
		"written for. Read the element again (get_unit) and send the change for what it holds now.",
		i18n.P{"id": node, "revision": revision, "expected": e.recent.since})
}

// place is where an operation puts an element among the given siblings under parent: after one of them, at a number
// from 1, or at the end. A place by number relies on the elements under the parent being those the writer read:
// counted says the map tells about them, so the place is refused when they changed since.
func (e *unitEdit) place(op jsonval.Dict, siblings []string, parent *unitRef, counted bool) (int, error) {
	switch {
	case given(op, "after") && given(op, "position"):
		return 0, opInvalid(e, "Give after or position, not both.")
	case given(op, "after"):
		name, _ := op.Value("after").(string)
		for i, sibling := range siblings {
			if name != "" && sibling == plainAddress(name) {
				return i + 1, nil
			}
		}
		return 0, opInvalid(e, "{after} is not under {id}.", i18n.P{"after": JSON(op.Value("after")), "id": parent.address})
	case given(op, "position"):
		n, ok := jsonval.Int(op.Value("position"))
		if !ok || n < 1 || int(n) > len(siblings)+1 {
			return 0, opInvalid(e, "The position is a place from 1 to {max} under {id}.",
				i18n.P{"max": len(siblings) + 1, "id": parent.address})
		}
		if revision, moved := e.recent.children[parent.address]; counted && moved {
			return 0, opConflict(e, "The elements under {id} changed in revision {revision}, after revision {expected} "+
				"that this change was written for, so a place by number may be another one now. Name the place with "+
				"after, or read {id} again.", i18n.P{"id": parent.address, "revision": revision, "expected": e.recent.since})
		}
		return int(n) - 1, nil
	}
	return len(siblings), nil
}

// serviceID is the id of a service a value names, by id or by address.
func (e *unitEdit) serviceID(value any) (string, bool) {
	name, _ := value.(string)
	for _, id := range []string{name, strings.TrimPrefix(name, "u-")} {
		if at := e.tree.refs["u-"+id]; id != "" && at != nil && at.kind == UnitService {
			return id, true
		}
	}
	return "", false
}

// meetingEnd is one end of a meeting point as the model keeps it, the thread and the function that meets there, from
// what a writer gave: that pair, or the function alone by id or address.
func (e *unitEdit) meetingEnd(value any) ([]any, bool) {
	name, _ := value.(string)
	rest := []any{}
	if pair, isPair := value.([]any); isPair && len(pair) >= 2 {
		name, _ = pair[1].(string)
		rest = pair[2:]
	}
	for _, id := range []string{name, strings.TrimPrefix(name, "f-")} {
		if at := e.tree.refs["f-"+id]; id != "" && at != nil && at.kind == UnitFunction {
			return append([]any{Str(at.item, "th"), id}, rest...), true
		}
	}
	return nil, false
}

// setFields writes the values of an operation into an element: a field with null goes, any other is replaced whole.
// own are the fields the server set itself for a new element, which the values may repeat but not change.
func (e *unitEdit) setFields(ref *unitRef, values jsonval.Dict, own map[string]bool) error {
	structure := set(unitStructure[ref.kind]...)
	for _, key := range values.Keys() {
		value := values.Value(key)
		if own[key] && jsonval.Equal(value, ref.item.Value(key)) {
			continue
		}
		if own != nil && ref.kind == UnitFunction && key == "steps" {
			continue // the steps that come with a new function; add puts them in
		}
		if structure[key] {
			return opInvalid(e, "The field {field} of {id} does not change this way: an address stays for good, and the "+
				"elements below an element are added, removed and moved one by one.", i18n.P{"field": key, "id": ref.address})
		}
		if ref.kind == UnitSystem && key == "project" {
			if err := e.setProject(value); err != nil {
				return err
			}
			continue
		}
		if value == nil {
			ref.item.Delete(key)
			continue
		}
		ref.item.Set(key, ojson.Clone(value))
	}
	if ref.kind == UnitScenario && Has(values, "m") {
		e.scenarios[ref.address] = true
	}
	return e.check(ref)
}

// check: the fields of an element this change wrote have the shape the map and the views rely on.
func (e *unitEdit) check(ref *unitRef) error {
	for i, field := range unitTexts[ref.kind] {
		value, has := ref.item.Get(field)
		text, isText := value.(string)
		if has && !isText {
			return opInvalid(e, "The field {field} of {id} is a text.", i18n.P{"field": field, "id": ref.address})
		}
		if i == 0 && namedKinds[ref.kind] && jsonval.Strip(text) == "" {
			return opInvalid(e, "{id} needs its name, the field {field}.", i18n.P{"field": field, "id": ref.address})
		}
	}
	switch ref.kind {
	case UnitStep:
		if as, has := ref.item.Get("as"); has {
			list, isList := as.([]any)
			for _, text := range list {
				if s, ok := text.(string); !ok || jsonval.Strip(s) == "" {
					isList = false
				}
			}
			if !isList {
				return opInvalid(e, "The assumptions of step {id} (as) are a list of texts.", i18n.P{"id": ref.address})
			}
		}
	case UnitExchange:
		for _, end := range []string{"a", "b"} {
			service, ok := e.serviceID(ref.item.Value(end))
			if !ok {
				return opInvalid(e, "The exchange {id} joins two services: give a and b, the ids of services.",
					i18n.P{"id": ref.address})
			}
			ref.item.Set(end, service)
		}
	case UnitMeeting:
		for _, end := range []string{"a", "b"} {
			pair, ok := e.meetingEnd(ref.item.Value(end))
			if !ok {
				return opInvalid(e, "The meeting point {id} joins two functions: give a and b, the ids of functions.",
					i18n.P{"id": ref.address})
			}
			ref.item.Set(end, pair)
		}
	case UnitScenario:
		if !e.scenarios[ref.address] {
			break // its messages are as the map had them
		}
		messages, isList := getOr(ref.item, "m", []any{}).([]any)
		for _, m := range messages {
			if q, ok := m.([]any); !ok || len(q) < 3 {
				isList = false
			}
		}
		if !isList {
			return opInvalid(e, "The messages of scenario {id} (m) are a list of messages, each a list: from, to, label, "+
				"function, step.", i18n.P{"id": ref.address})
		}
	}
	return nil
}

// setProject merges the given fields into the project of the root. Its assumptions live on the map.
func (e *unitEdit) setProject(value any) error {
	fields, ok := value.(jsonval.Dict)
	if !ok {
		return opInvalid(e, "The field project of the System is an object; give the fields of it that change.")
	}
	project, _ := e.model.Value("project").(jsonval.Dict)
	if project == nil {
		project = ojson.NewObject()
		e.model.Set("project", project)
	}
	for _, key := range fields.Keys() {
		if key == "assumptions" {
			return opInvalid(e, "The assumptions of the project live on the map: change them with propose_map_change.")
		}
		if v := fields.Value(key); v == nil {
			project.Delete(key)
		} else {
			project.Set(key, ojson.Clone(v))
		}
	}
	return nil
}

func insert(list []any, at int, item any) []any {
	out := make([]any, 0, len(list)+1)
	out = append(out, list[:at]...)
	out = append(out, item)
	return append(out, list[at:]...)
}

// drop is the list without the items that match.
func drop(list []any, match func(any) bool) []any {
	out := []any{}
	for _, item := range list {
		if !match(item) {
			out = append(out, item)
		}
	}
	return out
}

func isItem(d jsonval.Dict) func(any) bool {
	return func(item any) bool {
		other, _ := item.(jsonval.Dict)
		return other == d
	}
}

// values are the values of an operation: an object with at least one field.
func (e *unitEdit) values(op jsonval.Dict) (jsonval.Dict, error) {
	values, ok := op.Value("values").(jsonval.Dict)
	if !ok || values.Len() == 0 {
		return nil, opInvalid(e, "Give values: an object with the fields of the element.")
	}
	return values, nil
}

func (e *unitEdit) update(op jsonval.Dict) error {
	ref, err := e.find(op.Value("address"), "address")
	if err != nil {
		return err
	}
	if given(op, "parent") || given(op, "after") || given(op, "position") {
		return opInvalid(e, "update changes the fields of an element; use move for its place.")
	}
	if err := e.stale(ref.node(), false); err != nil {
		values, verr := e.values(op)
		if verr != nil || ref.kind != UnitScenario || values.Len() != 1 || !Has(values, "logic") {
			return err
		}
		// Only the logic of a scenario, which changed since: like git, the change is laid over what changed since
		// when the two touch different steps; where they touch the same, it is refused naming them (TEN-103).
		before := e.recent.first[ref.node()]
		unit, _ := Get(before, "unit").(jsonval.Dict)
		if unit == nil {
			return err
		}
		merged, conflicts := MergeLogic(unit.Value("logic"), values.Value("logic"), ref.item.Value("logic"))
		if len(conflicts) > 0 {
			return opConflict(e, "The logic of scenario {id} changed in the same steps since revision {expected}: {steps}. "+
				"Read the scenario again (get_unit) and build the change on its logic now.", i18n.P{"id": ref.address,
				"expected": e.recent.since, "steps": ConflictSteps([]TaskConflict{{ScenarioLabel: ref.title(), Steps: conflicts}})})
		}
		return e.setFields(ref, jsonval.NewDict("logic", merged), nil)
	}
	values, err := e.values(op)
	if err != nil {
		return err
	}
	return e.setFields(ref, values, nil)
}

// freeStep is an address for a new step of a function that no step has or had.
func (e *unitEdit) freeStep(function string) string {
	address := freeStepAddress(function, func(a string) bool {
		return e.tree.refs[a] != nil || e.recent.known[a] || e.taken[a]
	})
	e.taken[address] = true
	return address
}

func (e *unitEdit) add(op jsonval.Dict) error {
	values, err := e.values(op)
	if err != nil {
		return err
	}
	address, _ := op.Value("address").(string)
	address = plainAddress(address)
	var parent *unitRef
	if given(op, "parent") {
		if parent, err = e.find(op.Value("parent"), "parent"); err != nil {
			return err
		}
	}
	kind := ""
	switch {
	case strings.Contains(address, "/"):
		kind = UnitAssumption
	case address != "":
		if !newAddress.MatchString(address) {
			return opInvalid(e, "{id} is no address of an element: the letter of its kind (u, p, t, f, k, x, s or w), a dash "+
				"and an id of letters, digits, _, . and -.", i18n.P{"id": address})
		}
		kind = addressKinds[address[0]]
	case parent != nil && parent.kind == UnitFunction:
		kind = UnitStep
	default:
		return opInvalid(e, "Give the address of the new element; only a new step of a function (parent f-<function>) "+
			"can leave its address to the server.")
	}
	if address != "" && e.tree.refs[address] != nil {
		return opConflict(e, "Element {id} already exists.", i18n.P{"id": address})
	}
	if !placedKinds[kind] && (given(op, "after") || given(op, "position")) {
		return opInvalid(e, "An element of the kind {kind} takes no place: only steps, functions and the assumptions of a "+
			"service have an order, the others stand in the order they were added in.", i18n.P{"kind": kind})
	}
	// under: the new element stands under an element of one kind. top: it stands directly in the System.
	under := func(want string) error {
		if parent == nil || parent.kind != want {
			return opInvalid(e, "A new element of the kind {kind} needs parent, the address of its {parent}.",
				i18n.P{"kind": kind, "parent": want})
		}
		return nil
	}
	top := func() error {
		if parent != nil && parent.kind != UnitSystem {
			return opInvalid(e, "{id} takes no parent: its address says where it stands.", i18n.P{"id": address})
		}
		return nil
	}
	// inside: the address of a process or a thread starts with the id of its service.
	inside := func(prefix string) error {
		if !strings.HasPrefix(address, prefix) || len(address) == len(prefix) {
			return opInvalid(e, "An element of the kind {kind} under {id} has an address that starts with {prefix}.",
				i18n.P{"kind": kind, "id": parent.address, "prefix": prefix})
		}
		return nil
	}
	item := ojson.NewObject()
	ref := &unitRef{address: address, kind: kind, item: item}
	own := map[string]bool{"id": true}
	switch kind {
	case UnitService:
		if err := top(); err != nil {
			return err
		}
		item.Set("id", address[2:])
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		item.Set("procs", []any{})
		e.model.Set("services", append(List(e.model, "services"), item))
	case UnitProcess:
		if err := under(UnitService); err != nil {
			return err
		}
		prefix := "p-" + Str(parent.item, "id") + "-"
		if err := inside(prefix); err != nil {
			return err
		}
		item.Set("id", address[len(prefix):])
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		item.Set("threads", []any{})
		parent.item.Set("procs", append(List(parent.item, "procs"), item))
	case UnitThread:
		if err := under(UnitProcess); err != nil {
			return err
		}
		prefix := "t-" + Str(e.tree.service(parent.address).item, "id") + "-"
		if err := inside(prefix); err != nil {
			return err
		}
		item.Set("id", address[len(prefix):])
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		item.Set("f", []any{})
		parent.item.Set("threads", append(List(parent.item, "threads"), item))
	case UnitFunction:
		if err := under(UnitThread); err != nil {
			return err
		}
		at, err := e.place(op, parent.children, parent, e.recent.known[parent.address])
		if err != nil {
			return err
		}
		id := address[2:]
		// Its steps may come with it; one without an id gets an address here, and the draft keeps it.
		steps := []any{}
		if raw, has := values.Get("steps"); has && raw != nil {
			list, isList := raw.([]any)
			if !isList || len(Dicts(list)) != len(list) {
				return opInvalid(e, "The steps of the new function {id} are a list of steps.", i18n.P{"id": address})
			}
			for _, step := range Dicts(list) {
				if own, _ := step.Value("id").(string); own == "" {
					step.Set("id", e.freeStep(id))
					e.assigned = append(e.assigned, jsonval.NewDict("operation", int64(e.n), "address", step.Value("id"),
						"title", getOr(step, "n", "")))
				}
			}
			steps = list
		}
		item.Set("id", id)
		item.Set("svc", Str(e.tree.service(parent.address).item, "id"))
		item.Set("th", Str(parent.item, "id"))
		own["svc"], own["th"] = true, true
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		item.Set("steps", ojson.Clone(steps))
		for _, step := range Dicts(List(item, "steps")) {
			if err := e.check(&unitRef{address: Str(step, "id"), kind: UnitStep, item: step}); err != nil {
				return err
			}
		}
		e.model.Set("functions", append(List(e.model, "functions"), item))
		parent.item.Set("f", insert(anyList(parent.item.Value("f")), at, id))
	case UnitStep:
		if err := under(UnitFunction); err != nil {
			return err
		}
		at, err := e.place(op, parent.children, parent, e.recent.known[parent.address])
		if err != nil {
			return err
		}
		if address == "" {
			// The draft keeps the address the server gave, so writing the draft again gives the same step.
			address = e.freeStep(Str(parent.item, "id"))
			ref.address = address
			op.Set("address", address)
			e.assigned = append(e.assigned, jsonval.NewDict("operation", int64(e.n), "address", address,
				"title", getOr(values, "n", "")))
		}
		item.Set("id", address)
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		parent.item.Set("steps", insert(List(parent.item, "steps"), at, item))
	case UnitExchange:
		if err := top(); err != nil {
			return err
		}
		item.Set("id", address)
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		e.model.Set("exchanges", append(List(e.model, "exchanges"), item))
	case UnitMeeting:
		if err := top(); err != nil {
			return err
		}
		item.Set("id", address[2:])
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		e.model.Set("sync", append(List(e.model, "sync"), item))
	case UnitScenario:
		if err := top(); err != nil {
			return err
		}
		item.Set("id", address[2:])
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		e.model.Set("scenarios", append(List(e.model, "scenarios"), item))
	case UnitAssumption:
		cut := strings.Index(address, "/")
		service := e.tree.refs[address[:cut]]
		id := address[cut+1:]
		if service == nil || service.kind != UnitService || !assumptionID.MatchString(id) {
			return opInvalid(e, "A new assumption of a service has an address u-<service>/<id>, with an id of letters, "+
				"digits, _, . and -, and {id} is not one.", i18n.P{"id": address})
		}
		if parent != nil && parent != service {
			return opInvalid(e, "{id} takes no parent: its address says where it stands.", i18n.P{"id": address})
		}
		// The assumptions of a service are kept on the service, so any change of them since is a change of it.
		if err := e.stale(service.address, false); err != nil {
			return err
		}
		at, err := e.place(op, service.assumptions, service, false)
		if err != nil {
			return err
		}
		item.Set("id", id)
		if err := e.setFields(ref, values, own); err != nil {
			return err
		}
		service.item.Set("as", insert(anyList(service.item.Value("as")), at, item))
	}
	return nil
}

func (e *unitEdit) remove(op jsonval.Dict) error {
	ref, err := e.find(op.Value("address"), "address")
	if err != nil {
		return err
	}
	if ref.kind == UnitSystem {
		return opInvalid(e, "The System itself is not removed.")
	}
	if given(op, "values") || given(op, "parent") || given(op, "after") || given(op, "position") {
		return opInvalid(e, "remove takes only the address of the element.")
	}
	// What goes with it was read at the same revision: a step someone added to the function since would go too.
	gone := append([]string{ref.address}, e.tree.below(ref.address)...)
	functions := map[string]bool{}
	for _, address := range gone {
		at := e.tree.refs[address]
		if err := e.stale(at.node(), at.kind != UnitAssumption); err != nil {
			return err
		}
		if at.kind == UnitFunction {
			functions[Str(at.item, "id")] = true
		}
	}
	e.model.Set("functions", drop(List(e.model, "functions"), func(item any) bool {
		d, _ := item.(jsonval.Dict)
		return functions[Str(d, "id")]
	}))
	parent := e.tree.refs[ref.parent]
	id := Str(ref.item, "id")
	switch ref.kind {
	case UnitService:
		e.model.Set("services", drop(List(e.model, "services"), isItem(ref.item)))
		// An exchange goes with either of its services, as an arrow of the map goes with its ends.
		e.model.Set("exchanges", drop(List(e.model, "exchanges"), func(item any) bool {
			x, _ := item.(jsonval.Dict)
			return Str(x, "a") == id || Str(x, "b") == id
		}))
	case UnitProcess:
		parent.item.Set("procs", drop(List(parent.item, "procs"), isItem(ref.item)))
	case UnitThread:
		parent.item.Set("threads", drop(List(parent.item, "threads"), isItem(ref.item)))
	case UnitFunction:
		parent.item.Set("f", drop(anyList(parent.item.Value("f")), func(item any) bool { return item == id }))
	case UnitStep:
		parent.item.Set("steps", drop(List(parent.item, "steps"), isItem(ref.item)))
	case UnitExchange:
		e.model.Set("exchanges", drop(List(e.model, "exchanges"), isItem(ref.item)))
	case UnitMeeting:
		e.model.Set("sync", drop(List(e.model, "sync"), isItem(ref.item)))
	case UnitScenario:
		e.model.Set("scenarios", drop(List(e.model, "scenarios"), isItem(ref.item)))
	case UnitAssumption:
		parent.item.Set("as", drop(anyList(parent.item.Value("as")), isItem(ref.item)))
	}
	return nil
}

func (e *unitEdit) move(op jsonval.Dict) error {
	ref, err := e.find(op.Value("address"), "address")
	if err != nil {
		return err
	}
	if !placedKinds[ref.kind] {
		return opInvalid(e, "Only a step, a function and an assumption of a service move; the address of {id} says "+
			"where it stands.", i18n.P{"id": ref.address})
	}
	if given(op, "values") {
		return opInvalid(e, "move changes the place of an element; use update for its fields.")
	}
	if err := e.stale(ref.node(), false); err != nil {
		return err
	}
	old := e.tree.refs[ref.parent]
	target := old
	if given(op, "parent") {
		if target, err = e.find(op.Value("parent"), "parent"); err != nil {
			return err
		}
	}
	if target.kind != old.kind || (ref.kind == UnitAssumption && target != old) {
		return opInvalid(e, "{id} moves only under an element of the kind {kind}.", i18n.P{"id": ref.address, "kind": old.kind})
	}
	if target == old && !given(op, "after") && !given(op, "position") {
		return opInvalid(e, "Give the new place of {id}: parent, after or position.", i18n.P{"id": ref.address})
	}
	list := target.children
	if ref.kind == UnitAssumption {
		list = target.assumptions
	}
	siblings := []string{}
	for _, sibling := range list {
		if sibling != ref.address {
			siblings = append(siblings, sibling)
		}
	}
	at, err := e.place(op, siblings, target, ref.kind != UnitAssumption && e.recent.known[target.address])
	if err != nil {
		return err
	}
	switch ref.kind {
	case UnitStep:
		old.item.Set("steps", drop(List(old.item, "steps"), isItem(ref.item)))
		target.item.Set("steps", insert(List(target.item, "steps"), at, ref.item))
	case UnitAssumption:
		old.item.Set("as", insert(drop(anyList(old.item.Value("as")), isItem(ref.item)), at, ref.item))
	case UnitFunction:
		id := Str(ref.item, "id")
		old.item.Set("f", drop(anyList(old.item.Value("f")), func(item any) bool { return item == id }))
		target.item.Set("f", insert(anyList(target.item.Value("f")), at, id))
		thread := Str(target.item, "id")
		ref.item.Set("svc", Str(e.tree.service(target.address).item, "id"))
		ref.item.Set("th", thread)
		// A meeting point names the thread beside the function that meets there: it follows the function.
		for _, y := range Dicts(List(e.model, "sync")) {
			for _, end := range []string{"a", "b"} {
				if pair := anyList(y.Value(end)); len(pair) > 1 && pair[1] == id && pair[0] != thread {
					y.Set(end, append([]any{thread}, pair[1:]...))
				}
			}
		}
	}
	return nil
}

// stepsByAddress are the steps of the model with their function and their number in it, from 1.
func stepsByAddress(model jsonval.Dict) map[string][2]any {
	out := map[string][2]any{}
	for _, f := range Dicts(List(model, "functions")) {
		for i, step := range Dicts(List(f, "steps")) {
			out[stepAddress(Str(f, "id"), step, i)] = [2]any{Str(f, "id"), int64(i + 1)}
		}
	}
	return out
}

// nameSteps makes the messages of the scenarios name their steps by address instead of function and number, so the
// numbers do not point at other steps while steps are added, removed and moved. It also notes the steps and the
// meeting points the model has before the change.
func (e *unitEdit) nameSteps() {
	numbered := map[string]map[int64]string{}
	for address, at := range stepsByAddress(e.model) {
		function := at[0].(string)
		if numbered[function] == nil {
			numbered[function] = map[int64]string{}
		}
		numbered[function][at[1].(int64)] = address
		e.steps[address] = true
	}
	for _, y := range Dicts(List(e.model, "sync")) {
		e.meetings[Str(y, "id")] = true
	}
	for _, w := range Dicts(List(e.model, "scenarios")) {
		messages := []any{}
		for _, m := range anyList(w.Value("m")) {
			if q, ok := m.([]any); ok && len(q) > 4 {
				if n, isNumber := jsonval.Int(q[4]); isNumber {
					if address, found := numbered[jsonval.Str(q[3])][n]; found {
						q = append([]any{}, q...)
						q[4] = address
						m = q
					}
				}
			}
			messages = append(messages, m)
		}
		w.Set("m", messages)
	}
}

// numberSteps puts the messages of the scenarios back to function and number, as the model keeps them. A message
// that names a step this change removed is refused, and so is one, in messages this change wrote, that names a step
// that is not there.
func (e *unitEdit) numberSteps() error {
	steps := stepsByAddress(e.model)
	lengths := map[string]int64{}
	for _, f := range Dicts(List(e.model, "functions")) {
		lengths[Str(f, "id")] = int64(len(List(f, "steps")))
	}
	for _, w := range Dicts(List(e.model, "scenarios")) {
		address := "w-" + Str(w, "id")
		written := e.scenarios[address]
		messages := []any{}
		for i, m := range anyList(w.Value("m")) {
			q, ok := m.([]any)
			if !ok || len(q) <= 4 {
				messages = append(messages, m)
				continue
			}
			q = append([]any{}, q...)
			missing := false
			if step, named := q[4].(string); named {
				if at, found := steps[step]; found {
					q[3], q[4] = at[0], at[1]
				} else if e.steps[step] {
					return invalid(e.ctx, "Scenario {scenario} names step {step} in message {message}, and this change "+
						"removes that step. Change the messages (m) of the scenario in the same change.",
						i18n.P{"scenario": address, "step": step, "message": i + 1})
				} else {
					missing = written
				}
			} else if n, isNumber := jsonval.Int(q[4]); written && q[4] != nil && (!isNumber || n < 1 || n > lengths[jsonval.Str(q[3])]) {
				missing = true
			}
			if missing {
				return invalid(e.ctx, "Scenario {scenario} names step {step} in message {message}, and there is no such "+
					"step.", i18n.P{"scenario": address, "step": jsonval.Str(q[3]) + " / " + jsonval.Str(q[4]), "message": i + 1})
			}
			messages = append(messages, q)
		}
		w.Set("m", messages)
	}
	return nil
}

// dropBrokenMeetings removes the meeting points whose function or thread this change removed, as an arrow of the map
// goes with its ends, and the mark of a removed meeting point on the steps.
func (e *unitEdit) dropBrokenMeetings() {
	tree := indexUnits(e.model)
	e.model.Set("sync", drop(List(e.model, "sync"), func(item any) bool {
		y, _ := item.(jsonval.Dict)
		for _, end := range []string{"a", "b"} {
			pair := StrList(Get(y, end))
			if len(pair) < 2 {
				return false // no pair of thread and function: the checks of the map speak about it
			}
			f := tree.refs["f-"+pair[1]]
			if f == nil || tree.refs["t-"+Str(f.item, "svc")+"-"+pair[0]] == nil {
				return true
			}
		}
		return false
	}))
	kept := map[string]bool{}
	for _, y := range Dicts(List(e.model, "sync")) {
		kept[Str(y, "id")] = true
	}
	for _, f := range Dicts(List(e.model, "functions")) {
		for _, step := range Dicts(List(f, "steps")) {
			// Only the mark of a meeting point this change removed: any other mark is not this change's to clean.
			if meeting, ok := step.Value("sync").(string); ok && !kept[meeting] && e.meetings[meeting] {
				step.Delete("sync")
			}
		}
	}
}

// unitChangeOperations turns operations on elements of the model by services into the draft operations of the map
// that carry them out on the document as it is now. since is the revision the writer read the elements at: an
// operation on an element that an approved draft changed after it is refused, with the element and the revision.
// Beside the operations of the map it returns the element operations as the draft keeps them, with the addresses
// the server gave filled in, and those addresses as rows (operation, address, title).
func unitChangeOperations(ctx context.Context, data jsonval.Dict, operations any, since int64) ([]any, []any, []any, error) {
	list, ok := operations.([]any)
	if !ok || len(list) < 1 || len(list) > UnitChangeMax {
		return nil, nil, nil, invalid(ctx, "Give 1 to {max} operations on elements.", i18n.P{"max": UnitChangeMax})
	}
	model := ElementsToUnits(List(data, "nodes"), List(data, "edges"))
	if model == nil {
		return nil, nil, nil, invalid(ctx, "This project has no System in its map yet: send the whole model with put_units first.")
	}
	current := jsonval.IntOr(data.Value("revision"), 0)
	if since > current {
		return nil, nil, nil, invalid(ctx, "The map is at revision {revision}; expected_revision {expected} is newer than that.",
			i18n.P{"revision": current, "expected": since})
	}
	recent := changesAfter(data, since)
	if int64(len(recent.revisions)) < current-since {
		return nil, nil, nil, conflict(ctx, "The history of the project does not say what changed between revision "+
			"{expected} and revision {revision}. Read the elements again and send the change with expected_revision "+
			"{revision}.", i18n.P{"expected": since, "revision": current})
	}
	kept := ojson.Clone(list).([]any)
	e := &unitEdit{ctx: ctx, model: model, recent: recent, taken: map[string]bool{}, steps: map[string]bool{},
		meetings: map[string]bool{}, scenarios: map[string]bool{}}
	e.nameSteps()
	for i, raw := range kept {
		e.n = i + 1
		e.tree = indexUnits(e.model)
		op, _ := raw.(jsonval.Dict)
		var err error
		switch Get(op, "op") {
		case "update":
			err = e.update(op)
		case "add":
			err = e.add(op)
		case "remove":
			err = e.remove(op)
		case "move":
			err = e.move(op)
		default:
			err = opInvalid(e, "An operation is an object with op (update, add, remove or move) and the address of an element.")
		}
		if err != nil {
			return nil, nil, nil, err
		}
	}
	e.dropBrokenMeetings()
	if err := e.numberSteps(); err != nil {
		return nil, nil, nil, err
	}
	if err := checkSteps(ctx, model, Index(List(data, "nodes"))); err != nil {
		return nil, nil, nil, err
	}
	nodes, edges, err := UnitsToElements(ctx, model)
	if err != nil {
		return nil, nil, nil, err
	}
	out := systemOperations(data, nodes, edges)
	if len(out) == 0 {
		return nil, nil, nil, invalid(ctx, "The change leaves the System as it is: nothing to propose.")
	}
	return out, kept, e.assigned, nil
}

// ProposeUnitChange sends a change of single elements of the model by services as a draft of the map. It never
// approves: a person decides the draft in the app. The answer names the draft, what it changes on the map and the
// addresses given to new steps, and lists the other open drafts that change the same elements.
// @logic fn ProposeUnitChange start=model:2 partial
func ProposeUnitChange(ctx context.Context, projectID string, actor any, c UnitChange) (jsonval.Dict, error) {
	// @logic from agent "POST /mcp propose_unit_change → callTool" s=21,22,23
	// @logic if "jest expected_revision?" then=nie else=tak v="Bez expected_revision"
	if c.Expected == nil {
		// @logic end err "invalid: Give expected_revision" s=27
		return nil, invalid(ctx, "Give expected_revision: the revision at which you read the elements you change "+
			"(get_unit, list_units and get_units return it).")
	}
	since, err := Revision(ctx, c.Expected)
	if err != nil {
		return nil, err
	}
	if len(JSON(c.Operations)) > UnitsMaxBytes {
		return nil, invalid(ctx, "The model of services is larger than {limit} bytes.", i18n.P{"limit": UnitsMaxBytes})
	}
	var assigned, kept []any
	var count int
	// @logic call "Propose(Build: operacje z bieżącej mapy)" -> Propose into=none s=24,25
	draft, err := Propose(ctx, projectID, since, nil, actor, c.Reason, ProposeArgs{ProposalID: c.ProposalID,
		ExpectedVersion: c.ExpectedVersion, UI: c.UI, TaskID: c.TaskID, NeedTask: c.NeedTask, Title: c.Title,
		Build: func(data jsonval.Dict) ([]any, jsonval.Dict, error) {
			fields := jsonval.NewDict()
			if c.TaskID != nil {
				task, err := Task(ctx, data, c.TaskID)
				if err != nil {
					return nil, nil, err
				}
				fields.Set("task_id", task.Value("id"))
			}
			ops, own, given, err := unitChangeOperations(ctx, data, c.Operations, since)
			if err != nil {
				return nil, nil, err
			}
			fields.Set("unit_operations", own)
			assigned, kept, count = given, own, len(ops)
			return ops, fields, nil
		}})
	// @logic if "element zmienił się po expected_revision?" v="Element zmieniony"
	if err != nil {
		// @logic end err "conflict: element zmienił się" s=31
		return nil, err
	}
	// What the draft does to the map, element by element. An element that only stands at another number because a
	// neighbour came or went is left out; one this change moved itself is named as moved.
	moved := map[string]bool{}
	for _, op := range Dicts(kept) {
		if op.Value("op") == "move" {
			moved[plainAddress(Str(op, "address"))] = true
		}
	}
	changed := []any{}
	touched := map[string]bool{}
	for _, change := range Dicts(List(draft, "changes")) {
		before, _ := change.Value("before").(jsonval.Dict)
		after, _ := change.Value("after").(jsonval.Dict)
		id := Str(change, "id")
		row := jsonval.NewDict("address", id)
		switch {
		case before == nil:
			row.Set("change", "added")
		case after == nil:
			row.Set("change", "removed")
		case placeOnly(change):
			if !moved[id] {
				continue
			}
			row.Set("change", "moved")
		default:
			row.Set("change", "changed")
			row.Set("fields", changedFields(before, after))
		}
		touched[id] = true
		changed = append(changed, row)
	}
	out := jsonval.NewDict("project_id", projectID, "revision", draft.Value("base_revision"),
		"proposal", jsonval.NewDict("id", draft.Value("id"), "version", draft.Value("version"),
			"status", draft.Value("status"), "operations", int64(count)),
		"changed", changed)
	if title := draft.Value("title"); title != nil {
		out.Value("proposal").(jsonval.Dict).Set("title", title)
	}
	if len(assigned) > 0 {
		out.Set("assigned", assigned)
	}
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	overlaps := []any{}
	for _, other := range Dicts(all) {
		if !openStates[jsonval.Str(other.Value("status"))] || jsonval.Equal(other.Value("id"), draft.Value("id")) {
			continue
		}
		shared := []any{}
		for _, change := range Dicts(List(other, "changes")) {
			if id := Str(change, "id"); touched[id] && change.Value("kind") != "task" && !placeOnly(change) {
				shared = append(shared, id)
			}
		}
		if len(shared) > 0 {
			overlaps = append(overlaps, jsonval.NewDict("id", other.Value("id"), "author", other.Value("author"),
				"reason", other.Value("reason"), "addresses", shared))
		}
	}
	if len(overlaps) > 0 {
		out.Set("overlaps", overlaps)
	}
	out.Set("note", t(ctx, "The draft waits for a person to approve it in the app; the System stays as it is until then."))
	// @logic end ok "Szkic elementu" s=26
	return out, nil
}

// changedFields are the fields of a map element a change touches; those kept in its unit object come as unit.<key>,
// without the places the server keeps there (i, o).
func changedFields(before, after jsonval.Dict) []any {
	out := []any{}
	for _, key := range unionKeys(before, after) {
		if jsonval.Equal(before.Value(key), after.Value(key)) {
			continue
		}
		if key != "unit" {
			out = append(out, key)
			continue
		}
		was, _ := before.Value("unit").(jsonval.Dict)
		is, _ := after.Value("unit").(jsonval.Dict)
		if was == nil {
			was = ojson.NewObject()
		}
		if is == nil {
			is = ojson.NewObject()
		}
		for _, k := range unionKeys(was, is) {
			if k != "i" && k != "o" && !jsonval.Equal(was.Value(k), is.Value(k)) {
				out = append(out, "unit."+k)
			}
		}
	}
	return out
}
