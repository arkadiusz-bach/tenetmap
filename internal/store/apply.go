package store

import (
	"context"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func validateTree(ctx context.Context, nodes *ojson.Object) error {
	done := map[string]bool{}
	for _, key0 := range nodes.Keys() {
		path := map[string]bool{}
		current := Item(nodes, key0)
		for current != nil && !done[Str(current, "id")] {
			key := Str(current, "id")
			if path[key] {
				return invalid(ctx, "Nesting the nodes makes a cycle at {id}.", i18n.P{"id": key})
			}
			path[key] = true
			parent := current.Value("parent")
			if parent == nil {
				break
			}
			p, ok := parent.(string)
			if !ok || Item(nodes, p) == nil {
				return invalid(ctx, "Parent node {id} not found.", i18n.P{"id": parent})
			}
			current = Item(nodes, p)
		}
		for k := range path {
			done[k] = true
		}
	}
	return nil
}

func sequenceText(ctx context.Context, value any, limit int, field string) error {
	s, ok := value.(string)
	visible := false
	if ok {
		for _, r := range s {
			if jsonval.IsPrintable(r) && !jsonval.IsSpace(r) {
				visible = true
				break
			}
		}
	}
	if !ok || jsonval.Len(s) > limit || !visible {
		return invalid(ctx, "{field} needs visible text of up to {limit} characters.",
			i18n.P{"field": t(ctx, field), "limit": limit})
	}
	return nil
}

func keysEqual(d jsonval.Dict, keys ...string) bool {
	if d.Len() != len(keys) {
		return false
	}
	for _, k := range keys {
		if !Has(d, k) {
			return false
		}
	}
	return true
}

func validateSequence(ctx context.Context, value any) error {
	if value == nil {
		return nil
	}
	sequence, ok := value.(jsonval.Dict)
	if !ok || !keysEqual(sequence, "participants", "messages") {
		return invalid(ctx, "A sequence diagram needs the fields participants and messages.")
	}
	participants, ok := sequence.Value("participants").([]any)
	if !ok || len(participants) < MinParticipants || len(participants) > MaxParticipants {
		return invalid(ctx, "A sequence diagram needs {min} to {max} participants.",
			i18n.P{"min": MinParticipants, "max": MaxParticipants})
	}
	names := map[string]bool{}
	for _, p := range participants {
		if err := sequenceText(ctx, p, MaxParticipantName, i18n.N_("The name of a participant")); err != nil {
			return err
		}
		names[jsonval.Strip(p.(string))] = true
	}
	if len(names) != len(participants) {
		return invalid(ctx, "The participants of a sequence diagram need different names.")
	}
	messages, ok := sequence.Value("messages").([]any)
	if !ok || len(messages) < 1 || len(messages) > MaxMessages {
		return invalid(ctx, "A sequence diagram needs 1 to {max} messages.", i18n.P{"max": MaxMessages})
	}
	isParticipant := func(v any) bool {
		for _, p := range participants {
			if jsonval.Equal(p, v) {
				return true
			}
		}
		return false
	}
	for _, m := range messages {
		message, ok := m.(jsonval.Dict)
		if !ok || !keysEqual(message, "from", "to", "label") {
			return invalid(ctx, "A message of a sequence needs the fields from, to and label.")
		}
		if !isParticipant(message.Value("from")) || !isParticipant(message.Value("to")) {
			return invalid(ctx, "The sender and the recipient of a message must be participants of the sequence.")
		}
		if err := sequenceText(ctx, message.Value("label"), MaxMessageLabel, i18n.N_("The text of a message")); err != nil {
			return err
		}
	}
	return nil
}

func validateDiagrams(ctx context.Context, nodes *ojson.Object) error {
	for _, key := range nodes.Keys() {
		node := Item(nodes, key)
		if node.Value("type") == "diagram" {
			kind, ok := node.Value("diagram_kind").(string)
			if !ok || !DiagramKinds[kind] {
				return invalid(ctx, "Give the kind of the diagram: flow, assumptions or sequence.")
			}
			if kind != "sequence" && node.Value("sequence") != nil {
				return invalid(ctx, "Only a sequence diagram has messages.")
			}
		} else if Has(node, "diagram_kind") {
			return invalid(ctx, "Only a named diagram has the field diagram_kind.")
		}
		var parent jsonval.Dict
		if p, ok := node.Value("parent").(string); ok {
			parent = Item(nodes, p)
		}
		if Get(parent, "diagram_kind") == "sequence" {
			return invalid(ctx, "Write the content of a sequence diagram in its field sequence. Move its nodes to a flow "+
				"diagram.")
		}
		if Get(parent, "diagram_kind") == "assumptions" && node.Value("type") != "assumption" && node.Value("type") != "diagram" {
			return invalid(ctx, "An assumptions diagram holds only assumptions and named subdiagrams.")
		}
	}
	return nil
}

func normalizeNodeNames(ctx context.Context, value any, field string) ([]any, error) {
	values, ok := value.([]any)
	if !ok || len(values) > MaxNodeNames {
		return nil, invalid(ctx, "The field {field} needs a list of up to {limit} names.",
			i18n.P{"field": field, "limit": MaxNodeNames})
	}
	seen := map[string]bool{}
	var names []any
	for _, v := range values {
		s, ok := v.(string)
		if !ok || jsonval.Len(jsonval.Strip(s)) < 1 || jsonval.Len(jsonval.Strip(s)) > MaxNodeNameLen {
			return nil, invalid(ctx, "A name in the field {field} needs 1 to {limit} characters without the spaces around it.",
				i18n.P{"field": field, "limit": MaxNodeNameLen})
		}
		name := jsonval.Strip(s)
		if !seen[strings.ToLower(name)] {
			seen[strings.ToLower(name)] = true
			names = append(names, name)
		}
	}
	return names, nil
}

// isoDate is date.fromisoformat for a YYYY-MM-DD text.
func isoDate(value any) bool {
	s, ok := value.(string)
	if !ok || len(s) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func validateDecision(ctx context.Context, node jsonval.Dict, nodes *ojson.Object) error {
	status, successor := node.Value("status"), node.Value("superseded_by")
	if status != nil {
		s, ok := status.(string)
		if !ok || !contains(RuleStatuses, s) {
			return invalid(ctx, "The status of an assumption is accepted, proposed or superseded.")
		}
	}
	if node.Value("type") != "assumption" && (status != nil || successor != nil) {
		return invalid(ctx, "Only an assumption has a status and a successor, and {id} is not one.", i18n.P{"id": node.Value("id")})
	}
	if successor != nil {
		if status != "superseded" {
			return invalid(ctx, "Assumption {id} has a successor, so it needs the status superseded.", i18n.P{"id": node.Value("id")})
		}
		id, err := ID(ctx, successor)
		if err != nil {
			return err
		}
		if id == node.Value("id") || Get(Item(nodes, id), "type") != "assumption" {
			return invalid(ctx, "The successor of assumption {id} must be another assumption of the project, and "+
				"“{successor}” is not one.", i18n.P{"id": node.Value("id"), "successor": successor})
		}
	}
	if node.Value("rationale") != nil {
		if _, err := Text(ctx, node.Value("rationale"), "rationale", false); err != nil {
			return err
		}
	}
	if decided := node.Value("decided"); decided != nil && !isoDate(decided) {
		return invalid(ctx, "The date of the decision has the format YYYY-MM-DD.")
	}
	return nil
}

// ValidateElements checks nodes, edges and task anchors together.
func ValidateElements(ctx context.Context, nodes, edges, tasks *ojson.Object) error {
	for _, k := range edges.Keys() {
		if Has(nodes, k) {
			return invalid(ctx, "Nodes, arrows and tasks need different IDs.")
		}
	}
	for _, k := range tasks.Keys() {
		if Has(nodes, k) || Has(edges, k) {
			return invalid(ctx, "Nodes, arrows and tasks need different IDs.")
		}
	}
	for _, key := range nodes.Keys() {
		node := Item(nodes, key)
		typ, ok := node.Value("type").(string)
		if !ok || !NodeTypes[typ] {
			return invalid(ctx, "Unknown node type “{type}”.", i18n.P{"type": node.Value("type")})
		}
		if err := number(ctx, node.Value("x"), "x"); err != nil {
			return err
		}
		if err := number(ctx, node.Value("y"), "y"); err != nil {
			return err
		}
		if node.Value("parent") != nil {
			if _, err := ID(ctx, node.Value("parent")); err != nil {
				return err
			}
		}
		if node.Value("owner") != nil {
			if _, err := Text(ctx, node.Value("owner"), "owner", false); err != nil {
				return err
			}
		}
		if err := validateDecision(ctx, node, nodes); err != nil {
			return err
		}
		for _, field := range []string{"tags", "actors"} {
			if Has(node, field) {
				names, err := normalizeNodeNames(ctx, node.Value(field), field)
				if err != nil {
					return err
				}
				if len(names) > 0 {
					node.Set(field, names)
				} else {
					node.Delete(field)
				}
			}
		}
		if err := validateSequence(ctx, node.Value("sequence")); err != nil {
			return err
		}
	}
	if err := validateTree(ctx, nodes); err != nil {
		return err
	}
	if err := validateDiagrams(ctx, nodes); err != nil {
		return err
	}
	if err := validateSystem(ctx, nodes, edges); err != nil {
		return err
	}
	for _, key := range edges.Keys() {
		edge := Item(edges, key)
		if r := edge.Value("relation"); r != nil && r != "assumption" && !SystemRelations[jsonval.Str(r)] {
			return invalid(ctx, "The relation of an arrow is assumption, exchange, sync or null.")
		}
		for _, end := range []string{"source", "target"} {
			id, err := ID(ctx, edge.Value(end))
			if err != nil {
				return err
			}
			if !Has(nodes, id) {
				return invalid(ctx, "Arrow {id} points to node {node}, which does not exist.",
					i18n.P{"id": edge.Value("id"), "node": edge.Value(end)})
			}
		}
		if _, err := Text(ctx, getOr(edge, "condition", ""), "condition", false); err != nil {
			return err
		}
	}
	for i, table := range []*ojson.Object{nodes, edges} {
		for _, key := range table.Keys() {
			item := Item(table, key)
			if _, err := Text(ctx, item.Value("label"), "label", i == 0); err != nil {
				return err
			}
			if _, err := Text(ctx, getOr(item, "description", ""), "description", false); err != nil {
				return err
			}
			assumptions, ok := getOr(item, "assumptions", []any{}).([]any)
			if !ok {
				return invalid(ctx, "Assumptions must be a list of texts.")
			}
			for _, rule := range assumptions {
				if _, err := Text(ctx, rule, "assumptions", true); err != nil {
					return err
				}
			}
		}
	}
	for _, key := range tasks.Keys() {
		task := Item(tasks, key)
		anchors, err := IDs(ctx, getOr(task, "anchors", []any{}))
		if err != nil {
			return err
		}
		for _, anchor := range anchors {
			if !anchorExists(inTables(nodes, edges), anchor) {
				return invalid(ctx, "Element {anchor} of task {task} does not exist.",
					i18n.P{"anchor": anchor, "task": task.Value("id")})
			}
		}
	}
	return nil
}

// getOr is d.get(key, def).
func getOr(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

func newElement(kind, key string, count int) jsonval.Dict {
	if kind == "node" {
		return jsonval.NewDict("id", key, "label", "", "type", "action", "x", int64((count%4)*260),
			"y", int64((count/4)*150), "description", "", "assumptions", []any{}, "parent", nil, "owner", nil)
	}
	return jsonval.NewDict("id", key, "label", "", "condition", "", "description", "", "assumptions", []any{})
}

func allowedFields(kind string) map[string]bool {
	switch kind {
	case "node":
		return NodeFields
	case "edge":
		return EdgeFields
	}
	return set("anchors")
}

// Apply applies draft operations to a project document and returns the diff: one change per element that
// differs, with its state before and after.
func Apply(ctx context.Context, data jsonval.Dict, operations any) ([]any, error) {
	ops, ok := operations.([]any)
	if !ok || len(ops) < 1 || len(ops) > 10000 {
		return nil, invalid(ctx, "Give 1 to 10000 operations.")
	}
	before := map[string]*ojson.Object{}
	tables := map[string]*ojson.Object{}
	for _, k := range Kinds {
		before[k.Kind] = Index(List(data, k.Field))
		tables[k.Kind] = ojson.Clone(before[k.Kind]).(*ojson.Object)
	}
	for _, raw := range ops {
		op, ok := raw.(jsonval.Dict)
		if !ok {
			return nil, invalid(ctx, "An operation must be an object.")
		}
		key, err := ID(ctx, op.Value("id"))
		if err != nil {
			return nil, err
		}
		kind, _ := op.Value("kind").(string)
		action := op.Value("op")
		if fieldOf(kind) == "" || (action != "add" && action != "remove" && action != "update") {
			return nil, invalid(ctx, "Unknown kind of operation.")
		}
		table := tables[kind]
		valuesRaw, has := op.Get("values")
		if !has {
			valuesRaw = ojson.NewObject()
		}
		values, ok := valuesRaw.(jsonval.Dict)
		if ok {
			allowed := allowedFields(kind)
			for _, f := range values.Keys() {
				if !allowed[f] {
					ok = false
				}
			}
		}
		if !ok {
			return nil, invalid(ctx, "Fields not allowed for {kind}.", i18n.P{"kind": kind})
		}
		if kind == "task" && action != "update" {
			return nil, invalid(ctx, "On the map you can only change the anchors of an existing task.")
		}
		if action == "add" {
			if Has(table, key) {
				return nil, conflict(ctx, "Element {id} already exists.", i18n.P{"id": key})
			}
			table.Set(key, newElement(kind, key, table.Len()))
		} else if !Has(table, key) {
			return nil, conflict(ctx, "Element {id} no longer exists.", i18n.P{"id": key})
		}
		if action == "remove" {
			if values.Len() > 0 {
				return nil, invalid(ctx, "Removing an element takes no other fields.")
			}
			table.Delete(key)
			continue
		}
		item := Item(table, key)
		for _, f := range values.Keys() {
			item.Set(f, ojson.Clone(values.Value(f)))
		}
		if kind == "node" {
			// Omitted fields on existing maps and an explicit clear have the same meaning.
			for _, field := range []string{"sequence", "unit"} {
				if item.Value(field) == nil {
					item.Delete(field)
				}
			}
		}
		if kind == "edge" && item.Value("relation") == nil {
			item.Delete("relation")
		}
		if kind == "node" {
			// Accepted is the default state, so it is stored as an absent status, like other cleared fields.
			for _, field := range DecisionFields {
				v := item.Value(field)
				if v == nil || v == "" || (field == "status" && v == "accepted") {
					item.Delete(field)
				}
			}
		}
	}
	nodes, edges, tasks := tables["node"], tables["edge"], tables["task"]
	removedNodes := map[string]bool{}
	var removedOrder []string
	for _, k := range before["node"].Keys() {
		if !Has(nodes, k) {
			removedNodes[k] = true
			removedOrder = append(removedOrder, k)
		}
	}
	// Existing descendants, incident edges and their task anchors appear explicitly in the diff.
	descendants := map[string][]string{}
	for _, key := range nodes.Keys() {
		parent := Item(nodes, key).Value("parent")
		if parent != nil {
			p, err := ID(ctx, parent)
			if err != nil {
				return nil, err
			}
			descendants[p] = append(descendants[p], key)
		}
	}
	queue := append([]string{}, removedOrder...)
	for len(queue) > 0 {
		last := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, child := range descendants[last] {
			removedNodes[child] = true
			nodes.Delete(child)
			queue = append(queue, child)
		}
	}
	for _, key := range edges.Keys() {
		edge := Item(edges, key)
		source, err := ID(ctx, edge.Value("source"))
		if err != nil {
			return nil, err
		}
		target, err := ID(ctx, edge.Value("target"))
		if err != nil {
			return nil, err
		}
		if removedNodes[source] || removedNodes[target] {
			edges.Delete(key)
		}
	}
	removed := map[string]bool{}
	for k := range removedNodes {
		removed[k] = true
	}
	for _, k := range before["edge"].Keys() {
		if !Has(edges, k) {
			removed[k] = true
		}
	}
	var orphaned []string
	free := FreeTasks(data)
	was := inTables(before["node"], before["edge"]) // anchors name elements of the map as it was
	for _, key := range tasks.Keys() {
		task := Item(tasks, key)
		anchors, err := IDs(ctx, getOr(task, "anchors", []any{}))
		if err != nil {
			return nil, err
		}
		kept := []any{}
		for _, a := range anchors {
			if !removed[anchorTarget(was, a)] {
				kept = append(kept, a)
			}
		}
		task.Set("anchors", kept)
		// An open task always stays pinned to the map, so nobody works on something the map does not show, unless the
		// project lets tasks go without a place on the map.
		if len(kept) == 0 && !TaskClosed(task.Value("status")) && !free && jsonval.Truthy(Get(Item(before["task"], key), "anchors")) {
			orphaned = append(orphaned, key)
		}
	}
	if len(orphaned) > 0 {
		return nil, invalid(ctx, "Tasks {tasks} would lose their System element. First pin them to another System element "+
			"or finish them.", i18n.P{"tasks": strings.Join(orphaned, ", ")})
	}
	if err := ValidateElements(ctx, nodes, edges, tasks); err != nil {
		return nil, err
	}
	changes := []any{}
	for _, k := range Kinds {
		table, previous := tables[k.Kind], before[k.Kind]
		keys := unique(append(previous.Keys(), table.Keys()...))
		for _, key := range keys {
			old, newer := previous.Value(key), table.Value(key)
			if !jsonval.Equal(old, newer) {
				changes = append(changes, jsonval.NewDict("kind", k.Kind, "id", key, "before", old, "after", newer))
			}
		}
		data.Set(k.Field, Values(table))
	}
	if len(changes) == 0 {
		return nil, invalid(ctx, "The proposal has no changes.")
	}
	return changes, nil
}
