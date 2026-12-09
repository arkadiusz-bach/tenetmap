# The view Logic generated from annotations in the code

English · [Polski](logic-from-annotations.pl.md)

Status: a proposal with a working proof (branch `claude/logika-z-adnotacji`, task TEN-63). Nothing of it is deployed.

## The problem

The view Logic of the scenario map (`src/scenarioLogic.mjs`) draws a scenario as a UML activity diagram with a lane
for each class or function, decisions, loops, transactions and the line of code beside each node. Today an agent
writes its data, `logic {lanes, nodes}`, by hand after reading the code: for placing an order in the test shop that is
33 nodes, each with a line number and the text of that line. When anybody changes the code, the lines move, the texts
change, and the agent has to read it all again. Nothing tells that the diagram no longer matches.

The code is written by agents, in whatever language the project uses, and at the moment they write it they know what
each part does. So the description should be written by them, there, beside the code, in a form that does not depend
on the language, and the diagram should be generated from it.

## The options

| | Cost for the agent that writes the code | Lines that move | Drift found | Languages |
|---|---|---|---|---|
| **(a) Annotations in comments** (`// @logic if "cart empty?"`) | one comment for each node it wants to show; it knows them as it writes | anchored to the next line of code, counted on each run | orphaned and broken annotations, calls that no longer call, new branches without annotation (heuristic), stored logic ≠ generated | any language with comments: only the comment opener differs |
| **(b) A parser (AST, tree-sitter) builds the control flow**, annotations give only the names | small: names of the important steps | exact | exact for the structure | one grammar and one mapping of the flow for each language; the flow of real code is noisy (every `if err != nil`), the diagram needs choosing anyway |
| **(c) Traces of tests or OpenTelemetry** | instrumentation, tests that pass each branch | not needed (real calls) | only for paths the tests run | any language with an SDK; it shows what ran, not the decisions and their questions, and needs a running system |
| **(d) Hybrid** | (a), with a parser or traces only to check | as (a) | (a) + exact checks where a parser exists | as (a) |

**Recommendation: (a) now, (d) later.** One convention of annotations in comments, the same in every language; the
generator reads only comments and indentation. A parser is never required: where a grammar exists (tree-sitter, `go/ast`)
it can become an optional, stricter check, and traces of tests can later confirm that a branch really runs. The
annotations carry what no parser knows (the business name of a step, the question of a decision, which error variant
of the scenario a branch is, the steps of the sequence it belongs to) and leave to the code what the code knows (the
line, its text, the file).

## The format

An annotation is a comment that starts with `@logic`. Any comment opener works: `//`, `#`, `--`, `/* … */`, `;`, `%`,
`'`, `<!-- … -->`, ` * ` in a block comment.

```text
@logic <kind> [words] ["text"] [-> Target] [key=value …]
```

**Where it stands for.** A comment on its own line stands for the next line of code below it (blank lines and other
comments are skipped). A comment at the end of a line of code stands for that line. The generator writes the number and
the text of that line into the node on each run, so neither is ever written by hand.

**Nesting.** An annotation belongs to the nearest container above it that is indented less (the comment's own
indentation, or that of its line when it trails code). This is how every formatted language looks, so no parser is
needed: braces, `end`, or Python's indentation give the same picture.

| Kind | Example | Node |
|---|---|---|
| `fn Name [start=ID] [lane=…] [el=…]` | `// @logic fn OrderService.Create` | opens a function; its lane is the part before the dot (`OrderService`), or the name of a plain function. `start=zamowienie` makes it the entry of a scenario. `el=` names the element of the map when the model does not find it by name. |
| `act "text"` | `// @logic act "Load the cart" s=6` | an action |
| `call "text" -> Class.method` | `// @logic call "Create the order" -> OrderService.Create s=5` | a call; the logic of the called function follows it in its own lane |
| `if "question" [then=…] [else=…] [v=…] [ev=…]` | `// @logic if "cart empty?" v="Empty cart"` | a decision; the annotations indented below are the `then` branch, those below an `else` at the same indentation the other one. `then`/`else` are the guards (default `tak`/`nie`), `v`/`ev` name the error variant of the scenario a branch is. A branch that leaves (end, raise) is drawn to the side, the one that goes on straight down. |
| `else` | `} else { // @logic else` | the other branch of the `if` above at the same indentation |
| `loop "condition"` | `// @logic loop "for each item"` | a loop over the annotations below it |
| `tx "text"` | `// @logic tx "transaction"` | a transaction or another region |
| `catch` | `if err != nil { // @logic catch` | the handler of the errors of the last `call` above it; it is drawn only when an error reaches it |
| `raise Error ["text"] [up=…]` | `// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22` | the function leaves with an error: the generator goes up the calls and draws each `catch` on the way, until one ends |
| `end ok\|err "text"` | `// @logic end err "{status} {code}"` | the end of the activity |
| `error Name key=value…` | `case errors.Is(err, ErrEmptyCart): // @logic error ErrEmptyCart status=422 code=empty_cart` | the values an error gives the texts of the handlers (`{status}`, `{code}`, `{err}`) |
| `ignore` | `// @logic ignore` | the line is deliberately not in the logic (silences check) |

