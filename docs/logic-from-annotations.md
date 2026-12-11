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

### Decision (2026-12-09): the annotations stay in the code

The owner chose the annotations inline, all of them in `@logic` comments. A separate file beside the code (a
sidecar, e.g. `service.logic.yaml` anchored by the symbol of a function and a pattern of a line) and a hybrid (short
anchors in the code, the steps, variants and labels in a sidecar) were weighed and turned down:

- **Anchoring the branches.** A sidecar has to point at "this `if`" by a pattern of its condition or by its number in
  the function. A changed condition or a new `if` above it breaks the anchor or, worse, moves it silently onto another
  branch. An inline annotation stands on its line and moves with it, and the nesting comes from the indentation.
- **Drift.** An agent that changes a function sees the comment above the line it changes, not a second file; a review
  of the change shows the logic beside the code. With a sidecar the check finds the drift only afterwards.
- The cost is about one line of annotation for every 5–10 lines of the code of a scenario's path (Tenetmap's own
  annotated functions: 114 annotations for 1180 lines of code; the test shop, where almost every line is a step: 39
  for 98), close to ordinary explaining comments.

## The format

The full reference of the language, its grammar in EBNF, the comment openers of each language, the validation and
the measurements on large code is [logic-annotation-spec.md](logic-annotation-spec.md).

An annotation is a comment that starts with `@logic`. Any comment opener works: `//`, `#`, `--`, `/* … */`, `;`, `%`,
`'`, `<!-- … -->`, ` * ` in a block comment.

```text
@logic <kind> [words] ["text"] [-> Target] [key=value …]
```

**Where it stands for.** A comment on its own line stands for the next line of code below it (blank lines and other
comments are skipped). A comment at the end of a line of code stands for that line. The generator writes the number and
the text of that line into the node on each run, so neither is ever written by hand.

**Nesting.** An annotation belongs to the nearest container above it that is indented less (the comment's own
indentation, or that of its line when it trails code), and only while that container's block lasts: the block ends at
the first line of code indented no deeper than the container's line (a closing brace, an `else`, a `case`, a dedent).
This is how every formatted language looks, so no parser is needed: braces, `end`, or Python's indentation give the
same picture.

| Kind | Example | Node |
|---|---|---|
| `fn Name [start=ID,…] [entry=KEY,…] [partial] [lane=…] [el=…]` | `// @logic fn OrderService.Create` | opens a function; its lane is the part before the dot (`OrderService`), or the name of a plain function. `start=zamowienie` makes it the entry of a scenario. `entry=` names the contract keys other code (another repository) calls it by. `partial` says only some of its branches belong to scenarios (a dispatcher), so check does not ask for the rest. `el=` names the element of the map when the model does not find it by name. |
| `from Element "text"` | `// @logic from agent "POST /mcp put_units" s=1,10` | where the request comes from: a lane for that person or system of the model and its call of this function, so the logic starts with the same steps as the scenario |
| `act "text"` | `// @logic act "Load the cart" s=6` | an action |
| `call "text" -> Class.method [into=…]` | `// @logic call "Create the order" -> OrderService.Create s=5` | a call; the logic of the called function follows it in its own lane. A function without `@logic fn` is drawn without its inside. `into=callTool` follows the call through a wrapper that is not drawn, `into=none` does not go in. The target can be a contract key: `-> "http:POST /v1/payments"`. |
| `if "question" [then=…] [else=…] [v=…] [ev=…]` | `// @logic if "cart empty?" v="Empty cart"` | a decision; the annotations indented below are the `then` branch, those below an `else` at the same indentation the other one. `then`/`else` are the guards (default `tak`/`nie`), `v`/`ev` name the error variant of the scenario a branch is. A branch that leaves (end, raise) is drawn to the side, the one that goes on straight down. |
| `else` | `} else { // @logic else` | the other branch of the `if` above at the same indentation |
| `loop "condition"` | `// @logic loop "for each item"` | a loop over the annotations below it |
| `tx "text"` | `// @logic tx "transaction"` | a transaction or another region |
| `catch` | `if err != nil { // @logic catch` | the handler of the errors of the last `call` above it; it is drawn only when an error reaches it |
| `raise Error ["text"] [up=…]` | `// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22` | the function leaves with an error: the generator goes up the calls and draws each `catch` on the way, until one ends |
| `end ok\|err "text"` | `// @logic end err "{status} {code}"` | the end of the activity |
| `error Name key=value…` | `case errors.Is(err, ErrEmptyCart): // @logic error ErrEmptyCart status=422 code=empty_cart` | the values an error gives the texts of the handlers (`{status}`, `{code}`, `{err}`) |
| `ignore[: reason]` | `if !post { // @logic ignore: 405 for a GET` | the line is deliberately not in the logic (silences check) |

