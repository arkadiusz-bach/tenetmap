# Example data: the project Tenetmap

English · [Polski](README.pl.md)

`examples/tenetmap/` is an export of the project `tenetmap`, the project in which Tenetmap itself is planned and built. It gives a new contributor, and their agents, the same context the maintainers work with:

- **the System**: Tenetmap's services, threads, functions and steps, each tied to the code (`project.json`, readable in the app);
- **the assumptions** that bind the work, with their status and rationale (`assumptions.md`, `assumptions/`);
- **the tasks** with their descriptions, acceptance criteria, results and logs (`tasks.md`, `tasks/`);
- **the history** of approved changes and the drafts with their review decisions (`history.md`).

The files hold no tokens, agent connections, project settings or e-mail addresses. Before every refresh `update-tenetmap.sh` runs `go run ./examples/anonymize`: people's names become their roles (the maintainer from `git config user.name` becomes „właściciel”, others come from an `anonymize.local` file kept out of git), home directories become a description of the folder, and names of agents stay. It then checks that no e-mail address, home path or token-like string is left.

## Load it into your Tenetmap

1. Start Tenetmap from this checkout: `docker compose up --build -d --wait`.
2. Install the command line once: `curl -fsS http://127.0.0.1:8765/install.sh | sh`.
3. Import the example: `examples/import-tenetmap.sh`. The import never replaces a project; if you already have one called `tenetmap`, add `--as tenetmap-example`.
4. Open http://127.0.0.1:8765/?project=tenetmap&page=system. Drafts that waited for review still wait.
5. Connect your agents to that project: `tenetmap connect --project tenetmap` in this checkout. From then on they get the binding assumptions at the start of each session, and `get_rules`, `get_units` and `list_work` answer over MCP.

## Keep it current

The app is the source of truth, not these files: change the project in Tenetmap and refresh the export with `examples/update-tenetmap.sh` (with `TENETMAP_SERVER=…` for another address). The export depends only on the project's data, so an unchanged project gives no diff. The maintainers refresh it when a change of the System, the assumptions or the tasks is worth sharing, in the same commit as the code it describes; it is not rewritten on every change.

This is the one place where a project's export is committed on purpose, so `examples/tenetmap/README.md`, written by the export itself, says to keep it out of git: for this example that line does not apply. For your own projects keep `docs/export/` out of git, as the export's own README says.
