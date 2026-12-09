package store

// The rules of the System diagrams (the scenario map: C4 from the context to the code, sequences and the activity of
// the code), checked when a model is written. The views draw what they can and skip the rest, so a model an agent
// wrote wrongly would look fine until someone noticed the missing call or the empty frame; the server says it at
// once instead, with the path of the field. An error refuses the model; a warning only comes back with the answer.
// The rules follow src/scenarioMap.mjs and src/scenarioLogic.mjs, and the example of the test shop
// (pattern/units-sklep-testowy.json, get_units_example) keeps every one of them.

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

var (
	styleStepKinds  = set("call", "ret", "async", "self")
	styleFrameKinds = set("alt", "opt", "bg")
	styleC4Kinds    = set("person", "ext", "cont")
	stylePartKinds  = set("comp", "table")
	styleCodeKinds  = set("class", "iface", "func", "entity")
	styleLinkKinds  = set("calls", "implements", "uses")
	styleLogicKinds = set("act", "call", "if", "loop", "tx", "fork", "end")
	styleEndKinds   = set("ok", "err")
)

// styleProblemsShown is how many problems the message of a refused model lists; the check mode gives all of them.
const styleProblemsShown = 20

// usesScenarioMap: the model draws the scenario map, it has systems, C4 roles, parts, or scenarios with steps or
// logic. Models by services without them (threads, functions, exchanges) are not checked here.
func usesScenarioMap(units py.Dict) bool {
	if len(List(units, "systems")) > 0 {
		return true
	}
	for _, s := range Dicts(List(units, "services")) {
		if Has(s, "c4") || Has(s, "parts") || Has(s, "sys") {
			return true
		}
	}
	for _, sc := range Dicts(List(units, "scenarios")) {
		if len(List(sc, "steps")) > 0 || Has(sc, "logic") {
			return true
		}
	}
	return false
}

// number reads a whole number of the model: JSON numbers come as int64 or float64.
func styleNumber(v any) (int, bool) {
	switch x := v.(type) {
	case int64:
		return int(x), true
	case int:
		return x, true
	case float64:
		if x == float64(int(x)) {
			return int(x), true
		}
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n), true
		}
	}
	return 0, false
}

