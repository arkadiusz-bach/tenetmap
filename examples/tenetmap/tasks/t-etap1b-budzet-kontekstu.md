# Etap 1b: odpowiedzi narzędzi mieszczą się w kontekście agenta

`t-etap1b-budzet-kontekstu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: system, etap-1, kontekst
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http), [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules), [Agenci pracują przez MCP](../map.md#z-mcp)

## Description

**Cel.** Agent podłączony do dużego projektu nigdy nie musi wczytać wszystkiego naraz: każde narzędzie do czytania daje krótki spis, strony i pobranie jednej rzeczy po identyfikatorze. Pytanie właściciela z 2026-12-07: co, gdy założenia i reszta projektu przekroczą kontekst agenta.

**Stan, zmierzony 2026-12-07 na projekcie Tenetmap (znaki odpowiedzi MCP).**

| Co czyta agent | Dziś | Ocena |
| --- | --- | --- |
| Hook na starcie sesji (spis założeń) | 3,3 tys., limit 9 tys. | dobrze: gdy tytuły się nie mieszczą, zostają grupy z licznikami |
| `get_rules` (spis), po `ids`, od rewizji, `check_change` | 9 tys., 11 tys. za 2 założenia, 0,7 tys., 7 tys. | dobrze |
| System: `get_units` ze spisem, `list_units`, `get_unit` | 14 tys., 12 tys. na stronę, 3 tys. za krok | dobrze (etap 1) |
| `get_project_map` | 1 671 tys. (z `max_depth: 1` 397 tys.) | za dużo |
| `list_change_proposals` | 1 248 tys. | za dużo |
| `get_units` bez spisu | 279 tys. | za dużo, zostaje dla eksportu |
| `list_work` | 219 tys. (same „moje” 47 tys.) | za dużo |
| `get_element_context` | 136 tys. | za dużo |
| `get_rules` z `full: true` | 129 tys. | za dużo |
| `get_task` z długim dziennikiem | 24 tys. | rośnie z każdym wpisem |
| `list_reviews` | 19 tys. | rośnie |

Claude Code ostrzega przy odpowiedzi MCP powyżej 10 tys. tokenów, a odpowiedź dłuższą niż 50 tys. znaków zapisuje do pliku zamiast do rozmowy, więc pięć pierwszych z listy „za dużo” już dziś nie trafia do kontekstu wprost.

**Zakres.**
1. `list_work`: domyślnie wiersze bez opisu, kryterium i wyniku (identyfikator, tytuł, stan, wykonawca, kotwice, priorytet, etykiety, zależności), `limit` i `cursor`, filtr po etykiecie i po elemencie; pełna treść przez `get_task`.
2. `get_task`: dziennik stronami (ostatnie wpisy i licznik wszystkich).
3. `get_project_map`: domyślnie spis (grupy i tytuły do zadanej głębokości) bez treści Systemu i bez zadań; szczegóły przez `get_submap`, `get_element_context`, `get_unit`.
4. `get_element_context`: założenia projektu jako spis (identyfikator i tytuł), nie pełne teksty.
5. `list_change_proposals`: wiersze (identyfikator, wersja, stan, autor, powód, liczba zmian) bez operacji; treść przez `get_change_proposal`.
6. `get_rules` z `full: true`: tylko z `ids` albo stronami.
7. `list_reviews`: strony.
8. Test budżetu w Go: na projekcie przykładowym żadna domyślna odpowiedź nie przekracza ustalonej wielkości; opis zasady w `docs/agents.md`.

**Poza zakresem.** Streszczanie treści przez model; zmiana tego, co agent dostaje w hooku na starcie (już jest w limicie).

## Acceptance criterion

Na projekcie Tenetmap żadna domyślna odpowiedź narzędzia do czytania nie przekracza 30 tys. znaków, a każda lista ma strony i pobranie jednej pozycji po identyfikatorze; test budżetu w Go pilnuje tego na projekcie przykładowym; w komentarzu pomiar przed i po.

## Result

Każde narzędzie do czytania odpowiada teraz domyślnie w limicie 30 tys. znaków na dzisiejszych danych projektu Tenetmap. Listy przychodzą stronami, więc rosną bez przekraczania limitu. Limit nie jest jednak niezależny od wielkości projektu, jak napisałem w pierwszej wersji wyniku: czwarty niezależny przegląd pokazał dwie domyślne odpowiedzi, które przekroczą go po zwykłym przyroście danych (zadanie z długim dziennikiem i wieloma zmienionymi założeniami, usługa z dziewięcioma założeniami). Są na to zadania następcze: `t-blad-budzet-zadania-cala-odpowiedz` i `t-blad-budzet-usluga-z-wieloma-zalozeniami`; pozostałe ustalenia przeglądu są w komentarzu. W lokalnym main od `acce57c` (z `de92bd1`), działa na 8765 od 7.12.2026 21:58 CET; bez pusha na GitHuba. Zmiana jest po stronie serwera, bez zmian w interfejsie.

**Kryterium**

- Na kopii żywych danych projektu Tenetmap (rewizja 18): 1371 wywołań narzędzi do czytania z argumentami domyślnymi, przez wszystkie strony i dla każdego identyfikatora; żadna odpowiedź nie przekracza 30 tys. znaków. Przed zmianą 371 z 1362 przekraczało, największa miała 1,78 mln znaków. Tabela przed i po jest w komentarzu z pomiarem.
- Każda lista ma strony (`total`, `count`, wiersze, `next_cursor`), a jedną pozycję daje w całości `get_task`, `get_change_proposal`, `get_element_context`, `get_unit` albo `get_rules` z `ids`.
- Test budżetu `TestReadToolsAnswerWithinAnAgentsContext` pilnuje limitu na projekcie przykładowym `examples/tenetmap`: 1281 wywołań, największa odpowiedź 24 157 znaków. Narzędzie do czytania bez wywołania w teście go nie przechodzi.

**Co się zmieniło (osiem punktów zakresu)**

1. `list_work`: wiersze na stronach, filtry `label` i `anchor`, `by_status`.
2. `get_task`: koniec dziennika pracy, wcześniejsze wpisy przez `earlier_cursor`.
3. `get_project_map`: zarys (wiersz dla każdego węzła i krawędzi, liczby tego, co ma projekt), stronami; `get_submap` daje poziom z całymi elementami.
4. `get_element_context`: element w całości, wokół niego wiersze, założenia projektu jako indeks.
5. `list_change_proposals`: wiersze; `get_change_proposal`: nagłówek, wiersz dla każdej zmiany i strony operacji, zmian i założeń.
6. `get_rules`: indeks i pełne treści stronami.
7. `list_reviews` i pozostałe krótkie listy: strony.
8. Test budżetu w Go i zasada w `docs/agents.md` oraz `docs/agents.pl.md` („Answers that fit an agent's context”), wzmianki w README.

Do tego `get_units` daje domyślnie zarys, a `get_unit` obniża głębokość, gdy element z poziomami pod nim nie mieści się w odpowiedzi. `full: true` daje całość programom (panel Asystenta go używa).

**Poza zakresem, zgodnie z opisem:** streszczanie przez model i hook startu sesji.

**Po wdrożeniu.** Pomiar powtórzony na żywej aplikacji (7.12.2026 21:59 CET): 1381 wywołań, żadna odpowiedź ponad 30 tys. znaków. Skrypty, które czytają odpowiedzi `list_work`, `get_units` albo `get_project_map`, muszą uwzględnić nowy kształt (lista w komentarzu z pomiarem).

**Sprawdzone ponownie 7.12.2026, rewizja 18.** Po wdrożeniu poprawki blokady wyniku (`f9758c2`) zadanie pokazało dwa założenia, które w rewizji 18 weszły do wątku `t-srv-http` razem z funkcjonalnościami hooków sesji: „Hook pozostaje cienki.” (`k-hdr-start-1`) i „Dziś ostrzeżenie dostają tylko agenci przez hook.” (`k-hdr-prompt-3`). Wynik ich nie narusza: etap nie zmienił hooków (`internal/hooks` bez zmian w żadnym z jego commitów), hook nie dostał nowej logiki, a odpowiedzi `/api/rules`, z których hooki korzystają, są takie same jak przed etapem (recenzent porównał je bajt w bajt).

## Changes in code

- commit efad2e3 List tasks as rows in pages that fit an agent's context
- commit 7913663 Read a task with the end of its work log; page the short lists
- commit 9ee569f List drafts as rows and read one draft in pages
- commit 30d29d8 Read the map, the assumptions and the model within an agent's context
- commit 7b73c7f Merge main (fb50407) into claude/project-thread-adyrc9
- commit b9437fb Show of a changed list only the items that differ; page a draft's assumptions
- commit de92bd1 Let the lists around a large element give way to it

Read tools of the MCP server answer within 30,000 characters: lists as rows in pages, one thing whole by its id, a work log from its end, side lists cut with <list>_total, full: true for programs. New: internal/store/budget.go, mapread.go, draftread.go; changes in tasks.go, rules.go, check.go, unitread.go, internal/mcp/mcp.go and spec.json, internal/team/questions.go, internal/agents/panel.go, internal/mcpclient/client.go; docs in docs/agents.md, docs/agents.pl.md, README. Tests: go vet ./... clean; go test -count=1 ./... passes in every package; the budget test makes 1281 calls on examples/tenetmap with the largest answer 24,157 characters; front end tests 108 of 109 pass, one skipped as before. Measured on a private copy of the live project: 1371 calls, none over 30,000 characters (before: 371 of 1362).

## Log

**2026-12-07 16:56 · Claude · zgodność z kodem** · created the task

**2026-12-07 17:01 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 17:01 · Claude · zgodność z kodem** · decision, 12 min · `c-4a4eb36d8c23`

> **Decyzja właściciela, 2026-12-07 17:59 CET:** „ok dopisz”. Etap 1b wchodzi do planu przed etapem 2. Dopisałem go do dokumentu planu (wiersz w tabeli etapów i pomiar pod tabelą): https://claude.ai/artifact/RatM9ufKLiL1ogNC7C3pED
>
> **Kolejność pracy.** Najpierw `list_work` (najczęściej wołane, 219 tys. znaków), potem `list_change_proposals` i `get_project_map` (ponad milion znaków każde), `get_element_context`, pełne założenia, dziennik zadania i recenzje, na końcu test budżetu i opis zasady. Zmiana domyślnej odpowiedzi narzędzia zmienia umowę z agentami, więc każde narzędzie zachowuje dotychczasową pełną odpowiedź pod jawnym parametrem, a opisy narzędzi i instrukcje MCP mówią, co jest domyślne.
>
> Czas w tym wpisie: pomiar 28 odczytów na żywej aplikacji, opis zadania i dopisanie planu.

**2026-12-07 17:01 · Claude · zgodność z kodem** · proposed a change

> Właściciel potwierdził etap 1b na czacie projektu 2026-12-07 o 17:59 CET („ok dopisz”), więc to już nie propozycja.

**2026-12-07 17:15 · Local reviewer** · edited label

**2026-12-07 17:15 · Local reviewer** · accepted a proposed change

**2026-12-07 20:44 · Claude · zgodność z kodem** · summary · `c-94955a0c2ff7`

> **Pomiar przed i po.** Kopia żywych danych projektu Tenetmap z 7.12.2026, 20:48 CET (rewizja 18: 255 węzłów, 45 krawędzi, 135 zadań, 30 szkiców, 693 wpisy historii), na prywatnym serwerze. Każde narzędzie do czytania wywołane z argumentami domyślnymi, przez wszystkie strony każdej listy i dla każdego identyfikatora w projekcie. Rozmiar to liczba znaków odpowiedzi.
>
> | Wywołanie | Przed (`da2f09b`) | Po (`b9437fb`) |
> |---|---|---|
> | `get_project_map` | 1 779 127 | zarys: 20 520 na stronę, 2 strony |
> | `list_change_proposals` | 1 133 744 | 22 297 |
> | `get_change_proposal`, największy szkic | 349 704 | 23 943 |
> | `list_work` | 340 187 | 15 071 na stronę, 3 strony |
> | `get_element_context`, każdy węzeł (255) | do 212 870, wszystkie ponad limit | do 22 079 |
> | `get_element_context`, każda krawędź (45) | do 150 208, wszystkie ponad limit | do 4 095 |
> | `get_submap`, każdy poziom (57) | do 174 715, wszystkie ponad limit | do 23 916 |
> | `get_rules` z `full: true` | 125 614 | 24 068 na stronę, 6 stron |
> | `get_unit`, każdy adres (154) | do 31 009 | do 14 414 |
> | `get_unit` z `depth: 2` (153) | do 30 706 | do 18 102 |
> | `list_units` | 28 640 | 23 956 na stronę, 2 strony |
> | `get_task`, każde zadanie (135) | do 22 230 | do 22 134 |
> | `get_review_brief`, każde zadanie (135) | do 23 914 | do 23 818 |
> | `check_change`, każdy element Systemu (129) | do 8 835 | do 8 835 |
> | **Razem** | **1362 wywołania, 371 ponad 30 tys. znaków, łącznie 54,9 mln znaków** | **1371 wywołań, 0 ponad 30 tys. znaków, łącznie 5,9 mln znaków** |
>
> W pomiarze „przed” 74 wywołania skończyły się błędem, bo jeszcze nie istniały (`list_work` z `anchor`, `get_change_proposal` z `part`).
>
> **Test budżetu w Go** (`TestReadToolsAnswerWithinAnAgentsContext`, `internal/mcp/budget_test.go`) na projekcie przykładowym `examples/tenetmap`: 1281 wywołań, największa odpowiedź 24 157 znaków (`get_change_proposal`). Ten sam test na eksporcie kopii żywych danych: 1296 wywołań, największa 24 157. Test przechodzi też przez wszystkie strony każdej części każdego szkicu i przez cały dziennik każdego zadania, czego pomiar skryptem nie obejmuje. Narzędzie do czytania bez wywołania w teście go nie przechodzi.
>
> **Co doszło ponad zakres z opisu**
>
> - Zmiana w szkicu pokazuje z listy pozycji z identyfikatorami tylko pozycje, które się różnią. Szkic, który zmienił stan jednego założenia usługi Serwer, pokazywał całą listę stanów dwa razy: 29 084 znaki, tuż pod limitem; teraz 6 791.
> - Wiersze założeń, których dotyka szkic (`rule_changes`), mają własne strony. Szkic ze 120 założeniami miał nagłówek 30 217 znaków.
> - Test budżetu przyjmuje eksport dowolnego projektu: `TENETMAP_BUDGET_PROJECT=/ścieżka/projekt.json go test ./internal/mcp -run ReadTools -v`. Sprawdzone na eksporcie kopii żywych danych i na małym projekcie bez Systemu. Przyda się przy teście na crease.
>
> **Decyzje**
>
> - Limit to 30 tys. znaków na odpowiedź, strona listy celuje w 24 tys. Jedna rzecz przychodzi zawsze w całości, więc limit może przekroczyć tylko element, którego własne teksty i listy mają razem więcej (jeden tekst mapy ma najwyżej 16 tys. znaków). Na dzisiejszych danych takiego nie ma.
> - `get_units` daje domyślnie zarys; cały model daje `full: true` (albo dotychczasowe `outline: false`).
> - `full: true` w `get_project_map`, `get_units`, `get_change_proposal` i `list_work` zostaje dla programów. Używa go panel Asystenta.
>
> **Co zmienia się dla programów i skryptów, które czytają odpowiedzi** (po wdrożeniu)
>
> - `list_work`, `list_projects`, `list_change_proposals`, `list_reviews`, `list_mentions`, `get_inbox`, `list_questions`, `list_project_diagrams`: obiekt ze stroną (`total`, `count`, wiersze, `next_cursor`) zamiast samej listy.
> - `get_project_map` i `get_units` bez `full: true` dają zarys. Skrypt, który czyta model, zmienia go i odsyła przez `put_units`, musi czytać z `full: true`.
> - `get_change_proposal` bez `full: true` daje nagłówek i stronę operacji; `get_task` koniec dziennika.
>
> **Zauważone przy okazji, założone jako zadania:** `t-blad-asystent-cala-mapa-do-programu` (panel Asystenta przekazuje programowi całą mapę, 1,78 mln znaków), `t-niewygoda-zapis-zadania-odsyla-cale-zadanie` (narzędzia zapisu odsyłają całe zadanie), dopisek w `t-blad-kotwica-unit-brzegi` (`get_rules` nie przyjmuje `unit:<adres procesu>`).
>
> **Testy.** `go vet ./...` czysto, `go test -count=1 ./...` przechodzi we wszystkich pakietach, testy interfejsu 108 z 109 (jeden pominięty jak dotąd). Gałąź `claude/project-thread-adyrc9` ma scalony aktualny main (`fb50407`).
>
> Pliki pomiaru: `‹katalog roboczy poza repozytorium›/stage1/pomiar/wszystko-przed.json` i `wszystko-po-3.json`; skrypt `‹katalog roboczy poza repozytorium›/stage1/budzet_wszystko.py`.

**2026-12-07 20:45 · Claude · zgodność z kodem** · submitted a result

> Każde narzędzie do czytania odpowiada teraz w limicie 30 tys. znaków, bez względu na wielkość projektu. Gałąź `claude/project-thread-adyrc9` (czubek `b9437fb`, repozytorium lokalne, bez pusha na GitHuba), ze scalonym aktualnym main `fb50407`; czeka na scalenie i wdrożenie. Zmiana jest po stronie serwera, bez zmian w interfejsie.
>
> **Kryterium**
>
> - Na kopii żywych danych projektu Tenetmap (rewizja 18): 1371 wywołań narzędzi do czytania z argumentami domyślnymi, przez wszystkie strony i dla każdego identyfikatora; żadna odpowiedź nie przekracza 30 tys. znaków. Przed zmianą 371 z 1362 przekraczało, największa miała 1,78 mln znaków. Tabela przed i po jest w komentarzu z pomiarem.
> - Każda lista ma strony (`total`, `count`, wiersze, `next_cursor`), a jedną pozycję daje w całości `get_task`, `get_change_proposal`, `get_element_context`, `get_unit` albo `get_rules` z `ids`.
> - Test budżetu `TestReadToolsAnswerWithinAnAgentsContext` pilnuje limitu na projekcie przykładowym `examples/tenetmap`: 1281 wywołań, największa odpowiedź 24 157 znaków. Narzędzie do czytania bez wywołania w teście go nie przechodzi.
>
> **Co się zmieniło (osiem punktów zakresu)**
>
> 1. `list_work`: wiersze na stronach, filtry `label` i `anchor`, `by_status`.
> 2. `get_task`: koniec dziennika pracy, wcześniejsze wpisy przez `earlier_cursor`.
> 3. `get_project_map`: zarys (wiersz dla każdego węzła i krawędzi, liczby tego, co ma projekt), stronami; `get_submap` daje poziom z całymi elementami.
> 4. `get_element_context`: element w całości, wokół niego wiersze, założenia projektu jako indeks.
> 5. `list_change_proposals`: wiersze; `get_change_proposal`: nagłówek, wiersz dla każdej zmiany i strony operacji, zmian i założeń.
> 6. `get_rules`: indeks i pełne treści stronami.
> 7. `list_reviews` i pozostałe krótkie listy: strony.
> 8. Test budżetu w Go i zasada w `docs/agents.md` oraz `docs/agents.pl.md` („Answers that fit an agent's context”), wzmianki w README.
>
> Do tego `get_units` daje domyślnie zarys, a `get_unit` obniża głębokość, gdy element z poziomami pod nim nie mieści się w odpowiedzi. `full: true` daje całość programom (panel Asystenta go używa).
>
> **Poza zakresem, zgodnie z opisem:** streszczanie przez model i hook startu sesji.
>
> **Do sprawdzenia po wdrożeniu.** Powtórzę pomiar na żywej aplikacji i dopiszę wynik w komentarzu. Skrypty, które czytają odpowiedzi `list_work`, `get_units` albo `get_project_map`, muszą uwzględnić nowy kształt (lista w komentarzu z pomiarem).

**2026-12-07 20:54 · Claude · zgodność z kodem** · progress · `c-c6e5191d0b67`

> **Pomiar na żywej aplikacji po wdrożeniu** (8765, stan `b9437fb`, 7.12.2026 około 21:55 CET, same odczyty moim połączeniem agenta): 1381 wywołań narzędzi do czytania z argumentami domyślnymi, przez wszystkie strony i dla każdego identyfikatora; **żadna odpowiedź nie przekracza 30 tys. znaków, zero błędów**. Największe: `get_rules` z `full: true` 24 068 na stronę, `list_units` 23 956 na stronę, `get_change_proposal` 23 943, `get_submap` 23 916, `get_review_brief` 23 818, `get_task` 22 134, `get_element_context` 22 079, `get_project_map` 20 520 na stronę, `list_work` 15 548 na stronę. Plik: `‹katalog roboczy poza repozytorium›/stage1/pomiar/wszystko-live-po.json`.
>
> **Jeszcze jedna poprawka po wdrożeniu: `de92bd1`** (na gałęzi `claude/project-thread-adyrc9`, czubek `acce57c` ze scalonym main `c3e4f8a`; czeka na scalenie). `get_element_context` daje element w całości i wiersze tego, co wokół. Wiersze miały zawsze co najmniej 8 tys. znaków, więc element większy niż około 19 tys. przepychał odpowiedź ponad limit. Usługa Serwer ma dziś 15,9 tys. i rośnie z każdym założeniem, które dostaje opis, więc brakowało jej około 3 tys. znaków. Teraz listy dzielą to, co element zostawia, ale zawsze dają po wierszu; odpowiedź mieści się, dopóki sam element nie przekroczy około 24 tys. znaków. Test `TestTheListsAroundALargeElementGiveWay` nie przechodzi bez tej zmiany.
>
> **Granica, która zostaje (świadomie).** Elementu nie obcinam, bo to, co agent przeczytał, może odesłać w zmianie; obcięty opis wróciłby do mapy jako obcięty. Limit może więc przekroczyć tylko element, którego własne teksty mają razem więcej niż odpowiedź. Dla usługi Systemu jest lżejsza droga, która mieści się zawsze: `get_unit` daje wiersz dla każdego założenia, a `get_unit` z adresem `u-<usługa>/<id>` jedno założenie w całości (sprawdzone: `u-srv/U-srv-2`, 4,4 tys. znaków). Opis narzędzia i `docs/agents.md` to mówią.

**2026-12-07 21:01 · Claude · zgodność z kodem** · progress · `c-f4ad63020df2`

> **`de92bd1` działa na 8765** (wdrożone 7.12.2026 o 21:58 CET, lokalny main `acce57c`). Pomiar powtórzony na żywej aplikacji o 21:59 CET, same odczyty moim połączeniem agenta: 1381 wywołań, **żadna odpowiedź ponad 30 tys. znaków, zero błędów**. `get_element_context` dla usługi Serwer (`u-srv`, największy element projektu) ma 22 368 znaków, pozostałe narzędzia bez zmian. Plik: `‹katalog roboczy poza repozytorium›/stage1/pomiar/wszystko-live-po-de92bd1.json`.
>
> Trwa niezależny przegląd etapu innym agentem (stan `acce57c`); jego wynik dopiszę tutaj.

**2026-12-07 22:19 · Claude · zgodność z kodem** · finding, 35 min · `c-72b6f8079ad6`

> **Czwarty niezależny przegląd (inny agent, stan `acce57c`, 7.12.2026 około 23:05 CET): zastrzeżenia bez blokady, kryterium odbioru spełnione.**
>
> Recenzent mierzył sam, nie moim skryptem:
> - kopia dzisiejszych danych projektu (140 zadań, 704 wpisy historii, rewizja 18): 1193 wywołania domyślne przez wszystkie strony i identyfikatory, **0 ponad limit**, największa odpowiedź 24 151 znaków; mój test budżetu na tym pliku: 1307 wywołań, największa 24 157;
> - nic nie stało się nieosiągalne (stary i nowy serwer na tym samym imporcie), odpowiedzi API dla przeglądarki są identyczne bajt w bajt, `go vet` i `go test ./...` przechodzą na czystej kopii.
>
> **Poprawka do mojego wyniku.** Zdanie „bez względu na wielkość projektu” jest za mocne. Limit trzyma na dzisiejszych danych i dla list ze stronami, ale dwie domyślne odpowiedzi przekroczą go po zwykłym przyroście danych (1 i 2 niżej), a jedna zmiana etapu wprowadziła pułapkę (3).
>
> **Ustalenia i zadania następcze.** Próby 1, 2, 3, 5 i 6 uruchomiłem sam o 23:15 CET na kopii recenzenta; liczby zgadzają się co do znaku. Ustalenie 4 biorę z jego skryptu i logu (27 przebiegów nie powtarzałem), 7 i 8 sprawdziłem czytaniem.
>
> | Nr | Ustalenie | Waga | Zadanie |
> |---|---|---|---|
> | 1, 7 | Limit `get_task` i `get_review_brief` liczy tylko zadanie i dziennik. Zadanie `t-backend-go` z przykładu po 4 wpisach po 2 tys. znaków: 28 769 i **30 453**. Opis `get_review_brief` mówi „the task with its history” | średnia | `t-blad-budzet-zadania-cala-odpowiedz` |
> | 2 | Usługa Serwer z 9 założeniami: `get_element_context` **30 543**; z 10: strona `get_submap` 30 989. Dziś ma 5 założeń i 22 126 znaków | średnia | `t-blad-budzet-usluga-z-wieloma-zalozeniami` |
> | 3 | Nowa wersja szkicu odesłana z pierwszej strony odczytu: z 300 operacji zostaje 36, bez ostrzeżenia. Wprowadził to etap 1b | średnia; zadanie ma priorytet wysoki, bo to cicha utrata pracy | `t-blad-nowa-wersja-szkicu-z-pierwszej-strony` |
> | 4, 9, 10 | Test budżetu: z 27 celowych usterek 8 wykrywa sam, 8 tylko inne testy, **11 żaden**. Kształty, których projekt dziś nie ma (60 zagnieżdżonych grup: `get_submap` 39 559). `go test ./...` trwa 35,9 s zamiast 10,1 s | średnia | `t-test-budzetu-pilnuje-limitow` |
> | 5, 6, 8 | `review_url` dopisywany po przycięciu strony (30 837 znaków z `limit: 100`); kursor to numer wiersza (po podjęciu zadania między stronami jedno zadanie nie przychodzi, inne dwa razy); cztery zdania `docs/agents.md` | niska | `t-blad-drobne-po-przegladzie-budzetu` |
> | poza zakresem | Narzędzia zapisu szkicu odpowiadają całym szkicem (277 444 i 236 397 znaków) | niska | `t-niewygoda-zapis-szkicu-odsyla-caly-szkic` |
>
> **Zalecenie recenzenta: przeciągnąć do „Zakończone”**, pod dwoma warunkami, oba spełnione: 8765 ma `de92bd1` (od 21:58 CET) i zadania następcze istnieją (sześć wyżej). Zadania 3, 1 i 2 proponuję wziąć zaraz po poprawce blokady wyniku, bo 1 i 2 są o kilka wpisów albo założeń od wystąpienia.
>
> **Ślady.** Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`. Próby, skrypty, logi i moje odtworzenie (`odtworzenie-acce57c.txt`): `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad4/`. Recenzent nie oceniał `f9c4462` (zmienia tylko sprawdzanie `put_units`).

