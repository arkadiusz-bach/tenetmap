# Serwer tenetmap

`u-srv` · service · in the code · [System of Tenetmap](../system.md)

- Technology: Go 1.26 · net/http · modernc.org/sqlite
- Runs as: cmd/tenetmap-server, kontener Docker z wolumenem tenetmap_data
- Where: kontener tenetmap, port 8765; dane w wolumenie /data

## Zamykanie

`t-srv-stop` · proces: tenetmap-server · in the code

gorutyna czekająca na sygnał

<a id="f-srv-stop"></a>
### Zamknięcie po sygnale

`f-srv-stop` · in the code · entry: gorutyna w main.go:73

Serwer kończy pracę czysto po sygnale.

```mermaid
sequenceDiagram
  participant p0 as Gorutyna główna
  participant p1 as Żądania HTTP · API
  participant p2 as Pętla GitHuba
  participant p3 as SQLite
  Note over p0,p3: 1. Czekaj na sygnał
  p0->>p0: signal.Notify
  Note over p0,p3: 2. Zatrzymaj serwer
  p0->>p1: Shutdown(ctx)
  p0->>p2: cancel()?
  p0->>p3: Close()?
```

1. **Czekaj na sygnał**: Osobna gorutyna czeka na SIGINT albo SIGTERM. To punkt styku z gorutyną główną.
2. **Zatrzymaj serwer**: Zamyka serwer HTTP z limitem czasu; do sprawdzenia, czy anuluje pętlę GitHuba i zamyka bazę.

## Gorutyna główna

`t-srv-main` · proces: tenetmap-server · in the code

Init, pętla GitHuba, Serve

<a id="f-srv-main-start"></a>
### Start serwera

`f-srv-main-start` · in the code · entry: main() w cmd/tenetmap-server

Serwer gotowy do przyjmowania żądań z aplikacji, agentów i CLI.

```mermaid
sequenceDiagram
  participant p0 as Gorutyna główna
  participant p1 as SQLite
  participant p2 as Żądania HTTP · API
  participant p3 as Pętla GitHuba
  Note over p0,p3: 1. Wczytaj ustawienia
  p0->>p0: flagi + zmienne
  Note over p0,p3: 2. Otwórz bazę i migruj
  p0->>p1: open + PRAGMA user_version
  p1-->>p0: wersja schematu
  p0->>p1: migracje N+1…
  Note over p0,p3: 3. Zarejestruj trasy
  p0->>p2: /api, /mcp, /
  Note over p0,p3: 4. Uruchom pętlę GitHuba
  p0->>p3: pulls.Start → go pętla
  Note over p0,p3: 5. Nasłuchuj
  p0->>p2: httpServer.Serve()
```

1. **Wczytaj ustawienia**: Serwer czyta adres nasłuchu, katalog danych i tokeny z flag oraz zmiennych środowiska.
2. **Otwórz bazę i migruj**: s.Init (w main, cmd/tenetmap-server/main.go) otwiera SQLite (modernc.org/sqlite) w wolumenie danych; do sprawdzenia, jak działają migracje.
3. **Zarejestruj trasy**: Router dostaje /api dla aplikacji, /mcp dla agentów i pliki zbudowanej aplikacji React.
4. **Uruchom pętlę GitHuba**: pulls.Start (w main, cmd/tenetmap-server/main.go) uruchamia gorutynę pętli; rozmowy asystenta startują dopiero na żądanie (go drive w StartAssistant, internal/agents/assistant.go). To punkt styku.
5. **Nasłuchuj**: httpServer.Serve (w main, cmd/tenetmap-server/main.go); każde żądanie dostaje własną gorutynę na torze „Żądania HTTP”.

## Pętla GitHuba

`t-srv-gh` · proces: tenetmap-server · in the code

tor w tle, co 60 s, wyłącza TENETMAP_GITHUB=off

<a id="f-srv-gh-sync"></a>
### Synchronizacja z GitHubem

`f-srv-gh-sync` · in the code · entry: pętla w gorutynie

Stan PR i recenzji jest widoczny przy zadaniach.

