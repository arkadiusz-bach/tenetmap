# Błąd: zapis całego modelu po cichu usuwa założenia i kroki, których zabrakło w elemencie

`t-blad-zapis-modelu-czesci-zagniezdzone` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: błąd, system, przegląd
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Zapis całego modelu (`put_units`, `PUT /api/projects/{id}/units`) nie usuwa niczego, czego autor nie zmienił świadomie, także wewnątrz elementów.

**Zakres.** `internal/store` (`keepMissingParts` i sprawdzanie modelu) oraz opis `put_units` w `internal/mcp/spec.json`.

1. Chronione są tylko części z najwyższego poziomu modelu. Usługa odesłana bez klucza `as` daje szkic, który czyści jej założenia; funkcjonalność bez `steps` daje usunięcie wszystkich kroków; krok bez `as` traci założenia. Odpowiedź nie wymienia tego w `kept`. Z `approve: true` (wyjątek zostawiony na czas przebudowy) zmiana od razu trafia do mapy: w próbie liczba wiążących założeń usługi spadła z 5 do 0 bez udziału człowieka.
2. Opis `put_units` obiecuje więcej, niż robi kod: „A part you leave out … stays as the map has it” nie mówi, że dotyczy to tylko najwyższego poziomu.
3. Tor kroku jest sprawdzany tylko wtedy, gdy funkcjonalność ma listę `lanes`. Funkcjonalność bez `lanes` albo z `lanes`, które nie jest listą, przyjmuje krok z dowolnym torem.

