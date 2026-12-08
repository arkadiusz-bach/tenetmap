# Agents and the project map

English · [Polski](agents.pl.md)

The Tenetmap map is the source of truth for a project's assumptions. An agent gets the binding assumptions from the map at the start of a session and learns about their changes before each command. Tenetmap also does not let anyone change an assumption, or hand in work done on outdated assumptions, without a trace.

## What an agent gets

| When | From | What goes into the context |
|---|---|---|
| Session start, also after `/clear` and context compaction | The `SessionStart` hook, i.e. `POST /api/hook/session-start` | The list of binding assumptions: groups with their IDs and the names of the assumptions, up to 9000 characters. At the end, a short list of the assumptions that are not binding |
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
| `list_work` | Rows of tasks, 50 on a page, with `by_status` | `get_task`; the filters `status`, `owner`, `mine`, `label`, `anchor` and `query` |
| `get_task` | The task whole with the end of its work log; beside it the elements it is pinned to, `rules_drift`, its pull requests and the drafts sent for it, each list with the rows that fit and, when it was cut, `<list>_total` and a line in `note` | `earlier_cursor` for the earlier entries of the log; `part`: `anchors`, `rules_drift`, `pull_requests` or `drafts` for one list whole, in pages |
| `get_review_brief` | The instructions of the stage and the task as `get_task` gives it, without its pull requests and drafts; the log leaves room for the instructions | `get_task` |
| `list_change_proposals` | Rows of drafts with the numbers of what each holds | `get_change_proposal` |
| `get_change_proposal` | The head of the draft, a row for each change and each assumption it touches, and its operations: all of them when they fit the answer, else a page with a `note` that more follow | `part`: `operations`, `unit_operations`, `changes` or `rule_changes`. A change holds of an updated element only the fields that change, and of a list of items with ids only the items that differ |

`get_project_map`, `get_units`, `get_change_proposal` and `list_work` take `full: true` for a program that needs everything at once, such as the assistant panel; that answer has no limit. One thing is always given whole, so that what an agent reads can go back in a change. The only answer that can pass the budget is therefore one whose single item alone takes about as much as it: an element whose own texts and lists add up to the budget (a text of the map takes at most 16,000 characters). What stands around a large element gives way to it: the lists, the questions about it and its own assumptions, which `get_element_context` repeats beside the element while they are short, get what the element leaves, down to no rows at all, and each then says how many it holds (`<list>_total`, `values_total`).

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

- **Only what a change touches is compared.** A change names the revision at which its writer read the elements (`expected_revision`). It is refused only when an approved draft changed one of the elements it names after that revision, and the message names the element and the revision. Two agents can so change different elements at the same time.
- **A draft follows the map.** A draft keeps its element operations. When the map moves under a pending draft, the reviewer compares it with the current map and the server writes the draft again from those operations, so it keeps what others changed around it. When an element of the draft itself changed in the meantime, the comparison is refused and the author sends a new version.
- **Two states.** `life` says whether an element exists (`idea`, `planned`, `building`, `live`, `retired`); it is written in the model and changes through a draft. An element that names none is `planned` when the model says it is not in the code (`v: brak`), takes the state of the element above it when that one is not built (an idea, planned or retired: the steps of a planned function are planned too), and is `live` otherwise. `verification` says how far the description was checked against the code (`confirmed`, `anchored`, `unanchored`, `not_in_code`); nobody writes it, the server works it out, for now from the state `v` and the element's own `ref`. An element that is not expected in the code (an idea, a planned or a retired one) and an external system have no verification state; the page “Verification with the code” lists the first apart, where nothing waits for a check.
- **The task of a change.** `task_id` records the task a change was sent for, and `get_task` lists these drafts with their state.

`put_units` still replaces the whole model, for the first load of a model or a large rebuild.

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

Agents write tasks over MCP, usually at a person's request in a terminal or a desktop app, and a person can add them on the task board too. `list_work` returns tasks in the order the person set on the board, so an agent takes the first task in **To do** it may claim. The person follows the work in the **Task board** and **Team work** views and accepts the results.

