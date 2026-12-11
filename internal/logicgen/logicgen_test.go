package logicgen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const shopCode = "../../examples/sklep-testowy/kod"
const shopModel = "../store/pattern/units-sklep-testowy.json"

func shop(t *testing.T) ([]File, Elements, map[string]json.RawMessage) {
	t.Helper()
	files, err := ReadTree(shopCode)
	if err != nil {
		t.Fatal(err)
	}
	els, stored, err := ReadModel(shopModel)
	if err != nil {
		t.Fatal(err)
	}
	return files, els, stored
}

func errorsOf(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		if p.Error {
			out = append(out, p.String())
		}
	}
	return out
}

// The logic of placing an order in the test shop's model is the one its code's annotations give: a change of the code
// that nobody generated again fails here, as tenetmap-logic check fails in CI.
func TestShopModelStoresTheGeneratedLogic(t *testing.T) {
	files, els, stored := shop(t)
	res := Generate(files, els)
	if errs := errorsOf(res.Problems); len(errs) > 0 {
		t.Fatalf("problems: %v", errs)
	}
	if d := Drift(res, stored); len(d) > 0 {
		t.Fatalf("the model is out of date (run the gen of examples/sklep-testowy/README.md): %v", d)
	}
	if w := Unannotated(files); len(w) > 0 {
		t.Fatalf("branches without annotations: %v", w)
	}
	z := res.Scenarios["zamowienie"]
	var lanes []string
	for _, l := range z.Lanes {
		lanes = append(lanes, l.El)
	}
	want := []string{"klient", "web/kasa#CheckoutPage", "web/klient-api#createOrder", "api/zam-ctl#OrderHandler", "api/zam-svc#OrderService", "api/repo#Repository", "api/plat-svc#PaymentService", "api/plat-svc#PayClient"}
	if !reflect.DeepEqual(lanes, want) {
		t.Fatalf("lanes %v, want %v", lanes, want)
	}
}

func flat(nodes []Node, out *[]Node) {
	for _, n := range nodes {
		*out = append(*out, n)
		for _, b := range n.Br {
			flat(b.Do, out)
		}
		flat(n.Do, out)
	}
}

func nodesOf(res Result, id string) []Node {
	var out []Node
	flat(res.Scenarios[id].Nodes, &out)
	return out
}

// Lines added above a function, blank or code, move its nodes by as many lines and nothing else: the lines are counted
// from the code, not written down.
func TestLinesFollowTheCode(t *testing.T) {
	files, els, _ := shop(t)
	before := nodesOf(Generate(files, els), "zamowienie")
	const added = "\n\n\n// helper added by someone else\nfunc helper() int {\n\treturn 42\n}\n\n"
	moved := append([]File{}, files...)
	for i, f := range moved {
		if f.Path == "api/orders/service.go" {
			moved[i].Text = strings.Replace(f.Text, "import \"context\"\n", "import \"context\"\n"+added, 1)
		}
	}
	shift := strings.Count(added, "\n")
	res := Generate(moved, els)
	after := nodesOf(res, "zamowienie")
	if len(after) != len(before) {
		t.Fatalf("%d nodes, were %d", len(after), len(before))
	}
	movedNodes := 0
	for i := range before {
		b, a := before[i], after[i]
		want := b.Line
		if b.In == "OrderService" {
			want += shift
			movedNodes++
		}
		if a.Line != want || a.Code != b.Code || a.L != b.L || a.C != b.C {
			t.Errorf("node %d %q: line %d code %q, want line %d code %q", i, b.L+b.C, a.Line, a.Code, want, b.Code)
		}
	}
	if movedNodes < 8 {
		t.Fatalf("only %d nodes in OrderService", movedNodes)
	}
	if res.Symbols["OrderService.Create"].Line != Generate(files, els).Symbols["OrderService.Create"].Line+shift {
		t.Fatal("the symbol did not move")
	}
	// The stored logic of the model no longer matches: check reports the moved lines.
	_, _, stored := shop(t)
	d := Drift(res, stored)
	if len(d) == 0 || !strings.Contains(d[0].Msg+d[len(d)-1].Msg, "line") {
		t.Fatalf("drift not reported: %v", d)
	}
}