```mermaid
sequenceDiagram
  participant p0 as Pętla GitHuba
  participant p1 as GitHub
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  participant p4 as Odpytywanie
  Note over p0,p4: 1. Czekaj na takt
  p0->>p0: ticker 60 s
  Note over p0,p4: 2. Pobierz stan PR
  p0->>p1: GET /repos/…/pulls/{n}
  p1-->>p0: stan, recenzje
  Note over p0,p4: 3. Zapisz stan
  p0->>p2: savePR()
  p2->>p3: UPDATE pr
  Note over p0,p4: 4. Powiadom
  p2->>p4: stan pr.updated (odczyt przy odpytaniu)
```

1. **Czekaj na takt**: Pętla budzi się co 60 s (pulls.go:46); TENETMAP_GITHUB=off ją wyłącza.
2. **Pobierz stan PR**: Odczyt PR, recenzji i scalenia dla zadań, które mają powiązany PR.
3. **Zapisz stan**: Zapis idzie przez tę samą warstwę zapisu co żądania HTTP. To punkt styku z torem żądań.
4. **Powiadom**: Zdarzenie o zmianie PR trafia do aplikacji.

## Żądania HTTP

`t-srv-http` · proces: tenetmap-server · in the code

gorutyna na żądanie, /api i /mcp

<a id="f-srv-http-api"></a>
### API mapy dla aplikacji

`f-srv-http-api` · in the code · entry: GET /api/state

Aplikacja dostaje mapę z pracą (zadania, szkice, pytania) i widzi zmiany przy kolejnym odpytaniu.

```mermaid
sequenceDiagram
  participant p0 as Aplikacja
  participant p1 as Żądania HTTP · API
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  participant p4 as Odpytywanie
  Note over p0,p4: 1. Sprawdź Host i Origin
  p0->>p1: GET /api/state?project=…
  p1->>p1: Host i Origin lokalne?
  Note over p0,p4: 2. Wczytaj dokument mapy
  p1->>p2: loadMap(projekt)
  p2->>p3: SELECT dokument
  p3-->>p2: JSON + rewizja
  Note over p0,p4: 3. Dołącz pracę
  p2->>p3: SELECT zadania, szkice, pytania
  p2-->>p1: mapa + praca
  Note over p0,p4: 4. Odeślij#59; aplikacja odpytuje
  p1-->>p0: 200 JSON
  p4->>p1: GET ponownie (setInterval)
```

1. **Sprawdź Host i Origin**: Żądanie z obcego hosta albo strony dostaje 403, bo interfejs nie ma logowania.
2. **Wczytaj dokument mapy**: Warstwa zapisu czyta dokument mapy projektu i bieżącą rewizję założeń.
3. **Dołącz pracę**: Do odpowiedzi trafiają aktywne zadania, szkice i pytania z licznikami na element; zadanie przypięte do dwóch dzieci grupy liczy się raz.
4. **Odeślij; aplikacja odpytuje**: Odpowiedź JSON. Aplikacja nie ma strumienia zdarzeń: odpytuje serwer co 3–30 s.

<a id="f-srv-http-claim"></a>
### Podjęcie zadania

`f-srv-http-claim` · in the code · entry: narzędzie MCP claim_task

Dokładnie jeden agent zajmuje zadanie i wie, na której rewizji założeń pracuje.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · MCP
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  Note over p0,p3: 1. Uwierzytelnij agenta
  p0->>p1: tools/call claim_task
  p1->>p2: agentZTokenu()
  p2->>p3: SELECT uczestnik WHERE skrót
  Note over p0,p3: 2. Zajmij zadanie atomowo
  p2->>p3: UPDATE task … WHERE claimed_by IS NULL
  p3-->>p2: 1 albo 0 wierszy
  Note over p0,p3: 3. Zapamiętaj rewizję założeń
  p2->>p3: zapis claimed_revision, claimed_assumptions
  Note over p0,p3: 4. Zwróć kontekst
  p1-->>p0: zadanie + założenia elementów
