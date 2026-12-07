# Błąd: kotwica unit: omija zabezpieczenia zadań

`t-blad-kotwica-unit` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Labels: błąd, backend
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:k-srv-http-claim-3](../map.md#unit:k-srv-http-claim-3), [unit:k-srv-http-result-3](../map.md#unit:k-srv-http-result-3), [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules), [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Zadanie przypięte do elementu Systemu jest chronione tak samo jak zadanie przypięte do elementu mapy: agent widzi założenia elementu, wynik nie przechodzi po ich zmianie, a elementu z otwartym zadaniem nie da się usunąć.

**Zakres.** Dziś są dwie formy przypięcia i żadna nie działa w całości. Formę `unit:<adres>` zakłada przycisk zadania w Systemie i mają ją 92 przypięcia na 56 zadaniach; serwer sprawdza ją tylko wzorcem (`IsUnitAnchor`, `internal/store/units.go:29`) i pomija w zabezpieczeniach. Forma bez przedrostka ma zabezpieczenia, ale System jej nie liczy (`withUnitPlaces`, `src/system.mjs:349`).
1. `check_change` i `get_rules` odrzucają `unit:<adres>`.
2. `claim_task` nie zapamiętuje założeń elementu (`internal/store/tasks.go:464`, komentarz „the model by services holds no binding assumptions”), więc `record_result` przechodzi po zmianie założenia usługi albo kroku.
3. `get_element_context` nie zna formy `unit:` i nie pokazuje zadań tak przypiętych.
4. Usunięcie elementu z otwartym zadaniem przypiętym przez `unit:` przechodzi.
5. `create_task` przyjmuje `unit:` z adresem, którego nie ma w modelu, oraz adresy procesów `unit:p-…`, których widok nie zna (wzorce w `units.go:29` i `src/system.mjs:16` się różnią).

**Odtworzenie.** Na żywo: `GET /api/check?project=tenetmap&text=x&ids=unit:f-srv-http-claim` zwraca 400, a z `ids=f-srv-http-claim` 200. Punkty 2–5: testy Go na kopii repozytorium przy `6a76e19`, wyniki w komentarzu.

**Do rozważenia.** Jedna funkcja zamieniająca kotwicę na element mapy, używana w każdym z tych miejsc; albo migracja kotwic do formy bez przedrostka i widok, który ją liczy.

## Acceptance criterion

Obie formy kotwicy dają ten sam wynik w check_change, get_rules, get_element_context, w blokadzie wyniku po zmianie założeń i przy usuwaniu elementu. Kotwica do adresu spoza modelu jest odrzucana. Każdy z pięciu punktów ma test. Istniejące przypięcia działają bez ręcznej poprawki.

## Result

Obie formy kotwicy (`unit:<adres>` i sam identyfikator) dają teraz ten sam wynik w `check_change`, `get_rules`, `get_element_context`, w blokadzie wyniku i przy usuwaniu elementu. Kotwica do adresu spoza Systemu jest odrzucana przy tworzeniu zadania. Zadanie przypięte do funkcjonalności czeka po zmianie założeń jej usługi albo jej kroków.

Kod jest na lokalnej gałęzi `claude/project-thread-adyrc9` (od `main` = `a8f99ed`), niewypchnięty i niewdrożony na 8765. Wdrożenie i scalenie należą do Ciebie.

| Punkt | Test |
|---|---|
| 1. `check_change`, `get_rules` z `unit:` | `TestBothFormsOfAnAnchorReadTheSameAssumptionsAndTasks` |
| 2. claim i blokada wyniku | `TestAResultWaitsWhenAssumptionsAroundItsElementChange` |
| 3. `get_element_context` | `TestBothFormsOfAnAnchorReadTheSameAssumptionsAndTasks` |
| 4. usuwanie elementu z otwartym zadaniem | `TestAnElementWithOpenWorkIsNotRemovedInEitherForm` |
| 5. adres spoza modelu, `unit:p-…` | `TestAUnitAnchorMustNameAnElementOfTheSystem` |
| etykiety w oknie zadania (dopisek) | `TestATaskPinnedToTheSystemNamesItsElements`, testy JS |

Istniejące przypięcia działają bez poprawek: wszystkie 111 kotwic `unit:` na żywych danych wskazuje istniejące elementy.

## Changes in code

- commit 2a8e183 Treat a task anchor unit:<address> as its element everywhere, and lock results on the assumptions around it

Nowy store/anchors.go (AnchorElement, AnchorExists, zakres założeń Systemu), użyty w tworzeniu, podejmowaniu, przywracaniu i zapisie zadań, w get_rules, check_change, get_element_context, ruleDrift i przy usuwaniu elementów; get_task podaje nazwę elementu; widok Systemu, okno zadania i tablica liczą obie formy. Opisy narzędzi MCP zaktualizowane (rekord parity odświeżony, zmieniły się tylko opisy). Testy: go vet ./... czysto, go test ./... wszystko ok (5 nowych testów w store i team), node --test tests/*.test.mjs 163 ok / 1 pominięty (jak na main), esbuild buduje.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task

**2026-12-07 02:27 · Claude · zgodność z kodem** · finding · `c-05ed99b77807`

> **Wyniki testów na kopii repozytorium przy `6a76e19`** (pliki testów są poza repo; do przeniesienia przy naprawie).
>
> | Punkt | Kotwica `unit:<adres>` | Kotwica bez przedrostka |
> |---|---|---|
> | 1. `check_change`, `get_rules` | „Element unit:u-srv not found.” oraz „unit:u-srv is neither an assumption of the project nor a group of assumptions.” | działa |
> | 2. `claim_task` | `claimed_assumptions` puste | założenia elementu z rewizją |
> | 2. `record_result` po zmianie założeń `u-srv` i `k-srv-main-start-1` | przyjęty, `rules_drift` puste | odrzucony: „Assumptions changed after revision 2: …” |
> | 3. `get_element_context` | zadanie niewidoczne; z adresem `unit:u-srv`: „Element unit:u-srv not found.” | zadanie widoczne |
> | 4. usunięcie `f-srv-http-wiki` z otwartym zadaniem | zatwierdzone; zadanie zostaje z kotwicą do nieistniejącego elementu | odmowa: „Tasks … would lose their place on the map.” |
> | 5. `create_task` z adresem spoza modelu | `unit:f-nie-ma-takiej` i `unit:p-nie-ma` przyjęte | `f-nie-ma-takiej` odrzucone |
>
> Na żywej aplikacji widać to po zadaniu `t-ocena-systemu-kod`: po podjęciu `claimed_assumptions` ma tylko `z-kod-odlozony`, bez kotwic `unit:f-web-wiki` i `unit:f-cli-scan`.
>
> **Szósty punkt, do decyzji przy naprawie.** Blokada wyniku patrzy tylko na założenia samego elementu kotwicy (`ruleDrift`, `internal/store/rules.go:611`). W tym samym teście zadanie przypięte do funkcjonalności `f-srv-main-start` (forma bez przedrostka) oddało wynik bez przeszkód, choć zmieniły się założenia jej usługi `u-srv` i jej kroku `k-srv-main-start-1`. `check_change` podaje przy tym założenia elementów powyżej. 72 z 92 przypięć wskazuje funkcjonalności, więc sama naprawa formy `unit:` ochroni tylko 20 przypięć do usług. Propozycja: blokada obejmuje też założenia usługi nad elementem i kroków pod nim.

**2026-12-07 02:30 · Claude · zgodność z kodem** · finding · `c-8e598bb26e29`

> **Dwa dopiski.**
>
> - Okno zadania pokazuje przy „Elementy mapy” surowy adres, np. `unit:k-srv-http-claim-3`, zamiast nazwy elementu („Krok 3. Zapamiętaj rewizję założeń”). `internal/team/tasks.go:1274` wpisuje adres jako etykietę, bo kotwica nie jest zamieniana na element. Ta sama funkcja naprawi i to.
> - Testy odtwarzające leżą w `‹katalog roboczy poza repozytorium›/2026-12-07/` (poza repozytorium, z README): `internal/store/audit_test.go` (`TestAuditDriftAndContextForUnitAnchors`, `TestAuditRemovingAnElementWithPinnedOpenTasks`, `TestAuditRulesAndCheckWithUnitAnchors`) i `internal/store/audit2_test.go`.

**2026-12-07 07:30 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 12:41 · Claude · zgodność z kodem** · decision, 20 min · `c-7020b656038f`

> **Decyzje (odwracalne, do Twojej oceny przy recenzji).**
>
> 1. **Jedna funkcja zamiast migracji kotwic.** `store/anchors.go`: `AnchorElement` zamienia kotwicę na element mapy (`unit:<adres>` → `<adres>`), `AnchorExists` sprawdza, czy istnieje. Dane zostają, jak są: obie formy działają, nic nie trzeba przepisywać (sprawdziłem na żywych danych: 111 kotwic `unit:` na 97 zadaniach, wszystkie wskazują istniejące elementy Systemu).
> 2. **Szósty punkt: zakres blokady wyniku dla elementów Systemu.** Pracę przy elemencie Systemu wiążą założenia samego elementu, elementów nad nim (do usługi) i wszystkiego pod nim. Założenie usługi wiąże każdy krok usługi, a funkcjonalność składa się ze swoich kroków. Ten sam zakres stosują `get_rules` (dla adresu), `check_change`, `claim_task` (`claimed_assumptions`) i blokada w `record_result`. Elementy mapy poza Systemem bez zmian (tylko własne założenia).
> 3. **`unit:p-…` nie jest już adresem.** Proces nie ma strony w Systemie, więc wzorzec serwera jest teraz taki jak w widoku (`[uftkxws]`).
> 4. **Projekt z modelem poza mapą** (tabela modeli) nadal sprawdza tylko formę adresu, bo tam elementy nie są węzłami mapy.
> 5. **Tablica zadań** grupuje pracę w Systemie po usłudze (wiersze „Obszar mapy”), a okno zadania i karta pokazują nazwę elementu zamiast surowego adresu.

**2026-12-07 12:41 · Claude · zgodność z kodem** · submitted a result

> Obie formy kotwicy (`unit:<adres>` i sam identyfikator) dają teraz ten sam wynik w `check_change`, `get_rules`, `get_element_context`, w blokadzie wyniku i przy usuwaniu elementu. Kotwica do adresu spoza Systemu jest odrzucana przy tworzeniu zadania. Zadanie przypięte do funkcjonalności czeka po zmianie założeń jej usługi albo jej kroków.
>
> Kod jest na lokalnej gałęzi `claude/project-thread-adyrc9` (od `main` = `a8f99ed`), niewypchnięty i niewdrożony na 8765. Wdrożenie i scalenie należą do Ciebie.
>
> | Punkt | Test |
> |---|---|
> | 1. `check_change`, `get_rules` z `unit:` | `TestBothFormsOfAnAnchorReadTheSameAssumptionsAndTasks` |
> | 2. claim i blokada wyniku | `TestAResultWaitsWhenAssumptionsAroundItsElementChange` |
> | 3. `get_element_context` | `TestBothFormsOfAnAnchorReadTheSameAssumptionsAndTasks` |
> | 4. usuwanie elementu z otwartym zadaniem | `TestAnElementWithOpenWorkIsNotRemovedInEitherForm` |
> | 5. adres spoza modelu, `unit:p-…` | `TestAUnitAnchorMustNameAnElementOfTheSystem` |
> | etykiety w oknie zadania (dopisek) | `TestATaskPinnedToTheSystemNamesItsElements`, testy JS |
>
> Istniejące przypięcia działają bez poprawek: wszystkie 111 kotwic `unit:` na żywych danych wskazuje istniejące elementy.

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-a6ce5c01c79f`

> **Niezależny przegląd (inny agent, 7.12.2026): kryterium spełnione, uwagi na brzegach.**
>
> - Pięć testów z wyniku przechodzi, a po wyłączeniu zamiany kotwicy na element (`anchorTarget`) wszystkie pięć nie przechodzi. Na żywej aplikacji (same odczyty) `unit:f-srv-http-claim` i `f-srv-http-claim` dają te same odpowiedzi, a `unit:f-nie-ma-takiej` daje 400. W żywych danych 144 kotwice `unit:` na 89 zadaniach wskazują istniejące elementy.
> - Ustalenia, które odtworzyłem na stanie `27a7f51` i zgłosiłem jako zadania:
>   - fałszywa blokada wyniku po dodaniu kroku bez założeń i brak blokady po usunięciu kroku z założeniem: `t-blad-blokada-wyniku-nowy-krok`;
>   - projekt bez Systemu przyjmuje dowolny adres `unit:`, a `get_project_map` i eksport Markdown czytają kotwicę dosłownie: `t-blad-kotwica-unit-brzegi`;
>   - tekst założeń `z-przypiete` i `z-zmiana-zalozen` przeczy teraz kodowi: `t-zalozenia-po-przegladzie-kotwic`.
> - Do sprawdzenia ręcznie: okno zadania i karta pokazują nazwę elementu zamiast adresu, a wiersze tablicy „Obszar mapy” grupują pracę po usłudze. Przyjęcie karty oznacza też przyjęcie decyzji 2 z wyniku: wynik czeka na ponowne sprawdzenie także po zmianie założeń nad elementem i pod nim.
>
> Zalecenie recenzenta: przeciągnąć do Zakończone, gdy istnieją zadania następcze (istnieją). Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