`s=4,5` gives the steps of the scenario's sequence a node belongs to (lighting the node when the step is chosen).
`up=` gives the steps of the handlers' nodes a raise passes, in order, to those that give none of their own.

### Example (Go, the test shop)

```go
// @logic fn OrderService.Create
func (s *OrderService) Create(ctx context.Context, user UserID, in NewOrderIn) (Order, PaymentLink, error) {
	// @logic call "Wczytaj koszyk" -> Repository.LoadCart s=6
	items, err := s.repo.LoadCart(ctx, user)
	if err != nil {
		return Order{}, PaymentLink{}, err
	}
	// @logic if "koszyk pusty?" v="Pusty koszyk"
	if len(items) == 0 {
		// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22
		return Order{}, PaymentLink{}, ErrEmptyCart
	}
	// @logic loop "dla każdej pozycji koszyka"
	for _, it := range items {
		// @logic if "towar dostępny?" then=nie else=tak v="Brak towaru"
		if it.Stock < it.Qty {
			// @logic raise ErrOutOfStock "return ErrOutOfStock" s=27 up=28,29
			return Order{}, PaymentLink{}, OutOfStock(it.ProductID)
		}
		…
```

and in the handler that called it:

```go
	// @logic call "Utwórz zamówienie" -> OrderService.Create s=5
	order, link, err := h.svc.Create(r.Context(), user, in)
	if err != nil { // @logic catch
		// @logic act "writeError → {status}"
		writeError(w, err)
		// @logic end err "{status} {code}"
		return
	}
```

The empty cart becomes the branch `tak` of "koszyk pusty?" with `return ErrEmptyCart` in the lane OrderService, then
`writeError → 422` and the end `422 empty_cart` in the lane OrderHandler, exactly as the hand-written logic had it.

### Example (Python, a script of this repository)

```python
# @logic fn shoot
def shoot(base, view, out, side='after'):
    …
        # @logic loop "for each step of the view"
        for step in view.get('steps', []):
            # @logic if "a wait?" then=yes else=no
            if 'wait' in step:
                # @logic act "Wait"
                pg.wait_for_timeout(step['wait'])
```

### Example (JavaScript)

```js
  // @logic fn Cart.add start=add-to-cart
  async add(item) {
    /* @logic if "in stock?" then=no else=yes v="Out of stock" */
    if (!(await this.stock.has(item.id))) {
      // @logic end err "409 out_of_stock"
      throw new OutOfStock(item.id);
    }
    this.items.push(item); // @logic act "Add the item"
```

## The data model

The generator gives exactly the model the view reads (`src/scenarioLogic.mjs`), with the lines counted:

```json
{"scenarios": {"zamowienie": {"lanes": [{"id": "OrderHandler", "el": "api/zam-ctl#OrderHandler"}, …],
                              "nodes": [{"t": "act", "in": "OrderHandler", "l": "Odczytaj i sprawdź ciało",
                                         "line": 25, "code": "in, err := decodeOrder(r)", "s": [4]}, …]}},
 "symbols": {"OrderService.Create": {"file": "api/orders/service.go", "line": 32}, …}}
```

- A lane is the class or function of an annotated `fn`; with a model (`--model`) its `el` is the element of the code
  level of the same name (`api/zam-svc#OrderService`), and a node names its `file` only when it is not the lane's file.
- `symbols` gives the line of each annotated function, so the lines of the methods on the code level are counted too
  (`build_units.py` takes them).
- Anchors are symbols and annotations, never numbers: a scenario starts at `start=ID`, a call names `Class.method`.

## Keeping it up to date

1. **The agent writes the annotations with the code.** A rule in `AGENTS.md`/`CLAUDE.md` and in the assumptions: a
   function that a scenario passes gets `@logic fn`; a decision, loop, call to another class, error or end that the
   reader of the scenario should see gets its annotation in the same commit.
