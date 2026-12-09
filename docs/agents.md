# Agents and the project map

English · [Polski](agents.pl.md)

The Tenetmap map is the source of truth for a project's assumptions. An agent gets the binding assumptions from the map at the start of a session and learns about their changes before each command. Tenetmap also does not let anyone change an assumption, or hand in work done on outdated assumptions, without a trace.

## What an agent gets

| When | From | What goes into the context |
|---|---|---|
| Session start, also after `/clear` and context compaction | The `SessionStart` hook, i.e. `POST /api/hook/session-start` | The list of binding assumptions: groups with their IDs and the names of the assumptions. At the end, a short list of the assumptions that are not binding. After the list, when they have something: the plan of the project, what waits for the agent (its inbox; without a token, the open mentions of agents) and the titles of the notes and pages pinned for every agent. All of it fits in 9000 characters, and the list shrinks to leave the rest room |
| Before each command of the user | The `UserPromptSubmit` hook, i.e. `POST /api/hook/prompt` | After a change of the assumptions: a warning and the full text of the changed or removed assumptions. Up to 4 assumptions that clearly match the command, with fragments of their text. A session that did not get the list at its start gets it with its first command. When nothing changed and nothing matches, the hook adds nothing |
| Before a change in the code or on the map | MCP `check_change` or `GET /api/check` | The assumptions that the described change may concern, best matches first, with fragments of their text |
| When the agent asks | MCP `get_rules` or `GET /api/rules` | The full text of chosen assumptions or of a whole group, search by text, changes since a given revision |

The 9000-character limit comes from the hooks. Claude Code cuts hook output above 10,000 characters and keeps only the start. Codex accepts about 2500 tokens by default, so `.codex/hooks.json` sets `additionalContextLimit`. When the list is longer, the hook shows only the groups with the number of their assumptions.

The hints at a command come from `/api/check` with a higher threshold (`min_score=1.35`, at least 2 matching words) and fit in 2500 characters. A command unrelated to the assumptions, e.g. “Refactor the HttpClient”, gets nothing. The parameter `relevant=N` in the hook's address changes the number of hints, and `relevant=0` turns them off.

The server records the map revision each session saw in the `hook_sessions` table and removes the record after 30 days without contact. This record does not change the map, so it does not refresh the views in the browser. The hook command always ends with code 0, because code 2 would block the user's command. When Tenetmap is down, the agent gets a warning at the start to ask the person.

### `get_rules` and `/api/rules`

| MCP parameter | HTTP parameter | Effect |
|---|---|---|
| no filters | no filters | A compact index: `id`, `label`, `group_id`, `path`, `changed_revision` |
| `ids` | `ids=a,b` | IDs of assumptions or of groups that contain them. Returns the full text. The id of an element of the map gives the assumptions written on it: under `system` for an element of the System, under `elements` for any other, and under `removed`, with what it last said, for one that is no longer on the map |
| `query` | `q=word` | Search in the name, description and content of the assumptions |
| `full` | `full=1` | The full text for the whole selection |
| `since_revision` | `since=N` | Only the assumptions changed after revision N, and the list of removed ones |
| — | `format=md`, `limit=characters` | Text ready for a hook or a terminal, optionally shortened |

The HTTP response has the headers `X-Tenetmap-Revision` and `X-Tenetmap-Count`. Assumptions with the status proposal or superseded do not go into `rules`, and the index lists them in `not_binding`. In `since` mode, the ones that changed after revision N are in `removed` with their status.

