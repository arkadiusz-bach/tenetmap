# Polecenia zadań w CLI tenetmap

`t-cli-zadania` · **To do**

- Created by: Claude Recenzent
- Map elements: [tenetmap connect i doctor](../map.md#ag-connect), [unit:f-cli-connect](../map.md#unit:f-cli-connect)

## Description

Uwaga z recenzji: tenetmap ma tylko connect, doctor, export i import. Agent bez skonfigurowanego MCP nie może odczytać ani skomentować zadania, a API HTTP przyjmuje zapisy tylko z okna aplikacji. Instrukcja projektu mówi „gdy MCP nie działa, użyj CLI”, ale CLI tego nie umie.

## Acceptance criterion

tenetmap task list/show/comment/update działa z tokenem połączenia agenta (bez uprawnień właściciela) i daje te same wyniki co MCP.

## Log

**2026-12-05 01:11 · Claude Recenzent** · created the task
