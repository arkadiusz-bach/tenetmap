# Tenetmap

English · [Polski](README.pl.md)

Tenetmap tracks the projects and tasks of people and coding agents on a shared map of each project. People plan the work in projects, iterations and milestones and follow it in a list or on a board. Agents create, claim and finish tasks over MCP and session hooks, and a person accepts their results. Under the tasks lies the map, which holds the plan, the binding assumptions and the decisions: agents read the rules from it and propose changes as drafts, and a person reviews the differences and approves a chosen version. Agents also keep notes, wiki pages and artifacts for whoever works on the project next. The first start creates a sample order process with tasks pinned to its nodes and arrows.

![The main map of the sample order process](docs/images/map-overview.webp)

*The sample order process while people and agents work on it. Each step shows who works on it (Anna, Marek, Codex or Claude), how many of its tasks are done and a progress bar; small marks show results to accept and the work of agents, and the steps an agent works on now glow. The buttons **Waiting for me**, **My work** and **Agents** over the map pick out the steps with results waiting for you, with your own tasks or with the tasks of agents.*

Tenetmap 0.x runs locally for one person, in Docker or from the sources.

[docs/decisions.md](docs/decisions.md) describes the current scope and the decisions about the product and the interface. [docs/agents.md](docs/agents.md) explains how agents get the assumptions from the map, work on tasks and keep knowledge for each other, and how Tenetmap protects the assumptions from silent changes. The [roadmap](docs/roadmap.md) lists what is still missing.

## Run it in Docker

From the project directory, start the app with Docker Compose v2. The first build pulls the Node.js, Go and Debian images, the Go modules and the frontend libraries. The container runs the Go server, SQLite, the React Flow interface and the MCP endpoint. The local demo works offline.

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
4. Choose **New project** in the project menu and type a name. A project without a model of services opens on its start page with three cards: its assumptions (add the first one), the task board, and the command that connects an agent over MCP, with a copy button. Once an agent writes the first service, the System is the start of the project.

![A draft in review](docs/images/draft-review.webp)

*A draft that Claude sent over MCP. The new step and arrows are green, and the changed card is orange. The draft changes the assumptions of a step, so its approval needs a confirmation.*

To delete a project, open it and click **⋯** next to its name above the map. Choose **Delete the project…**, type the exact name of the project in the confirmation and click **Delete the project**. After you delete the last project, **New project** creates another one.

## Tasks and projects in the interface

