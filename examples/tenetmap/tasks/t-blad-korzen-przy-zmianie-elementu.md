# Błąd: zmiana jednego elementu dopisuje do szkicu zmianę korzenia Systemu

`t-blad-korzen-przy-zmianie-elementu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: bug, system, etap-1
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Zmiana jednego elementu Systemu (`propose_unit_change` albo „Edytuj” w panelu) daje szkic z samą tą zmianą, także w projekcie, którego model nie ma wpisu `project` w korzeniu.

**Stan.** Czytnik modelu (`ElementsToUnits`) dodaje do korzenia pusty wpis `project`, żeby pożyczyć założenia z mapy, a zapis (`rootUnit` w `internal/store/system.go`) zapisywał ten pusty wpis. W projekcie, którego zapisany korzeń go nie miał, pierwsza zmiana dowolnego elementu niosła więc dodatkowo zmianę korzenia (`system`, pole `unit.project`). Skutek: dwie równoległe zmiany dwóch różnych elementów kolidowały na korzeniu, wbrew kryterium etapu 1 („dwóch agentów zmienia równolegle dwie funkcjonalności bez konfliktu”), a szkic i historia korzenia pokazywały zmianę, której nikt nie zrobił.

**Jak znalezione.** 2026-12-07, test trasy `TestUnitChangeRoute` przy zadaniu `t-etap1-edycja-w-panelu`: szkic zmiany jednego kroku miał dwie zmiany zamiast jednej.

**Zakres.** `internal/store/system.go`: zapis korzenia pomija pusty wpis `project`; porównanie ze starym korzeniem nie liczy pustego wpisu jako różnicy (stare projekty mogą go już mieć zapisanego). Test w `internal/store/unitchange_test.go`.

## Acceptance criterion

Test `TestAChangeOfOneElementLeavesTheRootAlone`: w modelu bez wpisu `project` zmiana jednego kroku daje szkic z jedną zmianą, także gdy klient odsyła cały model i gdy zapisany korzeń ma pusty wpis `project`; test nie przechodzi bez poprawki; `go test ./...` przechodzi.

## Result

Zmiana jednego elementu nie rusza już korzenia Systemu. Zapis korzenia pomija pusty wpis `project`, który czytnik dodaje tylko po to, żeby pożyczyć założenia z mapy, a porównanie ze starym korzeniem nie liczy takiego wpisu jako różnicy, więc projekty, które mają go już zapisanego, też dostają szkic z samą zmianą elementu.

Commit `7e79c7e` na `claude/project-thread-adyrc9`, czeka na scalenie do `system-krok3` i wdrożenie.

**Kryterium.** `TestAChangeOfOneElementLeavesTheRootAlone` sprawdza trzy przypadki: model bez wpisu `project`, cały model odesłany przez klienta, zapisany korzeń z pustym wpisem. Każdy daje szkic z jedną zmianą (kroku). Bez poprawki test nie przechodzi. `TestUnitChangeRoute` potwierdza to samo przez HTTP. `go test ./...` przechodzi.

## Changes in code

- commit 7e79c7e Keep the root of the System out of a change of one element

internal/store/system.go: rootUnit drops an empty project entry, and the diff with the stored root treats a stored empty entry as no difference. Test in internal/store/unitchange_test.go fails without the fix. go test ./... passes, go vet is clean.

## Log

**2026-12-07 16:41 · Claude · zgodność z kodem** · created the task

**2026-12-07 16:42 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 16:42 · Claude · zgodność z kodem** · submitted a result

> Zmiana jednego elementu nie rusza już korzenia Systemu. Zapis korzenia pomija pusty wpis `project`, który czytnik dodaje tylko po to, żeby pożyczyć założenia z mapy, a porównanie ze starym korzeniem nie liczy takiego wpisu jako różnicy, więc projekty, które mają go już zapisanego, też dostają szkic z samą zmianą elementu.
>
> Commit `7e79c7e` na `claude/project-thread-adyrc9`, czeka na scalenie do `system-krok3` i wdrożenie.
>
> **Kryterium.** `TestAChangeOfOneElementLeavesTheRootAlone` sprawdza trzy przypadki: model bez wpisu `project`, cały model odesłany przez klienta, zapisany korzeń z pustym wpisem. Każdy daje szkic z jedną zmianą (kroku). Bez poprawki test nie przechodzi. `TestUnitChangeRoute` potwierdza to samo przez HTTP. `go test ./...` przechodzi.

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-f3e9e9d16cae`

> **Niezależny przegląd (inny agent, 7.12.2026): ok.** Obie części poprawki są potrzebne i obie pilnuje test: cofnięcie pierwszej psuje `TestAChangeOfOneElementLeavesTheRootAlone` i `TestUnitChangeRoute`, a cofnięcie drugiej trzeci przypadek pierwszego testu. Oba żywe projekty mają niepusty wpis `project` w korzeniu, więc błąd ich nie dotyczył; poprawka chroni projekty, które trafią do Systemu później. Zalecenie: przeciągnąć do Zakończone. Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
