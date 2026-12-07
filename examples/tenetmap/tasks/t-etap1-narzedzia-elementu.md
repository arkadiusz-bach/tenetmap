# Etap 1: narzędzia MCP dla jednego elementu Systemu (list_units, get_unit, propose_unit_change)

`t-etap1-narzedzia-elementu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: system, etap-1
- Accepted: Local reviewer, 2026-12-07 17:10
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft), [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules), [unit:t-srv-http](../map.md#unit:t-srv-http), [System i kod są zgodne w obie strony](../map.md#z-kod-zgodny)

## Description

**Cel.** Agent czyta i zmienia jeden element Systemu bez odsyłania całego modelu. Dziś `get_units` zwraca ponad 220 tys. znaków (klient zapisuje to do pliku zamiast do kontekstu), `put_units` przyjmuje tylko cały model, a każdy zatwierdzony szkic unieważnia zapisy całego modelu, które są w toku.

**Zakres.**
- `list_units`: wiersze elementów (adres, rodzaj, tytuł, rodzic, stan, odnośnik) z filtrem rodzaju, miejsca w drzewie i frazy, z limitem i kursorem.
- `get_unit`: jeden element z polami modelu, ścieżką, dziećmi do głębokości 0–2, założeniami usługi, otwartymi szkicami i zadaniami przy nim; założenie usługi ma własny adres `u-<usługa>/<id>`.
- `get_units` z `outline: true`: spis usług, wątków i funkcjonalności zamiast całego modelu.
- `propose_unit_change`: operacje na elementach (zmień, dodaj, usuń, przenieś) z powodem i opcjonalnym zadaniem; serwer nakłada je na bieżący model i tworzy szkic mapy. Nigdy nie zatwierdza. Starsza `expected_revision` jest przyjmowana, gdy dotykane elementy nie zmieniły się od tamtej rewizji; konflikt dotyczy tylko zmienionego elementu.
- Odświeżenie przeterminowanego szkicu elementów („Porównaj z bieżącą mapą”) nakłada operacje elementów na bieżący model zamiast ślepo nadpisywać całe pola, i odmawia, gdy dotykany element zmienił się po powstaniu szkicu.
- Odwołania scenariuszy do kroków i punktów styku do funkcjonalności zostają poprawne po dodaniu, usunięciu i przeniesieniu kroku.
- Opisy narzędzi, instrukcje serwera MCP, tłumaczenia komunikatów, testy Go.

**Poza zakresem.** Kotwice `code: [{path, symbol}]` i skaner (etap 2), kolejki (etap 3). Ręczna edycja w panelu i stan życia mają własne zadania.

**Plan.** Etap 1 dokumentu „Ocena sekcji System i plan zgodności kod ↔ Tenetmap” (https://claude.ai/artifact/RatM9ufKLiL1ogNC7C3pED), potwierdzonego przez właściciela 7 grudnia 2026.

## Acceptance criterion

Test MCP: agent zmienia opis jednego kroku wywołaniem krótszym niż 2 tys. znaków i powstaje szkic czekający na człowieka. Test: dwóch agentów, którzy czytali tę samą rewizję, zmienia dwie różne funkcjonalności; po zatwierdzeniu pierwszego szkicu drugi agent nadal może wysłać swój, a drugi szkic po odświeżeniu daje się zatwierdzić bez udziału autora. Test: zmiana elementu zmienionego po `expected_revision` jest odrzucana z nazwą elementu i rewizją. `get_units` z `outline` mieści się w 50 tys. znaków dla modelu Tenetmap. `go test ./...` i testy JS przechodzą; commity w wyniku.

## Steps

- [x] Odczyt: list_units, get_unit, get_units outline
- [x] Zapis: propose_unit_change z konfliktem na poziomie elementu
- [x] Odświeżenie szkicu elementów na bieżącym modelu
- [x] Opisy narzędzi, instrukcje MCP, tłumaczenia
- [x] Testy Go i JS, parity

## Result

Agent czyta i zmienia jeden element Systemu bez odsyłania całego modelu. Cztery narzędzia MCP: `get_units` z `outline: true` (spis), `list_units` (wiersze z filtrami i stronami), `get_unit` (element z otoczeniem, założeniami, szkicami i zadaniami) oraz `propose_unit_change` (operacje `update`, `add`, `remove`, `move` po adresach, zawsze szkic do decyzji człowieka, bez `approve`).

Kryterium odbioru:
- Zmiana opisu jednego kroku wywołaniem krótszym niż 2 tys. znaków tworzy szkic czekający na człowieka (`TestAnAgentChangesOneStepWithoutTheModel`).
- Dwóch autorów z tej samej rewizji zmienia dwie funkcjonalności; po zatwierdzeniu pierwszego szkicu drugi przechodzi po „Porównaj z bieżącą mapą” bez udziału autora, a trzeci autor z tą samą starą rewizją nadal wysyła swój szkic (`TestTwoWritersChangeTwoFunctionsFromTheSameRevision`, `TestADraftTheMapMovedUnderIsWrittenAgainFromItsOperations`).
- Zmiana elementu zmienionego po `expected_revision` jest odrzucana z adresem elementu i rewizją (`TestAChangeOfAnElementChangedSinceIsRefused`).
- Spis modelu Tenetmap ma 7 888 znaków przy limicie 50 tys.
- `go test ./...` i testy JS przechodzą.

Po scaleniu i wdrożeniu narzędzia będą dostępne na żywym serwerze; do tego czasu działa tylko `put_units`. Scalenie i wdrożenie są po stronie właściciela.

## Changes in code

- commit 15d93b2 Read and change single elements of the System over MCP (stage 1 of code sync)

Nowe pliki internal/store: unitindex.go (adresy i drzewo elementów), unitread.go (GetUnit, ListUnits, UnitsOutline), unitchange.go (ProposeUnitChange, operacje elementów, konflikt z historii), unitstate.go (stan życia i weryfikacji). Zmienione: proposals.go (szkic budowany na bieżącej rewizji, rebase z operacji elementów), systemdrafts.go (szkice zadania), unitchecks.go (kontrola life), internal/mcp/mcp.go i spec.json (34 narzędzia, instrukcja serwera), locales/pl.json (50 wpisów), docs/agents.md i docs/agents.pl.md, AGENTS.md. Testy: 10 nowych w internal/store (unitread_test.go, unitchange_test.go) i jeden w internal/mcp/units_test.go; zapisy parity odświeżone. go vet ./... czysto, go test ./... przechodzi we wszystkich pakietach, testy JS: 171, z czego 170 przechodzi i 1 jest pominięty. gofmt zgłasza tylko dwa pliki, które różniły się już wcześniej i których nie ruszałem. Gałąź lokalna claude/project-thread-adyrc9 od main 9f92a08, bez scalenia i bez wdrożenia.

## Log

**2026-12-07 13:57 · Claude · zgodność z kodem** · created the task

**2026-12-07 13:57 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 13:57 · Claude · zgodność z kodem** · decision · `c-ba4c56500089`

> **Projekt (przed kodem).** Praca na gałęzi `claude/project-thread-adyrc9` od `main` 9f92a08 (etap 0 jest w main).
>
> - Narzędzia pracują na modelu z `ElementsToUnits`: `propose_unit_change` nakłada operacje elementów na bieżący model po stronie serwera i idzie tą samą drogą co `put_units` (`checkSteps`, `UnitsToElements`, `systemOperations`, `Propose`), więc obowiązują te same kontrole.
> - Operacje mówią adresami i polami modelu (`n`, `d`, `entry`, `ref`, `v`…): to, co agent odczytał z `get_unit`, może odesłać bez tłumaczenia. `null` usuwa pole opcjonalne. Założenie usługi ma adres `u-<usługa>/<id>`, żeby zmiana jednego długiego tekstu nie wymagała odsyłania pozostałych.
> - Konflikt liczę z historii projektu: element zmieniony w rewizji nowszej niż `expected_revision` odrzuca tylko operację na nim. Szkic powstaje zawsze na bieżącej rewizji.
> - Szkic zapisuje swoje operacje elementów (`unit_operations`). „Porównaj z bieżącą mapą” przelicza z nich operacje mapy na bieżącym modelu, więc dwa równoległe szkice różnych funkcjonalności nie nadpisują sobie pól `unit`.
> - Odwołania scenariuszy do kroków trzymam w czasie zmiany jako identyfikatory kroków i na końcu zamieniam z powrotem na numery, bo dodanie albo usunięcie kroku przesuwa numerację.
> - `get_units` zostaje bez zmian domyślnie (pełny model pod `units`); spis jest pod osobnym kluczem `outline`, żeby nikt nie odesłał spisu jako modelu.
> - `approve` nie istnieje w `propose_unit_change` (z-kod-zgodny: agent nigdy nie zatwierdza własnego szkicu Systemu).

**2026-12-07 14:37 · Claude · zgodność z kodem** · checked a step (done): Odczyt: list_units, get_unit, get_units outline

**2026-12-07 14:37 · Claude · zgodność z kodem** · checked a step (done): Zapis: propose_unit_change z konfliktem na poziomie elementu

**2026-12-07 14:37 · Claude · zgodność z kodem** · checked a step (done): Odświeżenie szkicu elementów na bieżącym modelu

**2026-12-07 14:37 · Claude · zgodność z kodem** · checked a step (done): Opisy narzędzi, instrukcje MCP, tłumaczenia

**2026-12-07 14:37 · Claude · zgodność z kodem** · checked a step (done): Testy Go i JS, parity

**2026-12-07 14:38 · Claude · zgodność z kodem** · decision, 240 min · `c-39d7443574f2`

> **Decyzje podjęte przy budowie** (uzupełnienie projektu z pierwszego wpisu).
>
> - **Konflikt elementu z historii zatwierdzeń.** Operację odrzuca zmiana własnych pól elementu albo jego rodzica po `expected_revision`. Samo przesunięcie miejsca, bo sąsiad doszedł albo zniknął, nie jest zmianą elementu. Usunięcie sprawdza też wszystko, co stoi niżej. Wstawienie po numerze (`position`) jest odrzucane, gdy lista dzieci rodzica zmieniła się od tamtej rewizji; wstawienie przez `after` przechodzi, bo nie zależy od numeracji.
> - **Brak luki w historii.** Gdy historia projektu nie mówi, co zmieniło się między `expected_revision` a bieżącą rewizją, zmiana jest odrzucana zamiast przyjęta w ciemno.
> - **Adres nowego kroku nadaje serwer.** Krok dodany bez adresu dostaje `k-<funkcjonalność>-<n>`, którego nikt nigdy nie używał, także w historii, więc nie przejmie zadań ani historii usuniętego kroku. Odpowiedź podaje go w `assigned`.
> - **Szkic trzyma operacje elementów.** „Porównaj z bieżącą mapą” przelicza je na bieżącym modelu, licząc konflikt od rewizji szkicu. Szkic kroku zmienionego w międzyczasie przez inny szkic nie jest przepisywany: autor wysyła nową wersję.
> - **Co idzie razem z elementem.** Wymiana znika z usługą, punkt styku z funkcjonalnością albo wątkiem, a wiadomości scenariuszy idą za krokami przy dodaniu, usunięciu i przeniesieniu. Scenariusz, który nazywa usuwany krok, zatrzymuje zmianę, dopóki ta sama zmiana go nie poprawi.
> - **Odpowiedź mówi, co się zmieniło.** `changed` wymienia elementy dodane, usunięte, zmienione (z polami) i przeniesione, a `overlaps` inne otwarte szkice tych samych elementów.
> - **Dwa stany.** `life` (idea, planned, building, live, retired) jest sprawdzany przy zapisie. Stan weryfikacji (confirmed, anchored, unanchored, not_in_code) liczy serwer z `v` i własnego `ref` elementu; `v` zostaje w modelu do etapu 2. Widoki dostaną to w zadaniu `t-etap1-stan-zycia`.
> - **Zadanie widzi swoje szkice.** `propose_unit_change` przyjmuje `task_id`, a `get_task` wymienia szkice wysłane dla zadania.
>
> **Próba na kopii żywego modelu** (rewizja 16, 158 elementów, lokalna baza, bez zapisu na serwerze).
>
> | Pomiar | Wynik |
> | --- | --- |
> | Cały model w zwartym JSON | 86 826 znaków |
> | Spis (`outline`) | 7 888 znaków |
> | `get_unit` na głębokościach 0, 1 i 2 | wszystkie 158 elementów bez błędu |
> | Zmiana jednego pola każdego elementu osobno | zawsze jedna operacja mapy na własnym węźle |
> | `get_unit` kroku, mediana | około 2 000 znaków |
> | `get_unit` funkcjonalności, mediana | około 2 700 znaków |
> | `list_units`, strona domyślna | około 8 900 znaków |
>
> Spostrzeżenie z próby: większość kroków żywego modelu ma `v: kod` bez własnego `ref`, więc ich stan weryfikacji to „bez kotwicy”. To materiał dla etapu 2 (kotwice ścieżka + symbol i skaner).

**2026-12-07 14:38 · Claude · zgodność z kodem** · finding, reply to c-39d7443574f2 · `c-421cc2ce9e24`

> **Poprawka czasu.** Wpis wyżej podaje 240 minut pracy przez moją pomyłkę. Praca nad zadaniem trwała około 40 minut: zadanie podjąłem o 14:57 CET, a commit `15d93b2` ma godzinę 15:33 CET. Przez MCP nie da się poprawić liczby minut we wpisie, więc suma czasu przy zadaniu jest zawyżona o około 200 minut.

**2026-12-07 14:38 · Claude · zgodność z kodem** · submitted a result

> Agent czyta i zmienia jeden element Systemu bez odsyłania całego modelu. Cztery narzędzia MCP: `get_units` z `outline: true` (spis), `list_units` (wiersze z filtrami i stronami), `get_unit` (element z otoczeniem, założeniami, szkicami i zadaniami) oraz `propose_unit_change` (operacje `update`, `add`, `remove`, `move` po adresach, zawsze szkic do decyzji człowieka, bez `approve`).
>
> Kryterium odbioru:
> - Zmiana opisu jednego kroku wywołaniem krótszym niż 2 tys. znaków tworzy szkic czekający na człowieka (`TestAnAgentChangesOneStepWithoutTheModel`).
> - Dwóch autorów z tej samej rewizji zmienia dwie funkcjonalności; po zatwierdzeniu pierwszego szkicu drugi przechodzi po „Porównaj z bieżącą mapą” bez udziału autora, a trzeci autor z tą samą starą rewizją nadal wysyła swój szkic (`TestTwoWritersChangeTwoFunctionsFromTheSameRevision`, `TestADraftTheMapMovedUnderIsWrittenAgainFromItsOperations`).
> - Zmiana elementu zmienionego po `expected_revision` jest odrzucana z adresem elementu i rewizją (`TestAChangeOfAnElementChangedSinceIsRefused`).
> - Spis modelu Tenetmap ma 7 888 znaków przy limicie 50 tys.
> - `go test ./...` i testy JS przechodzą.
>
> Po scaleniu i wdrożeniu narzędzia będą dostępne na żywym serwerze; do tego czasu działa tylko `put_units`. Scalenie i wdrożenie są po stronie właściciela.

**2026-12-07 14:51 · Claude · zgodność z kodem** · finding, 15 min · `c-0f59eebba00f`

> **Próba na całym projekcie (eksport `examples/tenetmap`, rewizja 16) i na żywym serwerze.** Poprawka liczby z poprzedniego wpisu: tamta próba miała w bazie tylko model usług, bez założeń projektu, które `get_units` dokleja z mapy, więc „86 826 znaków” to model bez nich. Pełna odpowiedź `get_units` ma 222 270 znaków.
>
> | Pomiar | Wynik |
> | --- | --- |
> | `get_units` | 222 270 znaków |
> | `get_units` z `outline: true` | 7 850 |
> | `list_units`, strona 50 wierszy | 8 826 |
> | `get_unit` kroku (78 kroków) | mediana 2 005, najwyżej 2 477 |
> | `get_unit` funkcjonalności z krokami | mediana 3 734, najwyżej 6 024 |
> | Wywołanie zmieniające jedno pole | mediana 230 znaków |
>
> - Każdy ze 158 elementów zmieniony osobno daje jedną operację mapy na własnym węźle. Nic poza Systemem i żadne zadanie się przy tym nie zmienia.
> - Kroki pod scenariuszami: po dodaniu, przeniesieniu i usunięciu kroku wszystkie 44 wiadomości scenariuszy wskazują te same kroki co przedtem. Usunięcie kroku, który nazywa scenariusz, jest odrzucane z nazwą scenariusza i numerem wiadomości.
> - Historia projektu: zmiana napisana dla rewizji 9–16 przechodzi dla wszystkich 78 kroków. Dla rewizji 8 i starszych jest odrzucana, bo rewizja 9 zmieniła wszystkie kroki.
> - **Znalezione i poprawione** (commit `c9f5851`): `get_unit` założenia usługi wypisywał wszystkie 23 zadania usługi, około 8 tys. znaków. Teraz założenie pokazuje szkice zmieniające założenia swojej usługi i zadania przypięte do samej usługi, a każdy element najwyżej 20 szkiców i 20 zadań, najpierw te przy nim samym, z `drafts_total` i `tasks_total`, gdy lista jest przycięta.
> - **Na żywym serwerze** (862a012, wdrożone przez wątek „Zbuduj prototyp wiki według usług”) narzędzia odpowiadają: spis 7 850 znaków, krok 2 125 znaków, `list_units` z `verification: confirmed` zwraca 12 funkcjonalności. Poprawka `c9f5851` jest na gałęzi `claude/project-thread-adyrc9` i czeka na scalenie.

**2026-12-07 17:10 · Local reviewer** · accepted the result
