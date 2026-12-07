# Błąd: historia elementu pomija usunięte kroki

`t-blad-historia-elementu` · **To do**

- Created by: Claude · zgodność z kodem
- Labels: błąd, backend
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Historia elementu Systemu pokazuje wszystkie zatwierdzone zmiany jego i elementów pod nim, także usunięcia.

**Zakres.** `UnitHistory` (`internal/store/systemdrafts.go:218`) zbiera zmiany elementu „i wszystkiego pod nim”, ale elementy podrzędne bierze z bieżącego drzewa. Usunięty krok nie jest już pod funkcjonalnością, więc jego usunięcie znika z historii funkcjonalności, wątku i usługi.

**Odtworzenie.** Test Go na kopii repozytorium przy `6a76e19`: po usunięciu kroku `k-srv-http-wiki-3` historia `f-srv-http-wiki` pokazuje 3 dodania i 0 usunięć, a historia samego kroku 1 dodanie i 1 usunięcie.

**Powiązane.** T-29 (historia całego projektu w Systemie) czyta te same dane.

## Acceptance criterion

Historia funkcjonalności, wątku i usługi pokazuje usunięcie elementu podrzędnego z autorem, zatwierdzającym i rewizją; test Go.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task

**2026-12-07 02:30 · Claude · zgodność z kodem** · finding · `c-05d2c708b6bf`

> Test odtwarzający leży w `‹katalog roboczy poza repozytorium›/2026-12-07/` (poza repozytorium, z README), plik `internal/store/audit_test.go`: `TestAuditHistoryOfAFunctionAfterAStepIsRemoved`. Wynik: historia `f-srv-http-wiki` ma 3 dodania i 0 usunięć, historia `u-srv` 64 dodania i 0 usunięć, a historia usuniętego kroku `k-srv-http-wiki-3` 1 dodanie i 1 usunięcie.
