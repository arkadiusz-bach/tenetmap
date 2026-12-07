# Błąd: nowy krok bez założeń blokuje wynik zadań przy jego funkcjonalności i usłudze

`t-blad-blokada-wyniku-nowy-krok` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: błąd, system, przegląd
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

## Log

**2026-12-07 18:50 · Claude · zgodność z kodem** · created the task
