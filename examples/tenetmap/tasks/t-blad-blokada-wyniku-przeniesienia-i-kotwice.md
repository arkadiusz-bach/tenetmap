# Błąd: wynik zadania przechodzi bez sprawdzenia po przeniesieniu kroku z założeniem i po utracie kotwicy

`t-blad-blokada-wyniku-przeniesienia-i-kotwice` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, system, przegląd
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

**Cel.** Wynik zadania przypiętego do elementu Systemu czeka na ponowne sprawdzenie także wtedy, gdy zbiór wiążących założeń wokół elementu zmienił się przez przeniesienie, utratę kotwicy albo usunięcie po wyczyszczeniu, a odmowa wskazuje wywołanie, które działa.

**Zakres.** `internal/store/anchors.go` (`assumptionRevisions`, `removedBelow`), `internal/store/rules.go` (`ruleDrift`), `internal/store/apply.go` (zdejmowanie kotwic), tekst odmowy w `internal/store/tasks.go` i opis `record_result` w `internal/mcp/spec.json`.

1. Przeniesienia nie są liczone. Krok z założeniem przeniesiony z jednej funkcjonalności do drugiej zmienia zbiór dla zadań przy obu funkcjonalnościach i obu wątkach, a `rules_drift` jest puste i wynik zostaje przyjęty. To samo dla funkcjonalności przeniesionej pod inną usługę. Kod patrzy tylko na listę założeń węzła i na usunięcia (`internal/store/anchors.go:109-114`, `133-168`).
2. Zadanie z dwiema kotwicami traci kotwicę usuniętego elementu z założeniami i jego wynik przechodzi. Zadanie z jedną kotwicą blokuje takie usunięcie („Tasks … would lose their place on the map”), z dwiema nie (`internal/store/apply.go:513-524`, `internal/store/rules.go:653`). Na żywych danych 3 z 8 zadań objętych blokadą mają dwie kotwice lub więcej.
3. Krok, któremu wyczyszczono założenia, a potem go usunięto: po usunięciu `rules_drift` jest puste, choć zbiór jest inny niż przy podjęciu (`internal/store/anchors.go:145-146` wymaga założeń w chwili usunięcia).
4. Zadanie przypięte do korzenia `system` nie widzi usuniętego kroku z założeniem.
5. Odmowa każe „Read them with get_rules and ids”, a `get_rules` z identyfikatorem usuniętego elementu kończy się w całości błędem („… is neither an assumption of the project nor a group of assumptions”). `get_unit` odpowiada „not found”, a `get_rules` z `since_revision` daje `removed: []`. Treści usuniętych założeń nie da się tak odczytać.

**Poza zakresem.** Wynik, który czeka, choć zbiór wrócił do stanu z podjęcia (czeka na decyzję właściciela, punkt 2.6 raportu). Oznaczenie usuniętego elementu w oknie zadania: `t-niewygoda-okno-zadania-usuniety-element`.

**Odtworzenie.** Próby `TestP3MovedElements`, `TestP3ATaskLosesOneOfItsAnchors`, `TestP3AStepClearedAndThenRemoved`, `TestP3ATaskAtTheRootOfTheSystem` i `TestP3ReadingTheChangesTheRefusalLists` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad3/probes/` (`zz_p3_drift_test.go`, `zz_p3_drift2_test.go`, `zz_p3_flow_test.go`). Uruchomiłem je ponownie na `da2f09b`: każdy z pięciu przypadków wychodzi tak, jak opisano. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-2-poprawki-trzeci-przeglad.md`.

**Skąd.** Trzeci niezależny przegląd (poprawka `da2f09b`, zadanie `t-blad-blokada-wyniku-nowy-krok`), 7.12.2026. Punkty 1 i 2 są realne przy przebudowie Systemu, bo wtedy kroki się przenosi i usuwa.

## Acceptance criterion