```

1. **Uwierzytelnij agenta**: Token z nagłówka Authorization jest porównywany ze skrótem w bazie; odwołany token daje 401.
2. **Zajmij zadanie atomowo**: Jedno UPDATE z warunkiem „nikt nie podjął” w transakcji; z dwóch agentów wygrywa dokładnie jeden.
3. **Zapamiętaj rewizję założeń**: Zadanie dostaje claimed_revision i claimed_assumptions dla swoich kotwic; porównuje je zgłoszenie wyniku.
4. **Zwróć kontekst**: Agent dostaje opis zadania i założenia elementów, do których zadanie jest przypięte.

<a id="f-srv-http-result"></a>
### Zgłoszenie wyniku

`f-srv-http-result` · in the code · entry: narzędzie MCP record_result

Wynik agenta czeka na odbiór człowieka i nie przechodzi, gdy założenia zmieniły się w trakcie pracy.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · MCP
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  participant p4 as Odpytywanie
  Note over p0,p4: 1. Uwierzytelnij agenta
  p0->>p1: tools/call record_result
  p1->>p2: agentZTokenu()
  Note over p0,p4: 2. Sprawdź wykonawcę
  p1->>p2: loadTask(id)
  p2->>p3: SELECT task
  p3-->>p2: zadanie
  Note over p0,p4: 3. Porównaj rewizję założeń
  p2->>p3: max(claimed_revision, rules_revision, podana)
  p2-->>p1: (alternative) ruleDrift: konflikt + lista zmian
  Note over p0,p4: 4. Ustaw „Do recenzji”
  p2->>p2: status = review
  Note over p0,p4: 5. Zapisz w transakcji
  p2->>p3: BEGIN · UPDATE task · INSERT wynik, historia · COMMIT
  Note over p0,p4: 6. Powiadom aplikację
  p2->>p4: stan task.review (odczyt przy odpytaniu)
  p1-->>p0: ok: do recenzji
```

1. **Uwierzytelnij agenta**: Ten sam mechanizm co przy podjęciu zadania: token, skrót, uczestnik.
2. **Sprawdź wykonawcę**: Wynik może zgłosić tylko agent, który podjął zadanie.
3. **Porównaj rewizję założeń**: Jeżeli założenia elementów zadania zmieniły się od podjęcia, serwer odrzuca wynik i podaje, co się zmieniło.
4. **Ustaw „Do recenzji”**: Token agenta nie może nadać statusu „Zakończone”; wynik czeka na odbiór.
5. **Zapisz w transakcji**: Wynik z commitami i testami, komentarz i wpis historii zapisują się razem albo wcale.
6. **Powiadom aplikację**: Zdarzenie „wynik do odbioru” trafia do strumienia; aplikacja pokazuje je w „Czeka na mnie”.

<a id="f-srv-http-draft"></a>
### Szkic zmiany i zatwierdzenie

`f-srv-http-draft` · in the code · entry: propose_map_change, POST approve

Każda zmiana mapy przechodzi przez szkic, który zatwierdza człowiek.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · MCP
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  participant p4 as Odpytywanie
  participant p5 as Żądania HTTP · API
  participant p6 as Aplikacja
  participant p7 as Właściciel
  Note over p0,p7: 1. Przyjmij szkic
  p0->>p1: propose_map_change(zmiany)
  p1->>p2: createDraft()
  p2->>p3: INSERT szkic
  Note over p0,p7: 2. Policz różnicę
  p2->>p2: diff(rewizja, szkic)
  p2->>p4: stan draft.new (odczyt przy odpytaniu)
  Note over p0,p7: 3. Pokaż recenzję
  p7->>p6: otwiera „Czeka na mnie”
  p6->>p5: GET /api/drafts/{id}
  p5-->>p6: różnica
  Note over p0,p7: 4. Zatwierdź wersję
  p7->>p6: Zatwierdź + potwierdź założenia
  p6->>p5: POST /api/decision {approve, base_revision, confirm_rules}
  p5->>p2: Decide() proposals.go:361
  Note over p0,p7: 5. Podbij rewizję
  p2->>p3: UPDATE mapa · rewizja+1 · znaczniki zadań
  p2->>p4: stan map.revision (odczyt przy odpytaniu)
