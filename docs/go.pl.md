# Przejście serwera i wiersza poleceń z Pythona na Go

Wersja angielska: [go.md](go.md).

Właściciel zdecydował 5 grudnia 2026 r., że backend i wiersz poleceń Tenetmap przechodzą z Pythona na Go, dla wydajności i stabilności: statyczne typy, jeden plik binarny i wiersz poleceń, który nie wymaga python3 na komputerze użytkownika. Pracę prowadzi zadanie `t-backend-go` w projekcie `tenetmap`. Tam też czeka na recenzję właściciela zmiana założenia „React, jeden serwer Python, SQLite”.

## Zasada: to samo zachowanie, sprawdzane tymi samymi testami

Go nie zaimportuje modułów Pythona, więc przejście odbywa się za testami, które widzą obie wersje z zewnątrz:

- **Testy zgodności** uruchamiają program w Pythonie i jego wersję w Go na tych samych danych i wymagają tego samego wyjścia, kodu wyjścia, zapytań i plików. `cmd/tenetmap/parity_test.go` ma 54 scenariusze `tenetmap connect`, `doctor`, `export` i `import` na sztucznym serwerze, po angielsku i po polsku. Jedyna dopuszczalna różnica to treść błędu samego parsera, np. w którym miejscu zepsuty plik JSON jest niepoprawny. `cmd/mcp-headers` ma test tego samego rodzaju.
- **Testy kontraktowe** w `contract/` rozmawiają z serwerem tylko po HTTP i MCP: zasady dostępu tylko lokalnego i tylko dla właściciela, stan i reguły projektu, obie wersje protokołu MCP, szkic ze zmianą reguły i jego zatwierdzenie, hooki, które mówią działającej sesji o zmianie, zadanie od utworzenia do akceptacji (także wynik zatrzymany przez regułę zmienioną w trakcie pracy), eksport i import. Domyślnie uruchamiają `python3 server.py`; `TENETMAP_CONTRACT_SERVER='./tenetmap-server --port {port}'` uruchamia je na serwerze w Go i tam też przechodzą.
- Pomocnicze pakiety, które odtwarzają formaty Pythona, są sprawdzane z samym Pythonem: `internal/ojson` (JSON z zachowaną kolejnością kluczy i liczbami zapisanymi jak w Pythonie), `internal/pydiff` (`difflib.unified_diff`) i `internal/toml` (to, co przyjmuje `tomllib`).

## Kroki