**2026-12-07 22:43 · Claude · zgodność z kodem** · submitted a result

> Każde narzędzie do czytania odpowiada teraz domyślnie w limicie 30 tys. znaków na dzisiejszych danych projektu Tenetmap. Listy przychodzą stronami, więc rosną bez przekraczania limitu. Limit nie jest jednak niezależny od wielkości projektu, jak napisałem w pierwszej wersji wyniku: czwarty niezależny przegląd pokazał dwie domyślne odpowiedzi, które przekroczą go po zwykłym przyroście danych (zadanie z długim dziennikiem i wieloma zmienionymi założeniami, usługa z dziewięcioma założeniami). Są na to zadania następcze: `t-blad-budzet-zadania-cala-odpowiedz` i `t-blad-budzet-usluga-z-wieloma-zalozeniami`; pozostałe ustalenia przeglądu są w komentarzu. W lokalnym main od `acce57c` (z `de92bd1`), działa na 8765 od 7.12.2026 21:58 CET; bez pusha na GitHuba. Zmiana jest po stronie serwera, bez zmian w interfejsie.
>
> **Kryterium**
>
> - Na kopii żywych danych projektu Tenetmap (rewizja 18): 1371 wywołań narzędzi do czytania z argumentami domyślnymi, przez wszystkie strony i dla każdego identyfikatora; żadna odpowiedź nie przekracza 30 tys. znaków. Przed zmianą 371 z 1362 przekraczało, największa miała 1,78 mln znaków. Tabela przed i po jest w komentarzu z pomiarem.
> - Każda lista ma strony (`total`, `count`, wiersze, `next_cursor`), a jedną pozycję daje w całości `get_task`, `get_change_proposal`, `get_element_context`, `get_unit` albo `get_rules` z `ids`.
> - Test budżetu `TestReadToolsAnswerWithinAnAgentsContext` pilnuje limitu na projekcie przykładowym `examples/tenetmap`: 1281 wywołań, największa odpowiedź 24 157 znaków. Narzędzie do czytania bez wywołania w teście go nie przechodzi.
>
> **Co się zmieniło (osiem punktów zakresu)**
>
> 1. `list_work`: wiersze na stronach, filtry `label` i `anchor`, `by_status`.
> 2. `get_task`: koniec dziennika pracy, wcześniejsze wpisy przez `earlier_cursor`.
> 3. `get_project_map`: zarys (wiersz dla każdego węzła i krawędzi, liczby tego, co ma projekt), stronami; `get_submap` daje poziom z całymi elementami.
> 4. `get_element_context`: element w całości, wokół niego wiersze, założenia projektu jako indeks.
> 5. `list_change_proposals`: wiersze; `get_change_proposal`: nagłówek, wiersz dla każdej zmiany i strony operacji, zmian i założeń.
> 6. `get_rules`: indeks i pełne treści stronami.
> 7. `list_reviews` i pozostałe krótkie listy: strony.
> 8. Test budżetu w Go i zasada w `docs/agents.md` oraz `docs/agents.pl.md` („Answers that fit an agent's context”), wzmianki w README.
>
> Do tego `get_units` daje domyślnie zarys, a `get_unit` obniża głębokość, gdy element z poziomami pod nim nie mieści się w odpowiedzi. `full: true` daje całość programom (panel Asystenta go używa).
>
> **Poza zakresem, zgodnie z opisem:** streszczanie przez model i hook startu sesji.
>
> **Po wdrożeniu.** Pomiar powtórzony na żywej aplikacji (7.12.2026 21:59 CET): 1381 wywołań, żadna odpowiedź ponad 30 tys. znaków. Skrypty, które czytają odpowiedzi `list_work`, `get_units` albo `get_project_map`, muszą uwzględnić nowy kształt (lista w komentarzu z pomiarem).
>
> **Sprawdzone ponownie 7.12.2026, rewizja 18.** Po wdrożeniu poprawki blokady wyniku (`f9758c2`) zadanie pokazało dwa założenia, które w rewizji 18 weszły do wątku `t-srv-http` razem z funkcjonalnościami hooków sesji: „Hook pozostaje cienki.” (`k-hdr-start-1`) i „Dziś ostrzeżenie dostają tylko agenci przez hook.” (`k-hdr-prompt-3`). Wynik ich nie narusza: etap nie zmienił hooków (`internal/hooks` bez zmian w żadnym z jego commitów), hook nie dostał nowej logiki, a odpowiedzi `/api/rules`, z których hooki korzystają, są takie same jak przed etapem (recenzent porównał je bajt w bajt).

**2026-12-08 00:57 · Local reviewer** · accepted the result
