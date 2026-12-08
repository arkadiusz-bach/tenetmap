# Working on Tenetmap with an agent

English · [Polski](AGENTS.pl.md)

Tenetmap is planned and built in Tenetmap: the project `tenetmap` holds its System (services, functions and steps tied to the code), the binding assumptions and the tasks. Read them before you change the code.

## Where the context is

1. **Your Tenetmap, over MCP.** Load the example once (`examples/README.md`), then `tenetmap connect --project tenetmap` in this checkout. Use `get_rules` for the binding assumptions, `get_units`, `list_units` and `get_unit` for the System, `list_work` and `get_task` for the tasks, and `check_change` before a change. Propose changes of the map as drafts (`propose_unit_change` for elements of the System); a person approves them.
2. **Without Tenetmap, the files.** `examples/tenetmap/` is a read-only copy: `assumptions.md` first (status *accepted* binds the work), then `tasks.md` and the file of a task, and `system.md` with `system/` (diagrams of the services, exchanges and functions), `map.md` or `project.json` for the System. The first line of its `README.md` gives the revision; the copy can be older than the code.

## Rules of the repository

- A task has a goal, a scope and an acceptance criterion; write your progress, decisions and results (commits, tests) as comments on it.
- Assumptions change only through a draft that a person approves. Do not edit `examples/tenetmap/` by hand; refresh it with `examples/update-tenetmap.sh`.
- Go: `go test ./...`. Frontend: `node --test tests/*.test.mjs` and a build with esbuild (see `Dockerfile`). Texts of the interface are English in the code with Polish in `locales/pl.json`, sorted by key.
- Documentation is in English, with Polish versions beside it (`*.pl.md`).
- A large change of the interface (a new layout, new pages, navigation, a change of what something does) goes to the preview first: `sh scripts/podglad.sh <branch>` runs it on http://127.0.0.1:8790 with a fresh copy of the data, and `scripts/podglad_porownanie.py` makes the page that compares it with the running app (http://127.0.0.1:8791). It is deployed on 8765 only after the owner accepts it.
- A small change of the look (spacing, indents, colours, where a button stands, texts) goes to 8765 at once, in a commit of its own, after the tests and a backup of the data; the report gives the change (a measurement before and after) and a screenshot. If the owner does not want it, the commit is reverted. Changes without a visible effect (backend, tests) need no preview either.

[docs/agents.md](docs/agents.md) explains how agents get the assumptions from the map, and [docs/decisions.md](docs/decisions.md) the decisions about scope and interface.
