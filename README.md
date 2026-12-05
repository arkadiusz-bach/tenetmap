# Tenetmap

English · [Polski](README.pl.md)

Tenetmap is a shared map of a project that people and coding agents both stick to. The map holds the plan, the binding assumptions and the decisions. Agents read the rules from it over MCP and session hooks and propose changes as drafts. A person reviews the differences and approves a chosen version. The first start creates a sample order process with tasks pinned to its nodes and arrows.

![The main map of the sample order process](docs/images/map-overview.webp)

*The sample order process after two agents worked on it over MCP. The steps are grouped into three areas, each step has its actors and its owner, and small marks show the work of people and agents.*

Tenetmap 0.x runs locally for one person, in Docker or from the sources.

[docs/decisions.md](docs/decisions.md) describes the current scope and the decisions about the interface. [docs/agents.md](docs/agents.md) explains how agents get the assumptions from the map and how Tenetmap protects them from silent changes. The [roadmap](docs/roadmap.md) lists what is still missing.

## Run it in Docker

From the project directory, start the app with Docker Compose v2. The first build pulls the Node.js and Python images and the frontend libraries. The container runs the Python server, SQLite, the React Flow interface and the MCP endpoint. The local demo works offline.

```sh
docker compose up --build -d --wait
docker compose ps
```

