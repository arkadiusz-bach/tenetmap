# Working on Tenetmap with an agent

English · [Polski](AGENTS.pl.md)

Tenetmap is planned and built in Tenetmap: the project `tenetmap` holds its System (services, functions and steps tied to the code), the binding assumptions and the tasks. Read them before you change the code.

## Where the context is

1. **Your Tenetmap, over MCP.** Load the example once (`examples/README.md`), then `tenetmap connect --project tenetmap` in this checkout. Use `get_rules` for the binding assumptions, `get_units` with `outline: true`, `list_units` and `get_unit` for the System, `list_work` and `get_task` for the tasks, and `check_change` before a change. Propose changes of the project as drafts (`propose_unit_change` for elements of the System); a person approves them.
2. **Without Tenetmap, the files.** `examples/tenetmap/` is a read-only copy: `assumptions.md` first (status *accepted* binds the work), then `tasks.md` and the file of a task, and `system.md` with `system/` (diagrams of the services, exchanges and functions), `map.md` or `project.json` for the System. The first line of its `README.md` gives the revision; the copy can be older than the code.

## Rules of the repository

- A task has a goal, a scope and an acceptance criterion; write your progress, decisions and results (commits, tests) as comments on it.
- When a picture shows it better than text (a bug in the interface, the look of a change, the result of a view), attach a screenshot: `add_attachment` over MCP answers the Markdown to put into `comment_task` or the result, and people paste one with Ctrl+V. A screenshot that shows the problem of a new task belongs to its description: attach it as soon as the task is created and propose the description with it while the task still waits for the owner, since a later change of the description needs the owner's approval. Screenshots of progress and results go into comments whenever they help; nothing holds them back. A screenshot says more than a hundred lines of description.
- Assumptions change only through a draft that a person approves. Do not edit `examples/tenetmap/` by hand; refresh it with `examples/update-tenetmap.sh`.
- Go: `go test ./...`. Frontend: `node --test tests/*.test.mjs` and a build with esbuild (see `Dockerfile`). Texts of the interface are English in the code with Polish in `locales/pl.json`, sorted by key.
- Documentation is in English, with Polish versions beside it (`*.pl.md`).
- A change of the interface goes to the preview first: `sh scripts/podglad.sh <branch>` runs it on http://127.0.0.1:8790 with a fresh copy of the data, and `sh scripts/podglad_porownanie.sh CONFIG.json` makes the page that compares it with the running app (http://127.0.0.1:8791). It is deployed on 8765 only after the owner accepts it. Changes without a visible effect (backend, tests) need no preview. Every other copy of the app on the same computer runs with `TENETMAP_GITHUB=off` or with a stand-in for GitHub (`TENETMAP_GITHUB_API`), as the preview does: GitHub gives one address 60 requests an hour, and a copy reading it leaves the app on 8765 without pull requests.

[docs/agents.md](docs/agents.md) explains how agents get the assumptions from the project, and [docs/decisions.md](docs/decisions.md) the decisions about scope and interface.
