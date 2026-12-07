# Błąd: zapis całego modelu po cichu usuwa założenia i kroki, których zabrakło w elemencie

`t-blad-zapis-modelu-czesci-zagniezdzone` · **In progress**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: błąd, system, przegląd
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Zapis całego modelu (`put_units`, `PUT /api/projects/{id}/units`) nie usuwa niczego, czego autor nie zmienił świadomie, także wewnątrz elementów.

**Zakres.** `internal/store` (`keepMissingParts` i sprawdzanie modelu) oraz opis `put_units` w `internal/mcp/spec.json`.

1. Chronione są tylko części z najwyższego poziomu modelu. Usługa odesłana bez klucza `as` daje szkic, który czyści jej założenia; funkcjonalność bez `steps` daje usunięcie wszystkich kroków; krok bez `as` traci założenia. Odpowiedź nie wymienia tego w `kept`. Z `approve: true` (wyjątek zostawiony na czas przebudowy) zmiana od razu trafia do mapy: w próbie liczba wiążących założeń usługi spadła z 5 do 0 bez udziału człowieka.
2. Opis `put_units` obiecuje więcej, niż robi kod: „A part you leave out … stays as the map has it” nie mówi, że dotyczy to tylko najwyższego poziomu.
3. Tor kroku jest sprawdzany tylko wtedy, gdy funkcjonalność ma listę `lanes`. Funkcjonalność bez `lanes` albo z `lanes`, które nie jest listą, przyjmuje krok z dowolnym torem.

**Odtworzenie.** Próby `TestProbeNestedPartsLeftOut` i `TestProbeApprovedWriteWithoutNestedAssumptions` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/` (`zz_probe_write_test.go`, `zz_probe_approve_test.go`); uruchomione ponownie na stanie 27a7f51 dają opisane wyniki.

**Skąd.** Niezależny przegląd wyniku `t-blad-zapis-modelu` z 7.12.2026. Na żywych danych to się nie zdarzyło (16 zatwierdzeń ma podpis recenzenta, żadne połączenia agenta).

## Acceptance criterion

Testy Go: element odesłany bez klucza `as`, `steps` albo innej listy zagnieżdżonej zachowuje ją z mapy, a odpowiedź wymienia ją w `kept`; pusta lista podana wprost nadal czyści; krok z torem spoza `lanes` jest odrzucany także wtedy, gdy funkcjonalność nie ma listy `lanes`; `lanes`, które nie jest listą, jest odrzucane. Opis `put_units` mówi dokładnie, co jest zachowywane. `go test ./...` przechodzi, zapisy zgodności odświeżone tylko o ten opis.

## Log

**2026-12-07 18:50 · Claude · zgodność z kodem** · created the task

**2026-12-07 18:56 · Claude · zgodność z kodem** · claimed the task