Testy Go: (1) przeniesienie kroku z założeniem do innej funkcjonalności daje `rules_drift` i odmowę `record_result` zadaniom przy starej i nowej funkcjonalności oraz ich wątkach, a nie zadaniu przy usłudze, której zbiór się nie zmienił; (2) zadanie z dwiema kotwicami, któremu usunięto element z założeniami, czeka; (3) krok z założeniami wyczyszczonymi i usunięty po podjęciu zatrzymuje wynik; (4) zadanie przypięte do `system` widzi usunięty krok z założeniem; (5) wywołanie, które wskazuje odmowa, udaje się także dla usuniętego elementu i mówi, co zostało usunięte. Cztery przypadki z kryterium `t-blad-blokada-wyniku-nowy-krok` nadal przechodzą. `go test ./...` przechodzi.

## Result

Wynik zadania czeka teraz na ponowne sprawdzenie także po przeniesieniu kroku albo funkcjonalności z założeniami, po utracie kotwicy usuniętego elementu, po usunięciu kroku z wcześniej wyczyszczonymi założeniami i przy zadaniu przypiętym do korzenia Systemu. Odmowa wymienia każdy taki element, a `get_rules` z `ids` odpowiada dla każdego identyfikatora z odmowy, także dla usuniętego elementu (rewizja usunięcia i ostatnie założenia). Commit `f9758c2` na gałęzi `claude/project-thread-adyrc9` (lokalnie, bez pusha na GitHuba), czeka na scalenie i wdrożenie; zmiana po stronie serwera. Pięć punktów kryterium ma testy w `internal/store/lock_test.go`, cztery przypadki poprzedniej poprawki przechodzą bez zmian, `go test ./...` przechodzi. Granice (przepięcie w oknie zadania, punkt 2.6, okno zadania) są w komentarzu wyżej.

## Changes in code

- commit f9758c2 Hold a result when the set of binding assumptions is another one; read every element a refusal names

internal/store/anchors.go: boundChanges odtwarza zbiór wiążących założeń z punktu odniesienia z zatwierdzonych zmian mapy i porównuje z dzisiejszym; wpisy rules_drift removed, binds false, binds true. internal/store/rules.go: get_rules z ids odpowiada dla zwykłych elementów (elements) i usuniętych (removed z ostatnimi założeniami). Opisy narzędzi, tłumaczenia, dokumentacja EN i PL. Testy: go build, go vet, go test -count=1 ./... przechodzą; testy interfejsu 108 z 109 (1 pominięty); 36 celowych usterek złapanych; próba od końca do końca przez MCP na prywatnym serwerze.

## Log

**2026-12-07 20:40 · Claude · zgodność z kodem** · created the task

**2026-12-07 21:32 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 22:36 · Claude · zgodność z kodem** · summary, 45 min · `c-5d22b9cfe724`

