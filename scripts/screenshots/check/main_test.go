package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func parsed(t *testing.T, text string) any {
	t.Helper()
	value, err := ojson.Loads([]byte(text))
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return value
}

func write(t *testing.T, root, path, text string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A frame's text has the white space of the browser: a no-break space between a number and its unit is a space of
// the line, as it is in the text of the data that the line is compared with.
func TestLinesHaveSingleSpacesWhateverTheWhiteSpace(t *testing.T) {
	text := "  Koszt:\u00a012\u202fzł \t brutto  \n\n \u00a0 \n\ufeffSecond\u2028line\r\nA\u0085B\u200bC\n"
	want := []string{"Koszt: 12 zł brutto", "Second line", "A\u0085B\u200bC"}
	if got := lines(text); !slices.Equal(got, want) {
		t.Errorf("lines:\n got %q\nwant %q", got, want)
	}
}

func TestWholeTextIsNotAPartOfALongerWordOrNumber(t *testing.T) {
	holds := whole("zamówienie 7")
	for line, want := range map[string]bool{
		"zamówienie 7":                   true,
		"Nowe zamówienie 7.":             true,
		"(zamówienie 7)":                 true,
		"„zamówienie 7”":                 true,
		"zamówienie 70":                  false,
		"zamówienie 7a":                  false,
		"zamówienie 7_":                  false,
		"zamówienie 7ż":                  false,
		"Xzamówienie 7":                  false,
		"9zamówienie 7":                  false,
		"_zamówienie 7":                  false,
		"śzamówienie 7":                  false,
		"zamówienie":                     false,
		"podzamówienie 7 i zamówienie 7": true,
		"zamówienie 71, zamówienie 7":    true,
		"":                               false,
	} {
		if got := holds(line); got != want {
			t.Errorf("whole(%q) in %q: %v, wanted %v", "zamówienie 7", line, got, want)
		}
	}
}

func TestInterfaceTextCountsAsAWholeLineWhenItIsShortOrHasAPlace(t *testing.T) {
	for _, c := range []struct {
		text, line string
		want       bool
	}{
		// a place stands for anything, and the text is the whole line
		{"{count} points", "3 points", true},
		{"{count} points", "3 or 4 points", true},
		{"{count} points", " points", false},
		{"{count} points", "points", false},
		{"{count} points", "3 points left", false},
		{"{count} points", "Has 3 points", true},
		{"Has {count} points", "3 points", false},
		{"Has {count} points", "It Has 3 points", false},
		{"Updated {when} by {who}", "Updated today by Anna", true},
		{"Updated {when} by {who}", "Updated today", false},
		{"Add (optional) {name}?", "Add (optional) label?", true},
		{"Add (optional) {name}?", "Add optional label?", false},
		// one word: also a part of names from the code, so only the whole line
		{"Repository", "Repository", true},
		{"Repository", "Repository of the API", false},
		{"Repository", "OrderRepository", false},
		// a few short words: the whole line too
		{"Sign in", "Sign in", true},
		{"Sign in", "Sign in again", false},
		// a longer text of a few words: also inside a line, as a whole piece
		{"Elements of the System", "Elements of the System", true},
		{"Elements of the System", "4 changes (Elements of the System)", true},
		{"Elements of the System", "Elements of the Systems", false},
		{"Elements of the System", "NoElements of the System", false},
		{"Cost (net).", "The Cost (net).", true},
		{"Cost (net).", "The Cost (net)x", false},
	} {
		if got := interfacePattern(c.text)(c.line); got != c.want {
			t.Errorf("the text %q in the line %q: %v, wanted %v", c.text, c.line, got, c.want)
		}
	}
}

func TestInterfaceTextsComeFromTheCatalogAndThePluralFormsOfTheCode(t *testing.T) {
	root := t.TempDir()
	write(t, root, "locales/pl.json", `{
		"Save": "Zapisz",
		"OK": "OK",
		"Status": "Stan",
		"State": "Status",
		"{count} point": {"one": "{count} punkt", "few": "{count} punkty", "many": "{count} punktów"},
		"{count} file": {"one": "{count} plik", "few": "{count} pliki", "many": "{count} plików"},
		"{count} user's task": {"one": "{count} zadanie osoby", "many": "{count} zadań osoby"}
	}`)
	write(t, root, "src/Points.jsx", "const a = tn('{count} point', '{count} points', n);\n"+
		"const b = tn(\n  '{count} user\\'s task',\n  '{count} users\\' tasks', n);\n"+
		"const c = tn('{count} row', '{count} rows', n); // not in the catalog\n"+
		"const d = btn('{count} point', '{count} buttons', n); // another function\n")
	write(t, root, "src/node_modules/lib/index.mjs", "tn('{count} point', '{count} points of a library', n)\n")
	write(t, root, "src/notes.txt", "tn('{count} point', '{count} points of a note', n)\n")
	write(t, root, "internal/files/files.go", "package files\n\nvar s = l.Nf(n, \"{count} file\", \"{count} \\\"files\\\"\")\n")
	write(t, root, "cmd/tool/main.go", "package main\n")
	english, polish, err := interfaceTexts(root)
	if err != nil {
		t.Fatal(err)
	}
	wantEnglish := []string{"Save", "State", "{count} point", "{count} file", "{count} user's task",
		"{count} points", "{count} users' tasks", `{count} "files"`}
	if !slices.Equal(english, wantEnglish) {
		t.Errorf("english:\n got %q\nwant %q", english, wantEnglish)
	}
	wantPolish := []string{"Zapisz", "Stan", "{count} punkt", "{count} punkty", "{count} punktów", "{count} plik",
		"{count} pliki", "{count} plików", "{count} zadanie osoby", "{count} zadań osoby"}
	if !slices.Equal(polish, wantPolish) {
		t.Errorf("polish:\n got %q\nwant %q", polish, wantPolish)
	}
}

func TestTextsAndPairsOfTheData(t *testing.T) {
	var all set
	texts(parsed(t, `{"b": "second  line\nthird", "10": "tenth", "2": ["first", {"x": "second line"}], "n": 7, "e": ""}`), &all)
	if want := []string{"first", "second line", "tenth", "third"}; !slices.Equal(all.list, want) {
		t.Errorf("texts: %q, wanted %q", all.list, want)
	}
	var both sides
	pairs(parsed(t, `{"title": {"pl": "Koszyk", "en": "Cart"}, "items": [{"pl": "Zapłać", "en": "Pay", "note": 1},
		{"pl": ["a"], "en": ["b"]}, {"pl": "sam"}, {"deep": {"en": "Ship", "pl": "Wyślij"}}]}`), &both)
	if got, want := strings.Join(both.pl, "|")+" / "+strings.Join(both.en, "|"), "Koszyk|Zapłać|Wyślij / Cart|Pay|Ship"; got != want {
		t.Errorf("pairs: %s, wanted %s", got, want)
	}
}

// fixture is a small repository with two shops and an interface, and frames to check.
func fixture(t *testing.T, data string, frames map[string]string) (repo, work string) {
	t.Helper()
	repo, work = t.TempDir(), t.TempDir()
	if data == "" {
		data = `{"tasks": [{"title": {"pl": "Kod rabatowy przy zamówieniu", "en": "Discount code at checkout"}, "ref": "T-1"}]}`
	}
	write(t, repo, "examples/demo/data.json", data)
	write(t, repo, "internal/store/pattern/units-sklep-testowy.json",
		`{"services": [{"id": "api", "n": "API sklepu", "d": "Przyjmuje zamowienia", "file": "api/orders.go", "parts": [{"n": "Repository"}]}]}`)
	write(t, repo, "examples/test-shop/units.json",
		`{"services": [{"id": "api", "n": "Shop API", "d": "Takes the orders", "file": "api/orders.go", "parts": [{"n": "Repository"}]}]}`)
	write(t, repo, "locales/pl.json", `{"Task board": "Tablica zadań", "Repository": "Repozytorium", "Plan": "Plan",
		"{count} draft": {"one": "{count} szkic", "few": "{count} szkice", "many": "{count} szkiców"}}`)
	write(t, repo, "src/Inbox.jsx", "tn('{count} draft', '{count} drafts', n)\n")
	for _, dir := range []string{"internal/x", "cmd/x"} {
		write(t, repo, dir+"/x.go", "package x\n")
	}
	for name, text := range frames {
		write(t, work, name+".txt", text)
	}
	return repo, work
}

func run(repo, work string, expected []known) (int, string, string) {
	var out, problems strings.Builder
	code := check(repo, work, expected, &out, &problems)
	return code, out.String(), problems.String()
}

func TestFramesInTheirOwnLanguagePass(t *testing.T) {
	repo, work := fixture(t, "", map[string]string{
		"en/board": "Task board\nShop API\nTakes the orders\nDiscount code at checkout\napi/orders.go\nRepository\nPlan\n2 drafts\n",
		"pl/board": "Tablica zadań\nAPI sklepu\nPrzyjmuje zamowienia\nKod rabatowy przy zamówieniu\napi/orders.go\nRepozytorium\nPlan\n2 szkice\n",
	})
	if code, out, problems := run(repo, work, nil); code != 0 || out != "2 frame(s) read, 0 hit(s), 0 expected\n" || problems != "" {
		t.Errorf("exit %d\n%s%s", code, out, problems)
	}
}

func TestEveryKindOfWrongLanguageIsAHit(t *testing.T) {
	repo, work := fixture(t, "", map[string]string{
		"en/board": "Task board\nZażółć\nSee: Przyjmuje zamowienia.\nTablica zadań\n5 szkiców\nTakes the orders\n",
		"pl/board": "Tablica zadań\nNowe: Discount code at checkout\nTask board\n1 draft\n3 drafts\nPrzyjmuje zamowienia\n",
	})
	code, out, _ := run(repo, work, nil)
	want := `en/board: "Zażółć" has Polish letters
en/board: "See: Przyjmuje zamowienia." holds the Polish text "Przyjmuje zamowienia"
en/board: "Tablica zadań" has Polish letters
en/board: "Tablica zadań" is the interface's Polish text "Tablica zadań"
en/board: "5 szkiców" has Polish letters
en/board: "5 szkiców" is the interface's Polish text "{count} szkiców"
pl/board: "Nowe: Discount code at checkout" holds the English text "Discount code at checkout"
pl/board: "Task board" is the interface's English text "Task board"
pl/board: "1 draft" is the interface's English text "{count} draft"
pl/board: "3 drafts" is the interface's English text "{count} drafts"
2 frame(s) read, 10 hit(s), 0 expected
`
	if code != 1 || out != want {
		t.Errorf("exit %d\n got:\n%s\nwant:\n%s", code, out, want)
	}
}

// A text both languages have proves nothing: a name from the code that is in both models, a word of the interface
// that Polish keeps.
func TestWhatBothLanguagesHaveIsNotLookedFor(t *testing.T) {
	repo, work := fixture(t, "", map[string]string{"pl/code": "api/orders.go\nPlan\n", "en/code": "api/orders.go\nPlan\n"})
	if code, out, _ := run(repo, work, nil); code != 0 || out != "2 frame(s) read, 0 hit(s), 0 expected\n" {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestExpectedHitsPassAndTheOnesNotNeededFail(t *testing.T) {
	// "Repository" is a part's name from the code in both models and a word of the interface with a Polish
	// translation: in a Polish frame it is a hit unless it is expected there.
	frames := map[string]string{"pl/plan": "Repository\n", "pl/board": "Tablica zadań\n"}
	repo, work := fixture(t, "", frames)
	code, out, _ := run(repo, work, nil)
	if want := "pl/plan: \"Repository\" is the interface's English text \"Repository\"\n2 frame(s) read, 1 hit(s), 0 expected\n"; code != 1 || out != want {
		t.Errorf("not expected: exit %d\n%s", code, out)
	}
	for _, scope := range []string{"pl/plan", "pl"} {
		code, out, _ = run(repo, work, []known{{scope + ": Repository", "a name from the code"}})
		if want := "expected, " + scope + ": Repository: a name from the code\n2 frame(s) read, 0 hit(s), 1 expected\n"; code != 0 || out != want {
			t.Errorf("expected in %s: exit %d\n%s", scope, code, out)
		}
	}
	// expected in another frame of the run: a hit in this one, and the entry is not needed there
	code, out, _ = run(repo, work, []known{{"pl/board: Repository", "a name from the code"}})
	want := "pl/plan: \"Repository\" is the interface's English text \"Repository\"\n" +
		"not needed any more, take it out of expected: pl/board: Repository\n2 frame(s) read, 1 hit(s), 0 expected\n"
	if code != 1 || out != want {
		t.Errorf("expected elsewhere: exit %d\n%s", code, out)
	}
	// an entry for a frame that this run did not take says nothing about it
	code, out, _ = run(repo, work, []known{{"pl/plan: Repository", "a name from the code"}, {"en/inbox: Plan", "x"}})
	if code != 0 || strings.Contains(out, "not needed") {
		t.Errorf("an entry of a frame that was not read: exit %d\n%s", code, out)
	}
}

func TestEnglishSideOfTheDataHasNoPolishLetters(t *testing.T) {
	repo, work := fixture(t, `{"tasks": [{"title": {"pl": "Zapłać", "en": "Zapłać"}}]}`, map[string]string{"en/board": "Task board\n"})
	code, out, _ := run(repo, work, nil)
	want := "examples/demo/data.json: \"Zapłać\" has Polish letters on the English side\n1 frame(s) read, 1 hit(s), 0 expected\n"
	if code != 1 || out != want {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRunWithoutFramesFails(t *testing.T) {
	repo, work := fixture(t, "", nil)
	code, out, problems := run(repo, work, nil)
	if code != 1 || out != "0 frame(s) read, 0 hit(s), 0 expected\n" || !strings.Contains(problems, "no frames in "+work) {
		t.Errorf("exit %d\n%s%s", code, out, problems)
	}
}

// The entries of expected name frames that shots.mjs takes: a renamed frame leaves its entry behind.
func TestExpectedNamesFramesOfTheScreenshots(t *testing.T) {
	shots, err := os.ReadFile(filepath.Join("..", "shots.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range expected {
		scope, _, _ := strings.Cut(k.line, ": ")
		_, frame, _ := strings.Cut(scope, "/")
		if frame != "" && !strings.Contains(string(shots), "'"+frame+"'") {
			t.Errorf("expected names the frame %q, which shots.mjs does not take", frame)
		}
		if k.reason == "" {
			t.Errorf("the entry %q of expected has no reason", k.line)
		}
	}
}