func styleAt(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

// styleCode is a piece of code inside a component, with its methods, for the checks of af / bf and of the logic.
type styleCode struct{ methods map[string]bool }

// CheckUnitStyle checks the model against the rules of the System diagrams. It answers the errors, which refuse the
// model, and the warnings, each {path, message}: path names the field ("scenarios[4].steps[7].b"), message says what
// is wrong in the language of the request.
// @logic fn CheckUnitStyle partial
func CheckUnitStyle(ctx context.Context, units py.Dict) (errs, warns []any) {
	if !usesScenarioMap(units) {
		return nil, nil
	}
	styleErr := func(path, text string, params i18n.P) {
		errs = append(errs, py.NewDict("path", path, "message", t(ctx, text, params)))
	}
	styleWarn := func(path, text string, params i18n.P) {
		warns = append(warns, py.NewDict("path", path, "message", t(ctx, text, params)))
	}
	manual := units.Value("layout") == "manual"

	// The elements: systems, then services (persons, external systems, containers) with their parts and code.
	elements := map[string]string{} // id → kind
	codeByName := map[string][]styleCode{}
	codeIn := map[string]map[string]styleCode{} // part id → code by id and by name
	for i, s := range Dicts(List(units, "systems")) {
		path := styleAt("systems", i)
		id := Str(s, "id")
		if id != "" {
			elements[id] = "system"
		}
		if Str(s, "d") == "" {
			styleWarn(path+".d", "System {id} has no description d.", i18n.P{"id": id})
		}
	}
	// @logic act "Systemy, usługi, części i kod"
	for i, s := range Dicts(List(units, "services")) {
		path := styleAt("services", i)
		id := Str(s, "id")
		if id == "" {
			continue
		}
		if strings.ContainsAny(id, "/#") {
			styleErr(path+".id", "The id {id} must not hold / or #: they separate a service, its part and its code.",
				i18n.P{"id": id})
		}
		if elements[id] == "system" {
			styleErr(path+".id", "The id {id} is both a system and a service: the service would hold itself.",
				i18n.P{"id": id})
			continue
		}
		kind := py.Str(s.Value("c4"))
		if Has(s, "c4") && !styleC4Kinds[kind] {
			styleErr(path+".c4", "The C4 role of {id} is {value}; it must be person, ext or cont.",
				i18n.P{"id": id, "value": kind})
		}
		if !Has(s, "c4") {
			kind = "cont"
			if Str(s, "k") == "zewn" {
				kind = "ext"
			}
		}
		elements[id] = kind
		if sys := Str(s, "sys"); sys != "" {
			if kind != "cont" {
				styleErr(path+".sys", "{id} is not a container (c4 cont), so it cannot belong to system {sys}.",
					i18n.P{"id": id, "sys": sys})
			} else if elements[sys] != "system" {
				styleErr(path+".sys", "The system {sys} of {id} is not in systems.", i18n.P{"id": id, "sys": sys})
			}
		}
		if Str(s, "d") == "" {
			styleWarn(path+".d", "Service {id} has no description d.", i18n.P{"id": id})
		}
		if !manual {
			for _, key := range []string{"x", "y", "w", "h"} {
				if v, ok := styleNumber(s.Value(key)); (ok && v != 0 && (key == "x" || key == "y")) ||
					(Has(s, key) && key != "x" && key != "y") {
					styleWarn(path+"."+key, "The scenario map lays the elements out by itself, so {field} is "+
						"ignored; leave it out, or set layout: manual at the root to keep stored places.",
						i18n.P{"field": key})
				}
			}
		}
		parts := Dicts(List(s, "parts"))
		if len(parts) > 0 && kind != "cont" {
			styleErr(path+".parts", "{id} has parts but is no container (c4 cont): components and tables live "+
				"only inside a container.", i18n.P{"id": id})
		}
		seenParts := map[string]bool{}
		for j, p := range parts {
			ppath := styleAt(path+".parts", j)
			pid := Str(p, "id")
			if pid == "" {
				styleErr(ppath+".id", "A part of {id} has no id.", i18n.P{"id": id})
				continue
			}
			if strings.ContainsAny(pid, "/#") {
				styleErr(ppath+".id", "The id {id} must not hold / or #: they separate a service, its part and its code.",
					i18n.P{"id": pid})
			}
			if seenParts[pid] {
				styleErr(ppath+".id", "The part {part} repeats in {id}.", i18n.P{"part": pid, "id": id})
			}
			seenParts[pid] = true
			full := id + "/" + pid
			elements[full] = "part"
			if k := Str(p, "k"); !stylePartKinds[k] {
				styleErr(ppath+".k", "The kind of part {part} is {value}; it must be comp or table.",
					i18n.P{"part": full, "value": k})
			}
			if Str(p, "d") == "" {
				styleWarn(ppath+".d", "Part {part} has no description d.", i18n.P{"part": full})
			}
			own := map[string]styleCode{}
			codeIn[full] = own
			for c, code := range Dicts(List(p, "code")) {
				cpath := styleAt(ppath+".code", c)
				cid := Str(code, "id")
				if cid == "" {
					styleErr(cpath+".id", "A piece of code in {part} has no id.", i18n.P{"part": full})
					continue
				}
				if _, dup := own[cid]; dup {
					styleErr(cpath+".id", "The code {code} repeats in {part}.", i18n.P{"code": cid, "part": full})
				}
				if k := Str(code, "k"); !styleCodeKinds[k] {
					styleErr(cpath+".k", "The kind of code {code} is {value}; it must be class, iface, func or entity.",
						i18n.P{"code": cid, "value": k})
				}
				if Str(code, "d") == "" {
					styleWarn(cpath+".d", "Code {code} in {part} has no description d.", i18n.P{"code": cid, "part": full})
				}
				item := styleCode{methods: map[string]bool{}}
				for _, m := range Dicts(List(code, "m")) {
					item.methods[Str(m, "n")] = true
				}
				own[cid] = item
				if n := Str(code, "n"); n != "" && n != cid {
					own[n] = item
				}
				elements[full+"#"+cid] = "code"
				codeByName[cid] = append(codeByName[cid], item)
				if n := Str(code, "n"); n != "" && n != cid {
					codeByName[n] = append(codeByName[n], item)
				}
			}
			for c, col := range Dicts(List(p, "cols")) {
				if Str(col, "n") == "" {
					styleErr(styleAt(ppath+".cols", c)+".n", "A column of {part} has no name n.", i18n.P{"part": full})
					continue
				}
				elements[full+"#"+Str(col, "n")] = "col"
			}
			for c, link := range Dicts(List(p, "links")) {
				lpath := styleAt(ppath+".links", c)
				for _, end := range []string{"a", "b"} {
					if _, ok := own[Str(link, end)]; !ok {
						styleErr(lpath+"."+end, "The link names code {code} that {part} does not have.",
							i18n.P{"code": Str(link, end), "part": full})
					}
				}
				if k := Str(link, "k"); k != "" && !styleLinkKinds[k] {
					styleErr(lpath+".k", "The kind of a link is {value}; it must be calls, implements or uses.",
						i18n.P{"value": k})
				}
			}
		}
	}

	// codeAt checks af / bf of a step: the code (and method) in the component at that end.
	codeAt := func(path, end, f string) {
		if f == "" {
			return
		}
		if elements[end] != "part" {
			styleErr(path, "{field} names code, but the end {end} is no component (service/part).",
				i18n.P{"field": f, "end": end})
			return
		}
		name, method, hasMethod := strings.Cut(f, ".")
		code, ok := codeIn[end][name]
		if !ok {
			styleErr(path, "The component {end} has no code {code}.", i18n.P{"end": end, "code": name})
		} else if hasMethod && !code.methods[method] {
			styleErr(path, "The code {code} in {end} has no method {method}.",
				i18n.P{"end": end, "code": name, "method": method})
		}
	}

	// @logic act "Kroki: końce, af/bf, gałęzie, ramki"
	for i, sc := range Dicts(List(units, "scenarios")) {
		path := styleAt("scenarios", i)
		id := Str(sc, "id")
		steps := Dicts(List(sc, "steps"))
		if len(steps) == 0 && !Has(sc, "logic") {
			continue
		}
		if Str(sc, "d") == "" {
			styleWarn(path+".d", "Scenario {id} has no description d.", i18n.P{"id": id})
		}
		main := 0
		branches := map[string]bool{}
		for j, st := range steps {
			spath := styleAt(path+".steps", j)
			params := i18n.P{"scenario": id, "step": j + 1}
			for _, end := range []string{"a", "b"} {
				name := Str(st, end)
				if name == "" {
					styleErr(spath+"."+end, "Step {step} of scenario {scenario} has no end {end}.",
						i18n.P{"scenario": id, "step": j + 1, "end": end})
				} else if k := elements[name]; k == "" || k == "system" || k == "code" || k == "col" {
					styleErr(spath+"."+end, "Step {step} of scenario {scenario} goes to {element}, which is no "+
						"service or service/part of the model.", i18n.P{"scenario": id, "step": j + 1, "element": name})
				}
			}
			if k := Str(st, "k"); !styleStepKinds[k] {
				styleErr(spath+".k", "The kind of step {step} of scenario {scenario} is {value}; it must be call, "+
					"ret, async or self.", i18n.P{"scenario": id, "step": j + 1, "value": k})
			}
			if Str(st, "l") == "" {
				styleErr(spath+".l", "Step {step} of scenario {scenario} has no label l.", params)
			}
			codeAt(spath+".af", Str(st, "a"), Str(st, "af"))
			codeAt(spath+".bf", Str(st, "b"), Str(st, "bf"))
			if err := Str(st, "err"); err != "" {
				branches[err] = true
			} else {
				main++
				if Has(st, "after") {
					styleWarn(spath+".after", "Step {step} of scenario {scenario} is on the main path, so after "+
						"is ignored: it belongs to the first step of an error branch.", params)
				}
			}
		}
		if len(steps) > 0 && main == 0 {
			styleErr(path+".steps", "Scenario {scenario} has no main path: every step belongs to an error branch.",
				i18n.P{"scenario": id})
		}
		for j, st := range steps {
			if Str(st, "err") == "" || !Has(st, "after") {
				continue
			}
			if n, ok := styleNumber(st.Value("after")); !ok || n < 0 || n > main {
				styleErr(styleAt(path+".steps", j)+".after", "The branch {branch} of scenario {scenario} leaves the main "+
					"path after step {value}, which it does not have (1 to {count}).",
					i18n.P{"scenario": id, "branch": Str(st, "err"), "value": py.Str(st.Value("after")), "count": main})
			}
		}
		for j, fr := range Dicts(List(sc, "frames")) {
			fpath := styleAt(path+".frames", j)
			if k := Str(fr, "t"); !styleFrameKinds[k] {
				styleErr(fpath+".t", "The kind of a frame of scenario {scenario} is {value}; it must be alt, opt or bg.",
					i18n.P{"scenario": id, "value": k})
			}
			a, okA := styleNumber(fr.Value("a"))
			b, okB := styleNumber(fr.Value("b"))
			if !okA || !okB || a < 1 || b > len(steps) || a > b {
				styleErr(fpath, "A frame of scenario {scenario} spans steps {a} to {b}; the scenario has steps 1 to "+
					"{count}, and a frame goes from a to b, a not after b.",
					i18n.P{"scenario": id, "a": py.Str(fr.Value("a")), "b": py.Str(fr.Value("b")), "count": len(steps)})
			}
		}
		logic, hasLogic := sc.Value("logic").(py.Dict)
		if !hasLogic {
			if Has(sc, "logic") && sc.Value("logic") != nil {
				styleErr(path+".logic", "The logic of scenario {scenario} must be an object with lanes and nodes.",
					i18n.P{"scenario": id})
			}
			continue
		}
		lpath := path + ".logic"
		if len(steps) == 0 {
			styleErr(lpath, "Scenario {scenario} has logic but no steps: the logic shows the code of a scenario's "+
				"steps.", i18n.P{"scenario": id})
		}
		lanes := map[string]bool{}
		for j, lane := range Dicts(List(logic, "lanes")) {
			lid := Str(lane, "id")
			lanes[lid] = true
			if el := Str(lane, "el"); el == "" || elements[el] == "" || elements[el] == "system" {
				styleErr(styleAt(lpath+".lanes", j)+".el", "The lane {lane} of the logic of scenario {scenario} stands for "+
					"{element}, which the model does not have.", i18n.P{"scenario": id, "lane": lid, "element": el})
			}
		}
		if len(List(logic, "nodes")) == 0 {
			styleErr(lpath+".nodes", "The logic of scenario {scenario} has no nodes.", i18n.P{"scenario": id})
		}
		var walk func(path string, nodes []py.Dict)
		walk = func(path string, nodes []py.Dict) {
			for j, n := range nodes {
				npath := styleAt(path, j)
				kind := Str(n, "t")
				if !styleLogicKinds[kind] {
					styleErr(npath+".t", "The kind of a node of the logic of scenario {scenario} is {value}; it must "+
						"be act, call, if, loop, tx, fork or end.", i18n.P{"scenario": id, "value": kind})
				}
				if lane := Str(n, "in"); !lanes[lane] {
					styleErr(npath+".in", "A node of the logic of scenario {scenario} stands in lane {lane}, which "+
						"the logic does not have.", i18n.P{"scenario": id, "lane": lane})
				}
				for _, s := range anyList(n.Value("s")) {
					if k, ok := styleNumber(s); !ok || k < 1 || k > len(steps) {
						styleErr(npath+".s", "A node of the logic of scenario {scenario} names step {value}; the "+
							"scenario has steps 1 to {count}.", i18n.P{"scenario": id, "value": py.Str(s), "count": len(steps)})
					}
				}
				if v := Str(n, "v"); v != "" && !branches[v] {
					styleErr(npath+".v", "The logic of scenario {scenario} names the error branch {branch}, which "+
						"no step has (err).", i18n.P{"scenario": id, "branch": v})
				}
				if to := Str(n, "to"); to != "" {
					name, method, hasMethod := strings.Cut(to, ".")
					found, withMethod := len(codeByName[name]) > 0, false
					for _, c := range codeByName[name] {
						withMethod = withMethod || c.methods[method]
					}
					if !found {
						styleErr(npath+".to", "The logic of scenario {scenario} calls {to}, but no component has "+
							"the code {code}.", i18n.P{"scenario": id, "to": to, "code": name})
					} else if hasMethod && !withMethod {
						styleErr(npath+".to", "The logic of scenario {scenario} calls {to}, but the code {code} has "+
							"no method {method}.", i18n.P{"scenario": id, "to": to, "code": name, "method": method})
					}
				}
				switch kind {
				case "if", "fork":
					if len(List(n, "br")) == 0 {
						styleErr(npath+".br", "A node {kind} of the logic of scenario {scenario} has no branches br.",
							i18n.P{"scenario": id, "kind": kind})
					}
				case "loop", "tx":
					if len(List(n, "do")) == 0 {
						styleErr(npath+".do", "A node {kind} of the logic of scenario {scenario} holds nothing in do.",
							i18n.P{"scenario": id, "kind": kind})
					}
				case "end":
					if k := Str(n, "k"); k != "" && !styleEndKinds[k] {
						styleErr(npath+".k", "An end of the logic of scenario {scenario} is {value}; it must be ok "+
							"or err.", i18n.P{"scenario": id, "value": k})
					}
				}
				walk(npath+".do", Dicts(List(n, "do")))
				for b, br := range Dicts(List(n, "br")) {
					bpath := styleAt(npath+".br", b)
					if v := Str(br, "v"); v != "" && !branches[v] {
						styleErr(bpath+".v", "The logic of scenario {scenario} names the error branch {branch}, "+
							"which no step has (err).", i18n.P{"scenario": id, "branch": v})
					}
					walk(bpath+".do", Dicts(List(br, "do")))
				}
			}
		}
		// @logic act "Logika: tory, węzły, to"
		walk(lpath+".nodes", Dicts(List(logic, "nodes")))
	}
	return errs, warns
}

// styleRefusal is the error of a model that breaks the rules: the first problems, each with its path.
func styleRefusal(ctx context.Context, errs []any) error {
	lines := []string{t(ctx, "The model breaks the rules of the System diagrams (problems: {count}); check it with put_units "+
		"check_only: true, and see get_units_example:", i18n.P{"count": len(errs)})}
	for i, e := range errs {
		if i == styleProblemsShown {
			lines = append(lines, t(ctx, "… and {count} more.", i18n.P{"count": len(errs) - i}))
			break
		}
		d := e.(py.Dict)
		lines = append(lines, "- "+Str(d, "path")+": "+Str(d, "message"))
	}
	return apperr.Invalidf(strings.Join(lines, "\n"))
}

// CheckUnits checks a whole model as put_units would take it, without writing anything: merged with the System of
// the project's map as put_units merges it (the parts left out stay, named in kept), then the shape of the lists, the
// flow of the functions and the rules of the System diagrams. ok is false when put_units would refuse it.
// @logic fn CheckUnits partial
func CheckUnits(ctx context.Context, projectID string, units any) (py.Dict, error) {
	body, ok := units.(py.Dict)
	if !ok {
		return nil, invalid(ctx, "The model of services must be a JSON object.")
	}
	var errs, kept []any
	if projectID != "" {
		// @logic act "Wczytaj mapę" s=4
		data, err := MapData(ctx, projectID)
		if err != nil {
			return nil, err
		}
		// @logic if "mapa ma System?"
		if Item(Index(List(data, "nodes")), SystemRoot) != nil {
			// @logic call "Dołóż brakujące części" -> keepMissingParts s=5
			merged, left, err := keepMissingParts(ctx, body, data)
			if err != nil {
				errs = append(errs, py.NewDict("path", "", "message", err.Error()))
			} else {
				body, kept = merged, left
			}
		}
	}
	// @logic loop "checkUnits, checkExecutionFlow"
	for _, check := range []func(context.Context, py.Dict) error{checkUnits, checkExecutionFlow} {
		// @logic act "Kształt list i przepływ funkcji" s=6
		if err := check(ctx, body); err != nil {
			errs = append(errs, py.NewDict("path", "", "message", err.Error()))
		}
	}
	if len(errs) == 0 {
		if _, _, err := UnitsToElements(ctx, body); err != nil {
			errs = append(errs, py.NewDict("path", "", "message", err.Error()))
		}
	}
	if len(JSON(body)) > UnitsMaxBytes {
		errs = append(errs, py.NewDict("path", "", "message",
			t(ctx, "The model of services is larger than {limit} bytes.", i18n.P{"limit": UnitsMaxBytes})))
	}
	// @logic call "Reguły diagramów" -> CheckUnitStyle s=7
	style, warns := CheckUnitStyle(ctx, body)
	errs = append(errs, style...)
	if errs == nil {
		errs = []any{}
	}
	if warns == nil {
		warns = []any{}
	}
	note := t(ctx, "Nothing was written. put_units without check_only would take this model.")
	if len(errs) > 0 {
		note = t(ctx, "Nothing was written. put_units would refuse this model: fix the errors, each at its path.")
	}
	// @logic end ok "{ok, errors, warnings, kept}; nic nie zapisano" s=8,9
	out := py.NewDict("ok", len(errs) == 0, "errors", errs, "warnings", warns, "note", note)
	if len(kept) > 0 {
		out.Set("kept", kept)
	}
	return out, nil
}