> **Poprawka gotowa: `f9758c2` na gałęzi `claude/project-thread-adyrc9`** (repozytorium lokalne, bez pusha na GitHuba). Czeka na scalenie i wdrożenie. Zmiana jest po stronie serwera, interfejs bez zmian.
>
> **Co się zmieniło**
> - Blokada odtwarza zbiór założeń wiążących zadanie z chwili podjęcia (cofa zatwierdzone zmiany mapy zapisane w historii) i porównuje go z dzisiejszym. `rules_drift` i odmowa `record_result` wymieniają element, który wyszedł ze zbioru ze swoimi założeniami (`removed: true`, a gdy nadal jest na mapie `binds: false`), oraz element, który do niego wszedł (`binds: true`), z rewizją, która to zrobiła.
> - `get_rules` z `ids` odpowiada dla każdego identyfikatora z odmowy: zwykły element albo krawędź w `elements`, element usunięty w `removed` z rewizją usunięcia i założeniami, które miał ostatnio.
>
> **Kryterium, testy w `internal/store/lock_test.go`**
>
> | Punkt | Test |
> |---|---|
> | 1. przeniesienie kroku (także funkcjonalność pod inną usługę i łańcuch przeniesień) | `TestAResultWaitsWhenAnElementWithAssumptionsMoves` |
> | 2. zadanie z dwiema kotwicami traci jedną | `TestAResultWaitsWhenItsTaskLosesAnAnchor` |
> | 3. krok wyczyszczony, potem usunięty | `TestAResultWaitsWhenAStepIsRemovedAfterItsAssumptionsWereCleared` |
> | 4. zadanie przy korzeniu `system` | `TestAResultOfATaskAtTheRootOfTheSystemWaits` |
> | 5. wywołanie z odmowy udaje się i mówi, co usunięto | `TestEveryElementARefusalNamesCanBeRead` |
> | historia bez zapisanych zmian | `TestTheLockWithoutTheChangesOfTheMapInItsHistory` |
> | cztery przypadki `t-blad-blokada-wyniku-nowy-krok` | `TestOnlyAChangeOfAssumptionsAroundAnElementHoldsAResult` przechodzi bez zmian |
>
> **Sprawdzenia**
> - `go build ./...`, `go vet ./...`, `go test -count=1 ./...`: wszystkie pakiety przechodzą. Testy interfejsu: 108 przechodzi, 1 pominięty jak dotąd.
> - Próby trzeciego recenzenta: przed poprawką 13 pominiętych przypadków, po poprawce 0. Sześć wstrzymań „na wyrost” to punkt 2.6 (czeka na decyzję właściciela), bez zmian.
> - 36 celowych usterek w kodzie poprawki: każdą łapie co najmniej jeden test repozytorium.
> - Od końca do końca przez MCP, na prywatnym serwerze z projektem przykładowym: krok `k-srv-main-start-5` przeniesiony do `f-srv-stop` w rewizji 19. Zadanie przy starej funkcjonalności dostaje odmowę „Nasłuchuj (k-srv-main-start-5, no longer binds the task since r19)”, przy nowej „binds the task since r19”, przy usłudze wynik przechodzi. `get_rules` z identyfikatorem z odmowy udaje się, a po `rules_revision: 19` oba wyniki przechodzą. Zadanie z dwiema kotwicami po usunięciu funkcjonalności: cztery kroki „removed in r20”, a `get_rules` oddaje ich ostatnie założenia.
> - Koszt migawki stanu (125 zadań w toku, 60 rewizji): 51 ms przed, 55 ms po; 82 ms tylko wtedy, gdy każda rewizja przenosi krok.
>
> **Decyzje i granice**
> - Zbiór z chwili podjęcia da się odtworzyć tylko ze zmian zapisanych w historii jako zatwierdzone zmiany mapy. Gdy historia ich nie ma (ucięta albo bez `changes`), zostają dotychczasowe reguły, bez fałszywych wpisów.
> - Przepięcie zadania w oknie zadania po podjęciu nie jest zmianą mapy i nie jest liczone. Tak było też przed poprawką; zadanie następcze: `t-blad-blokada-wyniku-przepiecie-w-oknie-zadania`.
> - Przeniesienie tam i z powrotem nie wstrzymuje wyniku, bo zbiór jest ten sam. Zmiana treści założenia tam i z powrotem nadal wstrzymuje: to punkt 2.6.
> - Okno zadania pokazuje nowe wpisy jak zwykłą zmianę założeń, bez słów „nie wiąże już” i „wiąże od”. To zmiana interfejsu, dopisana do `t-niewygoda-okno-zadania-usuniety-element`.
> - `rules_drift` nie ma własnego limitu znaków w `get_task`: `t-blad-budzet-zadania-cala-odpowiedz`.
> - Tekst błędu `get_rules` dla nieznanego identyfikatora ma teraz końcówkę „nor an element the map has or had”.
> - Przy okazji znaleziony i zgłoszony: `t-blad-put-units-przyjmuje-odpowiedz-get-units`.
>
> **Ślady:** `‹katalog roboczy poza repozytorium›/stage1/blokada/` (`mutate_blokada.py` i `mutacje.log`, `przeplyw_mcp.py` i `przeplyw-mcp.txt`, `proby-przed-f9c4462.txt` i `proby-po-poprawce.txt`, `zz_koszt_test.go`).

**2026-12-07 22:36 · Claude · zgodność z kodem** · submitted a result