Open the [project map](http://127.0.0.1:8765/). You can edit diagrams, prepare drafts in the assistant panel and approve changes. The local app has no login, so do not expose it on a network. [SECURITY.md](SECURITY.md) describes the threat model.

Port 8765 is published only on the host's loopback interface. [/healthz](http://127.0.0.1:8765/healthz) shows whether the service is ready, and `docker compose logs tenetmap` shows its logs. `docker compose down` stops the app, and the next `docker compose up -d` opens the same database with the same keys from the `tenetmap_data` volume.

## Your first change of the map

1. On the map “Order system”, choose the arrow **Declined**. In the **Assistant** panel, choose the agent **Local demo** and type “Add a payment retry after the first decline”.
2. Open the draft. Choose the changed arrow in the list, expand the differences of its fields and check the new condition. Open the plain address of the map in a second tab to see the approved flow at the same time.
3. Approve the version shown, reject it or send feedback to its author. After the approval the second tab refreshes within a few seconds. The history of the project records the author, the reviewer, the time and the set of changes.
4. Choose **New project**, type a name and the steps, e.g. “Intake → Verification → Completion”. Once you accept the draft, the project appears in the navigation.

![A draft in review](docs/images/draft-review.webp)

*A draft that Claude sent over MCP. The new step and arrows are green, and the changed card is orange. The draft changes the assumptions of a step, so its approval needs a confirmation.*

To delete a project, open it and click **⋯** next to its name above the map. Choose **Delete the project…**, type the exact name of the project in the confirmation and click **Delete the project**. After you delete the last project, **New project** creates another one.

## Editing by hand in one draft

Dragging over a card pans the map. To move a card or change its content, click the pencil **Turn on editing** above the diagram. Clicking the pencil again goes back to browsing and keeps the draft.

In editing mode, choose to add a node, type its name and click **Add to the draft**. The default **Note** can stand alone on the map, e.g. for an idea that concerns several areas of the project. You can later change its type, add a description or connect it to another element with an arrow.

One draft covers the main map and its subdiagrams. You can add a parent, enter its new subdiagram, add two nodes and connect them with an arrow. **Undo** reverts the last edit. The browser keeps the working changes in the current tab, also after a reload.

Choose **Review the changes** to save the proposal on the server and see the whole set of differences. In the review you can choose **Continue editing** or **Approve version N**. The approval publishes the whole set as one revision of the map.

When a proposal moves several cards, a small dot marks the cards whose position alone changed. Choose a row in the review panel to see the card's previous place, an arrow to the new one and the coordinates. Clicking the background hides the trace. With a single move the trace shows right away. **Replay the move** repeats the animation. With reduced motion turned on, the marks stay static.

The project's assumptions are on the map and in its hierarchy. To reuse an existing note, open the assumption collection and choose **Link an existing node**. The rule then shows in the collection and keeps its place on the map.

Over MCP, an agent can send a single `add` operation of kind `node`. For a note set `values.type` to `note`, and for a project rule set it to `assumption` with `parent: null`. Several such operations and later connections can go into one proposal.

An assumption is **Binding**, a **Proposal** or **Superseded**. Only binding ones bind agents. A proposal has a dashed frame on the map, and a superseded assumption is faded and struck through. Instead of deleting a superseded assumption, give its successor, the rationale and the date of the decision in the form. [docs/agents.md](docs/agents.md#assumption-status) has the details.

![The map of the project's assumptions](docs/images/assumptions.webp)

*The map of assumptions in the sample project: binding rules, a superseded rule kept as the history of a decision, and a proposal with a dashed frame.*

## Node details and nested maps

By default, a thin grey outline that follows their layout surrounds the cards of one folder. Point at the empty space between subgroups to see the outline of their common folder. Inside a subgroup, the deepest group under the pointer stands out. Click the label of a folder to keep its group and cards highlighted while you read the description. Clicking the empty background clears the selection.

Under each card of a folder there is a small tree. Indents show the levels, and one folder has the same label color on all cards. Clicking a name opens the folder's description in the inspector. The eye next to the zoom buttons hides or brings back the outlines. The tree, the positions of the cards and the zoom stay in place.

In the left menu, expand **Project map**. The arrow at a branch shows its groups and cards. Clicking the name of a card opens its details and centers it in the visible part of the diagram. Clicking the name of a group selects it and frames its content. After you pan the diagram by hand, click the same name again to get back to the element. A subdiagram opens in a tab. The open icon at a group shows it the same way. Click the empty background of the diagram to deselect a group. Clicking **Project map** goes back to the root of the map.

The **Task board** in the left menu shows the tasks of the whole project in columns by state. Drag cards to plan the work: the order of **To do** is the queue agents take work from, and dragging a result from **To review** to **Done** accepts it. The **+** in **To do** adds a task, the **⋯** menu of a card moves, assigns, prioritizes or deletes it, and **Edit** in the task window changes everything else. Quick filters (such as **Waiting for me**), rows by assignee, priority or map area, labels and a list view with changes to many tasks at once help with larger projects. To see the tasks pinned to one card, click the counter at its name in the tree, then choose a task to open its details. A task pinned to several cards appears at each of them and once on the board.

![The task board](docs/images/task-board.webp)

*The task board with the work of people and agents. Cards show the priority, labels, the map element and the assignee, and a task can wait for another one: here the refunds wait for the inspection checklist.*

The menu **Choose the view of folders** also turns on **Group on demand** or **Show collapsible folders**. In the first view, pointing at a name shows the extent of one folder. In the second, the arrow in the header expands or collapses the group.

The legend at the bottom explains the icons on the diagram. A square is an action, a diamond a decision, and a red octagon with a cross an end with a blockage. In the form, choose **Blocked end**. Over MCP, write this type as `blocked_end`.

![A small project, Support desk](docs/images/support-desk.webp)

*A small second project with every kind of step: a start, a decision, actions, an end and an end with a blockage.*

Click a node or an arrow to open the inspector. On a computer it opens next to the diagram, and you can enlarge it or move it to the bottom. On a phone it opens from the bottom. You can scroll the documentation while the cards, arrows and camera stay where they are. In the sample project, choose **Authorization** to see an exchange of messages. Escape closes the panel.

A project has one main map. Choose **Add a subdiagram** to create, e.g., “Assumptions” as a map of assumptions and “Payment” as a flow diagram. On the main map choose **Connect**, point at these two nodes and name the transition. In “Payment” you can add further steps or a sequence diagram. Subdiagrams open in tabs. Going back to a tab restores its position, zoom and selection.

![The subdiagram Returns in the dark theme](docs/images/returns-dark.webp)

*The flow subdiagram “Returns” in the dark theme. A decision leads to a refund or to an end with a blockage.*

In the **Tags** field you can give several values separated by commas, e.g. `payment, logic`. On the main map, **Filter by tags** shows the chosen branches and the connections between them. Assumptions also get the automatic tag “Assumptions”. **Activity of the project** shows the tasks in progress, blockages and tasks to review with their assignees and diagrams.

To build your own sequence, choose **Edit** in the node's inspector and **Add a sequence diagram**. Name the participants. For each message give the sender, the receiver and the text. The arrows at a message change its order. Click **Save in the draft**. You can review the sequence with the other changes before publishing.

Under any node you can also build a full map with its own nodes and transitions.

1. Choose a node and open its subdiagram from the inspector. Nodes with children also have a **Subdiagram** button on the card.
2. On the empty level, choose to add a node, name the first step and click **Add to the draft**. The form already has the right parent node set. Add a second step to the same draft.
3. On this level add an **Arrow**, choose its ends and approve all three changes together. Each added node can hold a further subdiagram. The breadcrumb path leads to the parent levels.

## Working with agents

The **Actors** field names the participants of a step. For example, “Pays for the order” is the name of the action, and “Customer” is a tag with a person icon. The map filter lets you choose both actors and topics, e.g. “logic”. Over MCP, use `values.actors` for participants and `values.tags` for topics.

**Local demo** works offline. It understands the payment retry example and, with an element selected, “add step …”. On a new map, separate the steps with `→`. These are deterministic examples for trying the review.

**Codex and Claude** work in the panel once you run the optional variant of the container. Either client can also run on the host and use MCP with the default variant. The section “MCP connection” describes the host configurations.

### The Codex and Claude panel in the container

In the project directory, run Compose with the additional file. It picks an image with the official Codex and Claude Code CLIs for the same service and database. Downloading the packages at the first build and later use of the models need an internet connection.

```sh
docker compose -f compose.yaml -f compose.agents.yaml up --build -d --wait
docker compose exec tenetmap codex login --device-auth
docker compose exec tenetmap claude auth login
```

Run the login command of the provider you want and follow the CLI's instructions. The **Agent access** page in the app shows whether each CLI is in the image and signed in, and walks you through the sign-in. The login data lives in a separate Compose volume, `tenetmap_agent-home`, in `/home/tenetmap` with mode `0700` for the service user. The container uses its own configuration. To check the sessions, use `docker compose exec tenetmap codex login status` or `docker compose exec tenetmap claude auth status`. Then choose the provider in the **Assistant** panel, point at a part of the diagram and type your own command.

The startup of `codex-cli 0.174.0` and `Claude Code 2.1.336` as the service user, and the availability of the login options and adapters, were checked in throwaway containers with the network off. Generating with a paid provider needs your own signed-in account.

To go back to the image with the local demo, run `docker compose up --build -d --wait`. The maps stay in the data volume and the CLI sessions in the account volume.

With **Local demo** the panel prepares drafts. With Codex or Claude it is a conversation: the assistant can use only Tenetmap's MCP tools, without a shell, so it reads the map, answers questions, creates tasks and proposes changes that wait for your approval. You follow its steps live and can stop it. When you revise a draft, the panel calls `codex exec` or `claude -p` with the command, the map, the selection and the previous draft, submits the returned operations over MCP and waits at most 90 seconds. The command and the context go to the provider on the account the CLI uses.

**An external agent** can discover the tools on its own, read the context of a chosen arrow and prepare a draft. Paste it, for example, “In the project orders, look at e-declined and propose an extra path back to choosing the payment method. Return the review link.”

The **Team work** view groups tasks by assignee. The filter **Waiting for me** gathers results to accept, agents' questions and their drafts to review, **Mine** shows the tasks assigned to you, and **Agents** the work of MCP connections. A task whose pinned assumptions changed after the work started has the mark **To check again** with a link to the draft that changed them.

The task window shows the **History and work log**: state changes, agents' entries from `comment_task` (progress, finding, decision, summary), your comments and the time spent. You write a comment in an editor with a formatting bar, and the text is saved as Markdown, which agents read too. The **Tasks** tab in the inspector shows the same timeline for all tasks of an element.

When the map does not settle a decision, an agent asks the owner with `ask_owner` instead of guessing. The question is pinned to an element of the map or to a task. It shows in the section **Questions for you** of the **Team work** view, in the **Tasks** tab of the inspector and in the task window. You choose one of the agent's suggested answers or write your own, and the agent reads it with `get_question`. **Save as an assumption** prepares a draft from the answer that adds the assumption to the element. It binds agents only after the draft is approved.

![A question from an agent in the Team work view](docs/images/team-work.webp)

*An agent asks the owner instead of guessing and reads the answer over MCP. Below, the tasks are grouped by assignee.*

Map cards show work with small marks: a task in progress by an agent or a person, a result to accept, a blockage, a question for you and an agent's draft waiting for review. A new step or arrow from a draft is not on the map yet, so the draft's mark stands at the step it connects to. Cards and arrows with a task in progress pulse, so they are easy to find on a large map. With reduced motion turned on, a still glow remains. The marks of an arrow stand at its label or halfway along it. The header of a collapsed group adds up the work of all its elements, and a task pinned to two cards of the group counts once. The buttons **Waiting for me**, **My work** and **Agents** above the map highlight the elements with such work together with their groups and dim the rest. Clicking the button again brings back the whole map.

The **Task dependencies** view draws tasks as a graph. Required tasks stand on the left, and an arrow leads to the task that waits for them. The color of the bar at a task tells whether it can be claimed, waits for other tasks, is in progress, waits for review, is blocked or is done. In `create_task` an agent names only tasks that already exist, so dependencies cannot form a cycle.

## MCP connection

Compose publishes the port on `127.0.0.1`. The endpoint `http://127.0.0.1:8765/mcp` accepts Streamable HTTP with JSON responses in two protocol versions. An MCP 2026-07-28 client, e.g. Claude Code 2.1.334, does not send `initialize`. Each of its requests gives the version, the client capabilities and the method in `_meta` and in the headers `MCP-Protocol-Version`, `Mcp-Method` and `Mcp-Name`, and `server/discover` describes the server. A header that does not match the body of the request gets a 400 response. A 2025-11-25 or older client starts with `initialize` and can use `tools/list`, `tools/call` and `ping`. The server keeps no sessions in either version. Every MCP call needs the header `Authorization: Bearer <agent-token>`. The server generates separate keys with file mode `0600`.

| Key in the container's `/data/` directory | Rights and identity |
|---|---|
| `agent.token` | The first external client, “Codex MCP” in the history |
| `agent-b.token` | The second external client, “Claude MCP” in the history |
| `panel-demo.token`, `panel-codex.token`, `panel-claude.token` | Internal authors of proposals from the panel |

The token decides the name of the MCP author. The keys `agent.token` and `agent-b.token` work from the first start, and every further agent gets its own connection in the **Members** view. A connection has a name, e.g. “Claude · Linux · shop”, a description of where the agent works, a guardian and optionally a single project outside which the agent sees no maps. The token shows once, together with the command for Claude Code and the configuration for Codex. The database keeps only its SHA-256 digest. **Turn off** cuts the token off at once, so the next call gets a 401 response. **New token** invalidates the previous one.

You talk to a connected agent in a terminal or a desktop app. For “Show the open tasks in the project Order system”, a read with `list_work` is enough. “Claim the task about the payment retry and check its conditions” leads to choosing the task, calling `claim_task` and reading the context. When the work is done, the agent submits the result with `record_result`. The result also shows in Tenetmap's task views.

Two independent agents should use separate tokens. Both may see the same free task. On `claim_task`, SQLite starts `BEGIN IMMEDIATE` before reading the task. The first successful transaction saves the assignee, the status and the history. The second agent gets a conflict. A repeated request from the assignee of a task in progress returns the existing assignment. The same rule holds for two sessions sharing a token, since they stand for one assignee.

MCP tools save map proposals and the progress of tasks, and a person makes the decisions in the browser. An agent can assign a task to another member by giving their name as `owner` in `create_task`. The assignee finds their work with `list_work` and `mine`. A submitted result waits for acceptance in the task window. There you choose **Accept the result** or **Request changes**, and the feedback goes back to the agent in `review_feedback`. Decisions are signed with the name given in the **Members** view, and until then as “Local reviewer”.

The interface's local API gives full rights to the people using this machine. For writes, the server requires the `Origin` header to match `http://<Host>`, e.g. `http://127.0.0.1:8765`. The browser sets that header for writes from the app's page. Write requests to this API must not carry an `Authorization` header. The app uses no cookies to authenticate the person.

### The test client in two terminals

In the first terminal, list the tools and read the context of an existing arrow. `demo` prepares a draft of a new diagram, revises it to version 2 and submits a separate draft change of the orders map. The printed links lead to the review of each proposal. The client uses MCP 2026-07-28 by default, and with `--protocol 2025-11-25` it starts with `initialize`.

```sh
docker compose exec -T tenetmap python scripts/mcp_client.py list
docker compose exec -T tenetmap python scripts/mcp_client.py call get_element_context '{"project_id":"orders","element_id":"e-declined"}'
docker compose exec -T tenetmap python scripts/mcp_client.py demo
```

In the second terminal, act as a second agent. On the initial data, `demo-work` claims the task `t-retry` and submits a result for review. This is a lasting change of the task's status. Resending the same result from the same process with the same `request_id` is handled once.

```sh
docker compose exec -T tenetmap python scripts/mcp_client.py --token-file /data/agent-b.token call list_work '{"project_id":"orders","status":"todo"}'
docker compose exec -T tenetmap python scripts/mcp_client.py --token-file /data/agent-b.token demo-work
```

### A project repository: `tenetmap connect`

You connect a project repository with one command in its directory. `tenetmap connect` shows the differences and, once you confirm, adds the session hooks and the MCP server for Claude Code and Codex. Each of them gets its own agent connection, limited to the project, with the token saved outside the repository. Later, `tenetmap doctor` checks whether the agents get the assumptions. [docs/agents.md](docs/agents.md#connecting-a-project-repository) has the details.

```sh
cd path/to/your/repository
python3 <(curl -fsS http://127.0.0.1:8765/tenetmap.py) connect --project orders
python3 <(curl -fsS http://127.0.0.1:8765/tenetmap.py) doctor
```

`tenetmap` speaks English, and Polish in a shell with Polish locale settings, e.g. `LANG=pl_PL.UTF-8`, or with `LANGUAGE=pl`. The files it writes in the repository are in English for everyone.

The next two sections connect the MCP server alone by hand, without hooks.

### Codex CLI

The example below registers a server named `tenetmap`. The configuration holds the name of an environment variable. In the host terminal from which you start the client, load the value from the container's volume.

```sh
export TENETMAP_CODEX_TOKEN="$(docker compose exec -T tenetmap cat /data/agent.token)"
codex mcp add tenetmap --url http://127.0.0.1:8765/mcp --bearer-token-env-var TENETMAP_CODEX_TOKEN
codex mcp list
codex
```

Next time, set `TENETMAP_CODEX_TOKEN` again and run `codex`. The syntax was checked with `codex mcp add --help`. [MCP in the Codex documentation](https://developers.openai.com/codex/mcp/)

### Claude Code

Run it in the project directory. The single quotes in `--header` store a reference to the variable in the configuration, and Claude substitutes the value from its environment when it connects. `--scope project` adds the entry to the project's `.mcp.json`, which you can review. At first use, allow this project's server in the client.

```sh
export TENETMAP_CLAUDE_TOKEN="$(docker compose exec -T tenetmap cat /data/agent-b.token)"
claude mcp add --scope project --transport http tenetmap http://127.0.0.1:8765/mcp --header 'Authorization: Bearer ${TENETMAP_CLAUDE_TOKEN}'
claude mcp list
claude
```

In further terminals, set `TENETMAP_CLAUDE_TOKEN` again. The syntax was checked with `claude mcp add --help`. [MCP configuration in the Claude Code documentation](https://code.claude.com/docs/en/mcp#environment-variable-expansion-in-mcp-json)

Instead of the variable, `.mcp.json` can read the token with a `headersHelper` command: `"headersHelper": "python3 /path/to/tenetmap/scripts/mcp_headers.py agent-b"`. The script takes the token from `TENETMAP_TOKEN`, from `.local/` of a server started from the sources, or from the running container.

## Tool contract

| Tool | What it returns or saves |
|---|---|
| `list_projects`, `get_project_map` | Approved projects and revisions, nodes, edges, tasks. `max_depth` limits the nesting depth, and level 0 is the main nodes. |
| `list_project_diagrams` | The catalog of the project's main map and subdiagrams: their IDs, types, parents and labels. |
| `get_submap` | One level of the approved map. Give `project_id`. The optional `parent_id` names the node whose direct children you want. By default you get the main level. |
| `get_rules` | The project's binding assumptions: a compact index, the full text for `ids` (assumptions or groups), search with `query`, changes and removals since `since_revision`. Proposals and superseded assumptions are listed separately in `not_binding`. `GET /api/rules?project=<id>&format=md` gives the same list as text. [docs/agents.md](docs/agents.md) describes the agents' hooks. |
| `check_change` | Binding assumptions that a described change may concern: words matching the description, assumption IDs written in it and the assumptions of the given elements. The result quotes fragments of their text. `GET /api/check?project=<id>&text=…&format=md` gives the same result as text. |
| `get_element_context` | The element, its neighbors, connections, the paths of parent nodes, assumptions with their version and pinned tasks. |
| `propose_map_change` | A versioned draft of operations, the values before and after the change, and a `review_url`. |
| `list_change_proposals`, `get_change_proposal` | Drafts, reviewer feedback and the current decisions. |
| `list_work`, `get_task`, `create_task` | Work by status or person, and with `mine` the work of this agent. One task with its anchors, history and `rules_drift`, the assumptions changed after the work started. For a project connected to GitHub also `issue`, the number and address of the task's issue. A new task with a stable ID, a required pin to map elements (`anchors`), dependencies, a description, an acceptance criterion (`criteria`), and an assignee and a reviewer named after members. |
| `claim_task`, `update_task`, `comment_task`, `record_result` | Atomic claim of a task, progress, the work log and the assignee's result. `update_task` sets `todo`, `in_progress` or `blocked`. `comment_task` adds a log entry (`progress`, `finding`, `decision` or `summary`) with optional time spent in `minutes`, and the text can be Markdown. `record_result` moves the task to review. It rejects the result when the assumptions changed after the task was claimed, and the agent retries with `rules_revision`. A person closes the task, and a request for changes goes back to the agent in `review_feedback`. |
| `ask_owner`, `get_question`, `list_questions` | A question to the owner at a map element or a task, with suggested answers (`options`) and context. The state of the question and the person's answer. `get_element_context` also returns the questions at an element. |

An example change of an existing arrow. First read the current revision with `list_projects`. In the example, the fresh map `orders` is at revision 1.

```sh
docker compose exec -T tenetmap python scripts/mcp_client.py call list_projects
docker compose exec -T tenetmap python scripts/mcp_client.py call propose_map_change - <<'JSON'
{
  "project_id": "orders",
  "base_revision": 1,
  "reason": "Clarify the reason for the refusal",
  "operations": [
    {"op":"update","kind":"edge","id":"e-declined","values":{"condition":"The operator refused the authorization"}}
  ]
}
JSON
```

A new diagram comes from the same tool. Give a free `project_id`, a `project_name`, `base_revision: 0` and `add` operations for the nodes and arrows. The `demo` command has a runnable example. An edge names its nodes with `source` and `target`. The label and coordinates can change while the ID stays the same. One `update` operation of kind `task` with `values.anchors` pins a task to several elements.

The original author submits a revision by passing `proposal_id`, `expected_version` and the full new list of operations against the base map. A concurrent edit of the project needs a new comparison. Validating references, saving the set, raising the revision and the acceptance entry in the history happen in one SQLite transaction. Loops in a project's flow are allowed. Deleting a parent node includes its remaining descendants, their transitions and task anchors. These effects show in the differences before acceptance.

### Reading a level and changing a sequence over MCP

```sh
docker compose exec -T tenetmap python scripts/mcp_client.py call get_submap '{"project_id":"orders","parent_id":"authorize"}'
```

In the response, `nodes` holds the direct children, and `child_counts` gives how many children each of them has. `breadcrumbs` gives the path from the main level. `edges` holds the transitions between the nodes of this level, and `boundary_edges` the connections that lead to other levels. To nest a map with `propose_map_change`, add nodes with `values.parent` set to the ID of the parent. The coordinates `x` and `y` are relative to that parent.

The operation below for `propose_map_change` embeds a sequence in a node. The `participants` list sets the order of the lanes. The order of `messages` is the order of the messages. `from` and `to` give the exact names of participants, also when a participant sends a message to itself.

```json
{
  "op": "update",
  "kind": "node",
  "id": "authorize",
  "values": {
    "sequence": {
      "participants": ["Shop", "Operator"],
      "messages": [
        {"from": "Shop", "to": "Operator", "label": "Authorize the payment"},
        {"from": "Operator", "to": "Shop", "label": "Return the authorization result"}
      ]
    }
  }
}
```

A sequence holds 2 to 8 participants with unique names of up to 60 characters and 1 to 40 messages of up to 160 characters. To remove a sequence, propose `values.sequence` set to `null`. The detailed text of a node goes in `values.description`, and its assumptions in `values.assumptions`.

## Syncing with GitHub

You can connect a project to a GitHub repository. From then on the app keeps an up-to-date copy of the project there by itself, and there is no sync button. In the **⋯** menu next to the project's name, choose **GitHub integration…**, give the repository as `owner/name` and paste an access token. Saving checks the token, the access to the repository and whether Issues are on, so an error shows in the form.

Create the token as a **fine-grained personal access token** for this repository only, with **Issues: Read and write** and **Contents: Read and write**. GitHub adds **Metadata: Read-only** by itself. A classic token needs the `repo` scope, or `public_repo` for a public repository. A public repository needs a separate consent in the form, because tasks, comments and the map would be visible to everyone. The app signs the commits of the map's copy with your account's noreply address from GitHub, so they do not show your e-mail.

| In the app | On GitHub |
|---|---|
| Task | An issue with the description, acceptance criterion, place on the map, dependencies, questions to the owner, the result and the requested changes |
| Task state | The label `status: to do`, `status: in progress`, `status: blocked` or `status: in review`. An accepted result closes the issue as completed |
| Project, assignee and map elements | The labels `project: …`, `owner: …` and `map: …`, up to six elements per task |
| Priority | The label `priority: urgent`, `priority: high`, `priority: medium` or `priority: low` |
| Labels of a task | Labels of the same names, in the colors of the task board. A label that the repository already has is used as it is |
| A result or a question waits for the owner | The label `waiting for you` and the issue assigned to the login given in the settings |
| Assumptions changed after the task was claimed | The label `rules changed` |
| Work log: state changes, agents' entries, questions and answers | Comments on the issue |
| Required tasks | “Blocked by” relationships. When the repository does not support them, the dependencies stay in the issue's text |
| A deleted task | The issue closed as not planned, with a comment. A task that comes back under the same ID opens it again |
| The map, assumptions and a full copy of the project | The files `ID/map.json`, `ID/rules.md` and `ID/project.json` in the `tenetmap` branch |

Labels and comments use the language chosen in the integration's settings. The table shows the English ones.

**Each field has one owner.** The app is the source of truth for the work. On GitHub it overwrites the issue's title, text and state and its own labels. It leaves the labels, assignments, milestones and comments that people add on GitHub, so you can also organize issues there with your own labels and boards. Labels of tasks have ordinary names such as `bug`, so the app takes off an issue only the ones it put there itself, and a label of the same name that you add to another issue by hand stays. The app undoes a manual change of an issue's title, text or state at the next change of that task.

**Comments from GitHub come back to the app.** A comment written on the issue by the repository's owner, a member of the organization or a collaborator goes into the task's history marked **from GitHub**, with a link to the original. Comments from other people stay on GitHub only, so that a stranger's text does not reach agents.

**Pace.** Changes from the app reach GitHub within seconds, and the app reads new comments from GitHub every half minute. It writes the files in the branch after each approved change of the map, and for changes of tasks alone at most every 15 minutes. It sends at most one change per second and 400 per hour to stay within GitHub's limits, so the first sync of a large project may finish after a pause. No network, a restart or a limit only delay the sync. After resuming, the app compares the state and sends the difference, with no duplicate issues or comments.

The state of the sync shows in the integration window and on the **GitHub** badge above the task board. A task card shows the issue's number, and the task window a link to it. A dot at the **⋯** menu means that the sync needs attention, e.g. the token expired.

**Disconnecting** removes the token and the links from the app. Issues, comments, labels and the branch stay on GitHub, because the app never deletes anything there. When you connect the same repository again, the app recognizes its issues by a hidden marker in their text and does not create them a second time. To restore a project from the copy, download `ID/project.json` from the `tenetmap` branch and run `tenetmap import project.json`.

The token is stored in the app's database. [SECURITY.md](SECURITY.md) describes the limits.

## Data, a fresh demo and keys

The database `/data/map.sqlite3` holds the approved maps, tasks, history, draft versions and decisions. The named volume belongs to the Compose project. The app's process runs as the user `tenetmap` (UID 10001). The code and the built frontend are in the image.

To open a **second, clean demo** on the same port, first stop the running service, then start another one under a separate project name. Once the new instance runs, open the usual address of the map in the browser.

```sh
docker compose stop
docker compose -p tenetmap-second up --build -d --wait
```

To go back to the first database, run `docker compose -p tenetmap-second down`, then `docker compose up -d`.

### A copy of a project: `tenetmap export` and `tenetmap import`

`tenetmap export` saves one project in a JSON file: the map with its tasks, questions and history, every draft with all its versions and review decisions, and the submitted task results. The file holds no tokens or agent connections. By default it is named `ID-rREVISION.json` and lands in the current directory.

```sh
python3 <(curl -fsS http://127.0.0.1:8765/tenetmap.py) export --project orders
python3 <(curl -fsS http://127.0.0.1:8765/tenetmap.py) import orders-r1.json --as orders-copy --name "Copy of orders"
```

`tenetmap import` adds a project from such a file and never replaces an existing project. Without `--as` it restores the project under its own ID, e.g. on a new installation or after the project was deleted. With `--as` it creates a copy under another ID whose drafts get new IDs, so the copy and the original can live in one database. `--dry-run` only checks the file. The commands use `GET /api/project/export?project=ID` and `POST /api/project/import`, which accepts a file of up to 64 MB, only with the `Origin` header of the local app.

Updating Tenetmap keeps the database. Schema migrations run at the first connection to the database. `tests/test_migrations.py` opens dumps of databases written by earlier versions (`tests/fixtures/schema-N.sql`) and checks that maps, drafts, history, task results and agent connections stay unchanged. Before adding a migration, save a dump of the current schema with `python3 tests/fixtures/make_schema_fixture.py`.

### Replacing a key

You replace the token of any connection in the **Members** view with **New token**. For a built-in agent, the server also writes the new token to its file. A connection switched off with **Turn off** comes back only with a new token from this view. Without the interface, replace the key of a built-in agent with the commands below.

The commands below revoke the current token of the first agent. They move its file to the temporary file system of a throwaway container, and the next start generates a new token. Run them in the directory of the right Compose project.

```sh
docker compose stop tenetmap
docker compose run --rm --no-deps tenetmap mv /data/agent.token /tmp/previous.token
docker compose up -d --wait
```

For the second agent, use `/data/agent-b.token`. After the rotation, load the client's variable again.

## Tests

```sh
docker compose exec -T tenetmap python -m unittest discover -s tests -v
```

CI in `.github/workflows/ci.yml` runs the Python and JS tests and builds the frontend and the image. On a fresh container it runs the MCP scenario in both protocol versions, the export and import of a project, and the approval of an agent's draft in a browser (`tests/e2e_scenario.py`). The commands that run this scenario locally are at the top of that file.

The store tests use separate temporary databases. They cover a stale map version, double acceptance, atomic operations, a concurrent claim of a task, draft revisions and keeping a task after its group is deleted.

`tests/test_github_sync.py` checks the GitHub sync against a local fake of the API (`tests/github_fake.py`), so the tests send nothing to GitHub. They cover, among others, the first sync, request limits, a lost response, a deleted issue, missing permissions, the copy in the branch and comments from GitHub. You can also run the fake by hand with `python tests/github_fake.py 8799`. The variable `TENETMAP_GITHUB_API=http://127.0.0.1:8799` points the app at it.

An earlier version of the prototype was checked on a separate instance with the official Python MCP SDK 1.30.0. Two sessions discovered the tools of that version and read the context of an arrow. The client submitted and revised a draft of a new diagram and submitted a change of an existing map. The second session saw the published diagram after the reviewer's decision. The server rejected the acceptance of a stale version and an attempt to accept with an agent's credentials. With a simultaneous claim of one task, one client won. Repeating a result with the same key recorded one event. A restart kept the approved diagram.

### A large map trial

```sh
docker compose exec tenetmap python scripts/large_map.py
```

The generator submits over MCP a proposal of a diagram with 1000 nodes and 899 arrows. Open the printed link, accept the draft and search for, e.g., `step-900`. Clicking a result expands its groups.

| Operation in headless Chromium 141 under WSL | Visible nodes / arrows | Time |
|---|---:|---:|
| Showing the collapsed map | 10 / 9 | 66 ms |
| Expanding a group | 19 / 17 | 50 ms |
| Searching and highlighting a group | – | 50 ms |
| Going to a hidden step | 38 / 34 | 50 ms |

The measurements were taken before embedded sequences and the single-subdiagram view were added. The results are medians of five local runs in a 1024 × 640 viewport. Each measurement covered the time from rendering or a click to the DOM update and two following frames, without the network. A separate trial of fully opening a link to a hidden element in a fresh session at 1280 × 800 took 283 ms.

## Changing the code and running from the sources

The interface uses React and React Flow (`@xyflow/react`). After changing the code, run `docker compose up --build -d --wait` again. The build in the image runs `npm ci` and builds `web/app.js` and `web/app.css`.

To work without a container, you need Node.js 22 with npm and Python 3.10+ with SQLite. Run it in the project directory with port 8765 free.

```sh
npm ci
npm run build
python3 server.py
```

Open the [local map](http://127.0.0.1:8765/). The test client then runs as `python3 scripts/mcp_client.py`. The MCP agent tokens and the database are created in `.local/`. `MAP_STATE_DIR` sets the directory for data and tokens, and `MAP_DB` overrides the database path. The client's options `--url` and `--token-file` point it at another instance. To use the model options in the panel, start the server from a terminal with a signed-in `codex` or `claude` on `PATH`.

## License

[MIT](LICENSE)
