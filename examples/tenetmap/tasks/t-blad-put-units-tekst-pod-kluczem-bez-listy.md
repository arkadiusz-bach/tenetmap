# Błąd: `put_units` i `propose_unit_change` przyjmują tekst pod kluczem listy, której element jeszcze nie ma

`t-blad-put-units-tekst-pod-kluczem-bez-listy` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, system, mcp, przegląd
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Wartość, która nie jest listą, jest odrzucana pod każdym kluczem listy danego rodzaju elementu Systemu: także wtedy, gdy element tej listy jeszcze nie ma, w nowym elemencie i w zmianie pojedynczego elementu. Mapa nie trzyma tekstu tam, gdzie czytelnicy spodziewają się listy.

**Zakres.** `internal/store/unitchecks.go` (`keepMissingParts` z wewnętrzną funkcją `lists`, `checkUnitLists` ze stałym zestawem `as`, `procs`, `threads`, `f`, `steps`, `m` i torami funkcjonalności), sprawdzanie wartości w `propose_unit_change` (`internal/store/unitchange.go`), opis `put_units` w `internal/mcp/spec.json`, testy w `internal/store`.

**Co widać dziś** (kod `b607937`, który działa na 8765; próby piątego przeglądu):
- element nie ma listy pod danym kluczem: tekst przechodzi w 48 z 48 takich miejsc modelu testowego (`data` i `tests` usługi po 10, `code` usługi 6, `lp` wymiany 7, `code` wymiany w kodzie 7, `src` i `features` wątku po 4); po zatwierdzeniu `get_units` oddaje ten tekst;
- nowy element: tekst przechodzi pod 11 z 19 kluczy (`seq` kroku, `code`, `data` i `tests` usługi, `src` i `features` wątku, `lanes` scenariusza, `lp`, `pts` i `sc` wymiany, `code` wymiany w kodzie);
- `propose_unit_change` tworzy szkic dla `{"seq": "tekst"}` kroku i `{"code": "tekst"}` usługi, czyli po zatwierdzeniu zastępuje istniejącą listę tekstem (`as`, `steps` i `lanes` odrzuca);
- opis `put_units` mówi bez zastrzeżeń: „a value that is no list in the place of a list is refused”.

Żadna lista nie jest przy tym czyszczona. Skutek jest inny: interfejs czyta te pola jako listy (`functionMessages` i `lanesOf` w `src/system.mjs` kończą się wyjątkiem dla tekstu w `seq` i `lanes`), a agent, który ufa opisowi narzędzia, nie dostaje odmowy; z `approve: true` taki zapis trafia na mapę bez przeglądu.

**Kierunek.** Jedna tabela kluczy list dla każdego rodzaju elementu (usługa, proces, wątek, funkcjonalność, krok, scenariusz, wymiana, punkt styku, wymiana w kodzie, obszar), z której korzystają i zapis całego modelu, i zmiana pojedynczego elementu.

**Skąd.** Piąty niezależny przegląd, ustalenie Ś1 (`‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`). Luka była przed poprawką `f9c4462`, która zawęziła ją dla nowych elementów z 18 do 11 kluczy.

## Acceptance criterion

Próby `TestP5AAListKeyTheElementDoesNotHave` (48 miejsc) i `TestP5AANewElementWithAValueThatIsNoList` (19 kluczy) z `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/` przechodzą. `propose_unit_change` z `{"seq": "tekst"}` dla kroku i `{"code": "tekst"}` dla usługi kończy się odmową, która nazywa element i klucz. Model odczytany z mapy i odesłany bez zmian nadal niczego nie proponuje, a pusta lista nadal czyści. Opis `put_units` zgadza się z zachowaniem. `go test ./...` przechodzi.

## Log

**2026-12-08 00:22 · Claude · zgodność z kodem** · created the task