```

1. **Przyjmij szkic**: propose_map_change zapisuje szkic obejmujący wiele poddiagramów; mapa się nie zmienia.
2. **Policz różnicę**: Serwer liczy różnicę względem bieżącej rewizji i osobno wypisuje zmiany założeń.
3. **Pokaż recenzję**: Aplikacja pokazuje różnice na mapie i na liście.
4. **Zatwierdź wersję**: Właściciel zatwierdza konkretną wersję szkicu; zmiana założeń wymaga osobnego potwierdzenia.
5. **Podbij rewizję**: Mapa dostaje nową rewizję (proposals.go:438); zadania ze zmienionymi założeniami dostają znacznik „Do ponownego sprawdzenia”.

<a id="f-srv-http-rules"></a>
### Założenia dla agenta

`f-srv-http-rules` · in the code · entry: get_rules, check_change

Agent zna wiążące założenia bez czytania całej mapy.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · MCP
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  Note over p0,p3: 1. Podaj spis założeń
  p0->>p1: get_rules(element?)
  p1->>p2: rules(rewizja)
  p2->>p3: SELECT założenia, status = obowiązuje
  p1-->>p0: spis + rewizja
  Note over p0,p3: 2. Dopasuj zmianę
  p0->>p1: check_change(opis, pliki)
  p1->>p2: dopasuj słowa
  p2-->>p1: pasujące założenia
  Note over p0,p3: 3. Wskaż elementy wiki
  p1-->>p0: założenia + elementy wiki
```

1. **Podaj spis założeń**: get_rules zwraca założenia o statusie „Obowiązuje” z numerem rewizji, dla projektu albo elementu.
2. **Dopasuj zmianę**: check_change porównuje słowa opisu zmiany z założeniami; synonimów nie łączy.
3. **Wskaż elementy wiki**: Plan: odpowiedź check_change poda też elementy wiki, których dotyczy zmiana. Dziś tego nie ma.

<a id="f-hdr-start"></a>
### Spis założeń na starcie sesji

`f-hdr-start` · in the code · entry: hook SessionStart: curl → POST /api/hook/session-start

Agent zaczyna sesję ze spisem wiążących założeń i z tym, co na niego czeka.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · API
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  Note over p0,p3: 1. Przyjmij zdarzenie hooka
  p0->>p1: POST /api/hook/session-start
  p1->>p1: Origin lokalny, token agenta?
  Note over p0,p3: 2. Zbierz spis i zapamiętaj sesję
  p1->>p2: ProjectRules(projekt)
  p2-->>p1: założenia + rewizja
  p1->>p3: zapis sesji w hook_sessions
  p1->>p2: skrzynka albo @wzmianki
  Note over p0,p3: 3. Odeślij spis jako kontekst
  p1->>p2: RulesMarkdown(limit)
  p1-->>p0: spis założeń i to, co czeka
```

1. **Przyjmij zdarzenie hooka**: Na starcie sesji Claude Code albo Codex uruchamia polecenie curl zapisane przez tenetmap connect: wysyła ono JSON zdarzenia do serwera. Serwer przyjmuje żądanie tylko z nagłówkiem Origin równym własnemu adresowi: bez tokenu, tak jak z lokalnego interfejsu, albo z ważnym tokenem agenta.
2. **Zbierz spis i zapamiętaj sesję**: Serwer czyta wiążące założenia z bieżącą rewizją, zapisuje w tabeli hook_sessions, którą rewizję dostała ta sesja (wiersze starsze niż 30 dni usuwa), i dobiera to, co czeka na agenta: jego skrzynkę, gdy hook wysłał token, a bez tokenu otwarte wzmianki @agent.
3. **Odeślij spis jako kontekst**: Odpowiedź to zwykły tekst: spis założeń i to, co czeka, razem najwyżej 9000 znaków, bo Claude Code zachowuje pierwsze 10 000 znaków wyjścia hooka. Program agenta dodaje go do kontekstu sesji. Gdy serwer nie odpowiada, polecenie wypisuje ostrzeżenie, że założeń nie wczytano.

<a id="f-hdr-prompt"></a>
### Podpowiedź przy poleceniu

`f-hdr-prompt` · in the code · entry: hook UserPromptSubmit: curl → POST /api/hook/prompt

Agent widzi pasujące założenia i zmianę rewizji przy każdym poleceniu.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · API
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  Note over p0,p3: 1. Przyjmij polecenie
  p0->>p1: POST /api/hook/prompt
  p1->>p3: SELECT hook_sessions: rewizja, czas
  p1->>p2: nowości od ostatniego polecenia
  Note over p0,p3: 2. Ostrzeż o nowej rewizji
  p1->>p2: ProjectRules(od rewizji)
  p2-->>p1: zmienione założenia
  p1->>p3: UPDATE hook_sessions: nowa rewizja
  Note over p0,p3: 3. Dopasuj założenia
  p1->>p2: CheckChange(polecenie)
  p2-->>p1: pasujące założenia
  Note over p0,p3: 4. Odeślij podpowiedź
  p1-->>p0: ostrzeżenie, pasujące założenia, nowości
```

