# Błąd: wpisy modelu Systemu niezgodne z kodem

`t-blad-wpisy-modelu` · **To do**

- Created by: Claude · zgodność z kodem
- Labels: błąd, wiki
- Map elements: [unit:f-srv-main-start](../map.md#unit:f-srv-main-start), [unit:f-srv-http-api](../map.md#unit:f-srv-http-api), [unit:f-srv-login-codex](../map.md#unit:f-srv-login-codex), [unit:f-web-open](../map.md#unit:f-web-open), [unit:u-hdr](../map.md#unit:u-hdr)

## Description

**Cel.** Wejścia i opisy elementów Systemu wskazują to, co naprawdę jest w kodzie.

**Zakres.** Poprawka treści modelu jednym szkicem, który zatwierdza właściciel:
1. `f-srv-main-start`: wejście „main() w cmd/tenetmap”, a serwer startuje w `cmd/tenetmap-server/main.go`; odnośnik `main.go:29` nie mówi, o który z czterech plików `main.go` chodzi.
2. `f-srv-http-api`: wejście „handler GET /api/…/map”; takiej trasy nie ma, aplikacja czyta `GET /api/state` (`internal/server/server.go:647`).
3. `f-srv-login-codex`: wejście „POST /api/codex/login”; trasa to `/api/agents/login` (`server.go:684` i `1016`).
4. `f-web-open`: wejście „main.tsx → App”; aplikacja buduje się z `src/app.jsx` (`package.json:6`).
5. Usługa `u-hdr` (mcp-headers) jest opisana jako hook sesji, a `f-hdr-start` ma odnośnik `cmd/mcp-headers/main.go`. Hooki to polecenia `curl` do `POST /api/hook/…`, które zapisuje `tenetmap connect` (`cmd/tenetmap/connect.go:54`) i obsługuje serwer (`server.go:440`); `mcp-headers` tylko podaje nagłówki z tokenem dla `headersHelper`.
6. Listy `areas` i `code_exchanges` wracają z `get_units`, ale nie czyta ich żaden kod; wzorzec `entries` wymiany `api` używa `(?!…)`, czego `regexp` w Go nie obsługuje.

**Do rozważenia.** Punkt 5 zmienia przypisanie `f-hdr-start` i `f-hdr-prompt` (hooki obsługuje serwer). Punkt 6 łączy się z etapem 2 planu zgodności, gdzie te listy stają się regułami skanu.

## Acceptance criterion

Szkic poprawiający punkty 1–5 jest zatwierdzony przez właściciela; każde poprawione wejście da się znaleźć w kodzie przez grep; wzorce w modelu kompilują się w Go albo listy z punktu 6 są usunięte.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task
