# Błąd: zapis całego modelu gubi kroki i listy

`t-blad-zapis-modelu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Labels: błąd, backend
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Zapis modelu Systemu (`put_units`, `PUT /api/projects/{id}/units`) nie usuwa i nie podmienia niczego, czego autor nie zmienił świadomie.

**Zakres.** Cztery przypadki przyjmowane dziś bez ostrzeżenia:
1. Nowy krok bez identyfikatora wstawiony w środek listy dostaje adres z pozycji (`stepAddress`, `internal/store/system.go:127`) i zajmuje adres istniejącego kroku. Wysłane kroki [1, nowy, 2, 3, 4] dają [1, nowy, 3, 4]: krok 2 znika, a przypięte do niego zadania wskazują nowy krok.
2. Model wysłany bez którejś listy usuwa tę listę. `put_units` bez `scenarios`, `sync` i `exchanges` to 21 operacji usunięcia w jednym szkicu.
3. Zapis bez `expected_revision` bierze za podstawę bieżącą rewizję (`system.go:595–598`), więc stara kopia modelu nadpisuje nowsze, zatwierdzone zmiany innego autora. Z `expected_revision` serwer odmawia poprawnie.
4. Serwer nie sprawdza wartości pól: przyjmuje stan `v: "banana"`, nieistniejący tor `lane` i dowolny tekst jako `commit`.

**Odtworzenie.** Testy Go na kopii repozytorium przy `6a76e19`, wyniki w komentarzu.

**Do rozważenia.** Wymagać `expected_revision`; odrzucać krok bez identyfikatora, gdy jego adres z pozycji jest zajęty; brak listy traktować jako „bez zmian”, a usunięcie przyjmować tylko jawnie; sprawdzać `v` i `lane`. Plan zgodności (etap 1) zastępuje zapis całego modelu zmianą pojedynczych elementów, ale `put_units` zostaje do importu i migracji.

## Acceptance criterion

Każdy z czterech przypadków jest odrzucany z komunikatem, który mówi, co poprawić, albo nie zmienia danych; test dla każdego; zapis pełnego modelu z aktualną rewizją działa jak dziś.

## Result

Każdy z czterech przypadków jest teraz odrzucany z komunikatem, który mówi, co poprawić, albo nie zmienia danych.

| Przypadek | Teraz | Test |
|---|---|---|
| 1. Nowy krok bez id w środku listy | Odmowa: „Dwa kroki miałyby ten sam adres k-…-2…”, z wolnym id do użycia. Krok bez id nie przejmuje też adresu kroku z mapy o innej nazwie. | `TestANewStepNeverTakesTheAddressOfAnotherStep` |
| 2. Model bez listy | Brakująca część (albo `null`) zostaje jak na mapie, odpowiedź wymienia ją w `kept`; pusta lista nadal usuwa wszystkie elementy. | `TestPartsLeftOutOfTheModelStayAsTheMapHasThem` |
| 3. Zapis bez `expected_revision` | Gdy System jest na mapie, rewizja jest wymagana. | `TestAWriteNeedsTheRevisionItWasReadAt` |
| 4. Wartości pól | `v` ∈ kod, plan, zal, brak; tor kroku z torów funkcjonalności; `commit` to 7–40 cyfr szesnastkowych. | `TestTheModelHoldsKnownStatesLanesAndCommits` |

Zapis pełnego modelu z aktualną rewizją działa jak dotąd. Model wysłany ponownie bez identyfikatorów kroków nadal wskazuje te same kroki. Oba żywe modele (tenetmap, crease-android-start) przechodzą nowe sprawdzenia: wszystkie stany są z listy, tory się zgadzają, kroki mają unikalne identyfikatory.

Kod jest na lokalnej gałęzi `claude/project-thread-adyrc9`, niewypchnięty i niewdrożony.

## Changes in code

- commit f34e300 Keep a whole-model write from removing or replacing what its writer did not change

Nowy store/unitchecks.go (checkSteps, checkUnitValues, keepMissingParts) wywoływany z UnitsToElements i ProposeUnits; tłumaczenia komunikatów w locales/pl.json; opis put_units zaktualizowany; rekordy parity serwera i MCP odświeżone (zmieniły się tylko tłumaczenia i opis). Testy: go vet czysto, go test ./... wszystko ok (4 nowe testy).

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task

**2026-12-07 02:27 · Claude · zgodność z kodem** · finding · `c-47bcc663cdaa`

> **Wyniki testów na kopii repozytorium przy `6a76e19`** (pliki testów są poza repo; do przeniesienia przy naprawie).
>
> 1. Krok bez identyfikatora w środku. Przed: `k-srv-http-claim-1` Uwierzytelnij agenta, `-2` Zajmij zadanie atomowo, `-3` Zapamiętaj rewizję założeń, `-4` Zwróć kontekst. Wysłane: [1, nowy bez id, 2, 3, 4]. Po: `-1` Uwierzytelnij agenta, `-2` NOWY KROK, `-3` Zapamiętaj rewizję założeń, `-4` Zwróć kontekst. Szkic z 5 operacjami przyjęty, krok „Zajmij zadanie atomowo” zniknął.
> 2. Model bez `scenarios`, `sync` i `exchanges`: szkic z 21 operacjami przyjęty, model skurczył się z 52 246 do 38 607 bajtów.
> 3. Stara kopia modelu: z `expected_revision` odmowa „The map is already at revision 3…”, bez niej zapis przyjęty, a krok dodany przez drugiego autora zniknął.
> 4. Wartości pól: przyjęte `commit: definitely-not-a-commit`, funkcjonalność `v: banana` z odnośnikiem `no/such/file.go:999999`, krok `v: kod` z odnośnikiem `also/missing.go:1` i torem `no-such-lane`.
>
> W testach szkic był zatwierdzany od razu (`approve`, wyjątek z T-24). Bez `approve` te same operacje trafiają do recenzji jako szkic i właściciel musi wypatrzyć usunięcia w różnicach.

**2026-12-07 02:30 · Claude · zgodność z kodem** · finding · `c-ffa9319e50e8`

> Testy odtwarzające leżą w `‹katalog roboczy poza repozytorium›/2026-12-07/` (poza repozytorium, z README), plik `internal/store/audit_test.go`: `TestAuditNewStepWithoutIDInTheMiddle`, `TestAuditModelSentWithoutSomeLists`, `TestAuditStaleWriteWithoutExpectedRevision`, `TestAuditModelAcceptsAnyStateAndReference`.

**2026-12-07 12:41 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 12:47 · Claude · zgodność z kodem** · submitted a result

> Każdy z czterech przypadków jest teraz odrzucany z komunikatem, który mówi, co poprawić, albo nie zmienia danych.
>
> | Przypadek | Teraz | Test |
> |---|---|---|
> | 1. Nowy krok bez id w środku listy | Odmowa: „Dwa kroki miałyby ten sam adres k-…-2…”, z wolnym id do użycia. Krok bez id nie przejmuje też adresu kroku z mapy o innej nazwie. | `TestANewStepNeverTakesTheAddressOfAnotherStep` |
> | 2. Model bez listy | Brakująca część (albo `null`) zostaje jak na mapie, odpowiedź wymienia ją w `kept`; pusta lista nadal usuwa wszystkie elementy. | `TestPartsLeftOutOfTheModelStayAsTheMapHasThem` |
> | 3. Zapis bez `expected_revision` | Gdy System jest na mapie, rewizja jest wymagana. | `TestAWriteNeedsTheRevisionItWasReadAt` |
> | 4. Wartości pól | `v` ∈ kod, plan, zal, brak; tor kroku z torów funkcjonalności; `commit` to 7–40 cyfr szesnastkowych. | `TestTheModelHoldsKnownStatesLanesAndCommits` |
>
> Zapis pełnego modelu z aktualną rewizją działa jak dotąd. Model wysłany ponownie bez identyfikatorów kroków nadal wskazuje te same kroki. Oba żywe modele (tenetmap, crease-android-start) przechodzą nowe sprawdzenia: wszystkie stany są z listy, tory się zgadzają, kroki mają unikalne identyfikatory.
>
> Kod jest na lokalnej gałęzi `claude/project-thread-adyrc9`, niewypchnięty i niewdrożony.

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-aae96e1706be`

> **Niezależny przegląd (inny agent, 7.12.2026): cztery opisane przypadki naprawione, cel nieosiągnięty dla części zagnieżdżonych.**
>
> - Cztery testy z wyniku przechodzą, a po wyłączeniu nowych sprawdzeń każdy z nich nie przechodzi.
> - Luka: chronione są tylko części z najwyższego poziomu modelu. Usługa odesłana bez `as` traci założenia, funkcjonalność bez `steps` traci kroki, krok bez `as` traci założenia, a odpowiedź nie wymienia tego w `kept`. Z `approve: true` zmiana od razu trafia do mapy (próba: 5 założeń usługi → 0). Opis `put_units` obiecuje więcej, niż robi kod. Tor kroku nie jest sprawdzany, gdy funkcjonalność nie ma listy `lanes`.
> - Odtworzyłem to na stanie `27a7f51` i zgłosiłem jako `t-blad-zapis-modelu-czesci-zagniezdzone` (priorytet wysoki, biorę je jako pierwsze). Na żywych danych to się nie zdarzyło.
>
> Zalecenie recenzenta: przeciągnąć do Zakończone, gdy istnieje zadanie następcze (istnieje). Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
