package mcp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// serviceAssumption is an assumption of a service as a test finds or writes it in the export of the example project.
type serviceAssumption struct{ address, title, text string }

// manyAssumptions gives the server of the example project count assumptions: the five it has, with texts of two to
// three thousand characters, and new ones with texts of about three thousand. It returns all of them in their order.
func manyAssumptions(t *testing.T, document py.Dict, count int) []serviceAssumption {
	t.Helper()
	var all []serviceAssumption
	for _, node := range store.Dicts(store.List(document.Value("project").(py.Dict), "nodes")) {
		if node.Value("id") != "u-srv" {
			continue
		}
		unit := node.Value("unit").(py.Dict)
		titles, meta := store.List(node, "assumptions"), store.List(unit, "as_meta")
		for i := len(titles) + 1; i <= count; i++ {
			sentence := fmt.Sprintf("Zdanie dopisanego założenia numer %02d, które wiąże pracę w usłudze Serwer. ", i)
			titles = append(titles, fmt.Sprintf("Dopisane założenie usługi Serwer numer %02d: krótko, co obowiązuje.", i))
			meta = append(meta, py.NewDict("id", fmt.Sprintf("U-srv-%d", i), "src", "internal/server/server.go:Server.route", "v", "plan",
				"d", py.Slice(strings.Repeat(sentence, 45), 0, 3000)))
		}
		node.Set("assumptions", titles)
		unit.Set("as_meta", meta)
		for i, title := range titles {
			item := meta[i].(py.Dict)
			all = append(all, serviceAssumption{"u-srv/" + py.Str(item.Value("id")), py.Str(title), py.Str(item.Value("d"))})
		}
	}
	if len(all) != count {
		t.Fatalf("the server of the example project has %d assumptions after the change, not %d", len(all), count)
	}
	return all
}

// An agent reads a service of the System that has many long assumptions. The read of the map used to give the node of
// a service as the map keeps it, with the text of every assumption: the server of the example, with five of them,
// took 15,879 characters, with nine it passed the budget in get_element_context and with ten on its level in
// get_submap (the fourth review of the context budget, finding 2, probe TestPrzeglad4_UslugaZKolejnymiZalozeniami).
// Here the server has twenty assumptions of about three thousand characters, over sixty thousand in all: both reads
// keep within the budget, give a row for each assumption and the address that get_unit reads it whole by.
func TestAnAgentReadsAServiceWithManyAssumptions(t *testing.T) {
	var written []serviceAssumption
	e := newExampleCallsWith(t, func(document py.Dict) { written = manyAssumptions(t, document, 20) })
	p := []any{"project_id", e.project}
	read := func(name string, pairs ...any) py.Dict {
		t.Helper()
		answer, size := e.must("Claude", name, append(append([]any{}, p...), pairs...)...)
		if size > store.ReadBudget {
			t.Fatalf("%s %s answers %d characters, over the budget of %d", name, store.JSON(py.NewDict(pairs...)), size, store.ReadBudget)
		}
		return answer
	}
	data, err := store.MapData(e.ctx, e.project)
	if err != nil {
		t.Fatal(err)
	}
	kept := store.Item(store.Index(store.List(data, "nodes")), "u-srv")
	texts := 0
	for _, a := range written {
		texts += py.Len(a.text)
	}
	if size := store.Size(kept); size < 2*store.ReadBudget || texts < 55000 {
		t.Fatalf("the server takes %d characters on the map, its texts %d: too few for this test", size, texts)
	}

	context := read("get_element_context", "element_id", "u-srv")
	element := context.Value("element").(py.Dict)
	titles := store.StrList(element.Value("assumptions"))
	rows := store.Dicts(store.List(element.Value("unit").(py.Dict), "as_meta"))
	if len(titles) != len(written) || len(rows) != len(written) || store.Size(element) > 8000 {
		t.Fatalf("%d assumptions: %d titles, %d rows, the element takes %d characters", len(written), len(titles), len(rows), store.Size(element))
	}
	if note := py.Str(context.Value("note")); !strings.Contains(note, "get_unit") || !strings.Contains(note, "left_out") {
		t.Fatalf("the answer does not say how to read the texts: %q", note)
	}
	// Each assumption comes whole with the call its row points to.
	for i, row := range rows {
		want := written[i]
		if row.Value("address") != want.address || titles[i] != want.title || store.JSON(row.Value("left_out")) != `["d"]` || store.Has(row, "d") {
			t.Fatalf("the row %d: %v, beside the title %q", i, store.JSON(row), titles[i])
		}
		whole := read("get_unit", "address", row.Value("address"))
		fields := whole.Value("unit").(py.Dict).Value("fields").(py.Dict)
		if fields.Value("t") != want.title || fields.Value("d") != want.text || fields.Value("src") != row.Value("src") || fields.Value("v") != row.Value("v") {
			t.Fatalf("the assumption %s read whole: title %q, a text of %d characters (written: %d)", want.address, fields.Value("t"),
				py.Len(py.Str(fields.Value("d"))), py.Len(want.text))
		}
	}
	// The same element by its anchor, and on its level, every page of which keeps within the budget.
	if byAnchor := read("get_element_context", "element_id", "unit:u-srv"); store.JSON(byAnchor.Value("element")) != store.JSON(element) {
		t.Fatalf("the server by its anchor: %v", store.JSON(byAnchor.Value("element")))
	}
	found, services := false, 0
	for cursor := any(nil); ; {
		args := []any{"parent_id", store.SystemRoot}
		if cursor != nil {
			args = append(args, "cursor", cursor)
		}
		page := read("get_submap", args...)
		for _, node := range store.Dicts(store.List(page, "nodes")) {
			services++
			if node.Value("id") == "u-srv" {
				found = store.JSON(node) == store.JSON(element) && page.Value("note") == context.Value("note")
			}
		}
		next, more := page.Get("next_cursor")
		if !more {
			break
		}
		cursor = next
	}
	if !found || services < 12 {
		t.Fatalf("the level of the System: %d services, the server as the element gives it: %v", services, found)
	}
	// The service by its address still lists them by title, and the assumptions that bind work there come by title too.
	unit := read("get_unit", "address", "u-srv")
	if listed := store.Dicts(store.List(unit.Value("unit").(py.Dict), "assumptions")); len(listed) != len(written) ||
		listed[19].Value("address") != written[19].address || listed[19].Value("title") != written[19].title {
		t.Fatalf("get_unit of the server lists %d assumptions", len(listed))
	}
	read("get_rules", "ids", []any{"u-srv"})
	read("check_change", "description", "Zmiana odpowiedzi serwera", "element_ids", []any{"u-srv"})
}