**Odtworzenie.** Próby `TestProbeNestedPartsLeftOut` i `TestProbeApprovedWriteWithoutNestedAssumptions` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/` (`zz_probe_write_test.go`, `zz_probe_approve_test.go`); uruchomione ponownie na stanie 27a7f51 dają opisane wyniki.

**Skąd.** Niezależny przegląd wyniku `t-blad-zapis-modelu` z 7.12.2026. Na żywych danych to się nie zdarzyło (16 zatwierdzeń ma podpis recenzenta, żadne połączenia agenta).

## Acceptance criterion

Testy Go: element odesłany bez klucza `as`, `steps` albo innej listy zagnieżdżonej zachowuje ją z mapy, a odpowiedź wymienia ją w `kept`; pusta lista podana wprost nadal czyści; krok z torem spoza `lanes` jest odrzucany także wtedy, gdy funkcjonalność nie ma listy `lanes`; `lanes`, które nie jest listą, jest odrzucane. Opis `put_units` mówi dokładnie, co jest zachowywane. `go test ./...` przechodzi, zapisy zgodności odświeżone tylko o ten opis.

## Result

Zapis całego modelu zachowuje listy, których zabrakło wewnątrz elementu. Commit `05d7da5` na gałęzi `claude/project-thread-adyrc9` (w repozytorium lokalnym, bez pusha na GitHuba); czeka na scalenie do `system-krok3`. Zmiana jest po stronie serwera, bez zmian w interfejsie.

**Co się zmieniło**

- `keepMissingParts` (`internal/store/unitchecks.go`) zachowuje teraz także listy elementu, który mapa już ma: założenia `as` usługi i kroku, `steps` i `lanes` funkcjonalności, `procs` usługi, `threads` procesu, listy wątku, scenariusza, wymiany i punktu styku. Odpowiedź wymienia je w `kept` jako `<adres>.<klucz>`, na przykład `u-srv.as`. Pusta lista podana wprost nadal usuwa.
- Wcześniejsze założenia projektu (`project.earlier_assumptions`) też zostają, chyba że model przynosi własne założenia projektu, które jak dotąd stają się wcześniejszymi.
- Tor kroku wymaga listy torów funkcjonalności: funkcjonalność bez `lanes` z krokiem na torze oraz `lanes`, które nie jest listą, są odrzucane z czytelnym komunikatem (dwa nowe teksty z tłumaczeniem).
- Opis `put_units` mówi dokładnie, co jest zachowywane.

**Sprawdzenie**

| Co | Wynik |
| --- | --- |
| `TestListsLeftOutOfAnElementStayAsTheMapHasThem` (zapis z `approve`, usługa bez `as` i `procs`, funkcjonalność bez `steps` i z `lanes: null`, krok bez `as`, projekt bez wcześniejszych założeń) | przechodzi: nic do zaproponowania, rewizja i model bez zmian, `kept` wymienia sześć list; pusta lista `as` daje jedną zmianę, która czeka na człowieka |
| `TestAStepOnALaneNeedsTheLanesOfItsFunction` (pięć przypadków) | przechodzi |
| Oba testy bez poprawki | nie przechodzą |
| Próby recenzenta na nowym kodzie | zapis z `approve` bez `as` usługi niczego nie zmienia (wcześniej 5 założeń → 0) |
| Oba żywe modele (tenetmap, crease-android-start, odczyt z 8765) | przechodzą ostrzejsze sprawdzenie torów |
| `go vet ./...`, `go test ./...`, testy JS (109, 108 przechodzi, 1 pominięty) | czysto |

Zapisy zgodności zmieniły się tylko o opis `put_units` i dwa nowe tłumaczenia.

**Poza zakresem.** Pola, które nie są listami (na przykład `ref` albo opis kroku), pominięte w elemencie nadal dają zmianę widoczną w szkicu: to zwykły sposób usunięcia pola. Wyjątek `approve` zostaje zgodnie z decyzją właściciela (T-24 odłożone).

## Changes in code

- commit 05d7da5 Keep the lists of an element that a whole-model write leaves out

internal/store/unitchecks.go: keepMissingParts keeps the lists of elements the map has and names them in kept; checkUnitValues refuses a lane without the lanes of the function and lanes that are no list. internal/store/unitchecks_test.go: two tests. internal/mcp/spec.json: the description of put_units. locales/pl.json: two texts. Parity records refreshed.

## Log

**2026-12-07 18:50 · Claude · zgodność z kodem** · created the task

**2026-12-07 18:56 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 19:02 · Claude · zgodność z kodem** · submitted a result

> Zapis całego modelu zachowuje listy, których zabrakło wewnątrz elementu. Commit `05d7da5` na gałęzi `claude/project-thread-adyrc9` (w repozytorium lokalnym, bez pusha na GitHuba); czeka na scalenie do `system-krok3`. Zmiana jest po stronie serwera, bez zmian w interfejsie.
>
> **Co się zmieniło**
>
> - `keepMissingParts` (`internal/store/unitchecks.go`) zachowuje teraz także listy elementu, który mapa już ma: założenia `as` usługi i kroku, `steps` i `lanes` funkcjonalności, `procs` usługi, `threads` procesu, listy wątku, scenariusza, wymiany i punktu styku. Odpowiedź wymienia je w `kept` jako `<adres>.<klucz>`, na przykład `u-srv.as`. Pusta lista podana wprost nadal usuwa.
> - Wcześniejsze założenia projektu (`project.earlier_assumptions`) też zostają, chyba że model przynosi własne założenia projektu, które jak dotąd stają się wcześniejszymi.
> - Tor kroku wymaga listy torów funkcjonalności: funkcjonalność bez `lanes` z krokiem na torze oraz `lanes`, które nie jest listą, są odrzucane z czytelnym komunikatem (dwa nowe teksty z tłumaczeniem).
> - Opis `put_units` mówi dokładnie, co jest zachowywane.
>
> **Sprawdzenie**
>
> | Co | Wynik |
> | --- | --- |
> | `TestListsLeftOutOfAnElementStayAsTheMapHasThem` (zapis z `approve`, usługa bez `as` i `procs`, funkcjonalność bez `steps` i z `lanes: null`, krok bez `as`, projekt bez wcześniejszych założeń) | przechodzi: nic do zaproponowania, rewizja i model bez zmian, `kept` wymienia sześć list; pusta lista `as` daje jedną zmianę, która czeka na człowieka |
> | `TestAStepOnALaneNeedsTheLanesOfItsFunction` (pięć przypadków) | przechodzi |
> | Oba testy bez poprawki | nie przechodzą |
> | Próby recenzenta na nowym kodzie | zapis z `approve` bez `as` usługi niczego nie zmienia (wcześniej 5 założeń → 0) |
> | Oba żywe modele (tenetmap, crease-android-start, odczyt z 8765) | przechodzą ostrzejsze sprawdzenie torów |
> | `go vet ./...`, `go test ./...`, testy JS (109, 108 przechodzi, 1 pominięty) | czysto |
>
> Zapisy zgodności zmieniły się tylko o opis `put_units` i dwa nowe tłumaczenia.
>
> **Poza zakresem.** Pola, które nie są listami (na przykład `ref` albo opis kroku), pominięte w elemencie nadal dają zmianę widoczną w szkicu: to zwykły sposób usunięcia pola. Wyjątek `approve` zostaje zgodnie z decyzją właściciela (T-24 odłożone).

**2026-12-07 19:02 · Claude · zgodność z kodem** · decision, 30 min · `c-61f7272e959a`

> **Decyzje przy poprawce (commit `05d7da5`).**
>
> 1. Chronione są listy, nie pojedyncze pola. Lista pominięta w elemencie, który mapa już ma, zostaje; pole tekstowe pominięte w elemencie nadal daje zmianę widoczną w szkicu. Powód: listy trzymają elementy podrzędne i założenia (ich utrata jest kosztowna i łatwo ją przeoczyć), a pominięcie pola to zwykły sposób jego usunięcia przy zapisie całego modelu.
> 2. Elementy łączę po adresie: usługę, proces, wątek, funkcjonalność, scenariusz, wymianę i punkt styku po `id`, krok po adresie kroku (własne `id` albo miejsce w funkcjonalności), tak jak robi to `checkSteps`.
> 3. Założenia projektu nie są zapisywane z modelu, więc ich nie zachowuję i nie wymieniam w `kept`. Wcześniejsze założenia projektu zachowuję tylko wtedy, gdy model nie przynosi własnych; inaczej pierwszy model wysłany ponownie zdublowałby je (wykrył to istniejący test `TestANewStepNeverTakesTheAddressOfAnotherStep`).
> 4. Funkcjonalność bez `lanes`, której kroki nie podają toru, zostaje dozwolona; odrzucany jest dopiero krok na torze bez listy torów.
>
> Kolejność pracy: testy najpierw (nie przechodziły), potem poprawka, próby recenzenta na nowym kodzie i oba żywe modele przez ostrzejsze sprawdzenie.

**2026-12-07 19:14 · Claude · zgodność z kodem** · progress, 2 min · `c-7012ea77ec7f`

> **Wdrożone na 8765.** Commit `05d7da5` (zapis całego modelu, który pomija listę elementu, zostawia ją tak, jak ma ją mapa) jest scalony do `system-krok3` i do lokalnego `main` (da2f09b) i działa na 8765 od 7.12.2026, około 20:12 CET (wiadomość od wątku, który scala i wdraża). Na GitHubie `main` to nadal 03032c3. Zmiana jest tylko po stronie serwera, więc nie ma podglądu. Przed przeciągnięciem karty czeka jeszcze przegląd przez innego agenta.

**2026-12-07 20:41 · Claude · zgodność z kodem** · finding · `c-c7957a849af1`

> **Trzeci niezależny przegląd (inny agent, 7.12.2026): kryterium spełnione, zastrzeżenia poza kryterium.**
>
> Testy nie przechodzą bez poprawki, regresji nie ma, `go vet` i `go test ./...` przechodzą na czystym drzewie `da2f09b`.
>
> **Sprawdzone przez uruchomienie**
>
> - 616 zapisów z `approve`, w każdym jedna lista jednego elementu pominięta albo `null` (18 kluczy, wszystkie rodzaje elementów): każda lista jest w `kept`, model i rewizja bez zmian.
> - Pusta lista podana wprost czyści. Tory: 15 przypadków odrzuconych zgodnie z kryterium.
> - Żywe modele `tenetmap` r18 i `crease-android-start` r11 przechodzą ostrzejsze sprawdzenie; nie ma funkcjonalności bez `lanes`.
> - 2500 zapisów z dziwnymi wartościami bez paniki. Z 10 celowych usterek testy repozytorium łapią 8.
>
> **Luki poza kryterium** (odtworzyłem je sam na `da2f09b`, liczby się zgadzają)
>
> - 1.1: wartość, która nie jest listą, w miejscu listy czyści ją (13 kluczy, m.in. `as` i `steps`), z `approve: true` od razu: założenia 46 → 41, kroki 78 → 73.
> - 1.2: krok albo wątek przeniesiony pod innego rodzica gubi listy pominięte w zapisie, `kept` jest puste.
> - 1.3: opis `put_units` jest nieścisły w trzech miejscach.
>
> Te trzy punkty i brakujące testy są w zadaniu następczym `t-blad-zapis-modelu-nie-lista-i-przeniesienie`.
>
> **Do decyzji właściciela (1.5, decyzja 1 przy poprawce).** Pola pominięte wewnątrz elementu, które nie są listami, nadal znikają: 639 z 830 prób daje szkic, który pole usuwa. Moje zalecenie: zostawić. Zapis całego modelu znaczy „tak ma wyglądać element”, do zmiany jednego pola służy `propose_unit_change`, a opis `put_units` powie to wprost (punkt 3 zadania następczego).
>
> **Niska waga, bez zadania.** 1.4 (część `project` odesłana bez znacznika `from: map`), 1.6 (funkcjonalność bez `lanes`, która już jest na mapie, blokuje każdy zapis; na żywych danych takiej nie ma), 1.7 (`kept` wymienia też puste listy).
>
> **Werdykt recenzenta.** Przeciągnąć do „Zakończone” po założeniu zadania następczego. Zadanie następcze jest założone, więc karta może iść do „Zakończone”.
>
> Raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-2-poprawki-trzeci-przeglad.md`. Próby i logi: `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad3/`.

**2026-12-08 00:57 · Local reviewer** · accepted the result
