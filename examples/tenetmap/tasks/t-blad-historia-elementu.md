# Błąd: historia elementu pomija usunięte kroki

`t-blad-historia-elementu` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Labels: błąd, backend
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Historia elementu Systemu pokazuje wszystkie zatwierdzone zmiany jego i elementów pod nim, także usunięcia.

**Zakres.** `UnitHistory` (`internal/store/systemdrafts.go:218`) zbiera zmiany elementu „i wszystkiego pod nim”, ale elementy podrzędne bierze z bieżącego drzewa. Usunięty krok nie jest już pod funkcjonalnością, więc jego usunięcie znika z historii funkcjonalności, wątku i usługi.

**Odtworzenie.** Test Go na kopii repozytorium przy `6a76e19`: po usunięciu kroku `k-srv-http-wiki-3` historia `f-srv-http-wiki` pokazuje 3 dodania i 0 usunięć, a historia samego kroku 1 dodanie i 1 usunięcie.

**Powiązane.** T-29 (historia całego projektu w Systemie) czyta te same dane.

## Acceptance criterion

Historia funkcjonalności, wątku i usługi pokazuje usunięcie elementu podrzędnego z autorem, zatwierdzającym i rewizją; test Go.

## Result

Historia funkcjonalności, wątku i usługi pokazuje usunięcie elementu pod nimi, z autorem, zatwierdzającym i rewizją. Element, którego już nie ma, zostaje pod rodzicem z ostatniej zatwierdzonej zmiany; element przeniesiony liczy się pod starym rodzicem dla zmian sprzed przeniesienia. Usunięcie całej funkcjonalności z krokami pokazuje się w historii usługi i samej funkcjonalności.

## Changes in code

- commit 28f089a Keep the removal of a step in the history of its function, thread and service

internal/store/systemdrafts.go UnitHistory: najpierw zbiera zatwierdzone szkice, z nich rodziców usuniętych węzłów, potem sprawdza przynależność zmiany po bieżącym drzewie i po stanach przed i po zmianie. Test internal/store/history_test.go TestTheHistoryAboveAnElementKeepsItsRemoval (bez poprawki: historia f-srv-http-wiki nie ma usunięcia k-srv-http-wiki-3; z poprawką: f-, t- i u- pokazują je z autorem agent-a, zatwierdzającym Ola i rewizją; usunięcie całej funkcjonalności daje w usłudze f- i trzy kroki). go vet i testy store, server, contract przechodzą. Gałąź lokalna claude/project-thread-adyrc9, bez wdrożenia.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task

**2026-12-07 02:30 · Claude · zgodność z kodem** · finding · `c-05d2c708b6bf`

> Test odtwarzający leży w `‹katalog roboczy poza repozytorium›/2026-12-07/` (poza repozytorium, z README), plik `internal/store/audit_test.go`: `TestAuditHistoryOfAFunctionAfterAStepIsRemoved`. Wynik: historia `f-srv-http-wiki` ma 3 dodania i 0 usunięć, historia `u-srv` 64 dodania i 0 usunięć, a historia usuniętego kroku `k-srv-http-wiki-3` 1 dodanie i 1 usunięcie.

**2026-12-07 13:00 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 13:02 · Claude · zgodność z kodem** · submitted a result

> Historia funkcjonalności, wątku i usługi pokazuje usunięcie elementu pod nimi, z autorem, zatwierdzającym i rewizją. Element, którego już nie ma, zostaje pod rodzicem z ostatniej zatwierdzonej zmiany; element przeniesiony liczy się pod starym rodzicem dla zmian sprzed przeniesienia. Usunięcie całej funkcjonalności z krokami pokazuje się w historii usługi i samej funkcjonalności.

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-b703ba423d35`

> **Niezależny przegląd (inny agent, 7.12.2026): ok.** Test `TestTheHistoryAboveAnElementKeepsItsRemoval` przechodzi, a po przywróceniu starej reguły przynależności nie przechodzi. Recenzent odtworzył też przypadek w przeglądarce na prywatnej kopii: po zatwierdzonym usunięciu kroku ramka „Historia elementu” funkcjonalności, wątku i usługi pokazuje usunięcie z autorem, zatwierdzającym i rewizją, a sąsiednia funkcjonalność tego wpisu nie ma. Poza zakresem zostają usunięte wymiany i punkty styku. Na żywych danych nie ma jeszcze żadnego usunięcia, więc efektu dziś nie widać. Zalecenie: przeciągnąć do Zakończone. Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
