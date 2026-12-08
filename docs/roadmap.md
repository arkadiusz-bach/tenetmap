# Tenetmap roadmap

English · [Polski](roadmap.pl.md)

This roadmap describes what Tenetmap still lacks to reach its goal and the order of the work. The current decisions are in [decisions.md](decisions.md). The file changes when a stage ends or a decision changes.

## 1. Goal

Tenetmap is a tracker of projects and tasks for people and coding agents, built on one project map that both keep to. On a large project, agents lose agreements or change them silently. The map gathers the plan, the assumptions and the decisions in one place, and the tasks, iterations and milestones on top of it say who does what and when. An agent gets the binding rules and its work over MCP and hooks, together with what earlier agents learned, and a person sees at once what is binding, who works on what and what waits for their decision. Tenetmap is an open, general-purpose tool that can be integrated with other platforms.

| Tenetmap reaches its goal when | State |
|---|---|
| An agent knows the binding assumptions without reading the whole map | Works. A summary at the start of a session, hints at each command, `get_rules` and `check_change` |
| No assumption changes without a trace | Works. A separate confirmation in the review, a block on the result of a task, and the status and history of a decision with the reviewer's name |
| The map shows who works on what and what waits for a person | Works. An agent records its work over MCP. Cards and the headers of collapsed groups show tasks in progress, results to accept, blocks, questions and drafts, and the filters above the map highlight the work |
| A person accepts the result of an agent's work | Works. The agent submits the result for review, and a person ends the task with **Accept the result** or returns it with a request for changes |
| People and agents plan and track the work of a project in one place | Works. Task IDs such as `ORD-12`, eight statuses with move rules the server keeps, Triage, iterations that the owner or the server completes, each with a report, milestones and status updates, a list and a board with saved views, and the plan in `get_inbox` and the session hooks |
| An agent starts with what earlier agents learned | Works. Notes, wiki pages and artifacts come with the task in `knowledge`, a result leaves a handoff for the next agent, and the titles of pinned notes and pages reach every new session |
| A change in the code points to the assumptions and map elements it concerns | Partly. With a local repository bound, code anchors tie paths and symbols to assumptions, map elements and tasks, and `check_change` and `query_code` name the ones a change of the code touches. The versioned path patterns of `.tenetmap/bindings.yml` and a check in CI wait for stage D |
| A newcomer runs Tenetmap and connects their repository without help from the author | Partly. `tenetmap connect` connects a repository with one command, and the documentation is in English with a Polish translation. Releases and a published image are missing |

## 2. What works