1. **Przyjmij polecenie**: Przed każdym poleceniem użytkownika program agenta wysyła jego treść z identyfikatorem sesji. Serwer sprawdza żądanie tak jak przy starcie, czyta z hook_sessions, którą rewizję założeń ta sesja już widziała i kiedy pytała ostatnio, i zbiera to, co przyszło do agenta od tamtej chwili.
2. **Ostrzeż o nowej rewizji**: Gdy założenia zmieniły się od rewizji, którą sesja widziała, odpowiedź zaczyna się ostrzeżeniem i pełną treścią zmienionych założeń, a sesja dostaje nową rewizję. Sesja, która nie dostała spisu na starcie (serwer nie działał albo repozytorium podłączono później), dostaje teraz cały spis.
3. **Dopasuj założenia**: Słowa polecenia (pierwsze 1500 znaków) są porównywane z założeniami tak jak w check_change. Do odpowiedzi trafiają najwyżej 4 założenia i tylko przy wyraźnym dopasowaniu, więc polecenie bez związku z założeniami zostaje bez podpowiedzi. Parametr relevant w adresie hooka zmienia tę liczbę, a 0 wyłącza dopasowanie.
4. **Odeślij podpowiedź**: Odpowiedź łączy ostrzeżenie o zmianie, pasujące założenia i to, co przyszło do agenta od poprzedniego polecenia, razem najwyżej 9000 znaków. Gdy nic z tego nie ma, jest pusta i agent nie dostaje nic. Polecenie hooka zawsze kończy się kodem 0, więc nie blokuje polecenia użytkownika.

<a id="f-srv-http-stop"></a>
### Nowości przy zatrzymaniu

`f-srv-http-stop` · in the code · entry: hook Stop: curl → POST /api/hook/stop

Agent nie kończy tury, gdy w jej trakcie przyszło coś do niego: uwagi do wyniku, wzmianka albo nowe zadanie.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · API
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  Note over p0,p3: 1. Przyjmij zdarzenie zatrzymania
  p0->>p1: POST /api/hook/stop
  p1->>p1: token agenta? stop_hook_active?
  Note over p0,p3: 2. Sprawdź, co przyszło w trakcie tury
  p1->>p3: SELECT hook_sessions: rewizja, czas
  p1->>p2: skrzynka agenta od tego czasu
  p1->>p3: UPDATE hook_sessions: czas
  Note over p0,p3: 3. Każ agentowi pracować dalej
  p1-->>p0: decision: block + to, co czeka
```

1. **Przyjmij zdarzenie zatrzymania**: Gdy agent ma skończyć turę, jego program wysyła zdarzenie Stop. Bez tokenu agenta albo gdy tura trwa już z powodu tego hooka (stop_hook_active), serwer odpowiada pusto: hook wstrzymuje agenta najwyżej raz na każdą nowość.
2. **Sprawdź, co przyszło w trakcie tury**: Serwer bierze ze skrzynki agenta tylko to, co przyszło po ostatnim kontakcie tej sesji, i zapisuje nowy czas, więc ta sama rzecz nie wstrzyma agenta drugi raz. Sesja, która nie dostała spisu na starcie, zostaje bez odpowiedzi: wszystko dostanie przy następnym poleceniu.
3. **Każ agentowi pracować dalej**: Gdy coś przyszło, odpowiedź to decyzja „block” z treścią tego, co czeka, i dopiskiem, że prośba użytkownika o zatrzymanie ma pierwszeństwo. Program agenta kontynuuje wtedy turę z tą treścią.

<a id="f-srv-http-wiki"></a>
### Strona wiki dla agenta

`f-srv-http-wiki` · not in the code · entry: get_wiki_page (nowe)

Agent przed pracą czyta stronę elementu, do którego przypięte jest zadanie.

```mermaid
sequenceDiagram
  participant p0 as Agent
  participant p1 as Żądania HTTP · MCP
  participant p2 as Warstwa zapisu
  participant p3 as SQLite
  Note over p0,p3: 1. Znajdź element po adresie
  p0->>p1: get_wiki_page(adres)
  p1->>p2: element(adres)
  Note over p0,p3: 2. Zbierz trzy poziomy założeń
  p2->>p3: SELECT założenia: projekt, usługa, krok
  Note over p0,p3: 3. Dołącz zadania i rozjazdy
  p2->>p3: SELECT zadania, problemy
  p1-->>p0: strona: opis, sekwencja, założenia, zadania
