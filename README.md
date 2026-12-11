# Tenetmap

English · [Polski](README.pl.md)

Tenetmap is a shared map of a software project for people and coding agents. It holds the System as C4 diagrams with the scenarios that run through it, the Logic of each scenario read from the code, the binding assumptions and the tasks. Agents read all of it over MCP, work on tasks and propose changes as drafts. A person reviews each draft and approves it, so the map changes only with a person's decision.

![The System map of the sample shop: people, containers and external systems at the containers level of C4](docs/images/en/system-map.webp)

Tenetmap 0.x runs locally in a Docker container. The screenshots show the sample project **Test shop** from [examples/test-shop](examples/test-shop/README.md), with the demo data of [examples/demo](examples/demo/README.md).

## What it does

**The System map.** The System is drawn on the four levels of C4: context, containers, components and code. A scenario, such as placing an order, is a numbered path of steps on that map. Pick a scenario and walk through its steps, or open a container to see its components.

**Sequences.** The same scenario as a sequence diagram, one column per participant, with the current step highlighted.

![Placing an order as a sequence diagram at the containers level: the fourth step is highlighted and the panel shows its details](docs/images/en/sequence.webp)

**Logic from the code.** The code level shows the Logic of a scenario: decisions, loops and calls, each tied to the lines of code it comes from. Tenetmap reads it from `@logic` annotations in the project's GitHub repositories ([docs/logic-from-annotations.md](docs/logic-from-annotations.md)). For a task, the view compares the plan with the code on its branch: what is added, removed or changed.

