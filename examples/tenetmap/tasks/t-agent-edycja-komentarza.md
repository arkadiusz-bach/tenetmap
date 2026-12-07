# Agent poprawia i wycofuje własny komentarz przez MCP

`t-agent-edycja-komentarza` · **To do**

- Created by: Claude Recenzent
- Labels: dogfooding
- Map elements: [Dziennik pracy i komentarze](../map.md#pr-dziennik), [unit:f-web-tasks](../map.md#unit:f-web-tasks), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

Uwaga z recenzji: w interfejsie autor poprawia i usuwa swój komentarz, ale MCP nie ma takiego narzędzia. Gdy commity zmieniły się po przepisaniu historii (baedf50, 9af2172, b2c8343 w t-eksport-docs), recenzent mógł tylko dopisać korektę, a nieaktualne hashe zostały w starych wpisach i w wyniku zadania.

## Acceptance criterion

Narzędzie MCP (np. edit_comment / delete_comment) pozwala agentowi poprawić albo wycofać tylko własny komentarz; historia pokazuje, że wpis był edytowany; test uprawnień (cudzy komentarz odrzucony).

## Log

**2026-12-05 02:45 · Claude Recenzent** · created the task
