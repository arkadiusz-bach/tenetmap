# Błąd: `put_units` przyjmuje jako model całą odpowiedź `get_units` i zapisuje jej pola na korzeniu Systemu

`t-blad-put-units-przyjmuje-odpowiedz-get-units` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, system, mcp, przegląd
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Agent, który odeśle do `put_units` to, co dostał z domyślnego `get_units`, dostaje jasną odmowę, a nie szkic z niezrozumiałą zmianą korzenia Systemu.

**Zakres.** Sprawdzanie zapisu całego modelu w `internal/store/unitchecks.go` i `internal/store/system.go`, opis `put_units` w `internal/mcp/spec.json`.

**Co widać dziś** (stan `f9758c2`, prywatny serwer z projektem przykładowym, 7.12.2026):
- sam zarys (`outline` z odpowiedzi `get_units`) jako `units` jest odrzucony: „Every element of services needs an id.”;
- cała domyślna odpowiedź `get_units` jako `units` jest przyjęta: powstaje oczekujący szkic z jedną operacją `update node system`, która dopisuje do `unit` korzenia pola odpowiedzi: `project_id`, `revision`, `source`, `outline`, `note`. Części modelu zostają (`kept`), nic nie znika, ale recenzent widzi zmianę, której nikt nie zamierzał, a po zatwierdzeniu korzeń nosi zbędne pola.

**Kierunek.** Model z polami odpowiedzi narzędzia (`outline`, `project_id`, `revision`, `source`, `note`) jest odrzucany z komunikatem, który mówi, że to odpowiedź `get_units`, a nie model, i wskazuje `get_units` z `full: true` albo `propose_unit_change`. Do rozstrzygnięcia przy podjęciu: czy każde nieznane pole górnego poziomu modelu ma być odrzucane.

**Skąd.** Uwaga poza zakresem z czwartego przeglądu etapu 1b (`‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-etap1b-czwarty-przeglad.md`), odtworzona po poprawce `f9c4462`.

## Acceptance criterion

Test Go: `put_units` z `units` równym domyślnej odpowiedzi `get_units` jest odrzucone, a komunikat wskazuje, co wysłać zamiast niej; żaden szkic nie powstaje. Zapis całego modelu z `get_units` z `full: true` działa jak dotąd. `go test ./...` przechodzi.

## Log

**2026-12-07 22:35 · Claude · zgodność z kodem** · created the task
