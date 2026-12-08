# Błąd: nowy krok bez założeń blokuje wynik zadań przy jego funkcjonalności i usłudze

`t-blad-blokada-wyniku-nowy-krok` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: błąd, system, przegląd
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

**Cel.** Wynik zadania przypiętego do elementu Systemu czeka na ponowne sprawdzenie dokładnie wtedy, gdy zmienił się zbiór wiążących założeń, które go dotyczą: nie częściej i nie rzadziej.

**Zakres.** `internal/store/anchors.go` (`assumptionRevisions`) i to, co z niego korzysta: `TaskDrift`, `RecordResult`.

1. Fałszywa blokada. Dodanie kroku bez założeń pod funkcjonalnością odrzuca `record_result` zadań przypiętych do tej funkcjonalności i do jej usługi: „Assumptions changed after revision 2: New step without assumptions (k-srv-main-start-6, r3)”. Brak elementu przy podjęciu jest liczony jako zmiana wobec pustej listy założeń. Przy przebudowie Systemu każdy nowy krok zatrzymuje wyniki zadań przypiętych do usługi, dopóki agent nie ponowi zgłoszenia.
2. Luka w drugą stronę. Usunięcie kroku, który miał wiążące założenie, nie daje `rules_drift` ani odmowy dla zadań przypiętych do jego funkcjonalności i usługi, choć założenie `z-zmiana-zalozen` liczy wyjście założenia ze zbioru jako zmianę.