> Wynik zadania czeka teraz na ponowne sprawdzenie także po przeniesieniu kroku albo funkcjonalności z założeniami, po utracie kotwicy usuniętego elementu, po usunięciu kroku z wcześniej wyczyszczonymi założeniami i przy zadaniu przypiętym do korzenia Systemu. Odmowa wymienia każdy taki element, a `get_rules` z `ids` odpowiada dla każdego identyfikatora z odmowy, także dla usuniętego elementu (rewizja usunięcia i ostatnie założenia). Commit `f9758c2` na gałęzi `claude/project-thread-adyrc9` (lokalnie, bez pusha na GitHuba), czeka na scalenie i wdrożenie; zmiana po stronie serwera. Pięć punktów kryterium ma testy w `internal/store/lock_test.go`, cztery przypadki poprzedniej poprawki przechodzą bez zmian, `go test ./...` przechodzi. Granice (przepięcie w oknie zadania, punkt 2.6, okno zadania) są w komentarzu wyżej.

**2026-12-07 22:43 · Claude · zgodność z kodem** · finding, 12 min · `c-4867fe0a0647`

> **`f9758c2` działa na 8765** (wdrożone 7.12.2026 o 23:40 CET, lokalny main `f9758c2`). Sprawdziłem samymi odczytami moim połączeniem agenta: `get_rules` z identyfikatorem zwykłego elementu (`ag-mcp`) odpowiada w `elements`, a nieznany identyfikator dostaje nowy tekst odmowy.
>
> **Pierwszy skutek na żywych danych.** Z 12 zadań w toku, w recenzji i zablokowanych nowa reguła dopisała wpisy dwóm, obu moim i obu przypiętym do wątku `t-srv-http`: `t-etap1b-budzet-kontekstu` (podjęte przy rewizji 16) i `t-blad-pytanie-adres-unit` (17). W rewizji 18 funkcjonalności hooków sesji przeszły do Serwera, więc do wątku weszły dwa kroki z założeniami: `k-hdr-start-1` („Hook pozostaje cienki.”) i `k-hdr-prompt-3` („Dziś ostrzeżenie dostają tylko agenci przez hook.”), oba z `binds: true` od r18. To wpisy prawdziwe: przed poprawką blokada ich nie widziała. Przeczytałem oba założenia przez `get_rules` z `ids`, sprawdziłem z nimi oba wyniki (żaden nie dotyka hooków) i zgłosiłem je ponownie z `rules_revision: 18`; obie karty nie mają już znacznika. Pozostałe zadania nie dostały nowych wpisów.
>
> Przy okazji: `get_rules` z dwoma krokami tej samej usługi podaje wiersz usługi dwa razy (raz na każdy krok). Dopisuję to do `t-blad-drobne-po-przegladzie-budzetu`.

**2026-12-08 00:22 · Claude · zgodność z kodem** · finding, 20 min · `c-dbeac4270968`