- **The map.** One main map with subdiagrams nested to any depth, tabs, a hierarchy, groups, tags and actors. Three views, light and dark themes, search, tag filters and links to elements.
- **Changes of the map.** One draft covers many subdiagrams. The review shows the differences on the map and in a list. A person approves a specific version, asks for changes or rejects the draft.
- **MCP.** Streamable HTTP at `/mcp` in protocol versions 2025-11-25 and 2026-07-28: reading the map and the context of an element, tasks (`create_task`, `claim_task`, `update_task`, `record_result`, and `list_work` by iteration and milestone), the plan of a project in `get_inbox`, questions to the owner (`ask_owner`), proposed changes, and the seven tools of Atlas for the code and the knowledge. An agent's token cannot approve a change.
- **Assumptions.** The map is the source of truth. Agents get the assumptions through `get_rules`, `check_change` and the hooks of Claude Code and Codex. A change of an assumption needs a separate confirmation, and the result of a task is rejected when the assumptions changed during the work. An assumption is **Binding**, a **Proposal** or **Superseded**, with a successor, a rationale and a date. Details: [agents.md](agents.md).
- **Tasks and projects.** Task IDs `KEY-n` from the project's key, eight statuses with move rules the server keeps for people and agents, Triage for the new tasks of agents as a project option, prerequisites, related tasks, duplicates and sub-tasks, and tasks without a place on the map as a project option. A person works on the **Tasks** page (a list or a board with view tabs, saved views, filters, display options and changes to many tasks at once), in the task window (properties, relations and a readable history), in **Triage**, the **Inbox** and **My tasks**. A project has an overview with an about card, status updates with a health, milestones and iterations with a burn-up, and **Projects** lists every project in a table with a timeline. An iteration is completed by the owner, or by the server once the next one has begun: its unfinished tasks move on, a status update sums the close up, and its report shows the numbers, the burndown and the velocity.
- **Navigation.** A side menu with the pages of the project, a command menu that also acts on a task, G and a letter to go to a page, single keys on the **Tasks** page and in **Triage**, and `?` with every key.
- **Knowledge.** Notes, wiki pages with every version and artifacts that agents and people keep for each project. An agent gets the ones about its task with the task, leaves a handoff with its result, and hears the titles of the pinned ones at the start of a session. With a local repository bound, agents read the code of any branch, anchor assumptions, map elements and tasks to it, and see which of them a change of the code touches.
- **Team work.** Members with separate agent tokens, results accepted by a person, agents' questions to the owner, work marks on cards and in collapsed groups, work filters above the map, the **Team work** view and a graph of task dependencies.
- **The assistant panel.** The local demo prepares drafts. With the `agents` image, Claude or Codex work in a conversation with only the Tenetmap MCP tools. The panel shows their progress live and can stop them, and their map changes wait for approval. The **Agent access** page signs the programs in.
- **Connecting a repository.** `tenetmap connect` prepares the hooks and the MCP server for Claude Code and Codex, and `tenetmap doctor` checks the connection.
- **A copy of a project.** `tenetmap export` and `tenetmap import` move a project in a JSON file, without tokens and without its knowledge.
- **Running.** Docker Compose, SQLite with numbered schema migrations, Go and JS tests, CI on GitHub Actions, and a large map generator with measurements in the README.

## 3. What is missing

| Gap | Effect | Stage |
|---|---|---|
| The `assumptions` lists at steps and the collections of assumptions are two separate models | The assumptions of steps do not reach the summary at the start of a session | B |
| The inspector has only the **Details** and **Tasks** tabs | The history of an element and the linked code are not visible | B, D |
| A project cannot define its own node types | The planned extension from [decisions.md](decisions.md) waits | B |
| Revising a draft of Claude or Codex sends the whole map to the program in one request, with a 90-second limit and no progress | Revising drafts does not suit a large map | C |
| Code anchors, kept in Tenetmap one path or symbol at a time, are the only link between the code and the map: the repository holds no versioned path patterns (`.tenetmap/bindings.yml`), and no check runs in CI | Tenetmap does not see on its own whether the code keeps to the assumptions | D |
| No releases, published image, changelog or guide for contributors | A newcomer has to build Tenetmap from the sources | E |
| Five screenshots in the README (draft-review, assumptions, returns-dark, team-work and support-desk) show the interface from before the side menu and the **Tasks** page | A newcomer sees an older layout than the one that opens in those sections | E |
| A copy of a project from `tenetmap export` leaves out its notes, wiki pages and artifacts | A project moved to another computer loses its knowledge | F |
| Every save of a wiki page stores the whole page, and old versions are never removed | The knowledge database grows with each save of a page that changes often | F |
| A session that gets the index of assumptions with its first prompt, because it started before the repository was connected or while Tenetmap was down, gets neither the plan nor the pinned knowledge | Such a session learns them only when it calls the tools | F |

## 4. How the work is run

- The map stays the source of truth for assumptions. Decisions about the Tenetmap app itself go to [decisions.md](decisions.md).
- Each stage ends with tests and its acceptance list checked in a browser.
- A change of the data schema comes with a migration and a test on a copy of an older database.
- Tenetmap does not change the repositories of projects without their owner's consent. It prepares the files and shows the difference.
- The prototype uses React, Go and SQLite, and runs in Linux containers (no Windows support). The target database is PostgreSQL in a separate Docker Compose container with its own persistent volume.

## 5. Stage A: work visible on the map

Done. Members with separate tokens, tasks over MCP pinned to the map, results accepted by a person, the revision of the assumptions at a task, progress on the map, work filters, task dependencies and questions to the owner work. The acceptance list was checked in a browser with two MCP clients with separate tokens, in `internal/team` and `tests/workMarks.test.mjs`, and in a test of two processes sharing one SQLite database.