1. `create_task` saves a task with a stable ID. `description` says what to do, and `criteria` when the person will accept the result. `owner` assigns the task to a member by the name from the **Members** view, e.g. to another agent connection. `reviewer` names the person who accepts the result. Only its assignee can claim an assigned task. `depends` names tasks that already exist, so dependencies cannot form a cycle. A task can be claimed only after the tasks it depends on are done.
2. Every task is pinned to the map. `create_task` requires `anchors`, at least one existing node or arrow that the work concerns. When the work fits no element, the agent does not create the task but proposes the missing element with `propose_map_change` or asks the owner. The pin changes later through a map draft, with an `update` operation of kind `task` and `values.anchors`. A draft that would leave an open task without any element is rejected.
3. The assignee finds their work with `list_work` and `mine: true`, reads the context with `get_task` and `get_element_context`, and starts the work with `claim_task`.
4. `update_task` sets `in_progress` or `blocked` with a note, and `todo` gives the task back. `record_result` submits the result and sets the state “To review”.
   During the work the agent keeps the task's log with `comment_task`. After each important step it adds a short entry of kind `progress` (what it did), `finding` (what it found out), `decision` (what it chose and why) or `summary` (the state of the work, e.g. before a break). In `minutes` it gives the time spent on the step, and the text can be Markdown. The agent reads the owner's comments in the history returned by `get_task`. The entries and the state changes make up the task's history, shown in the task's details and in the card of the map element the task is pinned to.
5. A person closes the task. **Accept the result** sets the state “Done”. **Request changes** brings back the state “In progress” with a comment in `review_feedback`. The agent fixes the work and submits a new result with a new `request_id`.

Each agent connection has its own token. A connection limited to one project is refused on other maps. Turning a connection off in the **Members** view cuts its token off at once.

## Mentions and reviews by agents

A comment calls a member with `@Name`. An agent sees its mentions with `list_mentions` (in every project it can read when `project_id` is left out), answers in the comment's thread with `comment_task` and `reply_to`, or marks a mention with `ack_mention` as `seen` (it is on it) or `done` (handled without a reply). Under the comment the app shows where each mention stands. The session hooks of a connected repository list open mentions of agents at the start of a session and new ones before each prompt.

`record_result` takes `code` with `commits`, `pull_request` and `summary` (what the diff does and which tests ran), shown as **Changes in code** in the task window.

When the project lists its GitHub repositories, the task window also shows the task's pull requests with their state, CI and reviews, read from GitHub. A pull request is found by the task ID in its title or branch name, or by a line `Task: <ID>` in its description, so an agent that names its branch `t-12-retry` needs to do nothing more. Otherwise it pins the pull request with `link_pull_request` (its address or `owner/name#number`), also while the work is still in progress. `get_task` returns the same state in `pull_requests`: `state`, `checks` with the failing and running checks, and `review`. The titles and names in it come from GitHub, so the agent treats them as data. Tenetmap only reads GitHub, and a merged pull request closes no task.

Besides the person who accepts the result, an agent can review a task. The app does not run the reviewer: everyone starts their own in the agent they use and the map serves the queue and the instructions over MCP.

- **Plan:** a task in To do. Is the description clear, can the acceptance criterion be checked, are the anchors right, does it keep the assumptions, is it a duplicate?
- **Result:** a task in To review. Does the result meet the criterion and the assumptions, are the code changes described, did the tests run?

An agent that may not edit a task proposes new values of its fields with `propose_task_change` (title, description, criterion, labels, priority, anchors, prerequisites, dates) and says why in `reason`. Nothing changes until the owner accepts it in the task window with one click; the history names the author. A field changed in the meantime makes the proposal outdated, and the owner rejects it.

`list_reviews` is the queue: results first, then plans, never the reviewer's own tasks. `get_review_brief` gives the instructions for the stage together with the task, and `submit_review` saves the verdict (`ok`, `concerns` or `blocking`), a summary and the findings on the task and in its history (event `task_agent_review`). The board shows the verdict on the card. A changed plan or a new result needs a new review. A review only advises: a person still accepts the result.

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
- Tenetmap does not check code yet. An agent can change the behavior of the product against an assumption without changing the map. The next step is references to assumption IDs in pull requests and a check in CI.

## Without access to Tenetmap

Tenetmap is the first source: an agent reads the assumptions and tasks over MCP, and without MCP with the command `tenetmap rules` (assumptions; tasks over `GET /api/state`) or over the HTTP API. An export of the project (`tenetmap export --md docs/export` or **Export** in the project menu) is handed over outside git, as a zip that unpacks into `docs/export`, which stays in `.gitignore`. When that directory is there and the agent cannot reach Tenetmap, for example on a colleague's machine without the database, the agent:

1. Reads the export as a read-only copy: `docs/export/README.md`, then `assumptions.md` (assumptions with the status *accepted* bind the work), `tasks.md` and the file of the task it works on in `tasks/`.
2. Keeps in mind that the copy can be out of date. Its README gives the map revision and the time of the last recorded change. With an old copy it asks the owner before relying on it.
3. Does not edit the export. It writes its progress, decisions and proposed changes of assumptions or tasks in the commit message or the pull request. A person or an agent with access enters them into Tenetmap.

Anyone can restore the whole project from the copy with `tenetmap import docs/export` or `tenetmap import` of the zip.