// The questions about an element are the last thing its answer takes: beside an element that leaves them no room
// there is none, only their number. They used to get a question whatever the element took, on top of two thousand
// characters the lists kept, so an element well below the budget passed it.
func TestTheQuestionsAboutAnElementGiveWayToIt(t *testing.T) {
	e := newExampleCalls(t)
	const element = "pr-zadania" // a step of the map with four edges and four tasks
	p := []any{"project_id", e.project}
	sentence := "Zdanie pytania do właściciela, które zajmuje miejsce w odpowiedzi. "
	for i := 0; i < 3; i++ {
		e.must("Claude", "ask_owner", append(append([]any{}, p...), "question", py.Slice(strings.Repeat(sentence, 20), 0, 1200),
			"request_id", fmt.Sprintf("pytanie-%d", i), "element_id", element, "context", py.Slice(strings.Repeat(sentence, 20), 0, 900))...)
	}
	asked, _ := e.must("Claude", "list_questions", append(append([]any{}, p...), "element_id", element)...)
	first := store.Size(store.List(asked, "questions")[0])
	if len(store.List(asked, "questions")) != 3 || first < 2200 || first > store.QuestionsBudget {
		t.Fatalf("the questions of the element: %d, the first takes %d characters", len(store.List(asked, "questions")), first)
	}
	with, without, closest := 0, 0, store.ReadBudget
	for _, own := range []int{400, 12000, 20000, 23000, 24500, 25500, 26200, 26800, 27400, 28200, 29000, 29600, 31000} {
		texts := []any{}
		for n := 0; own-n*3900 > 0; n++ {
			texts = append(texts, py.Slice(strings.Repeat(fmt.Sprintf("Zdanie %02d długiego założenia kroku. ", n), 130), 0, min(3900, own-n*3900)))
		}
		data, err := store.MapData(e.ctx, e.project)
		if err != nil {
			t.Fatal(err)
		}
		draft, err := store.Propose(e.ctx, e.project, data.Value("revision"), []any{py.NewDict("op", "update", "kind", "node", "id", element,
			"values", py.NewDict("assumptions", texts))}, "Claude", "Long assumptions of a step", store.ProposeArgs{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Decide(e.ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
			t.Fatal(err)
		}
		answer, size := e.must("Claude", "get_element_context", append(append([]any{}, p...), "element_id", element)...)
		head := store.Size(py.NewDict("project_id", answer.Value("project_id"), "revision", answer.Value("revision"), "kind", answer.Value("kind"),
			"element", answer.Value("element"), "group_paths", answer.Value("group_paths")))
		if store.JSON(answer.Value("element").(py.Dict).Value("assumptions")) != store.JSON(texts) {
			t.Fatalf("%d characters of assumptions: the element does not come whole", own)
		}
		if size > max(store.ReadBudget, head+700) {
			t.Fatalf("%d characters of assumptions: the answer takes %d, the element with the head of the answer %d", own, size, head)
		}
		questions := store.List(answer, "questions")
		keys := answer.Keys()
		if !py.Equal(answer.Value("questions_total"), int64(3)) || len(questions) > 1 || keys[len(keys)-1] != "questions_total" {
			t.Fatalf("%d characters of assumptions: %d questions, total %v, the fields %v", own, len(questions), answer.Value("questions_total"), keys)
		}
		if len(questions) == 1 {
			with++
			closest = min(closest, store.ReadBudget-size)
			if size > store.ReadBudget || store.Size(questions[0]) != first {
				t.Fatalf("%d characters of assumptions: the answer with a question takes %d characters, the question %d", own, size, store.Size(questions[0]))
			}
		} else {
			without++
			// The question is left out only where it did not fit.
			if size+first+2 <= store.ReadBudget-questionsAround {
				t.Fatalf("%d characters of assumptions: the answer takes %d characters and leaves out a question of %d", own, size, first)
			}
		}
		t.Logf("%5d characters of assumptions: the element with the head %5d, the answer %5d, %d of 3 questions", own, head, size, len(questions))
	}
	if with < 4 || without < 4 || closest > 800 {
		t.Fatalf("%d answers hold a question and %d none; the nearest one with a question came to the budget is %d characters", with, without, closest)
	}
}

// The room of the questions to the character: an answer that has a question keeps within the budget, and a question
// is left out only when it would not fit, with the names of the list and of its total.
func TestTheQuestionsTakeExactlyWhatTheAnswerLeaves(t *testing.T) {
	question := py.NewDict("id", "q-1", "question", strings.Repeat("Czy tak? ", 60), "status", "open")
	questions := []any{question, py.NewDict("id", "q-2", "question", "Drugie pytanie.", "status", "open")}
	need := store.Size(question) + 2
	with, without := 0, 0
	for filler := store.ReadBudget - need - 400; filler < store.ReadBudget-need+100; filler++ {
		answer := py.NewDict("project_id", "p", "element", py.NewDict("id", "e", "description", strings.Repeat("x", filler)))
		before := store.Size(answer)
		withQuestions(answer, questions)
		given, size := store.List(answer, "questions"), store.Size(answer)
		switch {
		case len(given) > 0 && (size > store.ReadBudget || before+need > store.ReadBudget-questionsAround):
			t.Fatalf("an answer of %d characters got a question of %d and takes %d", before, need, size)
		case len(given) == 0 && (before+need <= store.ReadBudget-questionsAround || !py.Equal(answer.Value("questions_total"), int64(2)) ||
			size-before > questionsAround):
			t.Fatalf("an answer of %d characters got no question of %d: total %v, %d characters for the names", before, need,
				answer.Value("questions_total"), size-before)
		case len(given) > 0:
			with++
		default:
			without++
		}
	}
	if with < 100 || without < 100 {
		t.Fatalf("%d answers with a question and %d without: the sizes do not cross the edge of the budget", with, without)
	}
	// Short questions come up to their own budget, with the number of all when some are left out.
	many := []any{}
	for i := 0; i < 30; i++ {
		many = append(many, py.NewDict("id", fmt.Sprintf("q-%02d", i), "question", strings.Repeat("Krótkie pytanie. ", 10), "status", "open"))
	}
	answer := withQuestions(py.NewDict("project_id", "p", "element", py.NewDict("id", "e")), many)
	if given := store.List(answer, "questions"); len(given) < 10 || len(given) >= 30 || store.Size(given) > store.QuestionsBudget+2 ||
		!py.Equal(answer.Value("questions_total"), int64(30)) {
		t.Fatalf("thirty short questions: %d given, %d characters, total %v", len(store.List(answer, "questions")),
			store.Size(store.List(answer, "questions")), answer.Value("questions_total"))
	}
	if answer := withQuestions(py.NewDict("project_id", "p"), []any{}); store.JSON(answer) != `{"project_id":"p","questions":[]}` {
		t.Fatalf("an element without questions: %v", store.JSON(answer))
	}
}