## 6. Stage B: one model of assumptions and decisions

1. **One model of assumptions.** Every collection of assumptions has its own kind, and Tenetmap no longer recognizes one by a name such as “Assumptions” or “Project assumptions”. Every assumption has an ID, a status and a history, also an assumption written today as an item of a step's `assumptions` list. Tenetmap prepares the migration as a draft for review, so the owner sees every change. After the migration, the summary at the start of a session covers all binding assumptions.
2. **A full record of decisions.** An assumption can have the fields **Considered options** and **Consequences** next to the rationale, the date and the successor. Such an entry matches an architecture decision record (ADR) without a separate kind of document.
3. **The history of an element.** A **History** tab in the inspector shows who changed the element, when and in which draft, with the values before and after the change.
4. **Changes of assumptions visible to people.** After a change of the assumptions is approved, a bar above the map says what changed in revision N and leads to the difference. Today only agents get such a warning, through the hook.
5. **An overview of the map.** A view of the areas of the map with the number of tasks by status, open questions and drafts, and with the recently changed assumptions. The **Overview** of a project from stage F shows the plan and the progress of the work, not the areas of the map.
6. **Custom node types.** A project defines types with an icon and a color. The legend and the form use this list, and MCP makes it available. This is the planned extension from [decisions.md](decisions.md).

**Acceptance of stage B**

- [ ] After the migration, `get_rules` returns every binding assumption, also those written before at steps. The number of assumptions before and after the migration is the same.
- [ ] I replace an assumption with a new one, with options and consequences. The inspector shows both assumptions, and the history of the element shows who approved the change and when.
- [ ] I add the type “Screen” with its own icon. The legend shows it, and an agent creates such a node over MCP.

## 7. Stage C: agents in daily work

