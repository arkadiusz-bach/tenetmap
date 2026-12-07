# Etap 1: stan życia elementu oddzielony od stanu weryfikacji

`t-etap1-stan-zycia` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: system, etap-1
- Accepted: Local reviewer, 2026-12-07 17:15
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki), [unit:t-srv-http](../map.md#unit:t-srv-http), [System i kod są zgodne w obie strony](../map.md#z-kod-zgodny)
- Requires: [Etap 1: narzędzia MCP dla jednego elementu Systemu (list_units, get_unit, propose_unit_change)](t-etap1-narzedzia-elementu.md)

## Description

**Cel.** Element Systemu mówi osobno, czy istnieje (stan życia), i osobno, czy jego opis jest sprawdzony z kodem (stan weryfikacji). Dziś jedno pole `v` (kod, plan, zal, brak) znaczy naraz „zaplanowane” i „nie znaleziono w kodzie”, więc lista weryfikacji nie odróżnia planu od błędu.

**Zakres.**
- Nowe pole `life` elementu: `idea`, `planned`, `building`, `live`, `retired` (pomysł, planowane, w budowie, działa, wycofane), zmieniane szkicem; serwer sprawdza wartość.
- Gdy pola nie ma, stan życia wynika z `v`: `brak` daje `planned`, pozostałe `live`. Istniejące modele działają bez migracji danych.
- Stan weryfikacji liczy serwer z tego, co dziś jest w modelu (`v` i własny odnośnik `ref`): potwierdzone, z odnośnikiem bez potwierdzenia, bez odnośnika, nie ma w kodzie; elementy planowane nie mają stanu weryfikacji. Od etapu 2 ten sam stan będzie liczony z indeksu kodu.
- `list_units` i `get_unit` zwracają oba stany i filtrują po nich; strona Systemu pokazuje stan życia obok znacznika weryfikacji, a lista „Weryfikacja z kodem” nie liczy elementów planowanych jako niesprawdzonych.
- Ta sama reguła w Go i w `src/system.mjs`, z testami po obu stronach.

**Poza zakresem.** Usunięcie pola `v` (zostaje do etapu 2, gdy zastąpią je kotwice i indeks kodu).

## Acceptance criterion

`f-cli-scan` i `f-srv-http-wiki` (dziś `v: brak`) mają stan życia „planowane” i nie są liczone jako niesprawdzone. Szkic z `life` spoza listy jest odrzucany z nazwą elementu. Testy Go i JS sprawdzają tę samą tabelę: v i odnośnik → stan życia i stan weryfikacji. Sprawdzenie w przeglądarce na stronie „Weryfikacja z kodem”.

## Result

Element Systemu ma osobno stan życia (pomysł, planowane, w budowie, działa, wycofane) i osobno stan weryfikacji z kodem (potwierdzone, do potwierdzenia, bez odnośnika, nie ma w kodzie). Commit `07412e0`, scalony do `system-krok3` jako część `c777de9` i działa na 8765.

**Kryterium.**
- `f-cli-scan` i `f-srv-http-wiki` są planowane razem z krokami (10 elementów) i nie liczą się jako niesprawdzone; lista „Weryfikacja z kodem” ma dwie grupy: „Powinny być w kodzie” i „Planowane, pomysły i wycofane”, a licznik w menu liczy tylko pierwszą.
- Szkic z `life` spoza listy jest odrzucany z nazwą elementu (`TestPlannedElementsAreNotLeftToVerify`, a w teście trasy także przez HTTP).
- Go i JS czytają tę samą tabelę `internal/store/testdata/unit-states.json` (36 wierszy) i ten sam mały model `unit-states-tree.json` (27 elementów), więc reguła nie może się rozjechać po cichu.
- Przeglądarka: sprawdzone na prywatnej kopii (port 8793) przed scaleniem: lista w dwóch grupach, panel elementu, lista usług, klocki niezbudowanych elementów z kropkowanym obrysem, bez błędów w konsoli.

**Decyzje** są w komentarzu z 17:19: element bez własnego `life` przejmuje stan niezbudowanego elementu nad sobą; elementy niezbudowane i systemy zewnętrzne nie mają stanu weryfikacji; stan „działa” nie ma plakietki.

**Do sprawdzenia przez człowieka.** Strona „Weryfikacja z kodem” na 8765: dwie grupy i licznik w menu.

## Changes in code

- commit 07412e0 Show the life state of an element apart from its verification (stage 1 of code sync)

internal/store/unitstate.go: LifeAndVerification gives the life state (own life, else v: brak gives planned, else the state of an unbuilt element above, else live) and the verification state from v and the element's own ref; src/system.mjs has the same rule (unitStates); both are tested with the shared tables in internal/store/testdata/. The System pages show the two states apart and the verification list has two groups. go test ./... passes, go vet is clean, JS tests 98 (97 pass, 1 skipped as before), esbuild build passes.

## Log

**2026-12-07 13:57 · Claude · zgodność z kodem** · created the task

**2026-12-07 14:55 · Claude · zgodność z kodem** · decision · `c-64bdb13c8066`

> **Start pracy bez podjęcia zadania.** `claim_task` odmawia: zadanie zależy od `t-etap1-narzedzia-elementu`, które czeka w recenzji, a zadanie kończy tylko człowiek. Kod tamtego zadania jest scalony do `system-krok3` i działa na serwerze (c9f5851), więc buduję dalej na gałęzi `claude/project-thread-adyrc9` i zapisuję postęp tutaj. Podejmę zadanie, gdy właściciel przyjmie wynik tamtego.
>
> **Projekt.**
> - Reguła po stronie serwera już jest (`internal/store/unitstate.go`, commit 15d93b2): `life` z modelu, a bez niego `v: brak` daje `planned`, reszta `live`; stan weryfikacji z `v` i własnego `ref`. Dodaję jedną funkcję `UnitStates(kind, item)` i tę samą w `src/system.mjs` (`unitStates`), obie sprawdzane jedną tabelą z pliku `internal/store/testdata/unit-states.json`.
> - Widoki: przy elemencie plakietka stanu życia, gdy nie jest „działa” (pomysł, planowane, w budowie, wycofane), i plakietka weryfikacji (potwierdzone, do potwierdzenia, bez odnośnika, nie ma w kodzie). Stare plakietki `v` zostają przy założeniach, bo założenie ma tylko `v`.
> - „Weryfikacja z kodem”: lista i licznik w menu obejmują tylko elementy, które powinny być w kodzie; planowane, pomysły i wycofane są w osobnej części pod spodem i nie liczą się jako niesprawdzone.
> - Na diagramach element niezbudowany ma spokojny, kropkowany obrys; czerwony zostaje dla „nie ma w kodzie” (oznaczone jako działające, a nie znalezione).

**2026-12-07 16:19 · Claude · zgodność z kodem** · summary, 25 min · `c-84f6af27a9fe`

> **Zrobione, commit `07412e0`** na `claude/project-thread-adyrc9`, scalony do `system-krok3` i wdrożony na 8765 (razem z 5999ba0). Zadanie nadal nie jest podjęte, bo `claim_task` czeka na przyjęcie `t-etap1-narzedzia-elementu`; wynik zgłoszę przez `record_result`, gdy będzie to możliwe.
>
> **Decyzje.**
> - **Dziedziczenie stanu życia.** Sama reguła z opisu („`brak` daje `planned`, pozostałe `live`”) zostawiała 7 kroków dwóch planowanych funkcjonalności jako „do sprawdzenia”, bo kroki mają `v: plan`. Dlatego element bez własnego `life` przejmuje stan elementu nad sobą, gdy tamten nie jest zbudowany (pomysł, planowane, wycofane). Własne `life` zawsze wygrywa: funkcjonalność „w budowie” pod wycofaną usługą jest w budowie.
> - **Bez stanu weryfikacji** są elementy, których nie oczekuje się w kodzie, oraz systemy zewnętrzne (nie ma czego sprawdzać w naszym kodzie).
> - **Wymiana, punkt styku i scenariusz** nie stoją pod żadną usługą, więc nie dziedziczą; stan ustawia się na nich samych.
> - **Nazwy w interfejsie:** potwierdzone, do potwierdzenia, bez odnośnika, nie ma w kodzie; pomysł, planowane, w budowie, działa, wycofane. Stan „działa” nie ma plakietki, żeby nie zaśmiecać list. Założenia zachowują stare `v`.
> - **Lista „Weryfikacja z kodem”** jest jedną tabelą w dwóch grupach: „Powinny być w kodzie” (od najmniej pewnych) i „Planowane, pomysły i wycofane” (nic tu nie czeka na sprawdzenie). Licznik w menu liczy tylko pierwszą grupę bez potwierdzonych.
> - **Diagramy:** klocek niezbudowany ma spokojny, kropkowany obrys; czerwony zostaje dla „nie ma w kodzie”, czyli oznaczonego jako działające i nieznalezionego.
>
> **Kryterium odbioru.**
> - `f-cli-scan` i `f-srv-http-wiki` są planowane razem z krokami (10 elementów) i nie liczą się jako niesprawdzone: tytuł strony to „Weryfikacja z kodem: 23 z 125 potwierdzonych”, a grupa planowanych ma 10 wierszy.
> - Szkic z `life` spoza listy jest odrzucany z nazwą elementu (`TestPlannedElementsAreNotLeftToVerify`, a w teście trasy także przez HTTP).
> - Go i JS czytają tę samą tabelę `internal/store/testdata/unit-states.json` (36 wierszy: v i odnośnik na stan życia i weryfikacji) oraz ten sam mały model `unit-states-tree.json` (27 elementów ze stanami w drzewie), więc reguła i chodzenie po drzewie nie mogą się rozjechać po cichu.
> - Przeglądarka (prywatna kopia na porcie 8793, projekt z `examples/tenetmap`): lista w dwóch grupach, panel elementu, lista usług, klocki `f-cli-scan` i jego kroków z obrysem „niezbudowane”, brak błędów w konsoli.
>
> **Testy.** `go test ./...` przechodzi, `go vet` czysto, testy JS 98 (97 przechodzi, 1 pominięty jak wcześniej), build esbuild.
>
> **Poza kodem.** Restart laptopa około 16:00 wyczyścił katalog roboczy razem z niezapisaną pracą; odtworzyłem ją z zapisu sesji i od teraz commituję po każdym spójnym kawałku. Test JS czytał tabele spoza kontekstu budowania obrazu, przez co obraz się nie budował; poprawił to wątek „Zbuduj prototyp wiki według usług” w 5999ba0.

**2026-12-07 17:12 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 17:12 · Claude · zgodność z kodem** · submitted a result

> Element Systemu ma osobno stan życia (pomysł, planowane, w budowie, działa, wycofane) i osobno stan weryfikacji z kodem (potwierdzone, do potwierdzenia, bez odnośnika, nie ma w kodzie). Commit `07412e0`, scalony do `system-krok3` jako część `c777de9` i działa na 8765.
>
> **Kryterium.**
> - `f-cli-scan` i `f-srv-http-wiki` są planowane razem z krokami (10 elementów) i nie liczą się jako niesprawdzone; lista „Weryfikacja z kodem” ma dwie grupy: „Powinny być w kodzie” i „Planowane, pomysły i wycofane”, a licznik w menu liczy tylko pierwszą.
> - Szkic z `life` spoza listy jest odrzucany z nazwą elementu (`TestPlannedElementsAreNotLeftToVerify`, a w teście trasy także przez HTTP).
> - Go i JS czytają tę samą tabelę `internal/store/testdata/unit-states.json` (36 wierszy) i ten sam mały model `unit-states-tree.json` (27 elementów), więc reguła nie może się rozjechać po cichu.
> - Przeglądarka: sprawdzone na prywatnej kopii (port 8793) przed scaleniem: lista w dwóch grupach, panel elementu, lista usług, klocki niezbudowanych elementów z kropkowanym obrysem, bez błędów w konsoli.
>
> **Decyzje** są w komentarzu z 17:19: element bez własnego `life` przejmuje stan niezbudowanego elementu nad sobą; elementy niezbudowane i systemy zewnętrzne nie mają stanu weryfikacji; stan „działa” nie ma plakietki.
>
> **Do sprawdzenia przez człowieka.** Strona „Weryfikacja z kodem” na 8765: dwie grupy i licznik w menu.

**2026-12-07 17:15 · Local reviewer** · accepted the result