**Odtworzenie.** Próby niezależnego recenzenta `TestProbeAddedStepWithoutAssumptions` i `TestProbeRemovedStepWithAssumptions` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/zz_probe_anchor_test.go`; uruchomione ponownie na stanie 27a7f51 dają opisane wyniki.

**Skąd.** Niezależny przegląd wyniku `t-blad-kotwica-unit` z 7.12.2026.

## Acceptance criterion

Test Go: po dodaniu kroku bez założeń wynik zadania przypiętego do funkcjonalności i do usługi jest przyjmowany bez `rules_revision`; po dodaniu kroku z założeniem i po usunięciu kroku z założeniem zadanie ma `rules_drift`, a `record_result` prosi o ponowne sprawdzenie; zmiana nazwy innej funkcjonalności tej samej usługi niczego nie blokuje. `go test ./...` przechodzi.

## Result

Wynik zadania przypiętego do elementu Systemu czeka teraz tylko wtedy, gdy naprawdę zmienił się zbiór założeń wokół elementu. Commit `da2f09b` na gałęzi `claude/project-thread-adyrc9` (repozytorium lokalne, bez pusha na GitHuba), oparty na main `03032c3`; czeka na scalenie. Zmiana jest po stronie serwera, bez zmian w interfejsie.

**Co się zmieniło**

- Element, który przychodzi albo odchodzi bez założeń, nie jest już zmianą założeń (`assumptionsChanged` w `internal/store/anchors.go`, używane przez `assumptionRevisions` i `elementAssumptions`). Nowy krok bez założeń nie zatrzymuje wyników zadań przypiętych do jego funkcjonalności i usługi.
- Usunięty krok, który miał założenie, jest zmianą: `removedBelow` znajduje w historii węzły z założeniami usunięte spod przypiętego elementu po rewizji, od której pracował wykonawca. Zadanie dostaje wpis w `rules_drift` z polem `removed`, a `record_result` wymienia go jako „usunięty w rN”. Po ponownym zgłoszeniu z `rules_revision` wynik przechodzi i zadanie przestaje czekać.
- Opis `record_result` i `docs/agents.md` (obie wersje) mówią, które zmiany się liczą.

**Sprawdzenie**

| Co | Wynik |
| --- | --- |
| `TestOnlyAChangeOfAssumptionsAroundAnElementHoldsAResult`: nowy krok bez założeń, nowy krok z założeniem, usunięty krok z założeniem, zmiana nazwy innej funkcjonalności; zadania przy funkcjonalności, usłudze i sąsiednim kroku | przechodzi |
| Ten test bez poprawki | nie przechodzi („a new step without assumptions: t-fn waits”) |
| `TestAResultWaitsWhenAssumptionsAroundItsElementChange` (wcześniejszy) | przechodzi bez zmian |
| `go vet ./...`, `go test ./...`, testy JS (109, 108 przechodzi, 1 pominięty) | czysto |

Zapisy zgodności zmieniły się tylko o opis `record_result` i jeden nowy tekst z tłumaczeniem.

**Granice**

- Przeniesienie elementu pod inną usługę (operacja `move`) zmienia założenia nad nim, ale nie jest liczone jako zmiana, jeśli same założenia nowej usługi nie zmieniły się po podjęciu. To osobny przypadek, poza tym zadaniem.
- W oknie zadania wpis o usuniętym kroku wygląda jak każdy inny wpis „Do ponownego sprawdzenia”; odnośnik „zobacz zmianę” prowadzi do szkicu, który krok usunął. Kliknięcie nazwy kroku w tej ramce otwiera stronę „Funkcje” zamiast kroku (tak było już wcześniej, dla każdego kroku); zgłaszam to osobno.

## Changes in code

- commit da2f09b Hold a result only when the assumptions around its element changed

internal/store/anchors.go: assumptionsChanged, removedBelow; internal/store/rules.go: ruleDrift lists removed nodes with assumptions; internal/store/proposals.go: elementAssumptions uses assumptionsChanged; internal/store/tasks.go: the refusal names a removed element; internal/store/anchors_test.go: one test with four cases; spec.json, docs/agents.md, docs/agents.pl.md, locales/pl.json, parity records.

## Log

**2026-12-07 18:50 · Claude · zgodność z kodem** · created the task

**2026-12-07 19:02 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 19:09 · Claude · zgodność z kodem** · submitted a result

> Wynik zadania przypiętego do elementu Systemu czeka teraz tylko wtedy, gdy naprawdę zmienił się zbiór założeń wokół elementu. Commit `da2f09b` na gałęzi `claude/project-thread-adyrc9` (repozytorium lokalne, bez pusha na GitHuba), oparty na main `03032c3`; czeka na scalenie. Zmiana jest po stronie serwera, bez zmian w interfejsie.
>
> **Co się zmieniło**
>
> - Element, który przychodzi albo odchodzi bez założeń, nie jest już zmianą założeń (`assumptionsChanged` w `internal/store/anchors.go`, używane przez `assumptionRevisions` i `elementAssumptions`). Nowy krok bez założeń nie zatrzymuje wyników zadań przypiętych do jego funkcjonalności i usługi.
> - Usunięty krok, który miał założenie, jest zmianą: `removedBelow` znajduje w historii węzły z założeniami usunięte spod przypiętego elementu po rewizji, od której pracował wykonawca. Zadanie dostaje wpis w `rules_drift` z polem `removed`, a `record_result` wymienia go jako „usunięty w rN”. Po ponownym zgłoszeniu z `rules_revision` wynik przechodzi i zadanie przestaje czekać.
> - Opis `record_result` i `docs/agents.md` (obie wersje) mówią, które zmiany się liczą.
>
> **Sprawdzenie**
>
> | Co | Wynik |
> | --- | --- |
> | `TestOnlyAChangeOfAssumptionsAroundAnElementHoldsAResult`: nowy krok bez założeń, nowy krok z założeniem, usunięty krok z założeniem, zmiana nazwy innej funkcjonalności; zadania przy funkcjonalności, usłudze i sąsiednim kroku | przechodzi |
> | Ten test bez poprawki | nie przechodzi („a new step without assumptions: t-fn waits”) |
> | `TestAResultWaitsWhenAssumptionsAroundItsElementChange` (wcześniejszy) | przechodzi bez zmian |
> | `go vet ./...`, `go test ./...`, testy JS (109, 108 przechodzi, 1 pominięty) | czysto |
>
> Zapisy zgodności zmieniły się tylko o opis `record_result` i jeden nowy tekst z tłumaczeniem.
>
> **Granice**
>
> - Przeniesienie elementu pod inną usługę (operacja `move`) zmienia założenia nad nim, ale nie jest liczone jako zmiana, jeśli same założenia nowej usługi nie zmieniły się po podjęciu. To osobny przypadek, poza tym zadaniem.
> - W oknie zadania wpis o usuniętym kroku wygląda jak każdy inny wpis „Do ponownego sprawdzenia”; odnośnik „zobacz zmianę” prowadzi do szkicu, który krok usunął. Kliknięcie nazwy kroku w tej ramce otwiera stronę „Funkcje” zamiast kroku (tak było już wcześniej, dla każdego kroku); zgłaszam to osobno.

**2026-12-07 19:09 · Claude · zgodność z kodem** · decision, 25 min · `c-993eea9953e2`

> **Decyzje przy poprawce (commit `da2f09b`).**
>
> 1. Zmianą założeń elementu jest tylko różnica między listami, przy czym brak elementu znaczy to samo co pusta lista. Dzięki temu dodanie i usunięcie elementu bez założeń niczego nie zatrzymuje.
> 2. Usunięte elementy czytam z historii mapy, a nie z `claimed_assumptions` zadania. Powód: krok dodany z założeniem po podjęciu zadania i potem usunięty też zmienia zbiór, a w zapisie z podjęcia go nie ma.
> 3. Liczę tylko węzły usunięte spod przypiętego elementu (po łańcuchu rodziców, także przez inne usunięte węzły). Elementu nad przypiętym nie da się usunąć, dopóki zadanie jest otwarte.
> 4. Wpis o usuniętym elemencie ma pole `removed: true`; istniejące pola (`id`, `label`, `scope`, `changed_revision`) zostają, więc interfejs i agenci czytają go jak dotąd.
>
> Test powstał przed poprawką i bez niej nie przechodzi.

**2026-12-07 19:14 · Claude · zgodność z kodem** · progress, 2 min · `c-17f1bd59286c`

> **Wdrożone na 8765.** Commit `da2f09b` (wynik wstrzymuje tylko zmiana założeń wokół elementu zadania) jest scalony do `system-krok3` i do lokalnego `main` (da2f09b) i działa na 8765 od 7.12.2026, około 20:12 CET (wiadomość od wątku, który scala i wdraża). Na GitHubie `main` to nadal 03032c3. Zmiana jest tylko po stronie serwera, więc nie ma podglądu. Przed przeciągnięciem karty czeka jeszcze przegląd przez innego agenta.

**2026-12-07 20:41 · Claude · zgodność z kodem** · finding · `c-6399d4c53e2a`

> **Trzeci niezależny przegląd (inny agent, 7.12.2026): kryterium spełnione, zastrzeżenia poza kryterium.**
>
> Cztery przypadki z kryterium przechodzą, test nie przechodzi bez poprawki, regresji nie ma.
>
> **Sprawdzone przez uruchomienie**
>
> - Niezależna wyrocznia (zbiór wiążących założeń elementu przy podjęciu i teraz): 5 zmian razy 7 zadań, 35 wierszy zgodnych.
> - Funkcjonalność usunięta z krokami, kilka zmian naraz i `rules_revision` za małe, za duże i aktualne: zgodnie z opisem.
> - Żywa aplikacja (tylko odczyt): rewizja 18 dodała 9 elementów bez założeń; trzy otwarte zadania, które mają je w zasięgu, nie pokazują fałszywej blokady.
> - Z 8 celowych usterek testy repozytorium łapią 6. Koszt migawki projektu bez zmian (49 ms).
>
> **Luki poza kryterium** (odtworzyłem je sam na `da2f09b`)
>
> - 2.1: przeniesienia nie są liczone. Krok z założeniem przeniesiony do innej funkcjonalności zmienia zbiór dla czterech zadań, a wynik przechodzi.
> - 2.2: zadanie z dwiema kotwicami traci kotwicę usuniętego elementu z założeniami i jego wynik przechodzi.
> - 2.3: krok z założeniami wyczyszczonymi, a potem usunięty, nie zatrzymuje wyniku.
> - 2.4: zadanie przypięte do korzenia `system` nie widzi usuniętego kroku.
> - 2.5: odmowa każe czytać zmiany przez `get_rules` z `ids`, a to wywołanie kończy się błędem dla usuniętego elementu.
>
> Punkty 2.1–2.5 są w zadaniu następczym `t-blad-blokada-wyniku-przeniesienia-i-kotwice`, a 2.7 (okno zadania nie oznacza usuniętego elementu) w `t-niewygoda-okno-zadania-usuniety-element`.
>
> **Do decyzji właściciela (2.6, decyzja 2 przy poprawce).** Wynik czeka, choć zbiór wrócił do stanu z podjęcia: krok z założeniem dodany i usunięty przed wynikiem, założenie przepisane i przywrócone. To „częściej”, niż mówi cel zadania. Moje zalecenie: zostawić jako ostrożność, bo agent mógł pracować na stanie pośrednim, a ponowienie wyniku z `rules_revision` kosztuje jedno wywołanie.
>
> **Werdykt recenzenta.** Przeciągnąć do „Zakończone” po założeniu zadania następczego. Zadania następcze są założone, więc karta może iść do „Zakończone”.
>
> Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-2-poprawki-trzeci-przeglad.md`. Próby i logi: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad3/`.

**2026-12-08 00:57 · Local reviewer** · accepted the result
