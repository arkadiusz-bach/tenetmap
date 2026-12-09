# Tenetmap's System model

English · [Polski](README.pl.md)

`units.json` describes Tenetmap from its own code in the form of the test shop (`examples/sklep-testowy`): C4 from the
context (owner, agents, git, GitHub, the claude and codex programs) through the containers of the system `tenetmap`
(server, browser app, SQLite, the `tenetmap` command, `mcp-headers`, shared libraries, build and CI) to their
components and tables, and 17 scenarios as sequences of steps with error branches and frames. Three of them,
`szkic`, `model` and `podjecie`, also have the logic in the code, on the code level.

`build_units.py` writes it. It reads `old-units.json`, the earlier model by services, for the names and the
assumptions (`as`) of the twelve services, whose ids stay because tasks and assumptions are pinned to them, and for the
fields of the old views on the five scenarios that keep their ids. Lines of code are not typed in: each is found in the
source by a piece of its text, so the code level and the logic always give real lines, and a piece that is gone stops
the script.

The model leaves out `functions`, `sync`, `exchanges`, `participants`, `features` and the `procs` of the services:
`put_units` keeps what is left out as the map has it, so the old views still work until the switch.

## Regenerate

```sh
python3 examples/system-models/tenetmap/build_units.py
```

It prints the counts and writes `units.json` and `repin.json` (old address → new, for `../repin.py`).

## Check

Never send the model without `check_only`. The check needs no token and writes nothing:

```sh
python3 -c 'import json; print(json.dumps({"units": json.load(open("examples/system-models/tenetmap/units.json")), "check_only": True}))' \
  | curl -s -H 'Origin: http://127.0.0.1:8792' -H 'Content-Type: application/json' \
      -X PUT http://127.0.0.1:8792/api/projects/tenetmap/units --data-binary @-
```

It must answer `"ok": true` with no errors and no warnings; `kept` names the parts the map keeps.

## Old addresses and their replacements

A function and its steps go to the scenario that replaces it; a process or a thread to the scenario of its only work,
otherwise to its service. Services (`u-*`) keep their addresses.

| Old address | New address |
|---|---|
| `f-srv-main-start`, `k-srv-main-start-1` … `k-srv-main-start-5` | `w-start-serwera` |
| `f-srv-stop`, `k-srv-stop-1` … `k-srv-stop-2` | `w-start-serwera` |
| `f-srv-http-api`, `k-srv-http-api-1` … `k-srv-http-api-4` | `w-otwarcie` |
| `f-srv-http-claim`, `k-srv-http-claim-1` … `k-srv-http-claim-4` | `w-podjecie` |
| `f-srv-http-result`, `k-srv-http-result-1` … `k-srv-http-result-6` | `w-wynik` |
| `f-srv-http-draft`, `k-srv-http-draft-1` … `k-srv-http-draft-5` | `w-szkic` |
| `f-srv-http-rules`, `k-srv-http-rules-1` … `k-srv-http-rules-3` | `w-zalozenia` |
| `f-srv-http-wiki`, `k-srv-http-wiki-1` … `k-srv-http-wiki-3` | `w-wiki` |
| `f-srv-gh-sync`, `k-srv-gh-sync-1` … `k-srv-gh-sync-4` | `w-github` |
| `f-srv-asst-run`, `k-srv-asst-run-1` … `k-srv-asst-run-6` | `w-asystent` |
| `f-srv-login-codex`, `k-srv-login-codex-1` … `k-srv-login-codex-4` | `w-logowanie-codex` |
| `f-web-open`, `k-web-open-1` … `k-web-open-4` | `w-otwarcie` |
| `f-web-review`, `k-web-review-1` … `k-web-review-3` | `w-szkic` |
| `f-web-tasks`, `k-web-tasks-1` … `k-web-tasks-3` | `w-zadanie` |
| `f-web-wiki`, `k-web-wiki-1` … `k-web-wiki-3` | `w-wiki` |
| `f-web-asst`, `k-web-asst-1` … `k-web-asst-3` | `w-asystent` |
| `f-cli-scan`, `k-cli-scan-1` … `k-cli-scan-4` | `w-skan` |
| `f-cli-export`, `k-cli-export-1` … `k-cli-export-3` | `w-eksport` |
| `f-cli-connect`, `k-cli-connect-1` … `k-cli-connect-3` | `w-polaczenie` |
| `f-hdr-start`, `k-hdr-start-1` … `k-hdr-start-3` | `w-sesja` |
| `f-hdr-prompt`, `k-hdr-prompt-1` … `k-hdr-prompt-4` | `w-podpowiedz` |
| `f-srv-http-stop`, `k-srv-http-stop-1` … `k-srv-http-stop-3` | `w-podpowiedz` |
| `f-hdr-naglowki`, `k-hdr-naglowki-1` … `k-hdr-naglowki-3` | `w-sesja` |
| `p-srv-serve` | `u-srv` |
| `t-srv-stop` | `w-start-serwera` |
| `t-srv-main` | `w-start-serwera` |
| `t-srv-gh` | `w-github` |
| `t-srv-http` | `u-srv` |
| `t-srv-asst` | `w-asystent` |
| `t-srv-login` | `w-logowanie-codex` |
| `p-web-tab` | `u-web` |
| `t-web-ui` | `u-web` |
| `p-hdr-hookp` | `u-hdr` |
| `t-hdr-hook` | `w-sesja` |
| `p-cli-clip` | `u-cli` |
| `t-cli-cli` | `u-cli` |
| `w-sesja` | `w-sesja` (unchanged) |
| `w-zadanie` | `w-zadanie` (unchanged) |
| `w-szkic` | `w-szkic` (unchanged) |
| `w-skan` | `w-skan` (unchanged) |
| `w-asystent` | `w-asystent` (unchanged) |
