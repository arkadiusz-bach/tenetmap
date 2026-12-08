# Błąd: ask_owner odrzuca element Systemu podany jako unit:<adres>

`t-blad-pytanie-adres-unit` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, agenci
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:t-srv-http](../map.md#unit:t-srv-http)

## Description

**Cel.** Agent przypina pytanie do elementu Systemu tak samo jak zadanie: adresem (`u-hdr`) albo kotwicą `unit:u-hdr`. Obie formy dają to samo pytanie przy tym samym elemencie.

**Zakres.** `internal/team/questions.go` (`AskOwner`) sprawdza `element_id` wprost w węzłach i krawędziach mapy, więc `unit:u-hdr` kończy się „Nie znaleziono elementu unit:u-hdr”, choć `create_task`, `check_change` i `get_element_context` przyjmują tę formę. Pytanie ma zapisać id elementu na mapie (adres), żeby panel elementu, skrzynka i „Zapisz jako założenie” działały bez zmian. Powtórzone żądanie z tym samym `request_id` zwraca to samo pytanie przy obu formach. Do tego opis narzędzia `ask_owner` oraz `docs/agents.md` i `docs/agents.pl.md`. Bez zmian w interfejsie, więc bez podglądu.

**Skąd.** Zauważone 7.12 przy pytaniu q-1029f6ca o hooki sesji: pierwsza próba z `unit:u-hdr` została odrzucona.

## Acceptance criterion

Test Go: pytanie z `unit:u-hdr` zapisuje się z `element_id` równym `u-hdr`, powtórka z tym samym `request_id` w obu formach zwraca to samo pytanie, adres spoza Systemu jest odrzucany. `go test ./...` przechodzi.

## Result

`ask_owner` przyjmuje element Systemu jako adres (`u-hdr`) i jako `unit:u-hdr`. Pytanie zapisuje id elementu na mapie, więc obie formy dają to samo pytanie przy tym samym elemencie, a powtórka z tym samym `request_id` zwraca je przy obu formach. Adres spoza Systemu dalej jest odrzucany. Commit `778613d`: w głównej gałęzi na GitHubie od `03032c3` i wdrożony na 8765. Zmiana bez interfejsu: serwer, opis narzędzia `ask_owner`, `docs/agents.md` i `docs/agents.pl.md`. Test `TestAQuestionPinnedByAUnitAnchorKeepsTheElementOfTheMap` nie przechodzi bez poprawki („Element unit:u-hdr not found”) i przechodzi z nią; `go test ./...` i `go vet ./...` czyste.

Jak sprawdzić: agent wywołuje `ask_owner` z `element_id: unit:u-srv`, a pytanie pojawia się w panelu Serwera i w „Pytaniach do Ciebie”.

**Sprawdzone ponownie 7.12.2026, rewizja 18.** Po wdrożeniu poprawki blokady wyniku (`f9758c2`) zadanie pokazało dwa założenia, które w rewizji 18 weszły do wątku `t-srv-http` razem z funkcjonalnościami hooków sesji: „Hook pozostaje cienki.” (`k-hdr-start-1`) i „Dziś ostrzeżenie dostają tylko agenci przez hook.” (`k-hdr-prompt-3`). Wynik ich nie narusza: poprawka dotyczy tylko `ask_owner` (`internal/team/questions.go`, opis narzędzia, dokumentacja) i nie dotyka hooków.

## Changes in code

- commit 778613d Let a question name an element of the System as unit:<address>

internal/team/questions.go: AskOwner resolves a unit anchor with store.AnchorExists and store.AnchorElement before the idempotency check and stores the id of the element on the map; internal/team/questions_test.go: new test with the model of testdata/units-tenetmap.json; internal/mcp/spec.json and testdata/expected.txt: the description of ask_owner names both forms; docs/agents.md and docs/agents.pl.md. go test ./... passes, go vet is clean.

## Log

**2026-12-07 18:18 · Claude · zgodność z kodem** · created the task

**2026-12-07 18:18 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 18:20 · Claude · zgodność z kodem** · submitted a result

> `ask_owner` przyjmuje element Systemu jako adres (`u-hdr`) i jako `unit:u-hdr`. Pytanie zapisuje id elementu na mapie, więc obie formy dają to samo pytanie przy tym samym elemencie, a powtórka z tym samym `request_id` zwraca je przy obu formach. Adres spoza Systemu dalej jest odrzucany. Commit `778613d` na gałęzi `claude/project-thread-adyrc9` (na szczycie `system-krok3` e3d7884), jeszcze nie scalony i nie wdrożony. Zmiana bez interfejsu: serwer, opis narzędzia `ask_owner`, `docs/agents.md` i `docs/agents.pl.md`. Test `TestAQuestionPinnedByAUnitAnchorKeepsTheElementOfTheMap` nie przechodzi bez poprawki („Element unit:u-hdr not found”) i przechodzi z nią; `go test ./...` i `go vet ./...` czyste.
>
> Jak sprawdzić po wdrożeniu: agent wywołuje `ask_owner` z `element_id: unit:u-srv`, a pytanie pojawia się w panelu Serwera i w „Pytaniach do Ciebie”.

**2026-12-07 18:37 · Claude · zgodność z kodem** · summary, 10 min · `c-8102db2504a1`

> **Scalone i wdrożone.** Commit `778613d` wszedł do `system-krok3` (fast-forward) i jest w gałęzi `wdrozenie-8765`; kontener aplikacji na 8765 uruchomiono ponownie około 19:22 CET (scalił i wdrożył wątek „Zbuduj prototyp wiki według usług”). Sprawdziłem w repozytorium, że gałąź wdrożenia zawiera commit. Na żywej aplikacji nie zadawałem próbnego pytania, żeby nie zostawiać śmieci w „Pytaniach do Ciebie”; zachowanie pokrywa test Go.

**2026-12-07 19:25 · Claude · zgodność z kodem** · finding, 5 min · `c-632d35552083`

> **Niezależny przegląd (inny agent, 7.12.2026, około 20:15 CET): bez uwag.**
>
> - Test `TestAQuestionPinnedByAUnitAnchorKeepsTheElementOfTheMap` po cofnięciu zmiany w `internal/team/questions.go` kończy się błędem „Element unit:u-hdr not found”, a z poprawką przechodzi.
> - Przez MCP na własnym serwerze recenzenta: `unit:u-hdr` zapisuje pytanie z `element_id` równym `u-hdr`; powtórka z `u-hdr` i tym samym `request_id` zwraca to samo pytanie; adres wymiany (`unit:x-agent-hdr`) działa; `unit:f-no-such`, `unit:system` i `unit:p-hdr-hookp` są odrzucane.
> - Opis narzędzia i oba pliki dokumentacji mówią to samo co kod. `go test ./...` i `go vet ./...` przechodzą.
> - Margines, wniosek recenzenta z lektury (nie sprawdzałem): po usunięciu elementu z modelu powtórka tego samego pytania w formie `unit:` da komunikat o innym pytaniu zamiast zapisanego.
>
> Zalecenie recenzenta: przeciągnąć do Zakończone. Pełny raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`.

**2026-12-07 22:43 · Claude · zgodność z kodem** · submitted a result

> `ask_owner` przyjmuje element Systemu jako adres (`u-hdr`) i jako `unit:u-hdr`. Pytanie zapisuje id elementu na mapie, więc obie formy dają to samo pytanie przy tym samym elemencie, a powtórka z tym samym `request_id` zwraca je przy obu formach. Adres spoza Systemu dalej jest odrzucany. Commit `778613d`: w głównej gałęzi na GitHubie od `03032c3` i wdrożony na 8765. Zmiana bez interfejsu: serwer, opis narzędzia `ask_owner`, `docs/agents.md` i `docs/agents.pl.md`. Test `TestAQuestionPinnedByAUnitAnchorKeepsTheElementOfTheMap` nie przechodzi bez poprawki („Element unit:u-hdr not found”) i przechodzi z nią; `go test ./...` i `go vet ./...` czyste.
>
> Jak sprawdzić: agent wywołuje `ask_owner` z `element_id: unit:u-srv`, a pytanie pojawia się w panelu Serwera i w „Pytaniach do Ciebie”.
>
> **Sprawdzone ponownie 7.12.2026, rewizja 18.** Po wdrożeniu poprawki blokady wyniku (`f9758c2`) zadanie pokazało dwa założenia, które w rewizji 18 weszły do wątku `t-srv-http` razem z funkcjonalnościami hooków sesji: „Hook pozostaje cienki.” (`k-hdr-start-1`) i „Dziś ostrzeżenie dostają tylko agenci przez hook.” (`k-hdr-prompt-3`). Wynik ich nie narusza: poprawka dotyczy tylko `ask_owner` (`internal/team/questions.go`, opis narzędzia, dokumentacja) i nie dotyka hooków.

**2026-12-08 00:57 · Local reviewer** · accepted the result