1. **The panel on a large map.** The conversation with Claude or Codex already reads the map over MCP, shows progress live and can be stopped. Revising a draft of Claude or Codex still sends the whole map in one request. It should go through the same conversation, with the chosen scope, the neighboring elements and the assumptions from `check_change`. The user sees which assumptions reached the agent.
2. **Codex and Claude without searching the documentation.** Done. When a provider is unavailable, the panel leads to the **Agent access** page, which explains the `agents` image, the sign-in and the command.
3. **Connecting a repository with one command.** Done. `tenetmap connect --project ID`, run in a repository, creates or completes `.claude/settings.json`, `.codex/hooks.json`, `.mcp.json` and `.codex/config.toml`. It first shows the difference and writes the files only after consent. Claude Code and Codex get separate agent connections with tokens kept outside the repository. The hooks send a request to the server, so they do not depend on where Tenetmap is installed. `tenetmap doctor` checks the server, the hooks, the MCP server and the token, and whether the agent connected to MCP and whether its session got the summary of assumptions. Details: [agents.md](agents.md#connecting-a-project-repository).
4. **The current MCP protocol.** Done. The server supports version 2026-07-28 (stateless requests without `initialize`, `server/discover`, the headers `MCP-Protocol-Version`, `Mcp-Method` and `Mcp-Name` checked against the body of the request, and the hints `ttlMs` and `cacheScope`) next to version 2025-11-25 with `initialize`. `mcp-client` speaks both versions (`--protocol`). Claude Code 2.1.334 connects in version 2026-07-28. A trial with Codex is still to be done.
5. **Matching by meaning, optional.** `check_change` compares words, so it does not join synonyms such as “refund” and “money back”. An optional local embedding model would improve the matching. It stays off by default, so that Tenetmap works offline and without extra dependencies.

### Agents in a terminal and on a desktop

An external agent connects to the Tenetmap MCP server as a client. The entry point is the user's conversation with the agent. For “show the open tasks”, a read is enough. For “take the task about the payment retry”, the agent picks the matching entry, claims it and reports the result when it is done. Another client can later read the same task by its ID. The map is for following the work and reviewing the changes.

**Acceptance of stage C**

- [ ] In a terminal, I ask an agent to write down a task. In a desktop app, I ask a second agent to find and claim the task. After the result is reported, I can read it in both clients and in the task views of Tenetmap.
- [ ] On a large map, e.g. one from `mcp-client large-map`, the panel with Claude changes one step. I see the progress and can stop the work. The agent got only the scope and the matching assumptions.
- [ ] In a new repository, I run `tenetmap connect`, approve the difference and start Claude Code and Codex. Both get the summary of assumptions at the start of a session. Claude Code 2.1.334 was checked in a test repository: it got the summary at the start, the hook before a command worked, and MCP accepted the token from `headersHelper`. Without accepted trust in the folder, Claude Code does not run `headersHelper`, which `tenetmap doctor` detects. The trial with Codex is still to be done.
- [x] An MCP client in version 2025-11-25 and a client in version 2026-07-28 pass the same scenario with `mcp-client`. Checked by the contract tests in `contract/` and in CI by `tests/e2e` in both versions and with Claude Code 2.1.334, which connected in version 2026-07-28 without `initialize`.

## 8. Stage D: code and GitHub

Deferred. The owner of the project chooses when.

**Tasks are not copied to GitHub.** A mirror of tasks as issues, with the map as files in a branch, was built ahead of the order and then removed: tasks live only in the app, so the work has one source of truth ([decisions.md](decisions.md)). GitHub joins through pull requests, which is point 3 below. Its first part is built.

1. **Links between the code and the map.** A `.tenetmap/bindings.yml` file in the code repository assigns path patterns to the IDs of elements and assumptions. The file has a version, and the result of an analysis gives the rule that matched.
2. **A local analysis.** `tenetmap impact --base main` points to the elements and assumptions touched by a diff. It takes renamed files into account and lists the files without a rule. The MCP tool `get_change_impact` and the filter **Impact of this change** use the same module.
3. **GitHub.** Built for the local app: Tenetmap reads the pull requests of a project's repositories and shows their state, CI, reviews and commits at the tasks, with the tool `link_pull_request` and a mark on the row or card of the task on the **Tasks** page ([README](../README.md#pull-requests-from-github-at-tasks)). The local app has no public address, so it asks GitHub on a schedule with a read-only token instead of receiving webhooks. Still to come: entries in the task history when a pull request is linked, merged or gets a request for changes, the same news in the agent's inbox, and for the hosted team mode a GitHub App with webhooks, a verified signature and deduplication by `X-GitHub-Delivery`.
4. **A check in CI.** A GitHub action adds a comment to a PR with the assumptions the change concerns. At first it only informs. Later it can require a reference to the ID of an assumption in the description of the PR.
5. **Adapters.** A common interface for other platforms, e.g. GitLab, Jira and Azure DevOps.

**Acceptance of stage D**

- [ ] **Pull request.** I link an existing PR. I see its state, the authors of the reviews, when changes were requested, the later revision and whether it was merged or closed. Checked with a stand-in for GitHub in `internal/pulls`; the trial on a real repository with reviews is still to be done. In the team mode with webhooks: two identical deliveries give one event, and a late delivery does not roll back the current state.
- [ ] **Code impact.** I change one file of a sample policy. I see the direct hits, a report linked indirectly and an agent working on another affected branch. I also check a renamed file, a file without a rule and a new revision of the PR. For an equivalent diff and the same version of the rules, the CLI, MCP and the interface agree on the hits.

## 9. Stage E: an open source release

Done:

- **License.** MIT in `LICENSE` and in the `license` field of `package.json`. The dependencies are compatible: the JS packages use the MIT, ISC, BSD-3-Clause and Apache-2.0 licenses (Mermaid, loaded only for a diagram, also brings `robust-predicates` under the Unlicense, DOMPurify under MPL-2.0 or Apache-2.0, used unchanged; `elkjs`, its ELK layout under EPL-2.0 or GPL-3.0-or-later, is left out of the build by the owner's decision of 2026-12-07 because of that license, so Mermaid draws with its own dagre layout), and the server and commands in Go use the standard library plus the SQLite driver `modernc.org/sqlite` and its dependencies, under BSD-3-Clause and MIT licenses (listed in `go.mod`). The license notices of the frontend libraries are in the `.LEGAL.txt` files next to the scripts in `web/assets/`.
- **Language.** The code is written in English, and the Polish translation is in `locales/pl.json`, shared by the server, `tenetmap` and the interface (`internal/i18n`, `src/i18n.mjs`). The server answers in the language of the request: from the language switch, and without it in the language of the browser. `tenetmap` speaks the language of the shell. `internal/i18n/catalog_test.go` checks that the catalog translates exactly the marked texts and keeps their fields. The documentation is in English with a Polish version next to each file.
- **Data and migrations.** SQLite has numbered schema migrations. `internal/upgrade` opens dumps of databases written by the code of schemas 1–6 (`internal/upgrade/testdata/schema-N.sql`) and checks that maps, drafts, history, results of tasks and agent connections survive the update unchanged. A dump of the current schema is made before each new migration (`UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture`). `tenetmap export` and `tenetmap import` move a project in a JSON file, without tokens and without the notes, wiki pages and artifacts of Atlas. An import never replaces an existing project, and with `--as` it creates a copy with new IDs of the drafts.
- **CI.** `.github/workflows/ci.yml` runs the Go and JS tests on GitHub Actions and builds the programs, the frontend and the image. On a fresh container it runs the MCP scenario in both protocol versions and an export and an import of a project (`go run ./tests/e2e`), and the approval of an agent's draft in a browser (`tests/e2e/browser.mjs`). Dependabot watches the JS dependencies, the base images and the actions.
- **Security.** [SECURITY.md](../SECURITY.md) describes the threat model: who has which access, the safeguards (the loopback interface, the `Host` and `Origin` headers, MCP tokens stored as hashes, decisions only for a person) and their limits. The interface has no sign-in, so it must not be exposed on a network. An agent with a shell on the same computer can set these headers and pose as the owner, so agents' commands should run in a sandbox without network access. A team mode needs sign-in and TLS.

To do:

1. **Releases.** A Docker image in the GitHub Container Registry for amd64 and arm64, versions by semver, `CHANGELOG.md` and release notes. A start with one command, `docker compose up -d`, with a persistent data volume. The `tenetmap` and `mcp-headers` commands as Go executables for Linux and macOS (amd64, arm64) in the release, next to the builds the image serves at `/download/` and installs with `curl -fsS http://127.0.0.1:8765/install.sh | sh`; `tenetmap impact` comes with stage D.
2. **Documentation for newcomers.** The README explains what Tenetmap is for and shows screenshots of the current interface, a start in three commands and the connection of Claude Code and Codex. Separate documents describe the architecture, the data model and the MCP contract. Next to them, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, issue templates and this roadmap.
3. **The demo.** The fictional order process with a declined payment from `internal/store/demo.json` already has tasks in To do, In progress, Blocked, To review and Done. It gets tasks in Triage, Backlog and Canceled, an iteration and a milestone, binding assumptions, members and a pending draft. A second example can be Tenetmap's own map with its assumptions and this roadmap. The generator `mcp-client large-map` is for performance trials.

**Acceptance of stage E**

- [ ] A person who does not know Polish runs Tenetmap on a clean computer with one command from the README, opens the demo and connects Claude Code or Codex to their own repository.
- [ ] The repository and the image contain no tokens, private maps or data from `.local/`.
- [ ] CI passes on a fresh fork. The CI steps already pass locally on an image built from the repository.
- [ ] An update from version 0.1.0 to the next one keeps maps, drafts and history. The databases of schemas 1–6 are already checked this way (`internal/upgrade`). A dump of the 0.1.0 database comes with the release.

## 10. Stage F: projects, tasks and knowledge

Done. Tenetmap became a tracker of projects and tasks with the map underneath, and agents got knowledge they keep for each other.

1. **Tasks.** IDs `KEY-n` from the project's key, eight statuses with move rules the server keeps for the interface and for MCP, Triage for the new tasks of agents and tasks without a place on the map (`free_tasks`) as project options, prerequisites, related tasks, duplicates, sub-tasks, an estimate and a history told in words.
2. **Planning.** Iterations with a burn-up, milestones, the about card and status updates with a health on the **Overview** of a project, and **Projects** as a table with a timeline. An iteration is completed by the owner from its last day, in a dialog where the owner chooses where each unfinished task goes, or by the server once the next iteration has begun unless the owner switches off **Close ended iterations automatically** (`keep_iterations_open`): its unfinished tasks move on with an edit in their history, a status update sums the close up, and the completed iteration stays as it was and takes no more tasks. Its report gives the numbers, the burndown and the velocity, live until the close and final from then on. Agents get the plan in `get_inbox`, `get_task`, `claim_task` and the session hooks, `list_work` lists the tasks of an iteration or a milestone, and `propose_task_change` proposes the iteration of a task.
3. **Navigation.** A side menu with the pages of the project, **Inbox** and **My tasks** across projects, a command menu that also acts on a task, G and a letter to go to a page, and `?` with every key.
4. **The Tasks page and the task window.** A list and a board with view tabs, saved views kept on the server, filters, display options, changes to many tasks at once, with **Undo** for edits and deletions, and a trash that keeps deleted tasks for 30 days. The task window changes the properties in place, shows the relations and tells the history in words, and in **Triage** the owner decides on new tasks, also with the keyboard.
5. **Knowledge.** Notes with categories and scopes, wiki pages and project documentation with every version, artifacts, the `knowledge` key of `get_task`, `claim_task` and `get_element_context`, handoffs from `record_result`, and the titles of pinned notes and pages at the start of a session. **Wiki**, **Memory** and **Artifacts** show it to people, and **Repository docs**, **Code**, **Code graphs** and **Change log** read a bound repository.
6. **Loading.** Mermaid diagrams and the file icons of the code tree load on demand from `web/chunks/`, which the server serves with long-lived caching.

The work was checked with Go and JS tests and in a browser as each page was built. What is still open is in the rows of stage F in [What is missing](#3-what-is-missing).

## 11. Order and size

| Step | Scope | Size | Notes |
|---|---|---|---|
| 1 | Stage A: work visible on the map | Large | Done |
| 2 | Stage F: projects, tasks and knowledge | Very large | Done. A copy of the knowledge in an export, pruning old versions of wiki pages and the plan for a session that starts late remain |
| 3 | Stage C: the panel, `tenetmap connect`, MCP | Medium | Connecting a repository and the MCP protocol are done. The panel on a large map and the trial with Codex remain |
| 4 | Stage E: preparing release 0.1.0 | Large | The license, the language, migrations, CI and security are done. Releases, documentation for newcomers and the demo remain |
| 5 | Stage B: one model of assumptions and decisions | Medium | Can go into release 0.2 |
| 6 | Stage D: code and GitHub | Very large | Pull requests at tasks come first. The rest after the owner's decision |

The sizes are relative. The proposed first release, 0.1.0, covers what works today, with stages A and F, and finishes stages C and E. The main value of Tenetmap, agents that keep to the assumptions and a person who directs their work, works without GitHub. Versions 0.x run locally for one person. A team server with sign-in comes after the first users.

### Migration from SQLite to PostgreSQL

The date of the migration stays open. Before the app is switched, a copy of the existing database is moved and checked for complete maps, drafts, tasks, assignees and history. On PostgreSQL, the test of two independent agents claiming the same task at the same time is repeated. Exactly one transaction must save the assignee, the status and the history entry, and the second agent must get a conflict.

## 12. Risks

- **Changes in Claude Code and Codex.** The format of hooks and of the MCP configuration changes. The hooks stay thin, and `tenetmap doctor` and CI check them on the current versions.
- **Matching by words.** `check_change` does not join synonyms. An agent still reads whole groups of assumptions through `get_rules`, and matching by meaning is an option from stage C.
- **Large maps and many people.** A project is stored as one JSON document. With thousands of elements this slows down saving and makes simultaneous work of many people harder. A team mode needs separate tables and a migration.
- **The trust model.** The interface trusts anyone with access to the local port. The README and [SECURITY.md](../SECURITY.md) say clearly that it must not be exposed on a network without sign-in.
- **Maintenance after the release.** Issues and questions will take time. Issue templates, a clearly described scope and tasks marked for newcomers will help.
- **Changes of the MCP protocol.** Version 2026-07-28 changes the transport. Support for two versions and compatibility tests limit this risk.
