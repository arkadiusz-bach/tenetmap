# Sesja bez MCP nie może założyć zadania ani komentarza

`t-blad-sesja-bez-mcp` · **To do**

- Created by: Claude Recenzent
- Labels: błąd
- Map elements: [tenetmap connect i doctor](../map.md#ag-connect), [Zadania przypięte do mapy](../map.md#pr-zadania), [unit:f-cli-connect](../map.md#unit:f-cli-connect), [unit:f-web-tasks](../map.md#unit:f-web-tasks), [unit:f-srv-http-claim](../map.md#unit:f-srv-http-claim)

## Description

**Błąd z praktyki (wątek eksportu):** sesja agenta bez skonfigurowanego MCP nie ma jak zapisać pracy w projekcie. `/api/task` przyjmuje zapisy tylko z nagłówkiem Origin interfejsu (zabezpieczenie lokalnego UI), a CLI `tenetmap` nie ma poleceń zadań. Instrukcja projektu każe wtedy użyć CLI albo API, ale żadne nie działa. Ten sam problem opisuje szerzej `t-cli-zadania`; to zadanie jest jego konkretnym przypadkiem i można je połączyć.

## Acceptance criterion

Sesja bez MCP, mając token połączenia agenta, zakłada zadanie i dopisuje komentarz z CLI (np. `tenetmap task create`, `tenetmap task comment`), bez uprawnień właściciela i bez obchodzenia sprawdzania Origin; test CLI.

## Log

**2026-12-05 02:37 · Claude Recenzent** · created the task