`s=4,5` gives the steps of the scenario's sequence a node belongs to (lighting the node when the step is chosen);
`s.model=2,11` gives them for one scenario, where a function serves several. `only=podjecie` keeps an annotation to
some scenarios.
`up=` gives the steps of the handlers' nodes a raise passes, in order, to those that give none of their own.

### Example (Go, the test shop)

From `examples/sklep-testowy/kod`, whose annotations are in Polish; `examples/test-shop/code` is the same code with
the annotations in English.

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
     `nodes[0].line: 32 → 25`; and each class, function or method of the model's code level that no line of the code
     declares any more. gen gives with `--model` the line declaring every one of them (`defs`), annotated or not, so the
     code level never keeps a line from an older build of the model.
   It exits with 1 on an error, with `--strict` on a warning too. Each problem is `file:line:column: level: message
   (hint)`, the hint giving the syntax of the kind or the word that was meant; `--json` gives the same for agents.
   Given files (`check FILE …`) or `--staged`, it checks only those, each alone (grammar, nesting, branches): what an
   agent runs after an edit and a pre-commit hook runs on a commit.
3. **Pre-commit and CI.** `tenetmap-logic check --root . --staged` in the hook (`scripts/pre-commit-logic.sh` is an
   example; nothing installs it) and `tenetmap-logic check --root <code> --model <model> --strict` in CI; a test of
   the repository does the same for the test shop (`TestShopModelStoresTheGeneratedLogic`), so a change of the code
   without a new `gen` fails.
