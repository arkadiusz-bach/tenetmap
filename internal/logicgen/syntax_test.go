package logicgen

import (
	"encoding/json"
	"strings"
	"testing"
)

// One annotation in a Go function, so that nesting does not report it: the problems of its text alone.
func problemsOf(t *testing.T, line string) []Problem {
	t.Helper()
	src := "// @logic fn F start=x\nfunc F() {\n\t" + line + "\n\tdo()\n\treturn\n}\n"
	_, _, probs := scan(File{Path: "f.go", Text: src})
	var out []Problem
	for _, p := range probs {
		if p.Line == 3 && p.Error {
			out = append(out, p)
		}
	}
	return out
}

// The examples of docs/logic-annotation-spec.md: each is valid.
func TestGrammarExamplesAreValid(t *testing.T) {
	for _, line := range []string{
		`// @logic act "Load the cart" s=6`,
		`// @logic call "Create the order" -> OrderService.Create s=5`,
		`// @logic call "POST /v1/payments" -> "http:POST /v1/payments" s=2`,
		`// @logic call "callTool(put_units)" -> HandleHTTP into=callTool s=2,11 only=model`,
		`// @logic call "Reguły" ->CheckUnitStyle into=none`,
		`// @logic if "cart empty?" v="Empty cart"`,
		`// @logic if "in stock?" then=no else=yes v="Out of stock" ev="Other"`,
		`// @logic loop "for each item"`,
		`// @logic tx "transaction"`,
		`// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22`,
		`// @logic raise ErrOutOfStock`,
		`// @logic end err "{status} {code}"`,
		`// @logic end ok`,
		`// @logic end "done" s.model=2,11`,
		`// @logic error ErrEmptyCart status=422 code=empty_cart msg="Koszyk jest pusty"`,
		`// @logic ignore: 405 for a GET`,
		`// @logic ignore`,
		`// @logic from agent "POST /mcp put_units" s=1,10 only=model`,
		`/* @logic act "in a block comment" */`,
		`# @logic act "Python"`,
		`-- @logic act "SQL"`,
		`<!-- @logic act "HTML" -->`,
		`; @logic act "Lisp"`,
	} {
		if p := problemsOf(t, line); len(p) > 0 {
			t.Errorf("%s: %v", line, p)
		}
	}
	for _, line := range []string{
		`// @logic fn OrderService.Create`,
		`// @logic fn Server.mcp start=podjecie,model,szkic:2 entry="http:POST /mcp" partial`,
		`// @logic fn callTool partial lane=MCP el=srv/mcp#callTool`,
	} {
		_, _, probs := scan(File{Path: "f.go", Text: line + "\nfunc X() {\n}\n"})
		for _, p := range probs {
			if p.Error {
				t.Errorf("%s: %v", line, p)
			}
		}
	}
}

// Every mistake gives its column and a hint with the syntax or the likely word.
func TestGrammarErrors(t *testing.T) {
	for _, c := range []struct{ line, msg, hint string }{
		{`// @logic cal "Load" -> Repo.Load`, `unknown kind "cal"`, `did you mean "call"?`},
		{`// @logic bogus`, `unknown kind "bogus"`, `kinds: act, call`},
		{`// @logic`, `no kind after @logic`, `kinds:`},
		{`// @logicact "x"`, `@logic is glued`, `write a space after @logic`},
		{`// @logic act "unclosed`, `unclosed quote`, `close the text`},
		{`// @logic act Load the cart`, `act takes no word "Load"`, `put the text in quotes`},
		{`// @logic act "a" "b"`, `a second text`, `act "text"`},
		{`// @logic act "a" step=3`, `act takes no attribute step`, `did you mean s=?`},
		{`// @logic if "q" thn=no`, `if takes no attribute thn`, `did you mean then=?`},
		{`// @logic act "a" s=one`, `the steps are numbers from 1`, `s=4,5`},
		{`// @logic act "a" s=0`, `the steps are numbers from 1`, ``},
		{`// @logic act "a" s=1 s=2`, `the attribute s is given twice`, ``},
		{`// @logic call "Load"`, `call without its target`, `-> Class.method`},
		{`// @logic call "Load" ->`, `nothing after ->`, ``},
		{`// @logic call -> Repo.Load`, `call without its "text"`, `call "text" -> `},
		{`// @logic act "a" -> X`, `act takes no target`, ``},
		{`// @logic raise "return err"`, `raise without its name`, `raise ErrorName`},
		{`// @logic end maybe "x"`, `end does not take the word "maybe"`, `end ok|err`},
		{`// @logic act: free text`, `only ignore takes a colon`, ``},
		{`/* @logic act "x"`, `the comment /* is not closed`, `*/`},
		{`// @logic if "q" v=`, `the attribute v has no value`, ``},
	} {
		got := problemsOf(t, c.line)
		if len(got) == 0 {
			t.Errorf("%s: no error", c.line)
			continue
		}
		p := got[0]
		if !strings.Contains(p.Msg, c.msg) || !strings.Contains(p.Hint, c.hint) || p.Col < 2 {
			t.Errorf("%s: got %v (col %d), want %q with hint %q", c.line, p, p.Col, c.msg, c.hint)
		}
	}
}

// The column points at the word that is wrong, counted in characters, not bytes.
func TestColumnOfTheMistake(t *testing.T) {
	got := problemsOf(t, `// @logic act "żółw" stpe=1`)
	if len(got) != 1 || got[0].Col != 23 { // the tab of the line is column 1, "stpe" starts at column 23
		t.Fatalf("%v", got)
	}
	if s := got[0].String(); !strings.HasPrefix(s, "f.go:3:23: error: act takes no attribute stpe (did you mean s=?") {
		t.Fatal(s)
	}
}

// A mistake in the attributes keeps the annotation: the nodes below it are not orphaned.
func TestAMistakeDoesNotOrphanTheRest(t *testing.T) {
	src := "// @logic fn F start=x junk=1\nfunc F() {\n\t// @logic act \"a\"\n\tdo()\n}\n"
	_, _, probs := scan(File{Path: "f.go", Text: src})
	if len(probs) != 1 || !strings.Contains(probs[0].Msg, "fn takes no attribute junk") {
		t.Fatalf("%v", probs)
	}
}

// Validate checks files alone and reports empty blocks and orphaned annotations; the JSON is the agents' form.
func TestValidateFilesAlone(t *testing.T) {
	rep := Validate([]File{{Path: "a.go", Text: "func A() {\n\t// @logic act \"orphan\"\n\tdo()\n}\n" +
		"// @logic fn B start=b\nfunc B() {\n\t// @logic loop \"each\"\n\tfor range x {\n\t}\n\t// @logic call \"C\" -> C.Run\n\tc.Run()\n}\n"}})
	if rep.Errors != 1 || rep.Warnings != 1 {
		t.Fatalf("%+v", rep.Problems)
	}
	b, _ := json.Marshal(rep)
	for _, want := range []string{`"file":"a.go","line":2,"col":5,"level":"error","message":"orphaned annotation`,
		`"level":"warning","message":"loop with no annotation inside its block"`, `"errors":1`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s in %s", want, b)
		}
	}
	if !rep.Failed(false) {
		t.Error("an error fails")
	}
}

func TestNearest(t *testing.T) {
	for in, want := range map[string]string{"cal": "call", "iff": "if", "rasie": "raise", "xyzzy": "", "Fn": "fn"} {
		if got := nearest(in, kindNames()); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
