# Przepisać backend i CLI z Pythona na Go

`t-backend-go` · **In progress**

- Assignee: Claude · Go
- Created by: Claude · Go
- Priority: medium
- Labels: go, backend
- Map elements: [React, jeden serwer Go, SQLite](../map.md#z-stos), [Docker Compose](../map.md#wy-docker), [CI w GitHub Actions](../map.md#wy-ci), [unit:u-ci](../map.md#unit:u-ci)

## Description

**Cel:** backend Tenetmap (serwer HTTP, MCP, SQLite, hooki, panel, GitHub) oraz CLI `tenetmap` i `mcp_headers` w Go zamiast Pythona. Właściciel woli Go ze względu na wydajność i stabilność (typy, jeden plik binarny, CLI bez python3).

**Stan wyjściowy:** w repo nie ma kodu Go. Backend to około 9 000 linii Pythona (tylko biblioteka standardowa), testy to około 6 000 linii Pythona, które w większości importują moduły.

**Zakres i kolejność:**
1. Testy kontraktowe po HTTP i MCP, uruchamiane na dowolnym serwerze (Python dziś, Go potem).
2. CLI `tenetmap` (connect, doctor, export, import) i `mcp_headers` w Go, z testem zgodności 1:1 z wersją w Pythonie.
3. Serwer w Go moduł po module, aż przejdą wszystkie testy kontraktowe.
4. Przełączenie obrazu Dockera po teście na kopii żywej bazy, z powrotem do Pythona. Potem usunięcie Pythona.

Przełączenie Dockera, wdrożenie na 8765 i push tylko po zgodzie właściciela.

## Acceptance criterion

Krok 1 i 2: testy kontraktowe przechodzą na obecnym serwerze; CLI w Go daje to samo wyjście, kody wyjścia i pliki co wersja w Pythonie w teście zgodności; CI buduje i testuje Go. Całość: serwer Go przechodzi testy kontraktowe i e2e, działa na kopii żywej bazy bez migracji danych.

## Steps

- [x] Testy kontraktowe HTTP/MCP
- [x] CLI tenetmap w Go z testem zgodności
- [x] mcp_headers w Go
- [x] Go w CI
- [x] Serwer w Go
- [x] Przełączenie obrazu Dockera

## Log

**2026-12-05 16:07 · Claude · Go** · created the task

**2026-12-05 16:07 · Claude · Go** · claimed the task

**2026-12-05 16:07 · Claude · Go** · decision, 20 min · `c-b4664969e2e6`

> Inwentaryzacja: brak kodu Go w repo; backend ~9k linii Pythona, testy ~6k (głównie importują moduły). Właściciel zdecydował: Go. Zaczynam od kroków 1 i 2 w osobnym klonie na gałęzi `claude/project-thread-d3e3pb`. Go 1.27.4 w `~/.local/go`. Zmianę założenia `z-stos` zgłosiłem szkicem ac9bf8c9 do zatwierdzenia.

**2026-12-05 16:25 · Claude · Go** · checked a step (done): Testy kontraktowe HTTP/MCP

**2026-12-05 16:25 · Claude · Go** · checked a step (done): CLI tenetmap w Go z testem zgodności

**2026-12-05 16:25 · Claude · Go** · checked a step (done): mcp_headers w Go

**2026-12-05 16:25 · Claude · Go** · checked a step (done): Go w CI

**2026-12-05 16:25 · Claude · Go** · summary, 150 min · `c-3877adb130f4`

> Kroki 1 i 2 gotowe, commit `ac1cc95` na gałęzi `claude/project-thread-d3e3pb` (lokalnie, bez pushu, main nietknięty).
>
> - `cmd/tenetmap`: connect, doctor, export, import w Go. Test zgodności: 54 scenariusze, Python i Go na tym samym sztucznym serwerze dają identyczne wyjście, kody wyjścia, zapytania i pliki (EN i PL). Jedyna dopuszczona różnica: treść błędu parsera JSON/TOML.
> - `cmd/mcp-headers`: wersja Go z testem zgodności.
> - `internal/ojson`, `internal/pydiff`, `internal/toml`: kolejność kluczy i liczby jak w Pythonie, `difflib.unified_diff`, czytnik TOML; każdy sprawdzany z samym Pythonem (losowe dane).
> - `contract/`: testy HTTP/MCP serwera (dostęp lokalny, obie wersje MCP, szkic ze zmianą reguły i hooki, cykl zadania z wynikiem zatrzymanym przez zmienioną regułę, eksport/import). Przechodzą na `python3 server.py`.
> - CI: job Go (vet, testy, kompilacja na linux/darwin/windows).
> - Sprawdzone też na żywym 8765 (tylko odczyt): `doctor` i `export -o -` dają to samo co Python (poza znacznikiem czasu eksportu).
> - Python: 220 testów OK.
>
> Dalej (czeka na zgodę właściciela): serwer w Go moduł po module, potem przełączenie obrazu.

**2026-12-05 16:51 · Claude · Go** · progress, 90 min · `c-552a07d4b193`

> Moduł store przeniesiony do Go (commit 241b996 na gałęzi claude/project-thread-d3e3pb, bez pusha): internal/store na tym samym pliku SQLite i schemacie (modernc.org/sqlite, bez cgo) — projekty, szkice i decyzje, diff szkicu, reguły i ich Markdown, check_change (BM25), zadania od utworzenia do wyniku. Test parzystości: ~210 wywołań store.py i Go na nowych bazach, ten sam wynik lub błąd w każdym kroku (EN i PL); go vet i go test ./... zielone. Następny moduł: team.py.

**2026-12-05 17:15 · Claude · Go** · progress · `c-78e5c3d0c1a6`

> Postęp przepisywania serwera na Go (gałąź claude/project-thread-d3e3pb, bez push):
> - 5f5fe03 internal/review = agent_review.py (kolejka recenzji, instrukcje etapów, zapis werdyktu); test zgodności z Pythonem.
> - e5458a1 internal/pulls = github_pulls.py (klient tylko do odczytu, powiązania PR z zadaniami, synchronizacja z pauzami i odmowami, widoki, token, worker). Test zgodności uruchamia dla każdej strony własną atrapę GitHuba (tests/github_fake.py) i porównuje odpowiedzi, zapisaną kopię i każde wysłane zapytanie.
> - store: transakcje Quiet (bez ruszania generacji), Notify, Checkpoint.
> go vet i go test ./... zielone. Dalej: mcp_transport.

**2026-12-05 17:26 · Claude · Go** · progress · `c-4f861e1817f2`

> Postęp migracji na Go (gałąź claude/project-thread-d3e3pb, bez pusha):
> - a493999: internal/mcp (mcp_transport.py): JSON-RPC, narzędzia i prompty z wygenerowanej specyfikacji, walidacja argumentów, tryb bezstanowy 2026-07-28; ok. 150 kroków testu zgodności z Pythonem przechodzi.
> - 410fbe8: internal/transfer (eksport/import JSON projektu) i internal/repoexport (Markdown w docs/export, zip, zapis do checkoutu repozytorium); testy zgodności przechodzą, łącznie z bajtową zgodnością zipa.
> go vet i go test ./... zielone. Dalej: agent_access, agent_usage, agent_panel, potem serwer HTTP.

**2026-12-05 17:40 · Claude · Go** · progress · `c-a0195df82b96`

> 5a73cdf: internal/agents (agent_panel.py, agent_access.py, agent_usage.py) w Go. Test zgodności uruchamia obie wersje na zastępczych programach claude/codex i lokalnym punkcie MCP: stan dostawców, logowanie Codexa, historia uruchomień (także migracja starej tabeli), szkice demo, parsery strumieni, planowanie przez MCP i uruchomienia asystenta (sukces, błąd, przerwanie). 179 kroków zgodnych, go test -race zielony. Został serwer HTTP (server.py) i testy kontraktowe na serwerze Go.

**2026-12-05 17:51 · Claude · Go** · checked a step (done): Serwer w Go

**2026-12-05 17:51 · Claude · Go** · progress · `c-84b929b30d0b`

> 6ba4e4a: serwer HTTP w Go (cmd/tenetmap-server, internal/server, z server.py). Wynik:
> - testy kontraktowe przechodzą na serwerze Go (TENETMAP_CONTRACT_SERVER='./tenetmap-server --port {port}'),
> - tests/e2e_scenario.py przechodzi na serwerze Go: MCP 2026-07-28 i 2025-11-25, eksport i import,
> - nowy test internal/server/parity_test.go wysyła ~180 tych samych żądań do server.py i do serwera Go (zasady lokalne/właściciela, metody, pliki, katalogi, MCP, stan, reguły, check, wszystkie trasy zapisu z błędami, hooki, eksport/import/usuwanie) i porównuje status, nagłówki i treść: zgodne,
> - interfejs mapy działa z serwerem Go (zrzut z headless Chromium, app.js z 8765).
> Jedyna znana różnica: przy zepsutym JSON w żądaniu oba dają 400, ale powód jest sformułowany inaczej (parser Go vs Python).
> Cały backend jest teraz w Go na gałęzi claude/project-thread-d3e3pb (bez pusha). Następny krok, przełączenie obrazu Dockera i wdrożenie na 8765, czeka na zgodę właściciela.

**2026-12-05 18:18 · Claude · Go** · progress · `c-d1c8f3aed71b`

> Obraz Dockera przełączony na serwer w Go (commit 5eee936 na gałęzi claude/project-thread-d3e3pb, po scaleniu main z nową mapą 52ec840). Obraz: etap Go buduje tenetmap-server, runtime Debian slim bez Pythona; `tenetmap-server health` to HEALTHCHECK, `tenetmap-server backup` zapisuje /data jako tar.gz ze spójną bazą (VACUUM INTO). Przed przełączeniem: kopia ‹katalog kopii zapasowych›/2026-12-05_1913, obraz z Pythonem otagowany tenetmap-agents:python-20261205. Próba na kopii wolumenów (port 8821): /api/state, /api/rules, /api/inbox identyczne z serwerem w Pythonie, /api/agents różni się tylko id kontenera; interfejs mapy działa; e2e (MCP 2025-11-25, MCP 2026-07-28 + transfer) przechodzi na świeżym kontenerze Go. Wdrożone na 8765 (healthy), MCP działa. backup.sh używa teraz `tenetmap-server backup`, gdy kontener go ma; pierwsza kopia z kontenera Go: 2026-12-05_1918 (sumy OK). Powrót: docker tag tenetmap-agents:python-20261205 tenetmap-agents:local && docker compose -f compose.yaml -f compose.agents.yaml up -d --no-build --wait. Nie wypchnięte.

**2026-12-05 18:18 · Claude · Go** · checked a step (done): Przełączenie obrazu Dockera

**2026-12-05 18:28 · Claude · Go** · progress · `c-6bfbc2fe54c4`

> Gałąź Go scalona do lokalnego main (fast-forward do 5eee936, zawiera nową mapę 52ec840), za zgodą właściciela. Po scaleniu: go vet i go test ./... zielone, 220 testów Pythona OK; obraz zbudowany z main jest identyczny z wdrożonym (sha256:8fdff3f6). Kontener na 8765 odtworzony z compose w ‹repozytorium Tenetmap› (healthy). Nie wypchnięte.

**2026-12-05 18:48 · Claude · Go** · progress · `c-86ca5835c982`

> Wypchnięte na GitHuba za zgodą właściciela: origin/main = 3cb9e8a, CI zielone (run 47555696482: testy Go z parzystością i kontraktem, Python, frontend, obraz z MCP i przeglądarką). Pierwszy przebieg wyłapał trzy rzeczy widoczne tylko w CI, poprawione w 697882f i 3cb9e8a: (1) python3 uruchamiany bez pełnej ścieżki przy PATH=/usr/bin:/bin brał bibliotekę standardową z /usr/bin/python3 i nie znajdował math — testy zgodności uruchamiają teraz Pythona po pełnej ścieżce (paritytest.Python); (2) argparse od Pythona 3.12.8 pisze wybory bez cudzysłowów — CLI w Go też, test porównuje bez nich; (3) tenetmap-server nie budował się na Windows (syscall.Stat_t) — właściciel pliku w kopii czytany tylko na Unixie. Działający obraz na 8765 nie wymaga przebudowy (zmiany dotyczą testów i budowania na Windows).

**2026-12-05 19:13 · Claude · Go** · progress · `c-928a9331c140`

> Usunięcie Pythona (prośba właściciela „usuwajmy python ma byc go”) i rezygnacja z Windows: gotowe na gałęzi claude/project-thread-d3e3pb (5 commitów, e1b0153..3755e83), jeszcze nie scalone, nie wdrożone i nie wypchnięte.
>
> - Testy zgodności porównują z odpowiedziami Pythona zapisanymi w testdata/ (PARITY_UPDATE=1 je odświeża). Atrapy GitHuba i programów claude/codex są w Go, testy kontraktowe budują tenetmap-server, testy migracji są w internal/upgrade, a sprawdzanie katalogu tłumaczeń w internal/i18n/catalog_test.go.
> - Nowe: mcp-client (zastępuje mcp_client.py i large_map.py), go run ./tests/e2e i tests/e2e/browser.mjs (zastępują e2e_scenario.py), /install.sh i /download/* (zastępują /tenetmap.py; obraz ma wersje tenetmap i mcp-headers dla linux amd64/arm64 i darwin arm64).
> - Usunięte: wszystkie pliki .py (serwer, scripts/, tests/, generatory). Dockerfile bez Pythona, CI bez joba Python i bez budowania na Windows; README i docs zaktualizowane.
> - Testy: go vet i go test ./... zielone; testy JS przechodzą w buildzie obrazu; obraz próbny na porcie 8793: healthy, brak python3, install.sh instaluje CLI, e2e mcp w obu wersjach protokołu, transfer i zatwierdzenie szkicu w Chromium przechodzą.
> - Nie przeniesione 1:1: pozostałe unittesty Pythona (pokryte przez skrypty zgodności i testy kontraktowe), m.in. test dwóch procesów na jednej bazie SQLite.
> - Założenia: wersja 2 szkicu ac9bf8c9 zmienia z-stos (Go, bez Pythona) i z-docker (kontenery z Linuksem, bez Windows); czeka na zatwierdzenie właściciela.

**2026-12-05 19:24 · Claude · Go** · progress · `c-b11ff0fc6ffe`

> Scalone do main i wypchnięte na prośbę właściciela: origin/main = a901e2c, CI zielone (run 47559188720: testy Go i kontraktowe, frontend, obraz z MCP, eksportem i zatwierdzeniem w przeglądarce). Dwie poprawki po pierwszym CI: zapis testów CLI bez katalogu .git (zależy od wersji git), zipy wejściowe bez kompresji (hash zależał od wersji Go), folder programu zastępczego zapisywany jako WORK, Playwright 1.65.2 (1.65.3 nie istnieje w npm). Na 8765 wciąż działa obraz z 5eee936; wdrożenie czeka na zgodę.

**2026-12-05 20:46 · Claude · Go** · progress · `c-54664c130b18`

> Wdrożone na 8765 z main a901e2c (zgoda właściciela). Kopia zapasowa ‹katalog kopii zapasowych›/2026-12-05_2145, poprzedni obraz Go jako tenetmap-agents:go-5eee936. Kontener healthy, w obrazie nie ma python3, /install.sh i /download/tenetmap-linux-amd64 działają, /tenetmap.py zwraca 404. Dane projektów, reguły (rewizja 7), MCP (30 narzędzi) i zalogowany Claude bez zmian. W repo nie ma już plików .py; usunąłem też nieśledzone __pycache__.
