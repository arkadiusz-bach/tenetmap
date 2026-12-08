# Test: pięć celowych usterek w zapisie modelu i blokadzie wyniku nie psuje żadnego testu

`t-test-piec-usterek-po-piatym-przegladzie` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: test, system, przegląd
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

**Cel.** Testy repozytorium pilnują także pięciu miejsc, w których celowa usterka recenzenta przeszła niezauważona.

**Zakres.** Testy w `internal/store` (`unitchecks_test.go`, `lock_test.go`); kod bez zmian, chyba że nowy test pokaże błąd.

**Usterki, które przeżyły** (skrypt `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/skrypty/mutacje.py`: 53 usterki, 48 złapanych):
- `A02f`: listy obszaru (`areas`) nie są pilnowane przy zapisie modelu; dziś żaden obszar w modelu testowym ani przykładowym nie ma listy;
- `A03`: wątki są parowane z wątkami wszystkich usług zamiast własnej; brakuje testu z tym samym identyfikatorem wątku w dwóch usługach;
- `B18`: krawędź, która wyszła ze zbioru wiążącego zadanie, ale jest na mapie, zostaje nazwana usuniętą; brakuje testu, w którym zadanie traci kotwicę do krawędzi, a krawędź zostaje;
- `B22`: w projekcie bez Systemu zbiory nie są porównywane; brakuje testu blokady dla projektu bez Systemu;
- `B24`: zadanie zablokowane nie jest sprawdzane; kod sprzed poprawek, ale bez testu.

**Skąd.** Piąty niezależny przegląd, ustalenie N6 (`‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`).

## Acceptance criterion

Każda z pięciu usterek (`A02f`, `A03`, `B18`, `B22`, `B24` ze skryptu `mutacje.py`) psuje co najmniej jeden test repozytorium. `go test ./...` przechodzi.

## Log

**2026-12-08 00:22 · Claude · zgodność z kodem** · created the task
