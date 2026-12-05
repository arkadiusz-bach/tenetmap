# Moving the server and the command line from Python to Go

Polish version: [go.pl.md](go.pl.md).

The owner decided on 2026-12-05 to move Tenetmap's backend and command line from Python to Go, for performance and stability: static types, one binary, and a command line that needs no python3 on the user's machine. The work is the task `t-backend-go` in the project `tenetmap`; the change of the assumption "React, one Python server, SQLite" waits for the owner's review there.

## The rule: the same behaviour, checked by the same tests

Go cannot import the Python modules, so the move happens behind tests that see both implementations from the outside:

- **Parity tests** run a Python program and its Go version on the same inputs and require the same output, exit code, requests and files. `cmd/tenetmap/parity_test.go` has 54 scenarios of `tenetmap connect`, `doctor`, `export` and `import` against a fake server, in English and Polish. The only allowed difference is the wording of a parser's own error, e.g. where a broken JSON file fails. `cmd/mcp-headers` has the same kind of test.
- **Contract tests** in `contract/` talk to a server only over HTTP and MCP: the local-only and owner-only rules, the state and rules of a project, both MCP protocol versions, a draft with a rule change and its approval, the hooks that tell a running session about the change, a task from creation to acceptance (including a result stopped by a rule that changed during the work), export and import. They start `python3 server.py` by default; `TENETMAP_CONTRACT_SERVER='./tenetmap-server --port {port}'` runs them against the Go server, and they pass there too.
- Helpers that reproduce Python's formats are tested against Python itself: `internal/ojson` (JSON with the key order kept and numbers written as Python writes them), `internal/pydiff` (`difflib.unified_diff`) and `internal/toml` (what `tomllib` accepts).

## Steps

1. **Contract tests** for the server. Done for the main paths; each module of the server adds its own before it moves.
2. **Command line in Go**: `cmd/tenetmap` and `cmd/mcp-headers`. Done. The Python versions stay until the server serves the Go binaries (today `python3 <(curl …/tenetmap.py)`).
3. **The server in Go**, module by module (store and migrations, team and tasks, MCP, hooks, export and import, GitHub pull requests, the assistant panel), until the contract tests and `tests/e2e_scenario.py` pass. SQLite needs a driver outside the standard library: `modernc.org/sqlite`, a pure Go one without cgo. The database file and its schema stay as they are, so the live data needs no migration. The owner agreed on 2026-12-05; PostgreSQL comes as a separate step after this one.
   - **Store** (`internal/store`, from `store.py`): done. `internal/store/parity_test.go` runs a script of about 200 calls (drafts, decisions, rules and their Markdown, `check_change`, tasks from creation to result, errors in English and Polish) with `store.py` and with Go, each on a new database, and requires the same result or error at every step. `testdata/gen_steps.py` writes the script.
   - **Team** (`internal/team`, from `team.py`): done, with the same kind of test (about 160 calls: members and tokens, the owner's board, proposals of task changes, comments and mentions, questions). `internal/paritytest` runs these tests.
   - **Inboxes and project settings** (`internal/inbox` from `inbox.py` and `agent_inbox.py`, `internal/settings` from `project_settings.py`): done, tested together with one script; `internal/paritytest/run.py` runs any module function of the Python server for such scripts.
   - **Session hooks** (`internal/hooks`, from `agent_hooks.py`): done; the script covers the start of a session, prompts with changed and matching rules, mentions and the agent's inbox, the Stop decision and an index long enough to be shortened.
   - **Agent reviews** (`internal/review`, from `agent_review.py`): done; the script covers the queue of one or every project, the brief of each stage, every refusal of a review and the cut to the last ten reviews.
   - **GitHub pull requests** (`internal/pulls`, from `github_pulls.py`): done; both versions run against their own stand-in for GitHub (`tests/github_fake.py`), and the test compares the answers, the stored copy and every request sent: linking by title, branch, description, pin, result and commit, checks and statuses, reviews, a private repository with a fine-grained token, a server error, a limit, a moved repository, disconnecting and pruning.
   - **MCP endpoint** (`internal/mcp`, from `mcp_transport.py`): done; the tool schemas and prompts are `internal/mcp/spec.json`, written from Python by `testdata/gen_spec.py`. The script sends JSON-RPC requests of both protocol eras: invalid messages, every tool with its argument checks, scopes of an agent connection, prompts, and the headers and `_meta` of 2026-07-28.
   - **Export and import** (`internal/transfer`, `internal/repoexport`, from `transfer.py` and `repo_export.py`): done; the scripts export and import projects (also copies under a new ID, dry runs and about seventy broken documents), render the Markdown export of a busy project, write it into a directory, a zip and the project's checkout. Zip archives are compared by their entries, since Go and Python compress differently.
   - **Agent panel, access and usage** (`internal/agents`, from `agent_panel.py`, `agent_access.py` and `agent_usage.py`): done; both versions run stand-ins for the `claude` and `codex` programs (`testdata/fakecli.py`) and their own local MCP endpoint. The script covers the provider status (versions, models, sign-ins, API keys), the Codex sign-in with its link and code, the history of the assistant's runs on an older table, the local demo's drafts, both stream parsers, drafts planned through MCP by the demo and the CLIs, and assistant runs that finish, fail and are stopped.
   - **HTTP server** (`internal/server` and `cmd/tenetmap-server`, from `server.py`): done. `internal/server/parity_test.go` sends the same script of about 180 requests (the local-only and owner-only rules, methods, assets, catalogs, MCP, state, rules and checks, every write route with its errors, hooks, export, import and deleting a project) to `server.py` and to the Go server, each with its own state, and requires the same status, headers and body. The contract tests and `tests/e2e_scenario.py` (MCP in both protocol versions, export and import) pass against the Go server, and the map interface works with it. Broken JSON in a request gets 400 from both, with the reason worded by each parser.
4. **Switching the Docker image**: done on 2026-12-05. The image builds `tenetmap-server` in a Go stage and runs it on Debian slim, without Python. It was checked on a copy of the live data (the same state, rules and inbox as the Python server, the map interface, a backup) and then deployed on 8765; the Python image is kept as `tenetmap-agents:python-20261205` to go back to. `tenetmap-server health` is the container's health check, and `tenetmap-server backup` writes the state folder as a tar.gz with consistent databases, for the backup script. The Python code and its tests go in a later step; until then they remain the reference for the parity tests.

PostgreSQL is a separate later step.

## Building and testing

```sh
go test ./...                       # needs python3 for the parity and contract tests
go build -o tenetmap ./cmd/tenetmap  # the command line, e.g. ./tenetmap doctor
go build -o tenetmap-server ./cmd/tenetmap-server
./tenetmap-server --port 8765 --root .  # like python3 server.py: web/ and scripts/ from --root, state in MAP_STATE_DIR
```