Over MCP the answer is a page (see [Answers that fit an agent's context](#answers-that-fit-an-agents-context)): `binding` is the number of binding assumptions of the project, `total` the number of rows the request found and `count` those in this answer; `limit` and `cursor` move through the pages. Full texts of a whole project take several pages, so an agent asks for the assumptions it needs with `ids`. The HTTP answer is not paged: there `total` counts the binding assumptions.

### `check_change` and `/api/check`

An agent describes a planned change in plain text, e.g. the user's command or the description of a pull request. Tenetmap returns the binding assumptions that this change may concern, with fragments of their text. The result shows what to read before the work. It does not judge whether the change follows the assumptions.

| MCP parameter | HTTP parameter | Effect |
|---|---|---|
| `description` | `text` | The description of the change. Assumptions whose ID appears in it are always in the result |
| `element_ids` | `ids=a,b` | The map elements the change concerns. Adds the assumptions that lie in these elements and the `assumptions` lists of the elements and their parents |
| `limit` | `limit=N` | At most N assumptions, from 1 to 30, 8 by default |
| — | `min_score=0.45`, `min_terms=1` | The match threshold and the least number of matching words |
| — | `format=md`, `chars=characters` | Text ready for an agent or a terminal, optionally shortened |

Each assumption in the result has a `reason`: `element` (it lies in a given element), `id` (its ID is in the description) or `text` (words match). With `text` there are also `score`, `matched` and `snippets`. The match compares word stems with BM25. The name of an assumption weighs three times as much as its description and content. A score of 1 is roughly one word that occurs in only one assumption, so the thresholds do not depend on the number of assumptions. The HTTP response has the headers `X-Tenetmap-Revision` and `X-Tenetmap-Count`.

```sh
curl -sG http://127.0.0.1:8765/api/check -d project=orders -d format=md \
  --data-urlencode 'text=Retry a payment declined by the card once more'
```

## Answers that fit an agent's context

A project grows. The map of Tenetmap itself takes close to two million characters with its tasks, drafts and history, and before this rule a list of its tasks alone took over three hundred thousand. An agent cannot hold that, and its client cuts long tool output. So what a read tool answers by default takes at most **30,000 characters**, about ten thousand tokens, however large the project is.

| Rule | How it shows |
|---|---|
| A list comes as rows in pages | Every list answers `total`, `count`, its rows and, when more follow, `next_cursor`, which the next call passes as `cursor`. `limit` sets the number of rows, at most 200, and a page ends earlier when it would not fit. A row holds what tells items apart, not their texts |
| The whole of one thing comes by its id | `get_task`, `get_change_proposal`, `get_element_context`, `get_unit` and `get_rules` with `ids` give one task, draft, element or assumption whole |
| A log comes from its end | `get_task` holds the last entries of the work log that fit, with `history_total` and `earlier_cursor` for the entries before them |
| A list beside the main thing is cut and says so | `<list>_total` gives the number of all its rows, and the description of the tool names the list tool that has them in pages. A task names its cut lists in `note` and gives each of them whole with `part` |

| Tool | Default answer | The rest |
|---|---|---|
| `get_project_map` | The outline of the map: a row for each node and each edge, and `counts` of what the project holds | `get_submap` and `get_element_context` |
| `get_submap` | One level with its whole nodes and edges, in pages; a service of the System with a row for each of its assumptions | `get_unit` with the address of a row for that assumption whole |
| `get_element_context` | The element whole, a service of the System with a row for each of its assumptions; its neighbors, edges and tasks as rows; the assumptions of the project as an index of ids and titles | `list_work` with `anchor`, `list_questions` with `element_id`, `get_rules` with `ids`, `get_unit` with the address of a row |
| `get_rules` | The index, in pages; with `ids`, `query` or `full` the texts, in pages | |
| `get_units` | The outline of the model by services | `list_units` and `get_unit` |
| `get_unit` | One element with the levels below it that fit; `depth` says how many | `list_units` with `under` |
| `list_work` | Rows of tasks, 50 on a page, with `by_status` | `get_task`; the filters `status`, `owner`, `mine`, `label`, `anchor`, `query`, `cycle` and `milestone` |
| `get_task` | The task whole with the end of its work log; beside it the elements it is pinned to, `rules_drift`, its pull requests and the drafts sent for it, each list with the rows that fit and, when it was cut, `<list>_total` and a line in `note` | `earlier_cursor` for the earlier entries of the log; `part`: `anchors`, `rules_drift`, `pull_requests`, `drafts`, `subtasks`, `blocks`, `related` or `duplicated_by` for one complete list in pages |
| `get_review_brief` | The instructions of the stage and the task as `get_task` gives it, without its pull requests and drafts; the log leaves room for the instructions | `get_task` |
| `list_change_proposals` | Rows of drafts with the numbers of what each holds | `get_change_proposal` |
| `get_change_proposal` | The head of the draft, a row for each change and each assumption it touches, and its operations: all of them when they fit the answer, else a page with a `note` that more follow | `part`: `operations`, `unit_operations`, `changes` or `rule_changes`. A change holds of an updated element only the fields that change, and of a list of items with ids only the items that differ |

`get_project_map`, `get_units` and `get_change_proposal` accept `full: true` to return the complete document. For `list_work`, `full: true` returns complete tasks in pages. One thing is always given whole, so that what an agent reads can go back in a change. The only answer that can pass the budget is therefore one whose single item alone takes about as much as it: an element whose own texts and lists add up to the budget (a text of the map takes at most 16,000 characters). What stands around a large element gives way to it: the lists, the questions about it and its own assumptions, which `get_element_context` repeats beside the element while they are short, get what the element leaves, down to no rows at all, and each then says how many it holds (`<list>_total`, `values_total`).

The assumptions of a service of the System are elements of their own: each is read and changed by its address `u-<service>/<id>`. So `get_element_context` and `get_submap` give a service with a row for each of them in place of their texts. The titles stand in `assumptions`, and `unit.as_meta` holds, in the same order, the address of each assumption and its short fields; `left_out` names the fields a row leaves out, as a rule the text `d`, and a `note` in the answer says so. `get_unit` with the address gives the assumption whole. A service so fits an answer however long the texts of its assumptions are. The titles and the rows still count, about two hundred characters an assumption, so only a service with well over a hundred assumptions takes as much as the budget alone.

A task comes whole too, with at least the last entry of its work log: beside a long task or a long last entry the lists and the rest of the log get what is left, down to no rows at all, so `get_task` and `get_review_brief` pass the budget only when the task and that entry alone take about as much as it.

A new version of a draft replaces its whole list of operations, so an agent that corrects a draft reads every page of the operations first. A version written from one page would drop the rest without a word, so the server refuses a version that no longer names elements the version before it changes, and the message lists them. An element the new version removes is not left out. `confirm_dropped: true` sends a shorter version on purpose, with `propose_map_change` and with `propose_unit_change`.

The Go test `TestReadToolsAnswerWithinAnAgentsContext` (`internal/mcp/budget_test.go`) keeps the budget on the exported Tenetmap project in `examples/tenetmap`. It calls every read tool with its default arguments, through all the pages of every list and for every id of the project. A read tool without a call there fails the test, so a new tool comes with its budget. `TestReadToolsAnswerWithinAnAgentsContextBesideALargeService` reads the map, the assumptions and the System once more on a variant of that project whose server has twenty assumptions of about three thousand characters each.

The same test keeps the budget on your own project. Export the project and name the file:

```sh
tenetmap export --project orders -o /tmp/orders.json
TENETMAP_BUDGET_PROJECT=/tmp/orders.json go test ./internal/mcp -run ReadTools -v
```

It prints the number of calls and the largest answer of each tool, and fails with the call that passed the budget.

## The System, one element at a time

A project moved into the System keeps a model by services: services with their processes, threads, functions and steps, the exchanges between services, the points where threads meet and the scenarios. The whole model (`get_units` with `full: true`) can take a few hundred thousand characters, so an agent works on single elements.

| Tool | What it returns or does |
|---|---|
| `get_units` | The outline: services with their threads and functions, exchanges, meeting points and scenarios, each with its address, name and states, and the number of elements of each kind. The outline of a model that outgrows an answer leaves out the functions, then the threads, and names what it left out |
| `list_units` | Rows of elements (address, kind, title, states), narrowed by `kind`, `under` (an address), `life`, `verification` and `query`, in pages |
| `get_unit` | One element by its address: its own fields, the elements above and below it, the assumptions around it, the open drafts that change it and the open tasks pinned to it or below it |
| `propose_unit_change` | A change of single elements: operations `update`, `add`, `remove` and `move` by address. The result is a draft of the map that a person approves; the tool has no way to approve |

Addresses are fixed: `u-<service>`, `p-<service>-<process>`, `t-<service>-<thread>`, `f-<function>`, `k-<step>`, `x-<exchange>`, `s-<meeting point>`, `w-<scenario>`, and `u-<service>/<id>` for an assumption of a service. A task pinned to an element has the anchor `unit:<address>`.

A scenario message can lead to the receiving function and show its possible outcomes. Read the scenario first, then update its `details` field with `propose_unit_change`, retaining the other entries. Each key is the address of the handling step. Each entry in its list has a scenario-wide unique `id`, the message's exact `from`, `to` and `label`, an optional `receiver` function address and an `outcomes` list. Give each outcome an `id`, `label`, `description` and, when the flow continues, a `next` step address. A link ending in `#w-<scenario>?message=<id>` opens the message.

A new scenario can begin as a plan. Give it a name (`n`), its trigger (`entry`), the observable result (`goal`) and, if useful, another result (`alternative`). These are text fields on the scenario itself. Give a planned scenario `life: "planned"`. An empty message list (`m: []`) leaves the plan readable while its services and steps are being designed. Fill in the messages and their details as the behavior becomes known. Document an existing behavior with `life: "live"`. The separate verification state records how far the description has been checked against the code.

An outcome can explain how a reader got there. Its optional `cause` is the address of the deciding step. Each entry in `sources` identifies an input by its `field` and the address of the producing `step`. Keep the causal links on the outcome they explain. A timeout by itself leaves the reason the remote service failed to respond unknown. Point to the local decision that the deadline has elapsed. The server checks references against the finished model, so a draft removing a referenced step also updates the affected scenario. A link ending in `#w-<scenario>?message=<id>&outcome=<outcome-id>` opens that branch.

Record a check on the outcome it exercised in `evidence`. Give the `test` name or path and the optional `result` and `revision` as text. For example, `{"test":"TestOldBuild","result":"passed","revision":"build-104"}` identifies a reported run. A test name alone describes a check with an unknown result. Leave `evidence` out when no test is recorded.


- **Only what a change touches is compared.** A change names the revision at which its writer read the elements (`expected_revision`). It is refused only when an approved draft changed one of the elements it names after that revision, and the message names the element and the revision. Two agents can so change different elements at the same time.
- **A draft follows the map.** A draft keeps its element operations. When the map moves under a pending draft, the reviewer compares it with the current map and the server writes the draft again from those operations, so it keeps what others changed around it. When an element of the draft itself changed in the meantime, the comparison is refused and the author sends a new version.
- **Two states.** `life` says whether an element exists (`idea`, `planned`, `building`, `live`, `retired`); it is written in the model and changes through a draft. An element that names none is `planned` when the model says it is not in the code (`v: brak`), takes the state of the element above it when that one is not built (an idea, planned or retired: the steps of a planned function are planned too), and is `live` otherwise. `verification` says how far the description was checked against the code (`confirmed`, `anchored`, `unanchored`, `not_in_code`); nobody writes it, the server works it out, for now from the state `v` and the element's own `ref`. An element that is not expected in the code (an idea, a planned or a retired one) and an external system have no verification state; the page “Verification with the code” lists the first apart, where nothing waits for a check.
- **The task of a change.** `task_id` records the task a change was sent for, and `get_task` lists these drafts with their state.

`put_units` still replaces the whole model, for the first load of a model or a large rebuild.

### The scenario map lays itself out

The scenario map, the section System of a project (`?page=system`), draws the model as C4, from the context to the components and their code, with a scenario's steps on it. An agent describes what the elements are and how they call each other, never where they stand:

- `c4` on a service says its role: `person`, `ext` (an external system) or `cont` (a container); `sys` names the system (`systems` at the root) a container belongs to, and `parts` are its components and tables.
- The steps of the scenarios (`steps`, with `a` and `b` a service or `service/part`) give the calls.

From these the map places everything itself: persons at the left, then the containers in columns by the direction of the calls (front ends, the API, the data stores in one column, what reads a queue after it), external systems at the right; inside a column the order that crosses the fewest calls, inside an open container its parts in columns by the calls between them. The lines run in level and upright segments round the boxes, leave by the side facing the other end, lines along one gap are set apart and labels never cover a box or each other. The result is the same every time, and opening a container moves the rest without changing its order. So send no `x`, `y`, `w` or `h` for the scenario map; `layout: "manual"` at the root of the model keeps stored places instead.

The map has a fourth level, **Code**, as C4 describes it: the classes, interfaces, functions and entities inside a component and the columns of a table. It is optional; describe it only for the components that matter, best generated from the code (a parser or the language server) rather than written by hand, and keep it in step with the code:

- `code` on a part lists its code: `{id, n, k, d, file, line, m}`, with `k` one of `class`, `iface` (an interface), `func` or `entity`, and `m` its methods `{n, sig, line}`; `links` on the part relate them, `{a, b, k}` with `k` one of `calls`, `implements` or `uses`.
- `cols` on a table lists its columns: `{n, t, pk, fk}`, `fk` naming the column it refers to (`orders.id`).
- `af` and `bf` on a step name the code at its ends inside the components `a` and `b`: `OrderService.Create` (a class and its method) or `withTx` (a function). Above the code level the step stands at the component as before.

The code feeds the level Code and the panels: a step's panel gives the methods at its ends with their signatures and lines, an element's panel its methods or columns. On the map a component or table does not open; its code shows in the view Logic.

The level **Code** is the **Logic** of a scenario, its only view there (Map and Sequence are off on it, and the level is off for a scenario without logic): a UML activity diagram with a swimlane for each class or function, drawn from top to bottom beside the code line by line, with the decisions, loops, transactions and parallel work a sequence does not show. It is optional, for the scenarios whose logic matters, and lives on the scenario as `logic: {lanes, nodes}` (`src/scenarioLogic.mjs` describes it):

- `lanes` are the columns: `{id, el}`, with `el` an element of the map, best a class or function of the code level (`api/zam-svc#OrderService`).
- `nodes` are the activity as a tree in the order of the code. Each node stands in a lane (`in`) and can give its line (`line`, and `file` when it is not the lane's file), the text of that line (`code`) and the steps of the scenario it belongs to (`s`, their numbers in the whole scenario). The kinds: `act` (an action, `l`), `call` (`l`, `to`: the method it calls), `if` (`c` the question, `br` the branches `{g, v, do}`: the guard, the error branch of the scenario it belongs to and its nodes; the first branch goes straight down), `loop` and `tx` (`c`, `do`: a loop or a transaction drawn as a frame), `fork` (`br`, `join: false` when the other branches run in the background) and `end` (`l`, `k`: `ok` or `err`).

The current step lights its nodes, an error variant draws its branch in red and dims what it does not pass, and a click on a node or a line of code shows the node with its code and steps. A scenario without `logic` shows a message instead.

The look of the scenario map is decided by Tenetmap, not by the agent, and is bound by the assumptions of the group *Mapa scenariuszy (System)* in the project `tenetmap` (`get_rules` with the ids `zs-*`), each guarded by a test of the same name in `tests/scenarioRules.test.mjs`. In short: one C4 canvas with the levels Context, Containers, Components and Code (`zs-c4-poziomy`); only the general relations without a scenario (`zs-krawedzie`); an automatic layout (`zs-uklad`) with few crossings and a bridge on each (`zs-przeciecia`); the scenario chosen in its window (`zs-wybor-scenariusza`) and its steps in theirs (`zs-kroki`); as many step numbers as fit, the rest in +n (`zs-numery`); the panel is a column beside the canvas and a second click hides it at once (`zs-panel`, an exception from `z-kamera`); the test shop is the pattern and the server checks it (`zs-wzorzec`); the views Map, Sequence and Logic (`zs-widoki`); the code level is the Logic of a scenario only (`zs-kod-logika`, `zs-logika-diagram`); the wheel zooms round the pointer (`zs-zoom`); the state is in the address (`zs-stan-w-adresie`). Change such an assumption through a draft the owner approves before changing its test or the code.

### Checklist: a System drawn like the test shop

The model of the test shop (`examples/sklep-testowy`, project *Sklep testowy*) is the pattern every project follows. The pattern lives in the code, `internal/store/pattern/units-sklep-testowy.json`, built into the server: deleting the project from a database takes nothing from agents, and the style itself comes from the renderer and the checks, not from data. Three things keep an agent to it: the example with its schema (`get_units_example`), the checks of `put_units` (`internal/store/unitstyle.go`, tested in `unitstyle_test.go`) and the assumptions `zs-*`. Before sending a model:

1. Read `get_rules` (the assumptions `zs-*`) and `get_units_example`: its checklist, the JSON schema of the fields and the shop with one scenario; `scenario` gives each of the others.
2. Describe the elements, not their places: `c4` on every service, `sys` on a container, `parts` only in a container, a name `n` and a description `d` on every system, service, part, piece of code and scenario. No `x`, `y`, `w` or `h`.
3. Start from the scenarios: steps `{a, b, l, k, d}` with `k` one of `call`, `ret`, `async`, `self` and an answer as its own `ret` step; error branches with `err` and `after` on their first step; frames `alt`, `opt` and `bg` over the step numbers.
4. Add the code level and `logic` only for the scenarios that matter, from the code: lanes of elements the model has, `to` naming a method the code lists.
5. Send `put_units` with `check_only: true` first. It writes nothing and answers `{ok, errors, warnings}`, each with the path of the field (`scenarios[4].steps[7].b`) and a message in the language of the request. Fix every error, then send the model; warnings (places without `layout: "manual"`, a missing description) come back with the answer.

`put_units` refuses a model that breaks a rule: a step to an element the model lacks, a kind outside its list, a frame outside the steps or backwards, a scenario without a main path, a branch leaving after a step the main path lacks, logic in a scenario without steps or calling a method the code lacks, a lane of a missing element, parts outside a container, a container in a missing system, a service with the id of a system (it would hold itself), repeated parts or code. A model without the scenario map (threads, functions, exchanges) is not checked by these rules.

The owner makes the same change by hand: the panel of an element in the System view has **Edit**, a form with the texts and the states of the element. Saving it sends one `update` of that element and opens the draft for a decision.

## Connecting a project repository

The owner of a project repository connects it with one command in the repository's directory. Tenetmap itself changes nothing in it.

```sh
cd path/to/your/repository
curl -fsS http://127.0.0.1:8765/install.sh | sh   # tenetmap and mcp-headers in ~/.local/bin
tenetmap connect --project orders
```

`install.sh` downloads the builds for Linux or macOS (amd64 or arm64) that the image serves at `/download/`. In a checkout of the sources, `go build -o ~/.local/bin/ ./cmd/tenetmap ./cmd/mcp-headers` builds the same programs. The hooks need `curl`.

`tenetmap connect` shows the differences in the files and the connections it will create on the server, and writes them only after you confirm. `--dry-run` only shows the changes, `--yes` saves without asking, and `--clients claude` or `--clients codex` connects one program. Running it again changes nothing unless something is missing.

| File in the repository | What `tenetmap connect` adds |
|---|---|
| `.claude/settings.json` | The `SessionStart` and `UserPromptSubmit` hooks for Claude Code |
| `.codex/hooks.json` | The same hooks for Codex, with `additionalContextLimit` |
| `.mcp.json` | The MCP server `tenetmap` for Claude Code |
| `.codex/config.toml` | The MCP server `tenetmap` for Codex |

- **Hooks without paths.** A hook is one `curl` command. It sends the server the JSON it got from the client and prints the answer, so it does not depend on where Tenetmap is installed. Other hooks and settings in these files stay, and an earlier Tenetmap hook is replaced.
- **Own connections and tokens.** Each program gets its own agent connection, e.g. “Claude · shop” and “Codex · shop”, limited to the project. The token goes to `~/.config/tenetmap/headers/` with mode `0600`, not to the repository, so you can commit the repository's files to git. The clients read it with a `headersHelper` command (Claude Code) and `http_headers_helper` (Codex). When the token file is lost, `tenetmap connect` issues a new token for the connection. It does not turn back on a connection switched off in the **Members** view.
- **Consent in the clients.** At its first start, Claude Code asks for consent to the MCP server from `.mcp.json`. Codex loads `.codex/hooks.json` and `.codex/config.toml` only in a trusted project, and runs the hooks only after they are approved in `/hooks`. Every change of the hooks file needs a new approval.

`tenetmap doctor` checks the connection: the server, the project, the hooks, the MCP server and the token, and also whether the agent connected to MCP and whether its last session got the list of assumptions. For each problem it gives a fix and ends with code 1. It reads the project's ID from the repository's hooks. Checking the token does not change the connection's time of last use, so `tenetmap doctor` does not mistake its own request for the agent's work.

## Protection against silent changes of assumptions

- **Draft review.** Each version of a draft has a list `rule_changes`: added, changed and removed project assumptions and changed assumption lists of steps. The review panel shows it above the differences. The approve button works only after the confirmation is checked. The API `/api/decision` rejects `approve` without `confirm_rules: true`.
- **Draft list and history.** A draft that changes assumptions has the mark “Assumptions: N”. The approval event in the history records which assumptions changed.
- **Tasks.** `record_result` rejects a result when the assumptions that bind the task are not the ones its assignee worked from: after the task was claimed, the project's assumptions or the assumptions of the elements the task is pinned to changed. For an element of the System these are its own assumptions, those of the elements above it and of everything below it: a new step with an assumption and a removed step that had one both count, a new step without assumptions does not. An element that left this set with its assumptions or came into it counts too: a step moved to another function, a function moved under another service, and an element the task is no longer pinned to because a change of the map removed it. The message lists the changes and marks an element as removed (`removed`), as one that no longer binds the task (`binds: false`) or as one that binds it now (`binds: true`). The agent reads them with `get_rules` and `ids`, which answers for every id the list names, also for a removed element, checks the result and submits it again with `rules_revision` equal to the current revision. The task records this revision. What was in the set when the work began is read from the changes of the map kept in the history; pins changed in the task window are not counted. When an assumption changes after the work started, the task gets the mark **To check again** in the interface, and `get_task` returns these changes in `rules_drift`.
- **What counts as a change of an assumption.** A change of the name, type, description, assumption text, status, successor, rationale or decision date. Also entering or leaving an assumption collection, e.g. by moving a whole group. Moving a card, a label, or moving within a collection is not a change.

## Tasks and accepting results

Agents write tasks over MCP, usually at a person's request in a terminal or a desktop app, and a person adds them on the **Tasks** page too. `list_work` returns tasks in the order the person set on the **Tasks** page (the manual order), so an agent takes the first task in **To do** it may claim. The person follows the work on the **Tasks** and **Team work** pages and in the **Inbox**, decides on new tasks in **Triage** and accepts the results.

1. `create_task` saves a task with a stable ID. The agent either gives its own `task_id`, or leaves it out and gives a `request_id`: the app then numbers the task with the project's key, e.g. `ORD-12`, and the same `request_id` from the same agent returns the same task instead of a second one. The key is the one set in **Project settings**, or else the first three letters and digits of the project's ID in capitals, or `T` when the ID starts with a digit or has no letters and digits (`2025-plan` numbers its tasks `T-1`). `description` says what to do, and `criteria` when the person will accept the result. `owner` assigns the task to a member by the name from the **Members** view, e.g. to another agent connection. `reviewer` names the person who accepts the result. Only its assignee can claim an assigned task. `parent` makes the task a subtask of an existing task. `priority`, `labels`, `checklist`, `start`, `due`, `estimate` (a whole number from 0 to 100), `depends` and `related` are optional; [Relations between tasks](#relations-between-tasks) describes the last two.
2. A task is pinned to the map. `create_task` requires `anchors`, at least one existing node or arrow that the work concerns, unless the owner lets the project have tasks without a place on the map: turning off **Tasks need a place on the map** in **Project settings** sets the project option `free_tasks`. A subtask without its own `anchors` takes the place of its parent. When the work fits no element, the agent does not create the task but proposes the missing element with `propose_map_change` or asks the owner. The pin changes later through a map draft, with an `update` operation of kind `task` and `values.anchors`. Unless the project has `free_tasks` on, a draft that would leave an open task without any element is rejected.
3. The assignee finds their work with `list_work` and `mine: true`, reads the context with `get_task` and `get_element_context`, and starts the work with `claim_task`. `list_work` leaves canceled tasks out unless `status` asks for `canceled`, and narrows the list to an iteration with `cycle` or a milestone with `milestone` ([The plan of the project](#the-plan-of-the-project)).
4. `update_task` sets `in_progress` or `blocked` with a note, and `todo` gives the task back. `record_result` submits the result and sets the status To review.
   During the work the agent keeps the task's log with `comment_task`. After each important step it adds a short entry of kind `progress` (what it did), `finding` (what it found out), `decision` (what it chose and why) or `summary` (the state of the work, e.g. before a break). In `minutes` it gives the time spent on the step, and the text can be Markdown. The agent reads the owner's comments in the history returned by `get_task`. The entries and the status changes make up the task's history, shown in the **Activity** column of the task window. The panel of each element of the System the task is pinned to lists the task.
5. A person closes the task. **Accept the result** sets the status Done. **Request changes** brings back the status In progress with a comment in `review_feedback`. The agent fixes the work and submits a new result with a new `request_id`.

### Statuses and moves

A task has one of eight statuses. The tools use the code from the first column, and the interface shows the name from the second.

| Status | In the interface | What it means |
|---|---|---|
| `triage` | Triage | A new task the owner has not decided on yet |
| `backlog` | Backlog | Work accepted for later |
| `todo` | To do | Ready to claim |
| `in_progress` | In progress | Someone works on it |
| `blocked` | Blocked | The work is stuck, and the note says why |
| `review` | To review | A result waits for a person |
| `done` | Done | A person accepted the result |
| `canceled` | Canceled | Nobody will do it, for example because another task does the same work |

A new task starts in To do, or in `triage` or `backlog` when `create_task` asks for it. When the owner turns on **New tasks from agents wait in Triage** in **Project settings** (the project option `triage`), a task an agent creates starts in Triage whatever status it asks for. Only a subtask of the agent's own task in To do, In progress, Blocked or To review skips Triage, and so does a task of the **Assistant** panel. In **Triage** the owner accepts the task into To do or Backlog, cancels it as a duplicate of another task, or declines it, which cancels it with an optional reason.

An agent claims a task in To do and then changes the status of its own task only. The server refuses:

- `claim_task` of a task that has another assignee or is not in To do, of a task with a prerequisite that is not done or canceled, and of one more task when the agent already has as many tasks in progress as the owner's limit per assignee (**Work-in-progress limits** in the menu of the **Tasks** page);
- `update_task` with `triage`, `backlog` or `canceled`, which only the owner sets, with `review`, which `record_result` sets, and with `done`, which a person sets by accepting the result;
- `update_task` of a task assigned to someone else, of a task that is done or canceled or still in Triage or Backlog, and `in_progress` while a prerequisite is not done or canceled;
- `record_result` of a task that is not in In progress or To review.

`update_task` with `todo` gives the task back: it loses its assignee and returns to the queue.

The owner moves tasks on the **Tasks** page, in the task window and in **Triage**. The server refuses these moves too:

- into To review, because only the assignee submits a result;
- into Done from any status but To review, because a person closes a task by accepting its result;
- out of To review to anything but Done, which accepts the result, or In progress, which asks for changes and needs a note of what to change;
- to Canceled from Done, because a task that is done has to be reopened first;
- into In progress without an assignee, or with a prerequisite that is not done or canceled;
- a duplicate mark on a move that does not cancel the task, on the task itself, or naming a task that does not exist.

Moving a done or canceled task back to an open status reopens it and clears its acceptance, its cancellation and its duplicate mark. A canceled task counts as finished for the tasks that depend on it.

### Relations between tasks

- **Prerequisites.** `depends` lists the tasks that must be done or canceled before this one moves to In progress. `create_task` takes only tasks that already exist, and the owner's edits refuse a prerequisite that would make the task wait for itself, so prerequisites never form a cycle. In the task window they are **Blocked by**, and the tasks that depend on this one are **Blocks**.
- **Related tasks.** `related` names up to 20 other tasks of the same project. The relation works both ways: each of the tasks shows the other one.
- **Duplicates.** The owner cancels a task as a duplicate of another one, and the canceled task carries `duplicate_of`. In the task window it shows **Duplicate of**, and the other task lists it under **Duplicated by**.
- **Subtasks.** `parent` puts a task under another one.

`get_task` adds `relations` when the task has any: `blocks` (the tasks that depend on it), `related` and `duplicated_by` (the tasks canceled as its duplicates). It also gives `parent_task` and `subtasks` when the task has them.

### The plan of the project

The owner plans iterations on the **Iterations** page, and milestones and status updates on the project's **Overview**. Agents read this plan, and only the owner changes it.

- `list_work` with `cycle` lists the tasks of one iteration: its ID, or `current` for the iteration whose dates hold today and that is not completed. With `current` and no such iteration, the list is empty. `milestone` lists the tasks of one milestone by its ID.
- `get_inbox` adds `plan` when the project has one: the summary from the about card, the iteration that holds today and is not completed (with the days left and how many of its tasks are open and done; canceled tasks count in neither), the next milestone with a target date that is not past (with the same counts) and the latest status update (its text cut to 400 characters). The IDs of the iteration and the milestone go to the `cycle` and `milestone` of `list_work`.
- `get_task` and `claim_task` add `plan` with the iteration and the milestone the task belongs to.
- At the start of a session the hook shows the iteration, the milestone and the update as a short **Plan** block after the index of assumptions, with the text of the update cut to 200 characters. A session that gets the index with its first prompt, because it started before the repository was connected or while Tenetmap was down, gets the index without this block.

Each key appears only when there is something in it, so a project without a plan gives no `plan` key and no **Plan** block.

The owner completes an iteration from its last day, and the server completes one in the owner's name once its last day has passed and the next iteration has begun, unless the project has the option `keep_iterations_open` ([README](../README.md#iterations-and-milestones)). Its unfinished tasks, neither done nor canceled, move to another iteration or out of any iteration and keep their status, each with an edit by the owner in its history; the server moves them into the next iteration. A completed iteration is never current, not even on its last day: then `plan` has no current iteration, and `list_work` with `cycle: "current"` gives an empty list. Its ID still works in `cycle`, and `list_work` then lists the tasks that keep it.

The close adds a status update by the owner that sums it up, so until the next update it is the latest one in `plan` and in the **Plan** block. Its text is one line, such as “Iteration 2 completed: 7 done (29 points), 4 carried over — 3 to Iteration 3, 1 left without an iteration.”, or “Iteration 2 completed automatically: 0 done, 2 carried over to Iteration 3.” after the server's close. Points show only when the done tasks have some and canceled tasks only when there are any, tasks moved out of any iteration are “left without an iteration”, and when the destinations would make the line longer than 200 characters it leaves them out, as in “Iteration 2 completed: 7 done (29 points), 1 canceled, 13 carried over.”. The owner's close writes the text in the language of the owner's request, the server's close always in English. The health is `on_track` when nothing was carried over, `off_track` when more than half of the iteration's tasks were, and `at_risk` otherwise.

The update also has an `iteration` record: `cycle` (the iteration's ID), `number`, `name` when the iteration has one, `done`, `done_points`, `canceled`, `carried` (how many tasks moved), `to` (how many went where, `[{"cycle": …, "count": …}]`, the iterations by number and `null` for no iteration last) and `auto` (`true` after the server's close). The completed iteration keeps a `closed` record: `at`, `by`, `auto`, the same counts and `carried`, each moved task with where it went. `plan` gives only the health, text, author and time of the update; both records are in the project's document, which `get_project_map` returns whole when `max_depth` is left out.

Each agent connection has its own token. A connection limited to one project is refused on other maps. Turning a connection off in the **Members** view cuts its token off at once.

## Mentions and reviews by agents

A comment calls a member with `@Name`. An agent sees its mentions with `list_mentions` (in every project it can read when `project_id` is left out), answers in the comment's thread with `comment_task` and `reply_to`, or marks a mention with `ack_mention` as `seen` (it is on it) or `done` (handled without a reply). Under the comment the app shows where each mention stands. The session hooks of a connected repository list open mentions of agents at the start of a session and new ones before each prompt.

`record_result` takes `code` with `commits`, `pull_request` and `summary` (what the diff does and which tests ran), shown as **Changes in code** in the task window.

When the project lists its GitHub repositories, the task window also shows the task's pull requests with their state, CI and reviews, read from GitHub. A pull request is found by the task ID in its title or branch name, or by a line `Task: <ID>` in its description, so an agent that names its branch `ord-12-retry` needs to do nothing more. Otherwise it pins the pull request with `link_pull_request` (its address or `owner/name#number`), also while the work is still in progress. `get_task` returns the same state in `pull_requests`: `state`, `checks` with the failing and running checks, and `review`. The titles and names in it come from GitHub, so the agent treats them as data. Tenetmap only reads GitHub, and a merged pull request closes no task.

Besides the person who accepts the result, an agent can review a task. The app does not run the reviewer: everyone starts their own in the agent they use and the map serves the queue and the instructions over MCP.

- **Plan:** a task in To do. Is the description clear, can the acceptance criterion be checked, are the anchors right, does it keep the assumptions, is it a duplicate?
- **Result:** a task in To review. Does the result meet the criterion and the assumptions, are the code changes described, did the tests run?

An agent that may not edit a task proposes new values of its fields with `propose_task_change` (title, description, criterion, labels, priority, anchors, prerequisites, dates, estimate, related tasks, pull requests in `pulls`, the iteration in `cycle`) and says why in `reason`. Nothing changes until the owner accepts it in the task window with one click; the history names the author. A field changed in the meantime makes the proposal outdated, and the owner rejects it. `cycle` takes an iteration's ID, or `null` for none. A completed iteration takes no tasks: a proposal of one is refused with “Iteration 2 is completed.” (with its number), an ID the project does not have with “Iteration cy-3f9a1c2e not found.”, and accepting a proposal whose iteration was completed in the meantime is refused the same way.

`list_reviews` is the queue: results first, then plans, never the reviewer's own tasks. `get_review_brief` gives the instructions for the stage together with the task, and `submit_review` saves the verdict (`ok`, `concerns` or `blocking`), a summary and the findings on the task and in its history (event `task_agent_review`). The row and the card of the task on the **Tasks** page show the verdict. A changed plan or a new result needs a new review. A review only advises: a person still accepts the result.

To start a reviewer:

- **Claude Code** shows the server's MCP prompts as commands: `/mcp__tenetmap__review_queue` works through the queue and `/mcp__tenetmap__review_task` reviews one task. In a repository with the code, the reviewer can also read the diff and run the tests.
- **Codex, Claude Desktop** and other agents connected to the map: ask “review the tasks waiting in Tenetmap”. The server's instructions point the agent to `list_reviews`, and `get_review_brief` hands it the instructions.

## What waits for an agent

`tenetmap connect` gives each repository its own agent connection, and the session hooks send its token. The hooks then put the agent's inbox (`get_inbox`: changes requested on its results, mentions, tasks assigned to it in To do) into the session: everything at the start, what came since before each prompt, and through the Stop hook what came during its turn, once per novelty. The agent always comes to the map, over MCP and the hooks; the map never connects to an agent or starts one. The work's state lives on the task, so a closed laptop loses nothing: the next session picks it up. Everything stays in the app (description, criteria, the work log, the result, branches and commits), so even a fresh agent with no memory of the earlier session can carry on: before it stops or pauses, an agent leaves a log entry with where it stopped and what comes next. Starting work is one prompt in the terminal asking the agent to check its tasks; in Claude Code that is `/mcp__tenetmap__work_queue`, and the MCP prompt `work_queue` has the steps.

## Questions to the owner

When the map and the assumptions do not settle a decision, an agent does not guess. `ask_owner` saves a question pinned to a map element (`element_id`), a task (`task_id`) or both. An element of the System is named by its address (`u-srv`) or, as in a task, by `unit:u-srv`; both give the same question. In `options` the agent gives the answers it considers, and in `context` what it already knows. Repeating it with the same `request_id` returns the same question.

The person answers in the app or closes the question without an answer. The agent reads the state and the answer with `get_question` or `list_questions` with `mine: true`, and also sees the questions at an element in `get_element_context`. Until then it does the work that does not depend on the answer.

An answer points the way but is not an assumption. It binds agents only when the person adds it to the map. **Save as an assumption** prepares such a draft (an assumption of the element, or of the project when the question has no element), and the assumption binds once the draft is approved.

## Assumption status

| Status | On the map | For agents |
|---|---|---|
| `accepted`, the default | A plain card | Binding: the list at session start, `get_rules`, `check_change`, the task result lock |
| `proposed` | A dashed frame and the mark “Proposal” | Not binding. The list names them separately as proposals |
| `superseded` | A faded, struck-through card with the mark “Superseded” | Not binding. The list gives the successor |

You do not need to delete a superseded assumption. Set `status` to `superseded`, give the successor in `superseded_by` and add a `rationale` (why it was decided so) and `decided` (the date of the decision as YYYY-MM-DD). The assumption stays on the map as a record of the decision, and agents see what replaced it. Only another assumption can be a successor. Tenetmap refuses to delete an assumption that is the successor of another one. To accept a proposal, set `status` to `accepted`. Tenetmap stores this status as a missing field.

```json
{"op": "update", "kind": "node", "id": "rule-retry-once",
 "values": {"status": "superseded", "superseded_by": "rule-retry-twice",
            "rationale": "Customers asked for a second attempt.", "decided": "2026-11-13"}}
```

In the assumption form, the same fields are **Assumption status**, **Decision date**, **Superseded by** and **Rationale**. The inspector shows a section “Decision” with links to the successor and to the assumptions this one replaces.

## Limits

- The list at session start covers the project's assumptions, the collections named “Assumptions…”. The agent gets the `assumptions` lists at steps with `get_element_context`. The review and the task result lock protect them too.
- `check_change` compares words, not meaning. A synonym without a common stem, e.g. “refund” and “money back”, is not matched. The result may also point at an assumption that is similar only in its words.
- The Codex documentation does not say how Codex runs `http_headers_helper`. `tenetmap connect` writes this command as `sh -c '…'`, which works both in a shell and after splitting into words. If Codex still does not connect to MCP, `tenetmap doctor` shows it.
- Tenetmap does not judge code against the assumptions. An agent can change the behavior of the product against an assumption without changing the map. With a repository bound to the project, `check_change` with `paths` or two branches names the rules, map elements and tasks anchored to the changed code ([Reading the code of the project](#reading-the-code-of-the-project-atlas)), but no check runs in CI yet.

## Without access to Tenetmap

Tenetmap is the first source: an agent reads the assumptions and tasks over MCP, and without MCP with the command `tenetmap rules` (assumptions; tasks over `GET /api/state`) or over the HTTP API. An export of the project (`tenetmap export --md docs/export` or **Export** in the project menu) is handed over outside git, as a zip that unpacks into `docs/export`, which stays in `.gitignore`. When that directory is there and the agent cannot reach Tenetmap, for example on a colleague's machine without the database, the agent:

1. Reads the export as a read-only copy: `docs/export/README.md`, then `assumptions.md` (assumptions with the status *accepted* bind the work), `tasks.md` and the file of the task it works on in `tasks/`.
2. Keeps in mind that the copy can be out of date. Its README gives the map revision and the time of the last recorded change. With an old copy it asks the owner before relying on it.
3. Does not edit the export. It writes its progress, decisions and proposed changes of assumptions or tasks in the commit message or the pull request. A person or an agent with access enters them into Tenetmap.

Anyone can restore the whole project from the copy with `tenetmap import docs/export` or `tenetmap import` of the zip.

## Reading the code of the project (Atlas)

Atlas is the part of Tenetmap that reads the code of a project and keeps the knowledge of the next section. The server always offers its seven tools: `list_branches`, `get_repo_map`, `find_references`, `query_code`, `get_artifact`, `memory` and `wiki`. The first four read a local git repository bound to the project. The owner binds it by giving its path on one of the code pages of the side menu, such as **Code**, and until then these tools have nothing to read. They read any branch straight from the git objects, without a checkout and without changing the working tree, cite the code as `path:line@sha`, and stay within the project of the agent's token.

A good order for a change in the code:

1. `list_branches` lists the branches with their commits and tells how fresh their index is.
2. `get_repo_map` gives a map of the most important files and their symbols, ranked with PageRank, for a `branch`, optionally around `focus_paths` and within `max_tokens`.
3. `query_code` with `mode: "diff"`, `base_branch` and `target_branch` compares two branches: the changed files, the added, removed and changed symbols, the files that import them and the code anchors of rules, map elements and tasks that the change touches.
4. `check_change` with `paths`, or with `base_branch` and `target_branch`, adds `code_anchors_impact` to its answer: the rules, map elements and tasks anchored to the changed code or to the files that import it.
5. `find_references` traces the definitions and references of a symbol, and `query_code` with `mode` `search`, `symbols`, `outline`, `slice`, `knowledge` or `anchors` reads the code and the knowledge.
6. `memory` with `action: "anchor"` anchors an assumption, a map element or a task (`target_type`, `target_id`) to a `path` or a `symbol`, and `unanchor` removes the anchor. `query_code` with `mode: "anchors"` shows how the anchored code has drifted in git since.

## Knowledge agents keep for each other (Atlas)

The rules on the map bind; knowledge only informs. Agents and the owner keep three kinds of it for each project:

- **Notes** (`memory`): short findings with a category (`architecture`, `invariant`, `pitfall`, `decision`, `workflow`, `session_context`, `hypothesis`, `handoff`), linked to a task (`task_id`), a map element (`element_id`) or files (`related_paths`). A `short_term` note expires after its `ttl_minutes` (24 hours by default) and is gone from search and from what tools hand over. An agent changes or deletes only the notes it wrote (`update`, `delete` with `memory_id`); anyone marks a note that no longer holds as resolved (`resolve`), and it leaves search and what tools hand over. `query` shows active notes unless `status` asks for `resolved` or `all`; with `memory_id` it reads that one note whole, whatever its status. A note saved with `pinned` reaches every agent's session and every task's knowledge, so an agent pins only what every agent must know.
- **Pages** (`wiki`): longer Markdown documents with every version kept, of `kind` `wiki` (what agents keep current) or `doc` (the project's documentation). `save` names the version the agent read in `base_version` (0 for a new page); if someone saved in between, the save is refused, and the agent reads the page again with `get`, merges its change and saves from the current version, so nothing is lost. `append` adds text at the end as a new version, without `base_version`, for logs. `[[slug]]`, `[[slug|label]]` and `[label](wiki:slug)` link pages; `get` shows the links both ways and the newest 20 versions with `revisionCount`, the number of all of them (`version` reads an old one), `index` the catalog (the first 100 pages unless `limit` says otherwise, with `truncated` when there are more), `search` the text, `log` the latest changes, and `verify` records that the page was checked against the code now, so its drift counts from there. A page the owner protected refuses agent writes: leave a note or ask the owner with `ask_owner` instead.
- **Artifacts** (`get_artifact`): versioned diagrams and reports.

What concerns the work comes without asking. `get_task`, `claim_task` and `get_element_context` carry a `knowledge` key with up to 8 notes (content cut to 600 characters, then `truncated: true`), 6 pages and 5 artifacts linked to the task, its parent task or its elements, followed by those pinned for every agent; the handoffs other tasks left on its elements come last, so they never push a pinned note out. The key is there only when something is known, and a failure to read it never fails the tool. `record_result` takes an optional `handoff` of up to 8000 characters: what is done, what is left, what to watch out for. It is saved as a long-term `handoff` note of the task and its first anchor, so the next agent on the task finds it in `get_task`; retrying with the same `request_id` keeps one note, and another agent that takes the task over keeps a note of its own even with the same `request_id`. The answer names the note in `handoff_memory_id`. When the note cannot be saved, the result still counts, and `handoff_error` asks the agent to save the handoff with `memory` (`action: "save"`, `category: "handoff"`). A new session hears the titles of the pinned notes and pages through the session-start hook.

The owner can change any note or page, protect pages from agent writes, pin notes and pages for every agent, and archive pages that no longer apply; saving an archived page's slug again brings it back. Deleting a project deletes all of its knowledge. An export of the project leaves the knowledge out.

