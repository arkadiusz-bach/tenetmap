---
id: U-hdr-1
title: "Hook jest cienki i nie zależy od ścieżki $HOME/mapaprojektu."
status: accepted
level: service
element: u-hdr
place: "mcp-headers"
state: in the code
source: "cmd/tenetmap/connect.go:53"
---

# Hook jest cienki i nie zależy od ścieżki $HOME/mapaprojektu.

Service [mcp-headers](../system/hdr.md)

To, co Tenetmap dopisuje do Claude Code i Codex w repozytorium projektu, ma być cienkie: hook tylko przekazuje zapytanie do serwera, a cała logika jest w serwerze. Nic nie zależy od tego, gdzie leży kopia Tenetmap (np. `$HOME/mapaprojektu`).

## Co obowiązuje
- Roadmapa, etap C.3 (gotowe): hooki wysyłają zapytanie do serwera, więc nie zależą od miejsca instalacji Tenetmap. Ryzyka: format hooków i MCP w Claude Code i Codex się zmienia, dlatego hooki pozostają cienkie, a `tenetmap doctor` i CI sprawdzają je na bieżących wersjach.
- agents.pl.md, „Hooki bez ścieżek”: hook to jedno polecenie `curl`, które wysyła do serwera JSON od klienta i wypisuje odpowiedź.
- `tenetmap connect` zapisuje hooki `session-start`, `prompt` i `stop` jako `curl … /api/hook/<zdarzenie>?project=…&client=…; exit 0`. Hook nigdy nie blokuje promptu; gdy mapa nie odpowiada na starcie sesji, wypisuje ostrzeżenie dla agenta.
- Token MCP czyta `sh -c 'cat "${XDG_CONFIG_HOME:-$HOME/.config}/tenetmap/headers/<projekt>--<klient>.json"'` (`headersHelper` w Claude Code, `http_headers_helper` w Codex). `$HOME` rozwija się na komputerze każdej osoby, więc pliki w repozytorium są takie same dla wszystkich.

## Dlaczego
- Pliki w repozytorium można zatwierdzić w git i współdzielić; nie mogą zawierać ścieżek jednej osoby ani tokenów.
- Cienki hook nie psuje się, gdy zmienia się Tenetmap: nowa logika wchodzi po stronie serwera, bez ponownego `connect`.

## Skutki dla kodu i agentów
- Logikę hooków (spis założeń, skrzynka, wzmianki) zmienia się w `internal/hooks` na serwerze, nie w poleceniu hooka.
- Każda zmiana polecenia hooka wymaga ponownego zatwierdzenia w Codex (`/hooks`), więc warto jej unikać.

## Granice i wyjątki
- Program `mcp-headers` (usługa „hdr”) nie jest hookiem i `tenetmap connect` go nie używa. To starszy pomocnik `headersHelper` dla ręcznej konfiguracji (README): token bierze z `TENETMAP_TOKEN`, z `.local/<nazwa>.token` w katalogu z `compose.yaml` powyżej programu albo bieżącego katalogu, albo przez `docker compose exec`. Bez `TENETMAP_TOKEN`/`TENETMAP_ROOT` zależy więc od miejsca kopii Tenetmap.
- Hooki wymagają programu `curl`.
- Oznaczenie „plan” jest nieaktualne: dla `tenetmap connect` reguła działa w kodzie.

## W kodzie
- `cmd/tenetmap/connect.go:49` `helperCommand`: token z `~/.config/tenetmap/headers/`
- `cmd/tenetmap/connect.go:53` `hookCommand`: jedno polecenie `curl`
- `cmd/tenetmap/connect.go:71` `hookGroups`: `session-start`, `prompt`, `stop`
- `internal/hooks/hooks.go:205` `SessionStart`: logika po stronie serwera
- `cmd/mcp-headers/main.go:31` `root`: szukanie `compose.yaml`; `:64` `token`; `:79` `docker compose exec`
