# Tenetmap: project export

An export of the Tenetmap project `tenetmap` at map revision 18, with the last recorded change from 2026-12-07 19:00. The map in Tenetmap is the source of truth: change the project there and export it again with `tenetmap export --project tenetmap --md docs/export` or **Export** in the project menu. Do not edit these files by hand. The export is handed over as a zip or a directory outside git: keep `docs/export/` in `.gitignore`, so the project's data does not enter the repository's history.

| File | What it holds |
|---|---|
| [assumptions.md](assumptions.md) | 39 assumptions with their status, rationale and changes |
| [assumptions/](assumptions/) | each assumption of the project and of its services as its own file with front matter (id, title, status, level, element, place, date; a service's also state and source) |
| [map.md](map.md) | 255 elements of the map and 45 arrows, as a tree |
| [system.md](system.md) | the System: 12 services and the exchanges between them, with Mermaid diagrams |
| [system/](system/) | one page per program: its threads and functions, each with a sequence diagram of its steps |
| [tasks.md](tasks.md) | 129 tasks: in progress 5, to review 2, blocked 0, to do 64, done 58 |
| [tasks/](tasks/) | one file per task: description, acceptance criterion, result and the whole log |
| [history.md](history.md) | 671 history entries and 30 drafts with their review decisions |
| [project.json](project.json) | the canonical data: the whole project for `tenetmap import` |

## Import the project into your own Tenetmap

1. Start Tenetmap, e.g. `docker compose up -d` in a checkout of Tenetmap, and open http://127.0.0.1:8765.
2. Unpack the zip you got at the root of the project's repository, so the files land in `docs/export`, and run `tenetmap import docs/export` (`curl -fsS http://127.0.0.1:8765/install.sh | sh` installs `tenetmap`). `tenetmap import` also takes the zip itself. Add `--dry-run` to only check the file, and `--as ID` to import a copy under another project ID.
3. Open http://127.0.0.1:8765/?project=tenetmap. Drafts that waited for review still wait.

The files hold no tokens, agent connections or project settings. Connect agents of your own with `tenetmap connect --project tenetmap` in the project's repository.

## Where an agent reads the project

- **Tenetmap first.** An agent reads the assumptions and tasks from Tenetmap: over MCP (`get_rules`, `list_work`, `get_task`), and without MCP with `tenetmap rules` or over the HTTP API. With the repository connected (`tenetmap connect`) it gets the binding assumptions at the start of each session.
- **This export when Tenetmap is out of reach.** If `docs/export` is there, the agent reads it as a read-only copy: [assumptions.md](assumptions.md) first (assumptions with the status *accepted* bind the work), then [tasks.md](tasks.md) for what is in progress and what waits, and the file of a task for its context and log.
- **The copy can be out of date.** The first line of this file gives the map revision and the time of the last recorded change. Check with the owner before relying on an old copy.
- **Changes go back to Tenetmap.** The agent does not edit these files. It writes its progress, decisions and proposed changes of assumptions or tasks in the commit message or the pull request, so a person or an agent with access enters them into Tenetmap.
