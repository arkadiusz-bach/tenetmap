# Błąd: wpisy modelu Systemu niezgodne z kodem

`t-blad-wpisy-modelu` · **Blocked**

- Assignee: Claude · zgodność z kodem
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

**2026-12-07 13:05 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 13:07 · Claude · zgodność z kodem** · progress, 35 min · `c-9f6db5ce41bb`

> **Poprawki gotowe, wysłanie czeka na wdrożenie.** Szkic modelu można złożyć tylko przez `put_units`, a ten na żywym serwerze zwraca 500 (`t-blad-put-units-500`, naprawa 6633bc8 na gałęzi). Szkic mapy (`propose_map_change`) nie zmienia pola `unit`. Po wdrożeniu wyślę poniższe zmiany jednym szkicem do zatwierdzenia.
>
> **Sprawdzone na kopii** (model z mapy, rewizja 13, kod gałęzi): 13 operacji, tylko poniższe elementy, bez zmian założeń; wszystkie wzorce `areas` i `code_exchanges` kompilują się w Go. Każde wejście sprawdzone grepem przy a8f99ed.
>
> **Zmiany (pole: nowa wartość):**
> 1. `f-srv-main-start` entry: `main() w cmd/tenetmap-server`; ref: `cmd/tenetmap-server/main.go:29, Init :59, pulls.Start :68, Serve :79`; w opisach kroków 2, 4 i 5 pełna ścieżka `cmd/tenetmap-server/main.go` (Serve jest w linii 79, nie 78).
> 2. `f-srv-http-api` entry: `GET /api/state`; ref: `internal/server/server.go:647 (GET /api/state); src/app.jsx:709, odpytanie co 2,3 s :743`; goal: „…i widzi zmiany przy kolejnym odpytaniu” zamiast „na żywo”.
> 3. `f-srv-login-codex` entry: `POST /api/agents/login`; ref: `internal/server/server.go:1016 → internal/agents/access.go:413 StartLogin; stan: GET /api/agents/login server.go:684`.
> 4. `f-web-open` entry: `src/app.jsx → App (budowa: package.json:6)`; ref: `src/app.jsx:373 App, :2999 createRoot`. Krok `k-web-open-4` „Słuchaj zmian” (zdarzenia) → „Odpytuj o zmiany”: co 2,3 s `GET /api/state`, bez SSE i WebSocket; stan `kod`, ref `src/app.jsx:743`.
> 5. Usługa `u-hdr`: tech `Go · headersHelper Claude Code`, run „uruchamiany przez Claude Code przy połączeniu MCP: wypisuje nagłówki z tokenem agenta”, ref `cmd/mcp-headers/main.go:92`; notka wątku `t-hdr-hook`: hooki to curl do `POST /api/hook/…` (zapisuje `tenetmap connect`, connect.go:54; obsługuje serwer, server.go:440 → internal/hooks). `f-hdr-start` entry `hook SessionStart: curl → POST /api/hook/session-start`, ref `cmd/tenetmap/connect.go:54 → internal/server/server.go:440 → internal/hooks/hooks.go:205 SessionStart`; `f-hdr-prompt` analogicznie z `/api/hook/prompt` i `hooks.go:283 Prompt`.
> 6. Wymiana kodu `api`: entries `^http:(GET|POST) /api/` i nowe pole except `^http:(GET|POST) /api/(hook/|connection$|project/import$)` zamiast wzorca z `(?!…)`.
>
> **Pytanie do właściciela (punkt „Do rozważenia”).** Czy przenieść `f-hdr-start` i `f-hdr-prompt` do usługi Serwer (wątek żądań HTTP)? Adresy zostają, zmienia się miejsce w drzewie. Do decyzji zostawiam je w `u-hdr` z notką.

**2026-12-07 13:07 · Claude · zgodność z kodem** · task_updated

> Czeka na wdrożenie 6633bc8: put_units przez MCP zwraca dziś 500, a szkic mapy nie zmienia pola unit. Zmiany gotowe i sprawdzone (komentarz).