1. **Testy kontraktowe** serwera. Gotowe dla głównych ścieżek; każdy moduł serwera dokłada własne przed przeniesieniem.
2. **Wiersz poleceń w Go**: `cmd/tenetmap` i `cmd/mcp-headers`. Gotowe. Wersje w Pythonie zostają, dopóki serwer nie udostępnia binariów Go (dziś `python3 <(curl …/tenetmap.py)`).
3. **Serwer w Go**, moduł po module (magazyn i migracje, zespół i zadania, MCP, hooki, eksport i import, pull requesty z GitHuba, panel asystenta), aż przejdą testy kontraktowe i `tests/e2e_scenario.py`. SQLite wymaga sterownika spoza biblioteki standardowej: `modernc.org/sqlite`, w czystym Go, bez cgo. Plik bazy i jej schemat zostają bez zmian, więc żywe dane nie wymagają migracji. Właściciel zgodził się 2026-12-05; PostgreSQL to osobny krok po tym.
   - **Magazyn** (`internal/store`, z `store.py`): gotowy. `internal/store/parity_test.go` wykonuje skrypt około 200 wywołań (szkice, decyzje, reguły i ich Markdown, `check_change`, zadania od utworzenia do wyniku, błędy po angielsku i po polsku) w `store.py` i w Go, każde na nowej bazie, i wymaga tego samego wyniku lub błędu w każdym kroku. Skrypt zapisuje `testdata/gen_steps.py`.
   - **Zespół** (`internal/team`, z `team.py`): gotowy, z takim samym testem (około 160 wywołań: uczestnicy i tokeny, tablica właściciela, propozycje zmian zadań, komentarze i wzmianki, pytania). Te testy uruchamia `internal/paritytest`.
   - **Skrzynki i ustawienia projektu** (`internal/inbox` z `inbox.py` i `agent_inbox.py`, `internal/settings` z `project_settings.py`): gotowe, sprawdzane razem jednym skryptem; `internal/paritytest/run.py` wywołuje w takich skryptach dowolną funkcję modułów serwera w Pythonie.
   - **Hooki sesji** (`internal/hooks`, z `agent_hooks.py`): gotowe; skrypt obejmuje start sesji, prompty ze zmienionymi i pasującymi założeniami, wzmianki i skrzynkę agenta, decyzję Stop oraz spis na tyle długi, że trzeba go skrócić.
   - **Recenzje agentów** (`internal/review`, z `agent_review.py`): gotowe; skrypt obejmuje kolejkę jednego i wszystkich projektów, instrukcje obu etapów, każdą odmowę recenzji i przycięcie do dziesięciu ostatnich.
   - **Pull requesty z GitHuba** (`internal/pulls`, z `github_pulls.py`): gotowe; obie wersje rozmawiają z własną atrapą GitHuba (`tests/github_fake.py`), a test porównuje odpowiedzi, zapisaną kopię i każde wysłane zapytanie: powiązania przez tytuł, gałąź, opis, przypięcie, wynik i commit, testy i statusy, recenzje, prywatne repozytorium z tokenem fine-grained, błąd serwera, limit, przeniesione repozytorium, odłączenie i sprzątanie.
   - **Punkt MCP** (`internal/mcp`, z `mcp_transport.py`): gotowe; schematy narzędzi i prompty są w `internal/mcp/spec.json`, zapisywanym z Pythona przez `testdata/gen_spec.py`. Skrypt wysyła żądania JSON-RPC obu epok protokołu: błędne wiadomości, każde narzędzie z kontrolą argumentów, zakres połączenia agenta, prompty oraz nagłówki i `_meta` wersji 2026-07-28.
   - **Eksport i import** (`internal/transfer`, `internal/repoexport`, z `transfer.py` i `repo_export.py`): gotowe; skrypty eksportują i importują projekty (także kopie pod nowym ID, próby na sucho i około siedemdziesięciu zepsutych dokumentów), składają eksport Markdown projektu z historią i zapisują go do katalogu, do zipa i do checkoutu repozytorium projektu. Archiwa zip porównuje się po wpisach, bo Go i Python kompresują inaczej.
   - **Panel, dostęp i zużycie agentów** (`internal/agents`, z `agent_panel.py`, `agent_access.py` i `agent_usage.py`): gotowe; obie wersje uruchamiają zastępcze programy `claude` i `codex` (`testdata/fakecli.py`) i własny lokalny punkt MCP. Skrypt obejmuje stan dostawców (wersje, modele, logowania, klucze API), logowanie Codexa z linkiem i kodem, historię uruchomień asystenta na starszej tabeli, szkice lokalnego demo, oba parsery strumieni, szkice planowane przez MCP przez demo i CLI oraz uruchomienia asystenta, które kończą się, zawodzą i są przerywane.
   - **Serwer HTTP** (`internal/server` i `cmd/tenetmap-server`, z `server.py`): gotowe. `internal/server/parity_test.go` wysyła ten sam skrypt około 180 żądań (zasady dostępu tylko lokalnego i tylko dla właściciela, metody, pliki interfejsu, katalogi tłumaczeń, MCP, stan, reguły i sprawdzanie zmian, każda trasa zapisu z jej błędami, hooki, eksport, import i usuwanie projektu) do `server.py` i do serwera w Go, każdy z własnym stanem, i wymaga tego samego statusu, nagłówków i treści. Testy kontraktowe i `tests/e2e_scenario.py` (MCP w obu wersjach protokołu, eksport i import) przechodzą na serwerze w Go, a interfejs mapy z nim działa. Zepsuty JSON w żądaniu dostaje 400 od obu, z powodem opisanym słowami każdego parsera.
4. **Przełączenie obrazu Dockera**: gotowe 2026-12-05. Obraz buduje `tenetmap-server` w etapie z Go i uruchamia go na Debianie slim, bez Pythona. Sprawdzony na kopii żywych danych (ten sam stan, reguły i skrzynka co z serwerem w Pythonie, interfejs mapy, kopia zapasowa), potem wdrożony na 8765; obraz z Pythonem zostaje jako `tenetmap-agents:python-20261205` do powrotu. `tenetmap-server health` to sprawdzenie zdrowia kontenera, a `tenetmap-server backup` zapisuje folder stanu jako tar.gz ze spójnymi bazami, dla skryptu kopii. Kod w Pythonie i jego testy znikną w późniejszym kroku; do tego czasu są wzorcem dla testów zgodności.

PostgreSQL to osobny, późniejszy krok.

## Budowanie i testy

```sh
go test ./...                       # testy zgodności i kontraktowe wymagają python3
go build -o tenetmap ./cmd/tenetmap  # wiersz poleceń, np. ./tenetmap doctor
go build -o tenetmap-server ./cmd/tenetmap-server
./tenetmap-server --port 8765 --root .  # jak python3 server.py: web/ i scripts/ z --root, stan w MAP_STATE_DIR
```