A person plans and follows the work on the pages of the side menu and in the task window. The table [Keyboard](#keyboard) at the end of this section lists every key.

### The side menu

At the top of the side menu, the project switcher changes the current project, **Search…** opens the command menu and the button next to it starts a new task. **Inbox** and **My tasks** follow, then three groups that fold with a click on their name: **Workspace** with **Projects**; the current project under its own name, with **Overview**, **Tasks**, **Triage**, **Iterations**, **Team work** and **Dependencies**; and **Knowledge** with **Wiki**, **Repository docs**, **Memory**, **Artifacts**, **Code**, **Code graphs** and **Change log**. Between the project and **Knowledge** stands the menu of the System, the model of the project by services: under **System**, the System map of a project described in the scenario model (C4 from the context to the code, with the scenarios on it), or for another project the tree of the System from the overview of services down to the steps of each function and **Relations**; under **Knowledge and changes**, **Assumptions**, **Verification with the code**, **Proposals** and **History**. **Triage** shows while its option is on in the project or tasks wait in it. At the foot are **Members**, **Agent access**, **Project settings**, the **MCP server** button and your user menu.

### Inbox and My tasks

**Inbox** gathers what waits for your decision, in this project or in all of them: drafts of the map, results to accept, proposed changes of tasks, questions from agents and new tasks in Triage. Most decisions are taken in place: you accept a result, accept or reject a proposed change, answer a question, and accept a new task into **To do** or decline it with an optional reason. **Open the item** shows a draft in **Proposals** of the System, and **Open Triage** shows a new task in **Triage**. Any other item opens its page, **Team work** for a question and **Tasks** for the rest, and the window of its task when it has one.

**My tasks** lists your tasks from every project, grouped by project, in two tabs: **Assigned to me**, the open ones unless you turn on **Show closed tasks**, and **Created by me**. A row opens the task window in its project.

### Projects and the overview of a project

**Projects** is a table of every project with its status, the health of its latest update, its lead, target date, progress, open tasks and what waits for you in it, sorted by name, target date or progress. Under it a timeline shows the projects that have a start and a target date, with the milestones of the open project, the next milestone of each other project and a line for today. A row opens the project's **Overview**.

The **Overview** holds the about card, edited in place: a summary in one line, the status of the project (**Backlog**, **Planned**, **In progress**, **Paused**, **Completed** or **Canceled**), the lead, the start and target dates, an icon and a colour, and a description in Markdown. Below it are the progress of the work with links to the matching tasks, the current iteration, the milestones and the status updates. An update has a health, **On track**, **At risk** or **Off track**, and a text, and agents read the latest one. Completing an iteration adds an update that sums it up ([Iterations and milestones](#iterations-and-milestones)). A project with nothing planned yet shows three steps in place of the iteration and the milestones: describe it, add a milestone and plan an iteration.

### The Tasks page

![The board of the Tasks page with the columns To do, In progress, Blocked and To review](docs/images/task-board.webp)

*The tab **Active** as a board. A card shows its priority, ID, title, labels, due date, estimate, iteration, milestone, sub-tasks and assignee, a robot for an agent; **Waits for you** marks a result to accept.*

**Tasks** shows the tasks of the project as a list grouped by status or as a board of columns. The tabs **Active** (To do, In progress, Blocked and To review), **Backlog** and **All** come first, then the project's saved views. The **+** after the tabs saves what the page shows as a new view, and the menu of an open view renames it, updates it with the current settings, drops your changes or deletes it. Saved views are kept on the server with the project, so every browser shows the same ones. The tab, the filters and the display you have open are remembered in this browser, per project.

**Filter** narrows the tasks by status, assignee, priority, label, iteration, milestone, creator, map element or due date, and by the quick filters **Waiting for me**, **Mine**, **Agents** and **Unassigned**. A task passes a filter when it has any of the values chosen in it, and it shows when it passes every filter. The filters in force stand as chips under the bar. **Display** sets the layout, the grouping (status, assignee, priority, iteration, milestone, map area, label or none), the order (manual, priority, due date, last change, creation or estimate), whether sub-tasks nest under their parent and empty groups show, and the properties a row or a card shows.

On the board, a card moves by dragging: to another column, up or down in the manual order, or into another lane, which gives it the lane's assignee, priority, iteration or milestone; the lane of a completed iteration only groups. While a card is dragged, the columns that would refuse it look refused, and a card dropped there says why. Dragging a result from **To review** to **Done** accepts it, and the manual order of **To do** is the queue agents take work from. The **+** of a group or a column opens a short form for a new task: a title, in which `#label`, `@person` and `!high` set the labels, the assignee and the priority, then the status it starts in (Triage, Backlog or To do), the map element, the assignee and the priority. Enter adds the task and keeps the form open for the next one.

You select tasks with `x`, with the check box of a row, or with a click on a card while you hold Shift, Ctrl or Cmd. A bar then changes the status, assignee, priority, labels, estimate or iteration of all of them at once, or deletes them. When some of them changed in the meantime, the message says how many the change reached and which task was left as it is. After a change of a field, a move of one task or a deletion, a short message can take it back with **Undo**; a status change of several tasks at once has none. **Undo** takes back only what the change did, and leaves a task that changed again since, with a message that says so. An **Undo** of a change or a move that would put a task back into a completed iteration is refused, and the app shows the server's message, such as “Iteration 2 is completed.”; the **Undo** of a deletion brings the task back as the **Trash** does ([Iterations and milestones](#iterations-and-milestones)). The menu of the page holds the work-in-progress limits and, once a task is deleted, the **Trash**, which keeps deleted tasks for 30 days.

With the focus on a row or a card, `j` and `k` or the arrows go to the next or previous task, `Enter` opens it, `s`, `a`, `p`, `l`, `e` and `i` open the menu of its status, assignee, priority, labels, estimate or iteration, and `.` the menu of all its actions.

### The task window

![The window of a task over the Tasks page, with its properties and its activity](docs/images/task-window.webp)

*The window of a task an agent is assigned: its status and ID, the title, the properties with their menus, the description, sub-tasks and checklist, and the **Activity** column with the history of its changes and the box for a comment.*

A task opens in a window over the page you are on, and the address names it with `?task=`. At the top are its status, its ID (a click copies it) and **Edit**, which opens the whole form; the title, the description and the acceptance criterion also change in place. The status menu offers only the moves the server allows. A result in **To review** goes to **Done** when you accept it, or back to **In progress** with a request for changes. **Canceled** opens a short form with an optional reason and an optional task that this one duplicates. A closed task says who accepted or canceled it, and **Reopen** brings it back.

Under the title stand the properties, each with its own menu: the assignee, priority, due date, estimate, iteration, milestone, the person who accepts the result, the labels and the map elements. Then come the sub-tasks, the checklist, **What the next agent will get** (the notes, wiki pages and artifacts an agent receives with this task, and a form for a note to the next one) and the relations: **Blocked by** lists the prerequisites, **Blocks** the tasks that wait for this one, **Related** the tasks linked both ways (added and removed here), and **Duplicate of** and **Duplicated by** the duplicates. The **Activity** column has three tabs, **All**, **Comments** and **History**. The history tells every change in words, such as “To do → In progress” or a field with its old and new value. A comment mentions a member with `@` and can answer another comment in its thread.

The command menu acts on a task too. Opened over the task window, or with the row or card of a task focused, it starts with a section for that task: **Change status…**, **Assign to…**, **Assign to me**, **Change priority…**, **Move to iteration…**, **Copy task ID**, **Copy link to the task** and, from a row, **Open the task**. A choice that ends with `…` opens its own list in the menu, and Backspace in the empty field goes back.

### Triage

**Triage** lists the new tasks that wait for your decision, the oldest first, with the selected one beside the list. **Accept** moves it to **To do**, and its menu offers **Backlog** too. **Mark as duplicate** cancels it as the duplicate of a task you pick, and **Decline** cancels it with an optional reason. Before you decide, you can set its assignee and priority there. `j` and `k` move through the list, `1` accepts, `2` opens the choice of the task it duplicates, `3` opens the form to decline it and `Enter` opens the task window. A task lands in Triage when someone creates it there. With the option **New tasks from agents wait in Triage** in **Project settings**, every task an agent creates waits here, except a subtask of the agent's own task in To do, In progress, Blocked or To review and a task of the **Assistant** panel.

### Iterations and milestones

An iteration is a time box of the work with a number, an optional name and its dates. **Iterations** lists the current iteration, the upcoming ones and the past ones, each with its dates, the days left or to its start, the progress of its tasks in tasks and points and, once it has begun, a small burn-up. Under the current iteration its tasks are listed by status. An iteration whose last day has passed says “Ended” with that day until it is completed. A completed one says instead how and when it was completed, such as “Completed automatically Dec 14” after the server's close or “Completed Dec 13 by” and the name of whoever completed it, and its progress and burn-up stop at the close. Iterations never overlap, and a number is never given again, also after its iteration is deleted.

A milestone is a goal with a name, an optional target date and a short description. The **Overview** lists the milestones by date with the progress of their tasks and marks the next one. A task joins an iteration or a milestone in its window, or when you drag it into the lane of one on a board grouped by iteration or milestone, and an iteration also with `i` or the bar on the **Tasks** page and with **Move to iteration…** in the command menu. Deleting an iteration or a milestone takes it off its tasks. People plan iterations and milestones, and agents read them ([docs/agents.md](docs/agents.md#the-plan-of-the-project)).

An iteration is completed from its last day on, with **Complete iteration** beside it on **Iterations**. The dialog counts the tasks done, the points done out of all, when its tasks have estimates, and the unfinished tasks, those neither **Done** nor **Canceled**. Under “Move the unfinished tasks to” it offers the next iteration, the earliest one that is not completed and starts after this one ends, then **No iteration** and the other iterations that are not completed, with the next iteration chosen, or **No iteration** when there is none. It lists the unfinished tasks, each with a destination of its own, which follows the one for all until it is changed. The server refuses before the last day of its own calendar, for example with “Iteration 2 can be completed from its last day, 2026-12-13.”, and the dialog shows its message. A close moves the unfinished tasks without changing their status, and each move is an edit of the task's iteration by the owner, told in its history as “carried over from Iteration 2 to Iteration 3” or “left without an iteration when Iteration 2 was completed”.

The iteration keeps what the close found: when and by whom it was completed, whether the server did it, how many of its tasks were done, with their points, how many were canceled and where each unfinished task went. A status update by the owner sums the close up in one line, such as “Iteration 2 completed: 7 done (29 points), 4 carried over — 3 to Iteration 3, 1 left without an iteration.”, with the health **On track** when nothing was carried over, **Off track** when more than half of the iteration's tasks were and **At risk** otherwise. The **Overview** writes that line in the reader's language, with **Open the report** under it while the project has the iteration. While it is the latest update, agents get it with the plan ([docs/agents.md](docs/agents.md#the-plan-of-the-project)).

A script completes an iteration with `POST /api/project/meta` of the interface's local API, sent with the app's `Origin` header ([MCP connection](#mcp-connection)), and a body such as `{"project_id": "orders", "action": "cycle_complete", "cycle_id": "<its ID>"}`: without `to` the unfinished tasks go where the dialog would send them, `to` sends them to an iteration by its ID or with `null` out of any iteration, and `moves` sends single tasks elsewhere, for example `{"ORD-12": null}`.

The server completes an ended iteration, one whose last day has passed, by itself once the next iteration has begun, and carries its unfinished tasks into that one. It looks when it starts and then every ten minutes, by its own calendar day, and takes the oldest ended iteration first, so the tasks of several ended iterations move on step by step. Its summary says that the iteration was completed automatically, and the text agents read is in English. An ended iteration without a next one stays open until the owner completes it. Switching off **Close ended iterations automatically** in **Project settings** stops the server from completing iterations.

A completed iteration stays as it was at the close. A change of it is refused with “A completed iteration cannot be changed.”, no task can be given it (“Iteration 2 is completed.”), and it is never the current iteration, not even on its last day: neither agents nor the **Overview** take it as current, and **Iterations** lists it under **Past**. It can still be deleted. The iteration menus of the task window, the **Tasks** page and the command menu leave completed iterations out, except the one a task is in, which shows as the current value and cannot be chosen. A task restored from the **Trash** comes back without its iteration when that iteration was completed in the meantime, unless the task is done or canceled, and its history records that change.

The report of an iteration opens from its title once it is completed, from **Report** beside an iteration that has begun and is not completed, and from **Open the report** on the **Overview**. It takes the place of the list on **Iterations**; its address, such as `/?project=orders&page=cycles&report=cy-3f9a1c2e`, opens it again, and **Back to iterations** or Escape returns to the list. Its header gives the dates and the same line as the list. The numbers are **Planned**, the tasks in the iteration on its first day, **Added** and **Taken out**, the tasks that joined or left it later, **Tasks done** with their points and **Canceled**, then for a completed iteration **Carried over**, counted by where the tasks went, such as “3 to Iteration 3”, or for an open one **Remaining**. The report of a completed iteration shows it as it was at the close: the numbers of tasks done and canceled and the tasks carried over are those the close recorded, and the days come from the history up to the close, so later edits and moves of its tasks change neither. An open iteration's report is a live preview, with the note “The report is final once the iteration is completed.” above its numbers.

**Burndown** draws what was left to do day by day, in points, or in tasks when nothing has an estimate, beside the ideal line from what was planned on the first day to nothing on the last, with a dot on each day a task joined the iteration, and **Show the numbers** gives the same days as a table. **Velocity** shows the points done by the last three completed iterations that began no later than this one, or their tasks when none of them did points, and their average, such as “12 points per iteration on average”. Under them the report lists the tasks done, carried over, each with where it went, added and removed.

### Knowledge

**Wiki** holds the project's pages in Markdown, written by people and agents. The tree of the pages is on the left, and the page in the middle, with its outline and the links to it and from it. Every save keeps a whole version: the history shows what each version changed, and **Restore this version** brings an old one back. A page links to another with `[[slug]]`, and a link to a page that does not exist yet offers to create it. The menu of a page pins it for every agent, protects it from agents so that only you change it, or archives it. When the code changed after a page was checked against it, the page says by how many commits, and **Verify** marks it as checked again.

**Memory** lists the notes agents and people keep for each other: pinned notes, handoffs, other notes and resolved ones, with filters by status, category, scope and text. A note is added, edited, pinned, resolved or deleted in place. The task window and the panel of an element in the System show the notes, pages and artifacts of that task or element, with a form for a new note. **Artifacts** shows the diagrams, reports and pages agents publish with `get_artifact`, and the graphs saved from **Code graphs**.

**Repository docs**, **Code**, **Code graphs** and **Change log** read a local git repository bound to the project, without changing it. Until a repository is bound, they ask for its path.

### Project settings

**Project settings** holds the options of the project's tasks: the key of the task IDs, with the ID the next new task gets, **Tasks need a place on the map**, **New tasks from agents wait in Triage** and **Close ended iterations automatically** ([Iterations and milestones](#iterations-and-milestones)). A key has 1 to 7 capital letters or digits and starts with a letter. A project without a key numbers its tasks with the first three letters and digits of its ID, for example `ORD-1` in the project `orders`, or with `T` when its ID starts with a digit or has no letters and digits, so `2025-plan` numbers them `T-1`. Below are the name, the identifier and the version of the map, the GitHub repositories of the project with the token that reads them ([Pull requests from GitHub at tasks](#pull-requests-from-github-at-tasks)) and **Delete the project…**.

### Keyboard

Single keys and the sequences with G act while the focus is not in a text field or an open menu. The chords with Ctrl or Cmd act in text fields too, except `Ctrl+K` or `Cmd+K` in the Markdown editor, in the formatted text or the source, where it adds a link. While a window is open over the page, the other keys do nothing, but `Ctrl+K` or `Cmd+K` still opens the command menu over the task window. `?` lists every key, with the keys of the Tasks page and of Triage under their own headings.

| Keys | Where | What they do |
|---|---|---|
| `Ctrl+K` or `Cmd+K` | Any page and the task window | Open the command menu |
| `Ctrl+Shift+K` or `Cmd+Shift+K` | Any page | Search the code and the knowledge |
| `Ctrl+\` or `Cmd+\` | Any page | Collapse the side menu to icons or expand it |
| `c` | Any page | Start a new task: the Tasks page opens with the form |
| `?` | Any page | Show the keyboard shortcuts |
| `g`, then a letter within a second | Any page | Go to a page: `i` Inbox, `y` My tasks, `p` Projects, `o` Overview, `b` Tasks, `t` Triage, `c` Iterations, `m` System, `r` Proposals and `h` History in the System, `w` Wiki, `d` Repository docs, `e` Memory, `a` Artifacts |
| `\` | System | Show or hide the panel |
| `Escape` | System | Close the panel, then go one level up |
| `n` | Tasks | Start a new task |
| `/` | Tasks | Search the tasks |
| `j`, `k`, `↓`, `↑` | Tasks | Next or previous task |
| `←`, `→` | Tasks, on the board | The task in the column to the left or right |
| `Enter` | Tasks | Open the focused task |
| `x` | Tasks | Select the focused task |
| `Shift+↑`, `Shift+↓` | Tasks | Extend the selection up or down |
| `s`, `a`, `p`, `l`, `e`, `i` | Tasks | Change the status, assignee, priority, labels, estimate or iteration |
| `.` | Tasks | Open the menu of the focused task |
| `Shift+←`, `Shift+→` | Tasks | Move the task to the status of the column to the left or right |
| `Alt+↑`, `Alt+↓` | Tasks, in the manual order | Move the task up or down |
| `v` | Tasks | Switch between the list and the board |
| `Escape` | Tasks | Clear the selection |
| `j`, `k` | Triage | Next or previous task |
| `1` | Triage | Accept the task into To do |
| `2` | Triage | Choose the task it duplicates |
| `3` | Triage | Decline the task, with an optional reason |
| `Enter` | Triage | Open the selected task |
| `↑`, `↓`, `Home`, `End` | Command menu | Choose a command |
| `Enter` | Command menu | Run the chosen command |
| `Backspace` | Command menu, in the empty field | Go back to the previous list |
| `Escape` | Command menu | Close the menu |

## Editing by hand in one draft

Dragging over a card pans the map. To move a card or change its content, click the pencil **Turn on editing** above the diagram. Clicking the pencil again goes back to browsing and keeps the draft.

In editing mode, choose to add a node, type its name and click **Add to the draft**. The default **Note** can stand alone on the map, e.g. for an idea that concerns several areas of the project. You can later change its type, add a description or connect it to another element with an arrow.

One draft covers the main map and its subdiagrams. You can add a parent, enter its new subdiagram, add two nodes and connect them with an arrow. **Undo** reverts the last edit. The browser keeps the working changes in the current tab, also after a reload.

Choose **Review the changes** to save the proposal on the server and see the whole set of differences. In the review you can choose **Continue editing** or **Approve version N**. The approval publishes the whole set as one revision of the map.

When a proposal moves several cards, a small dot marks the cards whose position alone changed. Choose a row in the review panel to see the card's previous place, an arrow to the new one and the coordinates. Clicking the background hides the trace. With a single move the trace shows right away. **Replay the move** repeats the animation. With reduced motion turned on, the marks stay static.

The project's assumptions are on the map, in its hierarchy and under **Assumptions** in the System. To reuse an existing note, open the assumption collection and choose **Link an existing node**. The rule then shows in the collection and keeps its place on the map.

Over MCP, an agent can send a single `add` operation of kind `node`. For a note set `values.type` to `note`, and for a project rule set it to `assumption` with `parent: null`. Several such operations and later connections can go into one proposal.

An assumption is **Binding**, a **Proposal** or **Superseded**. Only binding ones bind agents. A proposal has a dashed frame on the map, and a superseded assumption is faded and struck through. Instead of deleting a superseded assumption, give its successor, the rationale and the date of the decision in the form. [docs/agents.md](docs/agents.md#assumption-status) has the details.

![The map of the project's assumptions](docs/images/assumptions.webp)

*The map of assumptions in the sample project: binding rules, a superseded rule kept as the history of a decision, and a proposal with a dashed frame.*

## Node details and nested maps

A group is a frame in the color of the group around everything that belongs to it. The title of the group sits on the top edge of the frame and shows the progress of its tasks (done out of all), the marks of the work inside and an arrow that collapses the group into one card. A collapsed group keeps the same summary on its card. Double-click a group to expand or collapse it, and double-click a card with a subdiagram to open it. The two buttons next to the zoom collapse or expand all groups at once and fit the map again. A large map opens with its groups collapsed, as an overview of its areas.

The map shows as much as fits at the current zoom. Close up, a card has its type, title, assignee, tags and the progress of its tasks. Halfway, only the titles stay, in a larger font. From afar, the map is a map of areas. Cards become blocks in the color of their type. The name of each group stands in the middle of its frame, in type that fits the frame without breaking a word, with the count of done tasks and the marks of the work inside. A collapsed group and a diagram become blocks with their names in the same type. One line joins each pair of areas that any arrow joins, and it keeps its distance from the frames. A collapsed group, a diagram and a card with a subdiagram keep a control that goes inside at every zoom: it stands in place of the icon halfway and beside the name from afar.

A collapsed group lists the elements inside it that arrows reach, one row each, and every arrow ends at the row of its own element. Arrows keep from crossing each other, and where two still cross, one jumps over the other. An arrow has the color of the area it starts in, arrows that leave an element on the same side run as one line until they part, and an arrow keeps out of the frames of open groups that hold neither of its ends. Point at an arrow, a card or a row to highlight its arrows and dim the rest.

On a level with groups, the map lays out its areas itself: areas joined by arrows stand next to each other, with the arrows going right and down, and the elements of a group that holds no other groups, diagrams or assumptions stand in rows along their arrows. Those cards cannot be dragged. A level without groups, such as a new map, and the inside of a diagram or an assumption collection keep the places you give the cards, and you can drag them while editing.

Click the title of a group to keep its frame and cards highlighted while you read the description. Clicking the empty background clears the selection.

A project described in the scenario model opens its map under **System**; an address of the older view (`#overview`, `#u-…`, `#f-…`, `#w-…`, `?page=scenario-map`) opens the map at the service or scenario it named. In a project not yet described that way, the tree of the System stands under **System**: the services with their threads, functions and steps, then the flows. The arrow at a branch opens it, and clicking a name opens that element in the System. The tree opens the branches above the element on the page and keeps its row in view. **System** at its root goes back to the overview of services. A click with Ctrl or Cmd, or with the middle button, opens the element in a new tab.

The tasks of the whole project are on the **Tasks** page ([Tasks and projects in the interface](#tasks-and-projects-in-the-interface)). A row of the tree shows how many tasks are pinned to its element and below it, or the marks of their work. To see them, open the element: the panel of the System lists its tasks, and **Pin a task** adds one. Choose a task there to open its window. A task pinned to several elements appears at each of them and once on the **Tasks** page.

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

**Where an agent reads the project.** An agent takes the assumptions and tasks from Tenetmap: over MCP, and without MCP with the command `tenetmap rules` (the index of assumptions, `tenetmap rules ID…` or `--ids` for the whole text, `--query`, `--since`) with `tenetmap task` for the tasks (`list`, `show`, `create`, `comment`, `update`), or over the HTTP API (`GET /api/rules`, `GET /api/state`). When it cannot reach Tenetmap and the repository has a local export in `docs/export` (handed over as a zip, kept out of git), it reads that as a read-only copy, which may be out of date: its README gives the map revision and the time of the last change. The agent then writes its progress and proposed changes in the commit message or the pull request, so they reach Tenetmap later. [docs/agents.md](docs/agents.md#without-access-to-tenetmap) has the details.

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

The **Activity** column of the task window holds the history and the work log: status changes, agents' entries from `comment_task` (progress, finding, decision, summary), your comments and the time spent. You write a comment in an editor with a formatting bar, and the text is saved as Markdown, which agents read too. The **Tasks** tab in the inspector shows the same timeline for all tasks of an element.

When the map does not settle a decision, an agent asks the owner with `ask_owner` instead of guessing. The question is pinned to an element of the map or to a task. It shows in the section **Questions for you** of the **Team work** view, in the **Tasks** tab of the inspector and in the task window. You choose one of the agent's suggested answers or write your own, and the agent reads it with `get_question`. **Save as an assumption** prepares a draft from the answer that adds the assumption to the element, or to the assumptions of the project when the question has no element (for example one pinned only to a task). It binds agents only after the draft is approved.

![A question from an agent in the Team work view](docs/images/team-work.webp)

*An agent asks the owner instead of guessing and reads the answer over MCP. Below, the tasks are grouped by assignee.*

Map cards show work with small marks: a task in progress by an agent or a person, a result to accept, a blockage, a question for you and an agent's draft waiting for review. A new step or arrow from a draft is not on the map yet, so the draft's mark stands at the step it connects to. Cards and arrows with a task in progress pulse, so they are easy to find on a large map. With reduced motion turned on, a still glow remains. The marks of an arrow stand at its label or halfway along it. The header of a collapsed group adds up the work of all its elements, and a task pinned to two cards of the group counts once. The buttons **Waiting for me**, **My work** and **Agents** above the map highlight the elements with such work together with their groups and dim the rest. Clicking the button again brings back the whole map.

The **Dependencies** view draws tasks as a graph. Required tasks stand on the left, and an arrow leads to the task that waits for them. The color of the bar at a task tells whether it can be claimed, waits for other tasks, is in progress, waits for review, is blocked or is done. In `create_task` an agent names only tasks that already exist, so dependencies cannot form a cycle.

### Pull requests from GitHub at tasks

A project lists its GitHub repositories in **Project settings**. Tenetmap reads their pull requests and shows them at the tasks they belong to: the state (open, draft, merged or closed), the result of CI with the checks that fail or still run, the reviews and the commits. A row or a card on the **Tasks** page carries a small mark with the number of the pull request and a dot for its CI.

A pull request finds its task in three ways:

- Its title or the name of its branch holds the task ID, for example `ORD-12: retry the payment` or the branch `ord-12-retry`.
- Its description has a line such as `Task: ORD-12`.
- Someone pins it in the task window, an agent pins it with `link_pull_request`, or the assignee gives its address in `code.pull_request` of the result.

In a public repository the first two count only for pull requests of people who may push to it, because anyone can open a pull request there under any title.

Tenetmap only reads GitHub. Every request is a GET, nothing is written there, and what GitHub says never changes a task: a merged pull request closes nothing, you still accept the result. The app runs on your computer, where no webhook reaches it, so it asks GitHub on a schedule. Without a token it reads public repositories every five minutes, within the 60 requests an hour that GitHub gives an address. For private repositories, and to see a change within a minute, paste a read-only token in **Project settings**: a fine-grained personal access token limited to the repositories of the project, with the repository permissions **Pull requests**, **Commit statuses** and **Actions** set to read-only. The app checks the token with GitHub, keeps it in its database and never shows it again. [SECURITY.md](SECURITY.md) says what that means.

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
docker compose exec -T tenetmap mcp-client list
docker compose exec -T tenetmap mcp-client call get_element_context '{"project_id":"orders","element_id":"e-declined"}'
docker compose exec -T tenetmap mcp-client demo
```

In the second terminal, act as a second agent. On the initial data, `demo-work` claims the task `t-retry` and submits a result for review. This is a lasting change of the task's status. Resending the same result from the same process with the same `request_id` is handled once.

```sh
docker compose exec -T tenetmap mcp-client --token-file /data/agent-b.token call list_work '{"project_id":"orders","status":"todo"}'
docker compose exec -T tenetmap mcp-client --token-file /data/agent-b.token demo-work
```

### A project repository: `tenetmap connect`

You connect a project repository with one command in its directory. `tenetmap connect` shows the differences and, once you confirm, adds the session hooks and the MCP server for Claude Code and Codex. Each of them gets its own agent connection, limited to the project, with the token saved outside the repository. Later, `tenetmap doctor` checks whether the agents get the assumptions. [docs/agents.md](docs/agents.md#connecting-a-project-repository) has the details.

```sh
cd path/to/your/repository
curl -fsS http://127.0.0.1:8765/install.sh | sh   # tenetmap and mcp-headers in ~/.local/bin
tenetmap connect --project orders
tenetmap doctor
```

#### Tasks without MCP: `tenetmap task`

An agent that has no MCP, for example in a new worktree, in another directory or in a session started before `tenetmap connect`, works with tasks from the command line. The commands use the token of the repository's agent connection (`~/.config/tenetmap/headers/`, `--client claude|codex`, or `TENETMAP_API_KEY`) and call the same MCP tools, so they answer exactly as MCP (`--json` prints that answer) and have the agent's rights only.

```sh
tenetmap task list [--status todo] [--mine]          # list_work
tenetmap task show T-12                              # get_task: description, branch, comments
tenetmap task create --label "Log declined cards" --anchors unit:f-pay --description -   # create_task, text from stdin
tenetmap task comment T-12 "Tests pass." [--kind decision]                               # comment_task
tenetmap task update T-12 --claim --repo acme/shop --branch t-12                         # claim_task
tenetmap task update T-12 --status blocked --note "Waiting for the API key"              # update_task
tenetmap task update T-12 --result "Done." --commits "abc1234 Retry" --pull-request URL  # record_result
```

The project comes from `--project` or from the repository's hooks. Accepting a result, closing, canceling and deleting a task stay a person's: the CLI has no command for them, and the server refuses them to an agent's token.

#### What waits for the agent reaches it by itself

The hooks `tenetmap connect` installs send the agent's own token, so the agent learns what waits for it without anyone telling it: changes you request when you do not accept a result, mentions to answer and tasks assigned to it.

- At the start of a session it gets everything waiting, and before each prompt what came since.
- The start of a session also brings the plan of the project, when it has one (the current iteration, the next milestone and the latest status update), and the titles of the notes and wiki pages pinned for every agent.
- When it is about to stop and something came during its turn, for example you clicked **Request changes**, the Stop hook makes it go on with that. Once per novelty, so it never loops.
- Nothing has to stay open: the work log, the result, the code changes and your feedback live on the task, so any new session picks the work up with `get_task`. In Claude Code, `/mcp__tenetmap__work_queue` goes through everything waiting; any agent can call `get_inbox`.
- Agents always come to the map themselves, over MCP and the hooks. The map never connects to an agent or starts one, so what waits reaches an agent when you work with it.

A repository connected before this works as before; run `tenetmap connect` again to get the personal inbox and the Stop hook.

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

Instead of the variable, `.mcp.json` can read the token with a `headersHelper` command: `"headersHelper": "mcp-headers agent-b"` (installed by `install.sh` with `tenetmap`). It takes the token from `TENETMAP_TOKEN`, from `.local/` of a server started from the sources, or from the running container.

## Tool contract

| Tool | What it returns or saves |
|---|---|
| `list_projects`, `get_project_map` | Approved projects and revisions, nodes, edges, tasks. `max_depth` limits the nesting depth, and level 0 is the main nodes. |
| `list_project_diagrams` | The catalog of the project's main map and subdiagrams: their IDs, types, parents and labels. |
| `get_submap` | One level of the approved map. Give `project_id`. The optional `parent_id` names the node whose direct children you want. By default you get the main level. |
| `get_rules` | The project's binding assumptions: a compact index, the full text for `ids` (assumptions, groups or elements of the map, also removed ones), search with `query`, changes and removals since `since_revision`. Proposals and superseded assumptions are listed separately in `not_binding`. `GET /api/rules?project=<id>&format=md` gives the same list as text. [docs/agents.md](docs/agents.md) describes the agents' hooks. |
| `check_change` | Binding assumptions that a described change may concern: words matching the description, assumption IDs written in it and the assumptions of the given elements. The result quotes fragments of their text. `GET /api/check?project=<id>&text=…&format=md` gives the same result as text. Over MCP, `paths`, or `base_branch` with `target_branch`, add `code_anchors_impact`: the rules, map elements and tasks anchored to the code the change touches, directly or through imports. |
| `get_element_context` | The element, its neighbors, connections, the paths of parent nodes, assumptions with their version, pinned tasks and the questions at the element. `knowledge` adds the notes, wiki pages and artifacts about the element when there are any. |
| `propose_map_change` | A versioned draft of operations, the values before and after the change, and a `review_url`. |
| `list_change_proposals`, `get_change_proposal` | Drafts, reviewer feedback and the current decisions. |
| `list_work` | The tasks of the project in the order the owner set, without canceled ones unless `status` asks for them. It filters by `status` (one of the eight statuses), `owner`, `mine` (the tasks of this agent), `cycle` (the ID of an iteration, or `current` for the iteration that holds today and is not completed) and `milestone`. |
| `get_task` | One task with its anchors, history and `rules_drift`, the assumptions changed after the work started. `relations` lists the tasks that wait for it, the related ones and its duplicates, `plan` its iteration and milestone, `pull_requests` its pull requests on GitHub with their state, the result of CI and the review, and `knowledge` the notes, wiki pages and artifacts about the task, its parent and its elements. |
| `create_task` | A new task. `label`, the title, is required. With `task_id` it keeps that ID; with `request_id` instead the app numbers it with the project's key, for example `ORD-12`, and a repeated call returns the same task. `anchors` pins it to map elements and is required unless the project allows tasks without a place on the map; a subtask (`parent`) without its own anchors takes its parent's. `status` is `todo` (the default), `backlog` or `triage`. The other fields are `depends`, `description`, `criteria`, `owner` and `reviewer` (named after members), `priority`, `labels`, `checklist`, `start`, `due`, `estimate` (0 to 100 points) and `related` (at most 20 tasks). |
| `claim_task` | Atomic claim of a task in To do: the agent becomes its assignee and the task moves to In progress. It refuses a task that has another assignee or another status, unfinished prerequisites, and a claim over the owner's limit of tasks in progress per assignee. The answer carries `plan` and `knowledge` as `get_task` does. |
| `update_task` | The progress `note` and the status of the agent's own task: `in_progress`, `blocked` (with the reason in `note`) or `todo`, which hands the task back. Only the owner moves a task to Triage, Backlog or Canceled, and only a person accepts a result into Done. |
| `comment_task` | An entry of the work log (`progress`, `finding`, `decision` or `summary`) with optional time spent in `minutes`; the text can be Markdown. `reply_to` answers a comment, for example one that mentions the agent. |
| `list_mentions`, `ack_mention` | The comments that mention this agent as `@name`, the open ones unless `all` is set. `ack_mention` marks one `seen` or `done`, and a reply with `comment_task` marks it answered. |
| `check_item`, `add_checklist_items` | Tick or untick an item of the checklist, and add items, on a task of this agent. |
| `record_result` | The assignee's result: the task moves to To review. `code` holds the commits, the pull request and a summary of the change. The call fails when binding assumptions changed after the claim, and the agent retries with `rules_revision`. `handoff` saves a note of at most 8000 characters for the next agent on the task. A person accepts the result, or a request for changes goes back to the agent in `review_feedback`. |
| `link_pull_request` | Pins a pull request to a task of this agent, by its address or as `owner/name#number`, so its state, CI and reviews show at the task during the work. A pull request with the task ID in its title or branch name is found without this call. Tenetmap only reads GitHub. |
| `propose_task_change` | New values for fields of a task the agent may not edit, with a `reason`: `label`, `description`, `criteria`, `labels`, `priority`, `anchors`, `depends`, `start`, `due`, `pulls`, `estimate`, `related` or `cycle` (an iteration that is not completed, or `null` for none). Nothing changes until the owner accepts the proposal, and a change of the task in the meantime makes it outdated. |
| `get_inbox` | What waits for this agent in a project, the most urgent first: changes a person asked for, mentions to answer and tasks assigned to it in To do. `plan` tells what the project works towards now: the current iteration, never a completed one, the next milestone and the latest status update, such as the summary of a completed iteration. |
| `list_reviews`, `get_review_brief`, `submit_review` | The tasks whose plan (in To do) or result (in To review) no agent has reviewed yet, results first and never the agent's own. The brief of one task with the instructions for its stage; from a bound repository, `atlas_evidence` adds the code anchors of the task and, with `base_branch` and `target_branch`, a diff of the two branches. The review, with the `verdict` `ok`, `concerns` or `blocking`, a `summary` and `findings`, stays on the task and changes nothing else. |
| `ask_owner`, `get_question`, `list_questions` | A question to the owner at a map element or a task, with suggested answers (`options`) and context. The state of the question and the person's answer. `get_element_context` also returns the questions at an element. |
| `list_branches` | The branches of the bound repository with the state of their index. |
| `get_repo_map` | The files and symbol signatures of a branch that matter most, within a budget of tokens. |
| `find_references` | The definitions of a symbol, its references with `path:line@sha` and the files that import it. |
| `query_code` | One `mode` per call: `search` (text or a regular expression), `symbols`, `outline` of a file, `slice` (lines at a commit), `knowledge` (full-text search in files, symbols, artifacts, notes and pages), `diff` (between `base_branch` and `target_branch`, with the code anchors it touches) or `anchors` (the code anchors of rules, elements and tasks, with their drift). |
| `memory` | Notes agents keep for each other, apart from the binding rules: `query`, `save` with a `category` such as `decision`, `pitfall` or `handoff` and a `scope` of `long_term` or `short_term`, `update` and `delete` of a note the agent wrote, `resolve` of any note, and `anchor` and `unanchor` of a rule, an element or a task to code. |
| `wiki` | The project's wiki in Markdown: `index`, `get` (an older version with `version`), `search`, `save` (with `base_version`, the version read, or 0 for a new page), `append`, `log` and `verify`. A protected page refuses changes from agents. |
| `get_artifact` | Reads (`get`) or publishes (`publish`) a versioned artifact: an HTML page, a React Flow graph, a class diagram, a Mermaid diagram, a Markdown report or a code report. |

`list_branches`, `get_repo_map`, `find_references` and `query_code` read a local git repository bound to the project ([Knowledge](#knowledge)). The server also offers three prompts: `work_queue` goes through what waits for the agent, `review_queue` through the tasks waiting for an agent's review, and `review_task` reviews the plan or the result of one task.

An example change of an existing arrow. First read the current revision with `list_projects`. In the example, the fresh map `orders` is at revision 1.

```sh
docker compose exec -T tenetmap mcp-client call list_projects
docker compose exec -T tenetmap mcp-client call propose_map_change - <<'JSON'
{
  "project_id": "orders",
  "task_id": "t-retry",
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
docker compose exec -T tenetmap mcp-client call get_submap '{"project_id":"orders","parent_id":"authorize"}'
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

## Data, a fresh demo and keys

The database `/data/map.sqlite3` holds the approved maps, tasks, history, draft versions and decisions. Next to it, `/data/atlas.sqlite3` holds the knowledge: notes, wiki pages with their versions, artifacts, the code anchors and the index of a bound repository. The named volume belongs to the Compose project. The app's process runs as the user `tenetmap` (UID 10001). The code and the built frontend are in the image.

To open a **second, clean demo** on the same port, first stop the running service, then start another one under a separate project name. Once the new instance runs, open the usual address of the map in the browser.

```sh
docker compose stop
docker compose -p tenetmap-second up --build -d --wait
```

To go back to the first database, run `docker compose -p tenetmap-second down`, then `docker compose up -d`.

### A copy of a project: `tenetmap export` and `tenetmap import`

`tenetmap export` saves one project in a JSON file: the map with its tasks, questions and history, every draft with all its versions and review decisions, and the submitted task results. The file holds no tokens or agent connections, and no notes, wiki pages or artifacts. By default it is named `ID-rREVISION.json` and lands in the current directory.

```sh
tenetmap export --project orders
tenetmap import orders-r1.json --as orders-copy --name "Copy of orders"
```

`tenetmap import` adds a project from such a file and never replaces an existing project. Without `--as` it restores the project under its own ID, e.g. on a new installation or after the project was deleted. With `--as` it creates a copy under another ID whose drafts get new IDs, so the copy and the original can live in one database. `--dry-run` only checks the file. The commands use `GET /api/project/export?project=ID` and `POST /api/project/import`, which accepts a file of up to 64 MB, only with the `Origin` header of the local app.

Updating Tenetmap keeps the database. Schema migrations run at the first connection to the database. `internal/upgrade` opens dumps of databases written by earlier versions (`internal/upgrade/testdata/schema-N.sql`) and checks that maps, drafts, history, task results and agent connections stay unchanged. Before adding a migration, save a dump of the current schema with `UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture`.

### Handing a project over: `tenetmap export --md`

`tenetmap export --md docs/export` writes the project as readable files for someone without your Tenetmap: `README.md` with an index, `assumptions.md` (every assumption with its status, rationale, successor and the approved drafts that changed it), `map.md` (the elements as a tree, with arrows and pinned tasks), for a project with a System `system.md` (the overview of services and every exchange step by step as Mermaid diagrams) and `system/` with one page per program (its threads and functions, each with a sequence diagram of its steps), `tasks.md` with one file per task in `tasks/` (description, acceptance criterion, result, commits and the whole log with comments and decisions), `history.md` (history, drafts with review decisions, questions) and `project.json`, the same document as `tenetmap export` without the export time. The output depends only on the project's data, in a fixed order. It writes only into an empty directory or an earlier export, and removes the files of tasks that are gone.

```sh
tenetmap export --project orders --md docs/export
```

The export is handed over outside git, as a zip or a directory, so the project's data does not enter the repository's history. This repository keeps `docs/export/` in `.gitignore`; do the same in a project's repository before exporting into it.

The **Export** item in the `⋯` menu next to the project name on the map does the same. When the server has a checkout of one of the repositories listed in the project's settings, it writes into its `docs/export`. The server looks for checkouts in the directories of `TENETMAP_REPOS` (separated by `:`), or, without it and when run from the sources, in the directory that holds its own checkout; it recognises a checkout by its GitHub remote. In Docker it has none, so the browser downloads a zip that unpacks into `docs/export`. The routes are `GET /api/project/export/files?project=ID`, `GET /api/project/export/zip?project=ID` and `POST /api/project/export/repository`.

A colleague who gets the zip unpacks it at the root of the project's repository and imports the project into their own, fresh Tenetmap:

```sh
docker compose up -d   # in a checkout of Tenetmap
tenetmap import docs/export   # or import tenetmap-export.zip
tenetmap connect --project orders
```

`tenetmap import` takes the directory or the zip and reads its `project.json`. The files hold no tokens, agent connections or project settings, so the colleague connects their own agents.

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
go test ./...
npm ci && node --test tests/*.test.mjs
```

The Go tests need Go 1.26 or newer and the JS tests Node.js 22. The parity tests compare the answers of the Go code with the ones in `testdata/` next to them, recorded from the earlier Python implementation (see [docs/go.md](docs/go.md)); `PARITY_UPDATE=1 go test ./...` records the current answers for a change on purpose, so review the diff. The contract tests in `contract/` build and start `tenetmap-server`.

CI in `.github/workflows/ci.yml` runs the Go and JS tests, builds the programs for Linux and macOS, the frontend and the image. On a fresh container it runs the MCP scenario in both protocol versions, the export and import of a project (`go run ./tests/e2e`), and the approval of an agent's draft in a browser (`tests/e2e/browser.mjs`). The commands that run this scenario locally are at the top of `tests/e2e/main.go`.

The store tests use separate temporary databases. They cover a stale map version, double acceptance, atomic operations, a concurrent claim of a task, draft revisions and keeping a task after its group is deleted.

An earlier version of the prototype was checked on a separate instance with the official Python MCP SDK 1.30.0. Two sessions discovered the tools of that version and read the context of an arrow. The client submitted and revised a draft of a new diagram and submitted a change of an existing map. The second session saw the published diagram after the reviewer's decision. The server rejected the acceptance of a stale version and an attempt to accept with an agent's credentials. With a simultaneous claim of one task, one client won. Repeating a result with the same key recorded one event. A restart kept the approved diagram.

### A large map trial

```sh
docker compose exec tenetmap mcp-client large-map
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

To work without a container, you need Node.js 22 with npm and Go 1.26 or newer, on Linux (or macOS). Tenetmap runs in Linux containers; Windows is not supported. Run it in the project directory with port 8765 free.

```sh
npm ci
npm run build
go run ./cmd/tenetmap-server --root .
```

Open the [local map](http://127.0.0.1:8765/). The test client then runs as `go run ./cmd/mcp-client`, and `go build -o ~/.local/bin/ ./cmd/tenetmap ./cmd/mcp-headers` installs the command line. The MCP agent tokens and the database are created in `.local/`. `MAP_STATE_DIR` sets the directory for data and tokens, and `MAP_DB` overrides the database path. The client's options `--url` and `--token-file` point it at another instance. To use the model options in the panel, start the server from a terminal with a signed-in `codex` or `claude` on `PATH`.

## Example project for contributors

[examples/tenetmap](examples/README.md) is an export of the project in which Tenetmap itself is built: its System tied to the code, the binding assumptions, the tasks and the history. Import it with `examples/import-tenetmap.sh` after the first start, so you and your agents work with the same context as the maintainers. [AGENTS.md](AGENTS.md) tells an agent where to read it.

## License

[MIT](LICENSE)
