# The @logic annotation language

English · [Polski](logic-annotation-spec.pl.md)

This is the reference of the language the code is annotated in for the view Logic of the scenario map. Why the
language exists, what the generator makes of it and how the logic is kept up to date is in
[logic-from-annotations.md](logic-from-annotations.md). The parser is `internal/logicgen`; the command
`tenetmap-logic` (`cmd/tenetmap-logic`) and, later, the server use the same code.

## Why a language of its own, and not a parser of each programming language

An annotation is one line of a comment. The parser reads only comments, the indentation of the lines and the first
line of code below each annotation; it never parses Go, TypeScript or Python. So:

- **One parser for every language.** A language is supported as soon as its comment opener is in the table below.
  Go, TypeScript, JavaScript and Python are annotated in this repository today, with the same parser.
- **The structure comes from the indentation.** Every formatted language indents its blocks (braces, `end`,
  Python's indentation all look the same), so the nesting of the annotations is the nesting of the code.
- **Fast on large code.** A file without the bytes `@logic` is dropped before it is split into lines; the files are
  read and scanned in parallel. Measurements below.

What a parser of the language would add (exact control flow, a call that really calls) is left to optional, stricter
checks where a grammar exists; check covers the common cases with heuristics (a `call` whose line no longer calls its
target, an `if` on a line that is not a decision, a decision no annotation stands for).

## Where an annotation is

An annotation is a comment whose text starts with `@logic`, followed by a space:

| Opener | Languages |
|---|---|
| `//` | Go, C, C++, C#, Java, JavaScript, TypeScript, Kotlin, Swift, Rust, Scala, Dart, PHP |
| `/* … */` | the same, as a block comment closed on the same line |
| ` * ` | a line inside a block comment (`/** … */`, JSDoc) |
| `#` | Python, Ruby, shell, Perl, R, YAML, TOML, Elixir |
| `--` | SQL, Lua, Haskell, Ada |
| `<!-- … -->` | HTML, XML, Vue and Svelte templates, Markdown |
| `;` | Lisp, Clojure, assembly, INI |
| `%` | Erlang, LaTeX, MATLAB |
| `'` | Visual Basic |

The opener must stand right before `@logic` (spaces between are allowed). `/*` and `<!--` must be closed on the
same line.

**What it stands for.** A comment on its own line stands for the next line of code below it (blank lines and other
comments are skipped); a comment at the end of a line of code stands for that line. The generator writes the number
and the text of that line into the node on each run; neither is ever written by hand.

**Nesting.** An annotation belongs to the nearest container above it (`fn`, `if`, `loop`, `tx`, `catch`) that is
indented less, and only while that container's block lasts: the block ends at the first line of code indented no
deeper than the container's line. `else` belongs to the `if` above it at the same indentation. A tab counts as four
spaces.

## Grammar

In EBNF (ISO 14977); `ws` is a space or a tab.

```ebnf
annotation  = opener , { ws } , "@logic" , ws , { ws } , body , [ { ws } , closer ] ;
opener      = "//" | "/*" | "*" | "#" | "--" | "<!--" | ";" | "%" | "'" ;
closer      = "*/" | "-->" ;
body        = ignore | statement ;
ignore      = "ignore" , [ ":" ] , { any character } ;
statement   = kind , { ws , { ws } , item } ;
kind        = "fn" | "from" | "act" | "call" | "if" | "else" | "loop" | "tx"
            | "catch" | "raise" | "end" | "error" ;
item        = text | target | attribute | word ;
text        = '"' , { any character - '"' } , '"' ;
target      = "->" , { ws } , ( name | text ) ;
attribute   = key , "=" , ( text | value ) ;
key         = letter , { letter | digit | "_" | "." } ;
value       = character - ( ws | '"' ) , { character - ws } ;
word        = name ;
name        = character - ( ws | '"' | "=" ) , { character - ( ws | "=" ) } ;
```

A `target` that names a contract key with spaces is quoted: `-> "http:POST /v1/payments"`. A text has no escapes:
it holds no `"`.

## The kinds

| Kind | Word | Text | Target | Attributes | Node |
|---|---|---|---|---|---|
| `fn` | the name, required (`Class.method` or `function`); `partial` may follow | – | – | `start`, `entry`, `lane`, `el`, `partial` | opens a function, the lane is the part before the dot |
| `from` | the element of the model, required | required | – | `s`, `s.ID`, `only` | where the request comes from: a lane for that person or system and its call |
| `act` | – | required | – | `s`, `s.ID`, `only` | an action |
| `call` | – | required | required | `into`, `s`, `s.ID`, `only` | a call; the logic of the target follows in its lane |
| `if` | – | required (the question) | – | `then`, `else`, `v`, `ev`, `s`, `s.ID`, `only` | a decision; nested annotations are the `then` branch |
| `else` | – | – | – | – | the other branch of the `if` above at the same indentation |
| `loop` | – | required (the condition) | – | `s`, `s.ID`, `only` | a loop over the nested annotations |
| `tx` | – | required | – | `s`, `s.ID`, `only` | a transaction or another region |
| `catch` | – | – | – | `only` | the handler of the errors of the last `call` above it |
| `raise` | the error, required | optional | – | `up`, `s`, `s.ID`, `only` | the function leaves with an error; the callers' `catch` run |
| `end` | `ok` or `err`, optional (default `ok`) | optional | – | `s`, `s.ID`, `only` | the end of the activity |
| `error` | the error, required | – | – | any: `status`, `code`, `msg`, … | the values an error gives the texts of the handlers (`{status}`) |
| `ignore` | – | free text after `:` | – | – | the line is deliberately not in the logic |

The attributes:

| Attribute | Value | Meaning |
|---|---|---|
| `s=4,5` | numbers from 1, by commas | the steps of the scenario's sequence a node belongs to |
| `s.ID=2,11` | as `s` | the steps in the scenario `ID` only, where a function serves several |
| `only=ID,…` | scenario ids | the annotation belongs only to these scenarios |
| `start=ID[:N],…` | scenario ids, a part number from 1 | the function starts the scenario (its part `N`) |
| `entry=KEY,…` | contract keys | the keys other code (another repository) calls this function by |
| `into=NAME` | a function, or `none` | the call goes into this function (through a wrapper not drawn), or not in |
| `then=`, `else=` | a word | the guards of the branches (default `tak`, `nie`) |
| `v=`, `ev=` | a text | the error variant of the scenario the `then` (`else`) branch is |
| `up=21,22` | numbers | the steps of the handlers a `raise` passes, in order |
| `lane=`, `el=` | a name, an element | the lane of a function, its element of the System when the model does not find it |
| `partial` | `true` (or the word alone) | only some branches of the function belong to scenarios: no warning for the rest |

### Examples

```go
// @logic fn OrderService.Create start=zamowienie
func (s *OrderService) Create(ctx context.Context, user UserID, in NewOrderIn) (Order, error) {
	// @logic call "Wczytaj koszyk" -> Repository.LoadCart s=6
	items, err := s.repo.LoadCart(ctx, user)
	if err != nil { // @logic catch
		// @logic end err "{status} {code}"
		return Order{}, err
	}
	// @logic if "koszyk pusty?" v="Pusty koszyk"
	if len(items) == 0 {
		// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22
		return Order{}, ErrEmptyCart
	}
```

```python
# @logic error InvalidAmount status=422 code=invalid_amount
# @logic fn create_payment entry="http:POST /v1/payments"
def create_payment(request, db):
    # @logic if "kwota dodatnia?" then=nie else=tak v="Odmowa"
    if payment["amount"] <= 0:
        # @logic raise InvalidAmount "422 invalid_amount" s=6 up=7
        return {"error": "invalid_amount"}, 422
```

```html
<!-- @logic act "Formularz zamówienia" s=1 -->
<form @submit="submit">
```

## Validation

The same code checks the annotations wherever they are read. Each problem is reported as

```text
FILE:LINE:COLUMN: error|warning: MESSAGE (HINT)
```

with the column of the word that is wrong (in characters) and a hint: the syntax of the kind, or the word that was
probably meant. For example:

```text
api/orders/service.go:4:5: error: orphaned annotation: no @logic fn above it (open the function first, above its declaration: @logic fn Class.method)
api/orders/service.go:10:12: error: unknown kind "cal" (did you mean "call"? call "text" -> Class.method|"contract:key" [into=NAME|none] [s=N,…] [only=ID,…])
api/orders/service.go:12:30: error: act takes no attribute step (did you mean s=? act "text" [s=N,…] [only=ID,…])
```

**The grammar of one annotation (errors):** `@logic` glued to the next word, no kind, an unknown kind, an unclosed
quote, a block comment not closed on its line, a word, a text or a target the kind does not take, a second text or
target, a required name, text or target missing, an unknown attribute, an attribute given twice or without a value,
steps that are not numbers from 1, a part of `start` that is not a number, a colon after a kind other than `ignore`.
An unknown kind, an unclosed quote and a glued `@logic` leave the annotation out; the other mistakes keep it, so one
mistake does not orphan the annotations below it.

**Nesting (errors and warnings):** an annotation outside any `fn` (orphaned), `fn` nested in another annotation,
`else` without an `if` at its indentation, `catch` without a `call` above it, an annotation with no line of code
below it (errors); an `if`, `loop` or `tx` with nothing in its block (a warning: the annotations meant for it are
indented no deeper than its line).

**The code (needs all of it):** a function annotated twice, an entry key taken twice, a `call` whose line no longer
calls its target (errors); a function no scenario reaches, a call of a contract key no entry takes, a `raise` of an
error no `error` declares, an `if` or a `loop` on a line that is not one, a decision or loop in an annotated function
that no annotation stands for (warnings).

**Against the model (with `--model`):** the stored logic that differs from the generated one, a step of a scenario
without a node, a code item of the model no line declares.

### Where it runs

| Where | Command | What |
|---|---|---|
| The agent, after an edit | `tenetmap-logic check --root . FILE …` | the files given, each alone: grammar, nesting, branches |
| A pre-commit hook | `tenetmap-logic check --root . --staged` | the files of the commit as staged; `scripts/pre-commit-logic.sh` is an example, nothing installs it |
| CI, or before sending the model | `tenetmap-logic check --root . --model units.json --strict` | everything, the whole code |
| Agents and programs | any of these with `--json` | `{files, scenarios, errors, warnings, problems: [{file, line, col, level, message, hint}]}` |
| The server (TEN-71) | `logicgen.Validate(files)`, `logicgen.Check(files, model, read)` | the same report for code it reads from a repository |

`check` exits with 1 on an error, with `--strict` on a warning too, and with 2 when it cannot read its input.

## Performance

`tenetmap-logic` on a synthetic repository (Go, TypeScript and Python files of 250 lines, written by
`synth.py`; 16 CPUs, files in the page cache; median of five runs, peak memory):

| Repository | Before | After |
|---|---|---|
| 486 000 lines, 1% of the files annotated (`check`) | 0.03 s, 8 MB | 0.02 s, 9 MB |
| 537 000 lines, every file annotated (`check`) | 0.13 s, 48 MB | 0.05 s, 46 MB |
| 4.9 million lines, 1% annotated (`check`) | 0.30 s, 9 MB | 0.13 s, 16 MB |
| 5.4 million lines, every file annotated (`check`) | 1.41 s, 356 MB | 0.53 s, 406 MB |

What made it faster: the files are read by a pool of workers and dropped before splitting when they hold no
`@logic`, folders outside `--include` and those of dependencies (`.git`, `node_modules`, `vendor`, `dist`, `build`,
`__pycache__`, `.venv`, `.hg`, `.svn`) are never entered, each file is split and scanned once for generating and
checking together (it was scanned twice), and the files are scanned in parallel. A cache of results by the hash of
a file was not added: a whole repository of five million lines takes half a second, less than reading the cache.
