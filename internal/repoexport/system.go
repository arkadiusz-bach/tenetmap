package repoexport

// The System of a project in the export (task T-17): system.md with the overview of services as a Mermaid flowchart
// and every exchange step by step as a Mermaid sequence diagram, and system/<service>.md with the functions of a
// service, each as a sequence diagram of its steps. GitHub draws the ```mermaid blocks; the text around them says the
// same for a reader without Mermaid. A project without a System gets none of these files. The diagrams name their
// boxes by position (s0, p0, …), so the output depends only on the model and its order.

import (
	"fmt"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// serviceKind names the kinds of services the model uses (k): a program, data, a library, something outside.
var serviceKind = map[string]string{"usluga": "service", "dane": "data", "lib": "library", "zewn": "external"}

var stateName = map[string]string{"kod": "in the code", "plan": "from the plan", "zal": "assumed", "brak": "not in the code"}

// systemModel is the model by services stored in the project's map, or nil when the project has no System or the
// System has no services yet.
func systemModel(project jsonval.Dict) jsonval.Dict {
	units := store.ElementsToUnits(list(project.Value("nodes")), list(project.Value("edges")))
	if units == nil || len(list(units.Value("services"))) == 0 {
		return nil
	}
	return units
}

// mermaidText makes a text safe inside a Mermaid label or message: the characters Mermaid reads itself become
// entity codes, and a text keeps one line.
func mermaidText(s string, message bool) string {
	var b strings.Builder
	for _, r := range strings.Join(jsonval.Split(s), " ") {
		switch {
		case r == '#':
			b.WriteString("#35;")
		case r == '"':
			b.WriteString("#quot;")
		case r == '<':
			b.WriteString("#lt;")
		case r == '>':
			b.WriteString("#gt;")
		case r == ';' && message:
			b.WriteString("#59;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func servicesOf(units jsonval.Dict) []jsonval.Dict { return store.Dicts(list(units.Value("services"))) }

// functionsOf are the functions of a service in the order of its processes and threads.
func functionsOf(units jsonval.Dict, service jsonval.Dict) []jsonval.Dict {
	byID := map[string]jsonval.Dict{}
	for _, f := range store.Dicts(list(units.Value("functions"))) {
		byID[jsonval.Str(f.Value("id"))] = f
	}
	var out []jsonval.Dict
	for _, p := range store.Dicts(list(service.Value("procs"))) {
		for _, th := range store.Dicts(list(p.Value("threads"))) {
			for _, id := range list(th.Value("f")) {
				if f, ok := byID[jsonval.Str(id)]; ok {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

func serviceFile(service jsonval.Dict) string { return "system/" + fileID(service.Value("id")) + ".md" }

// overviewChart is the flowchart of the services and the exchanges between them.
func overviewChart(units jsonval.Dict) []string {
	lines := []string{"```mermaid", "flowchart LR"}
	ids := map[string]string{}
	for i, s := range servicesOf(units) {
		id := fmt.Sprintf("s%d", i)
		ids[jsonval.Str(s.Value("id"))] = id
		name := mermaidText(text(s.Value("n")), false)
		shape := `["` + name + `"]`
		switch jsonval.Str(s.Value("k")) {
		case "zewn":
			shape = `(["` + name + `"])`
		case "dane":
			shape = `[("` + name + `")]`
		case "lib":
			shape = `[["` + name + `"]]`
		}
		lines = append(lines, "  "+id+shape)
	}
	for _, x := range store.Dicts(list(units.Value("exchanges"))) {
		a, b := ids[jsonval.Str(x.Value("a"))], ids[jsonval.Str(x.Value("b"))]
		if a == "" || b == "" {
			continue
		}
		if label := mermaidText(text(x.Value("pr")), false); label != "" {
			lines = append(lines, "  "+a+` -->|"`+label+`"| `+b)
		} else {
			lines = append(lines, "  "+a+" --> "+b)
		}
	}
	return append(lines, "```")
}

// message is one arrow of a sequence: who sends it to whom, what, whether it answers, and the step it belongs to.
type message struct {
	from, to, label string
	reply           bool
	group           string
}

// sequenceChart is a sequence diagram of the messages, with the lanes in the given order first and a note where
// each step starts.
func sequenceChart(units jsonval.Dict, order []any, messages []message) []string {
	participants := dict(units.Value("participants"))
	services := map[string]string{}
	for _, s := range servicesOf(units) {
		services[jsonval.Str(s.Value("id"))] = text(s.Value("n"))
	}
	var lanes []string
	seen := map[string]bool{}
	used := map[string]bool{}
	for _, m := range messages {
		used[m.from], used[m.to] = true, true
	}
	add := func(l string) {
		if !seen[l] && used[l] {
			seen[l] = true
			lanes = append(lanes, l)
		}
	}
	for _, l := range order {
		add(jsonval.Str(l))
	}
	for _, m := range messages {
		add(m.from)
		add(m.to)
	}
	ids := map[string]string{}
	lines := []string{"```mermaid", "sequenceDiagram"}
	for i, l := range lanes {
		ids[l] = fmt.Sprintf("p%d", i)
		name := l
		if p := dict(participants.Value(l)); p != nil && text(p.Value("n")) != "" {
			name = text(p.Value("n"))
		} else if services[l] != "" {
			name = services[l]
		}
		lines = append(lines, "  participant "+ids[l]+" as "+mermaidText(name, true))
	}
	span := ""
	if len(lanes) > 0 {
		span = ids[lanes[0]]
		if len(lanes) > 1 {
			span += "," + ids[lanes[len(lanes)-1]]
		}
	}
	group := "\x00"
	for _, m := range messages {
		if m.group != group {
			group = m.group
			if group != "" {
				lines = append(lines, "  Note over "+span+": "+mermaidText(group, true))
			}
		}
		arrow := "->>"
		if m.reply {
			arrow = "-->>"
		}
		lines = append(lines, "  "+ids[m.from]+arrow+ids[m.to]+": "+mermaidText(m.label, true))
	}
	return append(lines, "```")
}

// stepMessages are the calls of the steps of a function, each in the group of its step.
func stepMessages(f jsonval.Dict) []message {
	var out []message
	for i, s := range store.Dicts(list(f.Value("steps"))) {
		for _, q := range list(s.Value("seq")) {
			call, ok := q.([]any)
			if !ok || len(call) < 3 {
				continue
			}
			label := text(call[2])
			if len(call) > 4 && call[4] == "alt" {
				label = "(alternative) " + label
			}
			out = append(out, message{from: jsonval.Str(call[0]), to: jsonval.Str(call[1]), label: label,
				reply: len(call) > 3 && jsonval.IntOr(call[3], 0) == 1, group: fmt.Sprintf("%d. %s", i+1, text(s.Value("n")))})
		}
	}
	return out
}

// scenarioMessages are the calls of an exchange, each in the group of the function and step that handle it.
func scenarioMessages(units jsonval.Dict, scenario jsonval.Dict) []message {
	fns := map[string]jsonval.Dict{}
	for _, f := range store.Dicts(list(units.Value("functions"))) {
		fns[jsonval.Str(f.Value("id"))] = f
	}
	var out []message
	for _, q := range list(scenario.Value("m")) {
		call, ok := q.([]any)
		if !ok || len(call) < 3 {
			continue
		}
		m := message{from: jsonval.Str(call[0]), to: jsonval.Str(call[1]), label: text(call[2]), reply: len(call) > 5 && jsonval.IntOr(call[5], 0) == 1}
		if len(call) > 4 {
			if f := fns[jsonval.Str(call[3])]; f != nil {
				m.group = text(f.Value("n"))
				if steps, n := list(f.Value("steps")), int(jsonval.IntOr(call[4], 0)); n >= 1 && n <= len(steps) {
					m.group += fmt.Sprintf(", %d. %s", n, text(dict(steps[n-1]).Value("n")))
				}
			} else {
				m.group = jsonval.Str(call[3])
			}
		}
		out = append(out, m)
	}
	return out
}

// systemOverview is system.md: the services, the exchanges between them and every exchange step by step.
func systemOverview(project jsonval.Dict, units jsonval.Dict) string {
	lines := []string{"# System of " + jsonval.Str(project.Value("name")), "",
		"The model of the project by services, at project revision " + jsonval.Str(project.Value("revision")) + ": the services " +
			"of the code and what flows between them, then each exchange step by step. A program links to the page of " +
			"its functions. GitHub draws the diagrams; the tables say the same.", "",
		"## Architecture", ""}
	lines = append(lines, overviewChart(units)...)
	lines = append(lines, "", "| Service | Kind | Technology | Functions | State |", "|---|---|---|---:|---|")
	for _, s := range servicesOf(units) {
		name := cell(s.Value("n"))
		fns := functionsOf(units, s)
		if len(fns) > 0 {
			name = "[" + name + "](" + serviceFile(s) + ")"
		}
		lines = append(lines, "| "+name+" `"+jsonval.Str(s.Value("id"))+"` | "+lookup(serviceKind, s.Value("k"))+" | "+
			cell(s.Value("tech"))+" | "+fmt.Sprint(len(fns))+" | "+lookup(stateName, or(s, "v", "zal"))+" |")
	}
	if exchanges := store.Dicts(list(units.Value("exchanges"))); len(exchanges) > 0 {
		names := map[string]string{}
		for _, s := range servicesOf(units) {
			names[jsonval.Str(s.Value("id"))] = cell(s.Value("n"))
		}
		lines = append(lines, "", "### Exchanges", "", "| From | To | How | What |", "|---|---|---|---|")
		for _, x := range exchanges {
			lines = append(lines, "| "+names[jsonval.Str(x.Value("a"))]+" | "+names[jsonval.Str(x.Value("b"))]+" | "+cell(x.Value("pr"))+
				" | "+cell(x.Value("w"))+" |")
		}
	}
	if scenarios := store.Dicts(list(units.Value("scenarios"))); len(scenarios) > 0 {
		lines = append(lines, "", "## Exchanges step by step")
		for _, w := range scenarios {
			lines = append(lines, "", `<a id="w-`+jsonval.Str(w.Value("id"))+`"></a>`, "### "+text(w.Value("n")), "")
			if d := block(w.Value("d")); d != "" {
				lines = append(lines, d, "")
			}
			if messages := scenarioMessages(units, w); len(messages) > 0 {
				lines = append(lines, sequenceChart(units, list(w.Value("lanes")), messages)...)
			}
		}
	}
	return finish(lines)
}

// servicePage is system/<service>.md: a program with its threads and functions, each function a sequence diagram of
// its steps followed by the steps as a list.
func servicePage(project jsonval.Dict, units jsonval.Dict, s jsonval.Dict) string {
	lines := []string{"# " + text(s.Value("n")), "",
		"`u-" + jsonval.Str(s.Value("id")) + "` · " + lookup(serviceKind, s.Value("k")) + " · " + lookup(stateName, or(s, "v", "zal")) +
			" · [System of " + jsonval.Str(project.Value("name")) + "](../system.md)", ""}
	for _, f := range []string{"tech", "run", "where"} {
		if v := cell(s.Value(f)); v != "" {
			lines = append(lines, "- "+map[string]string{"tech": "Technology", "run": "Runs as", "where": "Where"}[f]+": "+v)
		}
	}
	if lines[len(lines)-1] != "" {
		lines = append(lines, "")
	}
	fns := map[string]jsonval.Dict{}
	for _, f := range store.Dicts(list(units.Value("functions"))) {
		fns[jsonval.Str(f.Value("id"))] = f
	}
	for _, p := range store.Dicts(list(s.Value("procs"))) {
		for _, th := range store.Dicts(list(p.Value("threads"))) {
			lines = append(lines, "## "+text(th.Value("n")), "", "`t-"+jsonval.Str(s.Value("id"))+"-"+jsonval.Str(th.Value("id"))+"` · "+
				text(p.Value("n"))+" · "+lookup(stateName, or(th, "v", "zal")), "")
			if d := block(th.Value("d")); d != "" {
				lines = append(lines, d, "")
			}
			for _, id := range list(th.Value("f")) {
				f := fns[jsonval.Str(id)]
				if f == nil {
					continue
				}
				fid := jsonval.Str(f.Value("id"))
				lines = append(lines, `<a id="f-`+fid+`"></a>`, "### "+text(f.Value("n")), "")
				facts := []string{"`f-" + fid + "`", lookup(stateName, or(f, "v", "zal"))}
				if e := cell(f.Value("entry")); e != "" {
					facts = append(facts, "entry: "+e)
				}
				lines = append(lines, strings.Join(facts, " · "), "")
				if g := block(f.Value("goal")); g != "" {
					lines = append(lines, g, "")
				}
				if messages := stepMessages(f); len(messages) > 0 {
					lines = append(lines, sequenceChart(units, list(f.Value("lanes")), messages)...)
					lines = append(lines, "")
				}
				for i, step := range store.Dicts(list(f.Value("steps"))) {
					line := fmt.Sprintf("%d. **%s**", i+1, cell(step.Value("n")))
					if d := cell(step.Value("d")); d != "" {
						line += ": " + d
					}
					lines = append(lines, line)
				}
				lines = append(lines, "")
			}
		}
	}
	return finish(lines)
}

// systemFiles adds the files of the System to an export, in a fixed order: system.md, then one page per service
// that has functions.
func systemFiles(out *ojson.Object, project jsonval.Dict) {
	units := systemModel(project)
	if units == nil {
		return
	}
	out.Set("system.md", systemOverview(project, units))
	for _, s := range servicesOf(units) {
		if len(functionsOf(units, s)) > 0 {
			out.Set(serviceFile(s), servicePage(project, units, s))
		}
	}
}