4. **The server generates it from GitHub (TEN-71).** `logic_generate {project_id, task_id | repo + ref, include?,
   dry_run?}` reads the code of the project's GitHub repositories at a branch or commit, read-only (assumption
   zs-repo-tylko-odczyt): it asks GitHub for the archive of the commit, keeps the text files in memory and never
   builds or runs them; the project's read-only token goes only to GitHub's API, never to the archive's own address.
   With `task_id` each repository is read at the task's branch where the task has one (its `code_ref`, see
   [agents.md](agents.md)) and at its main branch elsewhere. The logic is merged into the project's model in Go
   (`internal/logicrepo`: each scenario the code opens takes the generated logic, each code item of its lanes the
   lines counted from the code), checked (`logicgen.Check` and the rules of the System, `check_only`) and sent as a
   draft of the project with the task: the next generation of the same task gives a new version of that draft. Errors in
   the annotations, or a merged model that breaks the rules, give no draft. The answer names the sources (repository,
   ref, commit), the problems with file, line, column and hint, and the diff against the project: per scenario the nodes
   added and removed and how many moved. `logic_check` gives the same without a draft, with the whole report and the
   generated logic. Each run is kept in the table `logic_runs` (made when first needed), with its sources and its
   `include` (the folders read; the next run takes the last one). Limits: 300 MB of archive, 2 GB unpacked,
   400 000 entries, 2 MiB a file, three minutes. The same is `POST /api/logic` (`action: generate|check`) for the
   app, `GET /api/logic/runs?project=ID&task=ID`, and `tenetmap logic --task ID | --repo R --ref X [--include DIRS]
   [--check] [--dry-run] [--json]` on the command line.
   The view Logic reads the result with `GET /api/projects/ID/units/logic?scenario=S&source=plan|main|task|draft`
   (`&task=ID`, `&draft=ID&version=N`): the logic of the scenario from that source, the logic it is compared with
   (a task's branch with main, main and a draft with the project) and, for each repository, the ref, the commit and the
   paths of its annotated files. The view lays both over the diagram: nodes added, removed, changed and moved to
   another line, each with its line on GitHub at its commit; the address keeps the source as `src=main`,
   `src=task:ID` or `src=draft:ID@N`. A task's panel opens it with "Logic of this branch", and the review of a draft
   counts the nodes it changes and links there instead of showing the JSON.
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

## Where the logic starts

A scenario starts with a person or another system, not in the middle of the code: on the scenario map the agent sends
`POST /mcp put_units` before any function runs. `@logic from <element> "text"` in the function that takes the request
draws that first step: a lane for the element of the model (here `agent`) and its call of the function, with the
scenario's step numbers.

```go
// @logic fn Server.mcp start=podjecie,model
func (s *Server) mcp(ctx context.Context, r *http.Request, post bool) (*answer, error) {
	// @logic from agent "POST /mcp claim_task" s=1 only=podjecie
	// @logic from agent "POST /mcp put_units" s=1,10 only=model
	…
	// @logic call "callTool(put_units)" -> HandleHTTP into=callTool s=2,11 only=model
	code, reply, err := mcp.HandleHTTP(ctx, message, r.Header, py.Str(member.Value("name")), s.Origin, scope)
```

The logic of `model` (an agent writes the model of the System) now begins agent → srv/http#Server → srv/mcp#callTool,
the steps 1–2 and 10–11 of the scenario, and goes on through CheckUnits or ProposeUnits as before. The same works for
the owner in the browser or for a queue (`from kolejka "OrderPaid"`).

Every step of the scenario has a node in its logic: check with `--model` warns of the steps no node names. Where the
code of the page exists, it is annotated like the server's: in the test shop the order starts in
`web/src/pages/CheckoutPage.tsx` (`@logic fn CheckoutPage.submit start=zamowienie` with `from klient "Zamawiam i płacę"
s=1`), goes through the page's API client (`createOrder`, `call -> "http:POST /orders"`) into the Go handler
(`OrderHandler.Create entry="http:POST /orders"`), and the errors of the API end on the page with its message: the
handler's catch answers the error and the page's catch ends it, with the message an `error` declaration beside the
page's texts adds (`// @logic error ErrEmptyCart msg="Koszyk jest pusty"`; the declarations of one error in several
places add up). Where no code of the step is read (the client's click in a hand-written logic, an external system),
the step is an act or a call in the lane of its element, without a line.

A scenario that goes on later from another entry starts in several functions: `start=ID:2` draws the second part
after the first, in the same lanes. The draft of an assumption (`szkic`) is so: `Server.mcp start=szkic` with
`from agent "POST /mcp propose_map_change"` gives the agent's draft (Propose, storeVersion), and
`Server.post start=szkic:2` with `from owner "Zatwierdź; potwierdź zmianę założeń"` the owner's decision (Decide);
the polling of the page between them is no code of the server and stays in the sequence only.

## Several repositories

A scenario often crosses repositories: the backend of one calls the API of another, in another language, kept by
another team. The two sides meet at a **contract key**, a name both can write without seeing each other's code:

```go
// repository sklep: the caller
// @logic call "POST /v1/payments" -> "http:POST /v1/payments" s=2
resp, err := c.http.Post(c.base+"/v1/payments", "application/json", bytes.NewReader(body))
if resp.StatusCode != http.StatusCreated { // @logic catch
	// @logic end err "„Płatność odrzucona” ({status})"
```

```python
# repository bramka: the entry
# @logic error InvalidAmount status=422 code=invalid_amount

# @logic fn create_payment entry="http:POST /v1/payments"
def create_payment(request, db):
    # @logic if "kwota dodatnia?" then=nie else=tak v="Odmowa"
    if payment["amount"] <= 0:
        # @logic raise InvalidAmount "422 invalid_amount" s=6 up=7
        return {"error": "invalid_amount"}, 422
```

- Keys name the contract, not the code: `http:POST /v1/payments`, `grpc:payments.Create`, `mcp:put_units`,
  `queue:order-paid`, `cli:tenetmap scan`. They are the same strings the System already uses for an API of a component.
- **In each repository** gen and check work alone. A call of a key no entry in that repository takes is a warning
  (another repository, or a contract broken), and gen lists `entries` and `calls` by key in its output: that is the
  fragment of the repository.
- **Together** (`--root sklep=… --root bramka=…`, or Tenetmap reading the project's connected repositories) the
  generator follows a call into the entry of its key, in whichever repository it is: one logic from the client through
  the shop into the gateway's database. A `raise` in the gateway comes back across the contract to the shop's `catch`,
  as the HTTP error does. A key that no repository takes is then an error: the contract is broken.
- Each lane names its element of the System, so the lanes of the gateway stand in the gateway's container, and each
  node keeps its own file and line in its own repository.

`examples/logic-two-repos` shows it (Go and Python); `TestTwoRepositories` checks it.

## The limits of the proof

- `continue`/`break`, a loop back and an early normal `return` from a callee are not modelled (a branch that continues
  the loop merges below the decision; an early return is drawn as an `end`);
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
go run ./cmd/tenetmap-logic gen --root examples/sklep-testowy/kod --model internal/store/pattern/units-sklep-testowy.json \
  --out examples/sklep-testowy/logic.json
python3 examples/sklep-testowy/build_units.py
go run ./cmd/tenetmap-logic check --root examples/sklep-testowy/kod --model internal/store/pattern/units-sklep-testowy.json --strict
go run ./cmd/tenetmap-logic check --root scripts        # the same on Python
go test ./internal/logicgen/
# Tenetmap's own code: the scenarios model and podjecie of examples/system-models/tenetmap
go run ./cmd/tenetmap-logic gen --root . --include internal,cmd --no-tests --model examples/system-models/tenetmap/units.json \
  > /tmp/gen.json && python3 scripts/logic_for_model.py /tmp/gen.json examples/system-models/tenetmap/units.json out.json
# two repositories
go run ./cmd/tenetmap-logic gen --root sklep=examples/logic-two-repos/sklep --root bramka=examples/logic-two-repos/bramka
```

The logic generated for placing an order has the same 33 nodes, texts, branches, variants and steps as the one written
by hand; only the lines and texts of the code differ, because the code now exists and they are its own.