2. **`tenetmap-logic check`** (later `tenetmap logic check`) reports:
   - an annotation outside any `@logic fn` (orphaned), one with no line of code below it, an unknown kind, an `else`
     without its `if`, a `catch` without a call, a function annotated twice;
   - a `call` whose line no longer calls the method it names (the code changed under the annotation);
   - a `call` of a function no `@logic fn` names, a `raise` of an error no `@logic error` declares;
   - a `fn` no scenario reaches; an `if` or `loop` on a line that is not one (heuristic by keywords);
   - a decision or loop inside an annotated function with no annotation: a new branch (heuristic by keywords and
     indentation; a block that only passes an error on, `return …err`, `raise`, `throw`, does not count; `@logic ignore`
     silences it);
   - with `--model`, each difference between the logic the model stores and the logic generated now, e.g.
     `nodes[0].line: 32 → 25`.
   It exits with 1 on an error, with `--strict` on a warning too.
3. **Pre-commit and CI.** `tenetmap-logic check --root <code> --model <model> --strict` in the hook and in CI; a test of
   the repository does the same for the test shop (`TestShopModelStoresTheGeneratedLogic`), so a change of the code
   without a new `gen` fails.
4. **MCP for agents.** Two tools beside `check_change`: `logic_check {project, scenario?}` (the report above, for the
   files the agent changed) and `logic_generate {project, scenario}` (the logic as a draft of the scenario, which a
   person approves like every change of the map, assumption z-czlowiek-zatwierdza). `get_task` of a task anchored at a
   scenario can name the annotated functions it passes.
5. **Annotating old code.** The same convention works backwards: an agent gets a scenario and its entry (the handler,
   the command), follows the calls, writes the annotations, runs `logic_generate`, and the owner checks the diagram
   beside the code in the view Logic (each node shows its line). Procedure for the agent:
   1. find the entry and mark it `@logic fn … start=<scenario>`;
   2. go down the calls; for each function on the path write `@logic fn` and the nodes the reader needs (decisions
      with their question, loops, calls to other classes, errors with their variant, the ends), nothing for logging or
      plain passing of errors;
   3. run `check --strict` until it is clean, then `gen`;
   4. send the diagram as a draft and the list of what it left out (`@logic ignore` with a reason) for review.
   The annotations stay in the code: the next reader of the old code has the explanation beside the lines, and the
   next change keeps it current through check.

## The limits of the proof

- `continue`/`break` and a loop back are not modelled (a branch that continues the loop merges below the decision);
  `fork`/`join` (work in the background, the payment webhook) is not generated yet; both are new kinds of the same form.
- `s=` ties a node to the numbers of the steps of the sequence, which a person writes; when the steps get ids of their
  own, `s=` should name those.
- The keyword heuristics of check are for the common languages; a project can add its words, and a parser can replace
  them where one exists.

## The plan

1. **Stage 0 (this branch):** the generator `internal/logicgen` and `cmd/tenetmap-logic gen|check`, the test shop's code
   with annotations (`examples/sklep-testowy/kod`), its logic generated into `logic.json` and taken by `build_units.py`,
   tests.
2. **Stage 1:** `tenetmap logic gen|check` in the CLI, `check` in CI and as a pre-commit hook that `tenetmap connect`
   offers; the rule for agents in `AGENTS.md` and a proposed assumption.
3. **Stage 2:** MCP `logic_check` and `logic_generate` (as a draft); the server reads the connected repository.
4. **Stage 3:** `fork`, `continue`/`break`, step ids instead of numbers; the procedure for old code as a skill/prompt;
   optional strict checks by tree-sitter.
5. **Stage 4:** traces of tests (OpenTelemetry) as a check that each branch of the logic runs.

## Trying it

```sh
go run ./cmd/tenetmap-logic gen --root examples/sklep-testowy/kod --model internal/store/testdata/units-sklep-testowy.json \
  --out examples/sklep-testowy/logic.json
python3 examples/sklep-testowy/build_units.py
go run ./cmd/tenetmap-logic check --root examples/sklep-testowy/kod --model internal/store/testdata/units-sklep-testowy.json --strict
go run ./cmd/tenetmap-logic check --root scripts        # the same on Python
go test ./internal/logicgen/
```

The logic generated for placing an order has the same 33 nodes, texts, branches, variants and steps as the one written
by hand; only the lines and texts of the code differ, because the code now exists and they are its own.
