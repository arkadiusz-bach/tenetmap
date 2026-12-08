# Błąd: przepięcie zadania w toku w oknie zadania nie wstrzymuje wyniku

`t-blad-blokada-wyniku-przepiecie-w-oknie-zadania` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, system, przegląd
- Map elements: [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

**Cel.** Wynik zadania czeka na ponowne sprawdzenie także wtedy, gdy po podjęciu zadania właściciel przepiął je w oknie zadania do innych elementów (albo migracja do Systemu dopisała mu kotwice), a nowe elementy niosą założenia, których wykonawca nie czytał.

**Zakres.** `internal/store/anchors.go` (`boundChanges`: zbiór założeń wiążących zadanie z chwili podjęcia), `internal/team/tasks.go` (`applyEdit`: zdarzenie `task_edited` z `before_after.anchors`), `internal/team/migrate.go` (`tasks_pinned_to_system`, dziś bez listy zadań i kotwic), testy w `internal/store/lock_test.go`.

**Co widać dziś.** Po poprawce `t-blad-blokada-wyniku-przeniesienia-i-kotwice` (`f9758c2`) blokada odtwarza zbiór z chwili podjęcia, cofając zatwierdzone zmiany mapy (zdarzenia `approved` z `changes`). Zmiana kotwic przez szkic jest tam zapisana i liczy się. Zmiana kotwic w oknie zadania nie zmienia rewizji mapy i jest zapisana tylko jako `task_edited`; blokada jej nie widzi: `rules_drift` jest puste i `record_result` przechodzi, choć zadanie wiążą teraz inne założenia. Tak samo było przed poprawką.

**Kierunek.** Każdy wpis historii niesie rewizję mapy z chwili zapisu, a kolejność wpisów mówi, co było przed podjęciem, a co po. Przy cofaniu historii uwzględnić `task_edited` tego zadania z `before_after.anchors` zapisane po zdarzeniu, które ustaliło punkt odniesienia (podjęcie albo wynik z `rules_revision`). Dla `tasks_pinned_to_system` dopisać do zdarzenia, którym zadaniom jakie kotwice doszły, albo uznać migrację za zmianę, po której każde zadanie w toku sprawdza się ponownie.

**Skąd.** Granica poprawki `t-blad-blokada-wyniku-przeniesienia-i-kotwice`, zapisana w jej wyniku i w `docs/agents.md` (akapit „Tasks”).

## Acceptance criterion

Test Go: zadanie w toku przypięte do funkcjonalności A; właściciel przepina je w oknie zadania do funkcjonalności B, której krok ma założenie; `get_task` podaje ten krok w `rules_drift` z `binds: true`, a `record_result` odmawia do ponownego sprawdzenia. Przepięcie sprzed podjęcia nie wstrzymuje wyniku; przepięcie tam i z powrotem nie wstrzymuje wyniku. Przypadki z `internal/store/lock_test.go` nadal przechodzą. `go test ./...` przechodzi.

## Log

**2026-12-07 22:35 · Claude · zgodność z kodem** · created the task

**2026-12-08 00:22 · Claude · zgodność z kodem** · finding, 5 min · `c-92dea6c4cfab`

> **Dopisek po piątym przeglądzie (8.12.2026).** Jest druga droga, którą kotwice zadania zmieniają się bez zmiany mapy: propozycja zmiany zadania złożona przez jego wykonawcę i przyjęta przez właściciela (`ProposeTaskChange` z `DecideTaskChange` w `internal/team`). Działa tak samo jak przepięcie w oknie zadania: `rules_drift` zostaje puste i `record_result` przyjmuje wynik.
>
> Próba recenzenta: `TestP5BAnchorsChangedInTheTaskWindow` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/team/zz_p5_team_test.go`, obie drogi; odtworzona na `b607937`. Kryterium tego zadania obejmuje więc obie drogi: próba ma przechodzić dla `EditTask` i dla przyjętej propozycji.
>
> Kotwica dodana w oknie zadania do elementu, który potem usunięto zmianą mapy, jest po poprawce `f9758c2` widziana (`TestP5BAnchorAddedInTheTaskWindowAndThenRemoved`).