// The same annotations in Python (the comparison script this repository had in Python, kept here as a sample), in
// the JavaScript version of that script, and in JavaScript classes: the generator reads comments and indentation
// only.
func TestOtherLanguages(t *testing.T) {
	const wantKinds = "act loop loop call act act loop if act if act if act act act act loop act end"
	b, err := os.ReadFile(filepath.Join("..", "..", "scripts", "podglad_porownanie.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []File{{Path: "scripts/podglad_porownanie.py", Text: pythonSample},
		{Path: "scripts/podglad_porownanie.mjs", Text: string(b)}} {
		res := Generate([]File{f}, nil)
		if errs := errorsOf(res.Problems); len(errs) > 0 {
			t.Fatalf("%s: %v", f.Path, errs)
		}
		sc := res.Scenarios["comparison"]
		if len(sc.Lanes) != 2 || sc.Lanes[0].N != "main" || sc.Lanes[1].N != "shoot" {
			t.Fatalf("%s: lanes %+v", f.Path, sc.Lanes)
		}
		var kinds []string
		for _, n := range nodesOf(res, "comparison") {
			kinds = append(kinds, n.T)
		}
		if got := strings.Join(kinds, " "); got != wantKinds {
			t.Fatalf("%s: kinds %s", f.Path, got)
		}
	}

	js := `export class Cart {
  // @logic fn Cart.add start=add-to-cart
  async add(item) {
    /* @logic if "in stock?" then=no else=yes v="Out of stock" */
    if (!(await this.stock.has(item.id))) {
      // @logic end err "409 out_of_stock"
      throw new OutOfStock(item.id);
    }
    this.items.push(item); // @logic act "Add the item"
    // @logic call "Save the cart" -> CartStore.save
    await this.store.save(this.items);
  }
}

export class CartStore {
  // @logic fn CartStore.save
  async save(items) {
    // @logic act "UPDATE carts"
    await this.db.query('UPDATE carts SET items = $1', [items]);
  }
}
`
	res := Generate([]File{{Path: "web/cart.js", Text: js}}, nil)
	if errs := errorsOf(res.Problems); len(errs) > 0 {
		t.Fatalf("js: %v", errs)
	}
	got, _ := json.Marshal(res.Scenarios["add-to-cart"])
	want := `{"lanes":[{"id":"Cart","n":"Cart"},{"id":"CartStore","n":"CartStore"}],"nodes":[` +
		`{"t":"if","in":"Cart","c":"in stock?","br":[{"g":"yes","do":[]},{"g":"no","v":"Out of stock","do":[{"t":"end","in":"Cart","l":"409 out_of_stock","k":"err","line":7,"code":"throw new OutOfStock(item.id);"}]}],"line":5,"code":"if (!(await this.stock.has(item.id))) {"},` +
		`{"t":"act","in":"Cart","l":"Add the item","line":9,"code":"this.items.push(item);"},` +
		`{"t":"call","in":"Cart","l":"Save the cart","to":"CartStore.save","line":11,"code":"await this.store.save(this.items);"},` +
		`{"t":"act","in":"CartStore","l":"UPDATE carts","line":19,"code":"await this.db.query('UPDATE carts SET items = $1', [items]);"}]}`
	if string(got) != want {
		t.Fatalf("js:\n%s\nwant\n%s", got, want)
	}
}

// An error raised deep down runs the handlers of the callers on the way up, with the values of the error in their labels.
func TestRaiseUnwindsToTheCallersHandlers(t *testing.T) {
	files, els, _ := shop(t)
	res := Generate(files, els)
	var branch []Node
	for _, n := range nodesOf(res, "zamowienie") {
		for _, b := range n.Br {
			if b.V == "Bramka nie odpowiada" {
				branch = b.Do
			}
		}
	}
	var got []string
	for _, n := range branch {
		got = append(got, n.In+": "+n.L)
	}
	want := []string{"PaymentService: status = payment_failed", "OrderHandler: writeError → 502 payment_unavailable", "CheckoutPage: „Spróbuj zapłacić za chwilę”"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !reflect.DeepEqual(branch[1].S, []int{25}) || !reflect.DeepEqual(branch[2].S, []int{26}) {
		t.Fatalf("steps from up=: %v %v", branch[1].S, branch[2].S)
	}
}

func TestCheckFindsDrift(t *testing.T) {
	src := `package x

func Other() {}

// @logic act "outside any function"
var y = 1

// @logic fn S.Run start=run
func (s *S) Run() {
	// @logic call "Load" -> Repo.Load
	s.repo.Fetch()
	// @logic call "Nothing" -> Repo.Missing
	s.repo.Missing()
	if s.ready {
		s.go_()
	}
	if err != nil {
		return err
	}
	// @logic catch
	x := 1
	// @logic bogus
	// @logic else
}

// @logic fn Repo.Load
func (r *Repo) Load() {}

// @logic fn Lonely.Fn
func Lonely() {}
`
	files := []File{{Path: "x.go", Text: src}}
	res := Generate(files, nil)
	all := append(res.Problems, Unannotated(files)...)
	var msgs []string
	for _, p := range all {
		msgs = append(msgs, p.String())
	}
	text := strings.Join(msgs, "\n")
	for _, want := range []string{
		"x.go:5:4: error: orphaned annotation",
		"x.go:10: error: drift: the line 11 no longer calls Load",
		"x.go:22:12: error: unknown kind \"bogus\"",
		"x.go:23:5: error: else without an if",
		"x.go:29: warning: fn Lonely.Fn is reached by no scenario",
		"x.go:14: warning: a branch no @logic annotation stands for (if, loop): if s.ready {",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "x.go:17:") {
		t.Errorf("an if that only passes the error on is not a branch:\n%s", text)
	}
}

// Tenetmap's own code carries annotations for two scenarios of its model (examples/system-models/tenetmap): an agent
// writes a model with put_units, an agent claims a task over MCP. They stay without problems and name known code.
func TestTenetmapAnnotations(t *testing.T) {
	files, err := ReadTree("../..", "internal", "cmd")
	if err != nil {
		t.Fatal(err)
	}
	var code []File
	for _, f := range files {
		if !strings.HasSuffix(f.Path, "_test.go") {
			code = append(code, f)
		}
	}
	els, _, err := ReadModel("../../examples/system-models/tenetmap/units.json")
	if err != nil {
		t.Fatal(err)
	}
	res := Generate(code, els)
	if len(res.Problems) > 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	if w := Unannotated(code); len(w) > 0 {
		t.Fatalf("branches without annotations: %v", w)
	}
	steps, err := StepsOf("../../examples/system-models/tenetmap/units.json")
	if err != nil {
		t.Fatal(err)
	}
	if p := MissingSteps(res, steps); len(p) > 0 { // every step of the three scenarios has a node
		t.Fatalf("%v", p)
	}
	for id, want := range map[string]string{"model": "agent", "podjecie": "agent", "szkic": "agent"} {
		lanes := res.Scenarios[id].Lanes
		if len(lanes) == 0 || lanes[0].El != want {
			t.Fatalf("%s: lanes %+v", id, lanes)
		}
		for _, l := range lanes {
			if l.El == "" {
				t.Errorf("%s: lane %s names no element of the model", id, l.ID)
			}
		}
	}
}

// Two repositories joined by a contract key: the shop (Go) calls http:POST /v1/payments, the gateway (Python) takes it
// with entry=. Read together they give one logic; the gateway's error comes back to the shop's handler. Read alone,
// the shop's check warns of the call no entry takes.
func TestTwoRepositories(t *testing.T) {
	read := func(name string) []File {
		files, err := ReadTree("../../examples/logic-two-repos/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for i := range files {
			files[i].Path = name + "/" + files[i].Path
		}
		return files
	}
	both := Generate(append(read("sklep"), read("bramka")...), nil)
	if len(both.Problems) > 0 {
		t.Fatalf("problems: %v", both.Problems)
	}
	p := both.Scenarios["platnosc"]
	var lanes []string
	for _, l := range p.Lanes {
		lanes = append(lanes, l.ID)
	}
	if strings.Join(lanes, " ") != "klient Checkout create_payment" {
		t.Fatalf("lanes %v", lanes)
	}
	if p.Nodes[1].To != "create_payment" || p.Nodes[1].L != "POST /v1/payments" {
		t.Fatalf("the call by contract: %+v", p.Nodes[1])
	}
	var branch []string
	for _, n := range p.Nodes[2].Br[1].Do {
		branch = append(branch, n.In+": "+n.L)
	}
	if strings.Join(branch, " | ") != "create_payment: 422 invalid_amount | Checkout: „Płatność odrzucona” (422)" {
		t.Fatalf("the error across the repositories: %v", branch)
	}
	if len(both.Calls) != 1 || both.Calls[0].Into != "create_payment" || len(both.Entries) != 1 {
		t.Fatalf("contracts: %+v %+v", both.Calls, both.Entries)
	}
	alone := Generate(read("sklep"), nil)
	if len(alone.Problems) != 1 || !strings.Contains(alone.Problems[0].Msg, "no entry= of the code read") {
		t.Fatalf("the shop alone: %v", alone.Problems)
	}
}

// A scenario that goes on later from another entry (the owner's decision on an agent's draft) starts in two
// functions; start=ID:2 draws the second after the first, in the same lanes.
func TestScenarioInParts(t *testing.T) {
	files := []File{{Path: "a.go", Text: `
// @logic fn Api.decide start=draft:2
func (a *Api) decide() {
	// @logic from owner "Approve" s=3
	// @logic act "Apply" s=4
	apply()
}

// @logic fn Api.propose start=draft
func (a *Api) propose() {
	// @logic from agent "Propose" s=1
	// @logic act "Store the draft" s=2
	store()
}
`}}
	res := Generate(files, nil)
	if len(res.Problems) > 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	var got []string
	for _, n := range res.Scenarios["draft"].Nodes {
		got = append(got, n.In+":"+n.L)
	}
	if want := "agent:Propose Api:Store the draft owner:Approve Api:Apply"; strings.Join(got, " ") != want {
		t.Fatalf("nodes %v, want %s", got, want)
	}
	if l := res.Scenarios["draft"].Lanes; len(l) != 3 {
		t.Fatalf("lanes %+v", l)
	}
	files[0].Text = strings.Replace(files[0].Text, "start=draft:2", "start=draft", 1)
	res = Generate(files, nil)
	if len(res.Problems) == 0 || !res.Problems[0].Error || !strings.Contains(res.Problems[0].Msg, "part 1 starts in two functions") {
		t.Fatalf("problems %v", res.Problems)
	}
}

// The lines of the code level come from the code, for methods no @logic names too.
func TestDefsOfMethodsWithoutAnnotations(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("s.go", "package s\n\ntype Server struct{}\n\nfunc (s *Server) state() {}\n\n// state\nfunc (s *Server) hook(x int) {}\n\nfunc helper[T any]() {}\n")
	write("a.py", "class Gate:\n    def __init__(self):\n        pass\n\n    async def pay(self, x):\n        pass\n\ndef create_payment(r):\n    pass\n")
	write("a.js", "export class Board {\n  static load(id) {\n    return id\n  }\n  async save(x) {\n  }\n}\nexport async function render(el) {}\nconst toList = (x) => x\n")
	items := []CodeItem{
		{Ref: "s#Server", ID: "Server", Kind: "class", File: "s.go", Methods: []string{"state", "hook"}},
		{Ref: "s#helper", ID: "helper", Kind: "func", File: "s.go", Methods: []string{"helper"}},
		{Ref: "p#Gate", ID: "Gate", Kind: "class", File: "a.py", Methods: []string{"pay"}},
		{Ref: "p#create_payment", ID: "create_payment", Kind: "func", File: "a.py", Methods: []string{"create_payment"}},
		{Ref: "j#Board", ID: "Board", Kind: "class", File: "a.js", Methods: []string{"load", "save"}},
		{Ref: "j#render", ID: "render", Kind: "func", File: "a.js"},
		{Ref: "j#toList", ID: "toList", Kind: "func", File: "a.js"},
		{Ref: "j#gone", ID: "Gone", Kind: "class", File: "a.js", Methods: []string{"x"}},
	}
	defs, probs := Defs(dir, items)
	want := map[string]int{"Server": 3, "Server.state": 5, "Server.hook": 8, "helper": 10, "Gate": 1, "Gate.pay": 5,
		"create_payment": 8, "Board": 1, "Board.load": 2, "Board.save": 5, "render": 8, "toList": 9}
	for k, n := range want {
		if defs[k].Line != n {
			t.Errorf("%s: line %d, want %d", k, defs[k].Line, n)
		}
	}
	if len(probs) != 2 { // Gone and its method x
		t.Errorf("problems %v", probs)
	}

	// Tenetmap: Server.state, hook and task have no @logic, and their lines follow the code
	items, err := ReadCode("../../examples/system-models/tenetmap/units.json")
	if err != nil {
		t.Fatal(err)
	}
	defs, _ = Defs("../..", items)
	b, _ := os.ReadFile("../../internal/server/server.go")
	lines := strings.Split(string(b), "\n")
	for _, m := range []string{"state", "hook", "task"} {
		d, ok := defs["Server."+m]
		if !ok || !strings.HasPrefix(lines[d.Line-1], "func (s *Server) "+m+"(") {
			t.Errorf("Server.%s: %+v", m, d)
		}
	}
}

// The logic of the order starts where its scenario starts: the client, the checkout page and the API client of the
// page (TypeScript) before the handler (Go), joined by the contract key http:POST /orders; every step of the scenario
// is in a node, and the errors of the API end on the page with its message.
func TestShopLogicStartsAtTheClient(t *testing.T) {
	files, err := ReadTree(shopCode)
	if err != nil {
		t.Fatal(err)
	}
	els, _, err := ReadModel(shopModel)
	if err != nil {
		t.Fatal(err)
	}
	res := Generate(files, els)
	for _, p := range res.Problems {
		if p.Error {
			t.Fatalf("problem: %v", p)
		}
	}
	lg := res.Scenarios["zamowienie"]
	var lanes []string
	for _, l := range lg.Lanes[:4] {
		lanes = append(lanes, l.ID+"="+l.El)
	}
	want := "klient=klient CheckoutPage=web/kasa#CheckoutPage createOrder=web/klient-api#createOrder OrderHandler=api/zam-ctl#OrderHandler"
	if strings.Join(lanes, " ") != want {
		t.Fatalf("lanes %s", strings.Join(lanes, " "))
	}
	if n := lg.Nodes[3]; n.In != "createOrder" || n.To != "OrderHandler.Create" || !reflect.DeepEqual(n.S, []int{4}) {
		t.Fatalf("the call over the contract: %+v", n)
	}
	steps, err := StepsOf(shopModel)
	if err != nil {
		t.Fatal(err)
	}
	if p := MissingSteps(res, steps); len(p) > 0 {
		t.Fatalf("%v", p)
	}
	b, _ := json.Marshal(lg)
	if !strings.Contains(string(b), `"in":"CheckoutPage","l":"„Koszyk jest pusty”"`) {
		t.Fatalf("the empty cart does not end on the page: %s", b)
	}
}