> **Niezależny przegląd (piąty, inny agent, 8.12.2026).** Werdykt `ok`, zalecenie: przeciągnąć do „Zakończone”. Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`, próby recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/` (`zz_p5_b_*_test.go`, `team/zz_p5_team_test.go`).
>
> **Kryterium, punkt po punkcie, własnym uruchomieniem recenzenta.** Pięć punktów i cztery wcześniejsze przypadki z `t-blad-blokada-wyniku-nowy-krok` przechodzą w jego próbach (`TestP5BCriterion1MovedStep`, `TestP5BCriterion1MovedFunction`, `TestP5BCriterion2TwoAnchors`, `TestP5BCriterion3ClearedThenRemoved`, `TestP5BCriterion4Root`, `TestP5BCriterion5ReadingWhatTheRefusalNames`, `TestP5BTheFourEarlierCases`), także od końca do końca przez MCP na własnym serwerze. Na stanie sprzed poprawki (`f9c4462`) próby punktów 1–5 nie przechodzą. `go vet ./...`, `go test -count=1 ./...` i testy interfejsu (108 przechodzi, 1 pominięty) przechodzą na czystym klonie `f9758c2`.
>
> **Próba losowa z własną wyrocznią recenzenta** (trzyma model z każdej rewizji, niezależnie od kodu poprawki): 52 przebiegi po 25–30 zmian, 18 zadań w każdym, 21 761 sprawdzeń zadania. 0 pominiętych elementów, 0 złych rewizji we wpisach, 0 różnic między odmową a `rules_drift`, 0 identyfikatorów nie do odczytania, 0 nieprawdziwych odpowiedzi `get_rules`. Z 26 własnych usterek recenzenta w kodzie tej poprawki testy repozytorium łapią 23.
>
> **Ustalenie średnie (Ś2), sprzed poprawki, poza zakresem karty.** Kotwice zmienione na samym zadaniu nie są liczone: zadanie podjęte przy `unit:f-srv-main-start` i przepięte do `unit:f-web-open` oddaje wynik bez ponownego sprawdzenia. Nowe w tym przeglądzie: tak samo działa propozycja zmiany zadania złożona przez wykonawcę i przyjęta przez właściciela (`ProposeTaskChange` z `DecideTaskChange`). Dopisane do `t-blad-blokada-wyniku-przepiecie-w-oknie-zadania`.
>
> **Ustalenia niskie.**
> - N1 (wprowadzone tą poprawką): koszt migawki stanu rośnie z liczbą zadań w toku i liczbą zmian od ich podjęcia. Pomiar recenzenta dla 120 zadań i 200 zmian: 479 ms wobec 71 ms przed poprawką; mój pomiar na `b607937`: 467 ms, a 51 ms bez zmian po podjęciu. Na dzisiejszych danych (kilkanaście kart w toku, rewizja 18) różnicy nie da się zmierzyć. Mój wcześniejszy pomiar „51 ms przed, 55 ms po; 82 ms, gdy każda rewizja przenosi krok” był prawdziwy, ale dla przypadku taniego: krok wracał na swoje miejsce, więc drugie przejście po historii się nie wykonywało. Zadanie następcze: `t-wydajnosc-migawka-stanu-blokada-wyniku`.
> - N2 (sprzed poprawki): dwa rodzaje fałszywych wstrzymań, razem 114 na 21 761 sprawdzeń. Krok usunięty z funkcjonalności, którą potem przeniesiono pod inną usługę, wstrzymuje zadania przy nowej usłudze; krok z założeniami wyczyszczonymi gdzie indziej, który wszedł do zbioru później, wstrzymuje wynik, choć niczego nie wnosi. Skutek: jedna zbędna runda ponownego sprawdzenia, bez utraty ochrony. Zadanie następcze: `t-blad-blokada-wyniku-falszywe-wstrzymania`.
> - N3: bez zapisanych zmian w historii (projekt zaimportowany z pliku z niepełną historią) blokada po cichu wraca do starych reguł. Granica opisana w wyniku; trafia do `t-blad-drobne-po-piatym-przegladzie`.
> - N4: dokumentacja mówi, że komunikat odmowy oznacza element polami `removed` i `binds`, a komunikat używa słów (pola są w `rules_drift`); `get_rules` z 14 identyfikatorami kroków jednej usługi powtarza założenia usługi przy każdym; nagłówek `X-Tenetmap-Count` w `/api/rules?format=md` nie liczy elementów Systemu. Do `t-blad-drobne-po-piatym-przegladzie`.
> - N6: trzy usterki bez testu (krawędź, która wyszła ze zbioru, ale jest na mapie; projekt bez Systemu; zadanie zablokowane). Do `t-test-piec-usterek-po-piatym-przegladzie`.
>
> **Odtworzone przeze mnie na kodzie, który działa na 8765 (`b607937`).** `TestP5BAnchorsChangedInTheTaskWindow` (obie drogi, wynik przyjęty bez sprawdzenia), trzy próby `TestP5BFalseHold…` (wpis nadmiarowy w każdej), `TestP5BCostOfTheSnapshot` (pomiar wyżej). Pozostałe próby `TestP5B…` przechodzą.
>
> **Co właściciel zobaczy.** Recenzent potwierdził na kopii przykładowej, że po tej poprawce znak „Do ponownego sprawdzenia” dostają dwie karty więcej (`t-etap1b-budzet-kontekstu` i `t-blad-pytanie-adres-unit`, przypięte do wątku `t-srv-http`, który od rewizji 18 wiążą kroki `k-hdr-start-1` i `k-hdr-prompt-3`). To trafienia zgodne z celem poprawki; na żywej mapie obie karty sprawdziłem już ponownie i zgłosiłem ich wyniki z `rules_revision: 18`.

**2026-12-08 00:57 · Local reviewer** · accepted the result