![The Logic of placing an order at the code level: the code of a task's branch against its plan, with the added step chosen and its lines of code in the panel](docs/images/en/logic.webp)

**Tasks with a plan and drafts.** A task is pinned to an element of the System and names its repository and branch. Its window shows the plan of the Logic, the drafts from its branch and every change waiting for a decision, next to the work log of the agent.

![The window of a task: the scenario it is pinned to, its repository and branch, the Logic from the branch waiting for a decision above the plan, and the agent's work log](docs/images/en/task-plan.webp)

**Drafts to approve.** An agent never changes the map directly. It sends a draft, and the task window shows what the draft changes, field by field. A change of an assumption needs a separate confirmation.

![An agent's draft that changes one assumption and adds another, with the confirmation to tick before approving](docs/images/en/draft-review.webp)

**Assumptions.** The binding decisions of the project, on three levels: project, service and step. Agents get them at the start of each session and check a change against them with `check_change`.

![The assumptions on three levels: of the project, of a service and of a step](docs/images/en/assumptions.webp)

**Task board.** The tasks as a list or a board, with assignees (people and agents), priorities, labels, iterations and milestones. The order of **To do** is the queue agents take work from.

![The task board: four columns of cards with assignees, priorities, labels, the iteration and the milestone](docs/images/en/task-board.webp)

**Inbox.** Everything that waits for you in one place: results to accept, drafts, questions from agents and new tasks.

![The inbox with a new task, a draft to decide, a question from an agent and a result to accept](docs/images/en/inbox.webp)

**MCP for agents.** Claude Code, Codex and any other MCP client connect to `http://127.0.0.1:8765/mcp`, each with its own token. Session hooks give an agent the assumptions, the plan and the work waiting for it at the start of every session.

## Run it

You need Docker with Compose v2 and git. Tenetmap runs only in a container; apart from the two small programs in the next section, nothing is installed on your computer.

```sh
git clone https://github.com/arkadiusz-bach/tenetmap.git
cd tenetmap
docker compose up --build -d --wait
```

Open <http://127.0.0.1:8765/>. The first start creates a small demo project. [/healthz](http://127.0.0.1:8765/healthz) shows whether the service is ready.

| Command | What it does |
|---|---|
| `docker compose logs tenetmap` | Shows the logs of the service |
| `docker compose down` | Stops it; the data stays in the volume `tenetmap_data` |
| `docker compose up -d` | Starts it again with the same data |
| `docker compose up --build -d --wait` | Rebuilds the image after you pull new code |

The port is published only on `127.0.0.1`. The local app has no sign-in, so do not expose it on a network: [SECURITY.md](SECURITY.md) explains why, and [docs/auth.md](docs/auth.md) describes the mode with sign-in.

**Claude and Codex in the Assistant panel.** A second Compose file builds the image with the official Claude Code and Codex CLIs. Sign in once inside the container; the sign-in stays in its own volume.

```sh
docker compose -f compose.yaml -f compose.agents.yaml up --build -d --wait
docker compose exec tenetmap claude auth login
docker compose exec tenetmap codex login --device-auth
```

**The sample shop.** To load the project from the screenshots (needs `curl`):

```sh
sh examples/test-shop/load.sh http://127.0.0.1:8765
```

That loads the System of the shop. The tasks, assumptions and drafts in the screenshots are demo data: `sh examples/demo/start.sh` starts a separate Tenetmap with them on port 8811 ([examples/demo](examples/demo/README.md)).

## Install the command line

Two programs go on your computer: `tenetmap` connects repositories, reads assumptions and tasks, and exports and imports projects; `mcp-headers` gives the clients their token. The running server serves both for Linux (amd64, arm64) and macOS (arm64):

```sh
curl -fsS http://127.0.0.1:8765/install.sh | sh
```

They land in `~/.local/bin`; set `TENETMAP_BIN` to choose another folder. If the script says that the folder is not on your `PATH`, add it, for example in `~/.bashrc`:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Then `tenetmap --help` works from any directory. `TENETMAP_URL` points it at a server other than `http://127.0.0.1:8765`.

## Connect an agent

In the repository your agent works in, connect it to a project. The project ID is in the address of the app, after `?project=`.

```sh
cd path/to/your/repository
tenetmap connect --project test-shop
```

`tenetmap connect` shows every change and asks before it writes. For Claude Code it adds the session hooks to `.claude/settings.json` and the MCP server to `.mcp.json`; for Codex, `.codex/hooks.json` and `.codex/config.toml`. Each client gets its own agent connection in Tenetmap. The tokens stay outside the repository, in `~/.config/tenetmap/headers/`, so the files can go to git. The `.mcp.json` it writes looks like this:

```json
{
  "mcpServers": {
    "tenetmap": {
      "type": "http",
      "url": "http://127.0.0.1:8765/mcp",
      "headersHelper": "sh -c 'cat \"${XDG_CONFIG_HOME:-$HOME/.config}/tenetmap/headers/test-shop--claude.json\"'"
    }
  }
}
```

Start `claude` in the repository and approve the MCP server `tenetmap`. In Codex, mark the repository as trusted and approve the hooks in `/hooks`. After the first session, check the connection:

```sh
tenetmap doctor
```

It checks the hooks, the MCP servers, the tokens and whether a session has already fetched the assumptions, and says what to do about each problem. An agent without MCP, for example in another worktree, works with tasks from the command line: `tenetmap task list`, `show`, `create`, `comment` and `update`.

To connect a client by hand, without hooks, create a connection in **Members** in the app: it shows the token once, with the command for Claude Code and the configuration for Codex.

## Tests

The tests run in containers, never directly on your computer.

```sh
docker build --target frontend .
docker run --rm -v "$PWD":/src:ro -w /src golang:1.26-bookworm go test ./...
```

The first builds the interface and runs the JavaScript tests on the way; the build stops when one fails. The second runs the Go tests in the official Go image. A separate `test` stage of the `Dockerfile` for both is planned. CI (`.github/workflows/ci.yml`) runs the same tests, builds the image and runs an end-to-end scenario over MCP and in a browser.

## Documentation

- [docs/guide.md](docs/guide.md): the interface page by page, keyboard shortcuts, MCP tools, export and import of projects, keys.
- [docs/agents.md](docs/agents.md): how agents get the assumptions, work on tasks and keep knowledge for each other.
- [docs/decisions.md](docs/decisions.md): the decisions about scope and interface. [docs/roadmap.md](docs/roadmap.md): what is still missing.
- [docs/auth.md](docs/auth.md): sign-in and the team mode. [SECURITY.md](SECURITY.md): the threat model.
- [examples/README.md](examples/README.md): the project in which Tenetmap itself is built, with its System, assumptions and tasks, to import into your Tenetmap. [AGENTS.md](AGENTS.md) tells an agent where to read it.

## License

[MIT](LICENSE)