```

1. **Znajdź element po adresie**: Stały adres elementu (np. k-srv-http-result-3) jest kotwicą zadania i strony.
2. **Zbierz trzy poziomy założeń**: Do strony trafiają założenia projektu, usługi i kroku, każde ze źródłem.
3. **Dołącz zadania i rozjazdy**: Zadania elementu i rozjazdy z kodem, np. plik bez usługi albo krok bez kodu.

## Rozmowy asystenta

`t-srv-asst` · proces: tenetmap-server · in the code

gorutyna na rozmowę + czytanie stderr

<a id="f-srv-asst-run"></a>
### Rozmowa z asystentem

`f-srv-asst-run` · in the code · entry: obsługa rozmów

Agent w panelu zmienia wybrany zakres mapy, a właściciel widzi postęp.

```mermaid
sequenceDiagram
  participant p0 as Żądania HTTP · API
  participant p1 as Rozmowy asystenta
  participant p2 as Warstwa zapisu
  participant p3 as claude / codex
  participant p4 as Odpytywanie
  Note over p0,p4: 1. Przyjmij prośbę
  p0->>p1: kanał: nowa rozmowa (zakres, prośba)
  Note over p0,p4: 2. Zbierz zakres
  p1->>p2: zakres + check_change
  p2-->>p1: kontekst
  Note over p0,p4: 3. Uruchom agenta
  p1->>p3: exec claude / codex (prompt, MCP)
  Note over p0,p4: 4. Przekaż postęp
  p3-->>p1: postęp
  p1->>p4: stan chat.progress (odczyt przy odpytaniu)
  Note over p0,p4: 5. Pilnuj limitu
  p1->>p3: (alternative) kill przy limicie albo anulowaniu
  Note over p0,p4: 6. Zapisz odpowiedź
  p1->>p2: zapisz odpowiedź + szkic
```

1. **Przyjmij prośbę**: Żądanie z aplikacji przekazuje prośbę i zakres przez kanał do toru rozmów. To punkt styku.
2. **Zbierz zakres**: Wybrany zakres, sąsiednie elementy i pasujące założenia zamiast całej mapy.
3. **Uruchom agenta**: Serwer uruchamia claude albo codex jako proces potomny z podłączonym MCP.
4. **Przekaż postęp**: Linie postępu idą do strumienia zdarzeń aplikacji.
5. **Pilnuj limitu**: Konfigurowalny limit czasu i anulowanie z aplikacji kończą proces.
6. **Zapisz odpowiedź**: Odpowiedź trafia do rozmowy, a zmiany mapy jako szkic do recenzji.

## Logowanie Codex

`t-srv-login` · proces: tenetmap-server · in the code

tor na żądanie

<a id="f-srv-login-codex"></a>
### Logowanie Codex

`f-srv-login-codex` · in the code · entry: POST /api/agents/login

Codex jest zalogowany, zanim panel go uruchomi.

```mermaid
sequenceDiagram
  participant p0 as Żądania HTTP · API
  participant p1 as Logowanie Codex
  participant p2 as claude / codex
  participant p3 as Warstwa zapisu
  Note over p0,p3: 1. Rozpocznij logowanie
  p0->>p1: start logowania
  Note over p0,p3: 2. Pokaż kod urządzenia
  p1->>p2: codex login (kod urządzenia)
  p2-->>p1: adres + kod
  p1-->>p0: pokaż kod
  Note over p0,p3: 3. Czekaj na potwierdzenie
  p1->>p2: czekaj na koniec
  Note over p0,p3: 4. Zapisz stan
  p1->>p3: codex: zalogowany
```

1. **Rozpocznij logowanie**: Aplikacja prosi o logowanie; serwer startuje osobny tor, żeby nie blokować żądania.
2. **Pokaż kod urządzenia**: codex podaje adres i kod, które aplikacja pokazuje właścicielowi.
3. **Czekaj na potwierdzenie**: Tor czeka, aż właściciel potwierdzi logowanie w przeglądarce.
4. **Zapisz stan**: Stan „zalogowany” czyta potem tor rozmów asystenta. To punkt styku.
