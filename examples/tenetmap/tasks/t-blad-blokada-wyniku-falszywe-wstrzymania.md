# Błąd: wynik czeka z powodu elementu, który nie zmienił tego, co wiąże zadanie

`t-blad-blokada-wyniku-falszywe-wstrzymania` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, system, przegląd
- Map elements: [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

**Cel.** `rules_drift` i odmowa `record_result` wymieniają tylko elementy, które zmieniły zbiór założeń wiążących zadanie od punktu odniesienia.

**Zakres.** `internal/store/anchors.go` (`removedBelow`, wiersz około 138: miejsce usuniętego kroku szukane po dzisiejszych rodzicach), `internal/store/rules.go` (`ruleDrift`, wiersze około 739–755: reguła „element wiąże zadanie dziś, a jego założenia zmieniono po punkcie odniesienia”), testy w `internal/store/lock_test.go`.

**Co widać dziś** (kod `b607937`; tak samo było przed poprawką `f9758c2`):
- krok z założeniem usunięto z funkcjonalności usługi A, potem funkcjonalność przeniesiono pod usługę B: zadanie przy B albo przy jej wątku czeka z wpisem „removed in r4”, choć krok nigdy go nie wiązał; tak samo, gdy szkic przypiął zadanie do wątku już po usunięciu kroku;
- założenia kroku wyczyszczono w innym miejscu, a krok wszedł do zbioru zadania później i niczego nie wnosi: zadanie czeka z wpisem zmiany.

W próbie losowej recenzenta to jedyne wpisy nadmiarowe: 114 na 21 761 sprawdzeń, w 11 z 52 przebiegów. Agent dostaje odmowę, czyta element, który niczego nie zmienił, i wysyła wynik ponownie z `rules_revision`: jedna zbędna runda, bez utraty ochrony.

**Poza zakresem.** Wynik, który czeka, choć zbiór wrócił do stanu z podjęcia (punkt 2.6 trzeciego przeglądu): to czeka na decyzję właściciela.

**Skąd.** Piąty niezależny przegląd, ustalenie N2 (`‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`).

## Acceptance criterion

Próby `TestP5BFalseHoldThroughARemovedStep`, `TestP5BFalseHoldAfterADraftPinsTheTask` i `TestP5BFalseHoldThroughAStepClearedElsewhere` (`zz_p5_b_more_test.go` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/`) przechodzą. Próba losowa `TestP5BFuzz` z `P5_SEEDS=52` nie zgłasza żadnego pominiętego elementu. Testy w `internal/store/lock_test.go` nadal przechodzą. `go test ./...` przechodzi.

## Log

**2026-12-08 00:22 · Claude · zgodność z kodem** · created the task
