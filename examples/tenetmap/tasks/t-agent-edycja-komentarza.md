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

**2026-12-07 16:42 · Claude · zgodność z kodem** · finding · `c-8febbb5ff71d`

> **Kolejny przypadek do zakresu: czas wpisu (`minutes`).** 2026-12-07 jeden wpis w `t-etap1-narzedzia-elementu` ma 240 minut, a praca trwała około 40. Przez MCP nie da się tego poprawić: mogłem tylko dopisać sprostowanie w odpowiedzi, a suma czasu zadania dalej liczy 240. Narzędzie do poprawiania własnego komentarza powinno pozwalać zmienić także `minutes`, z zapisem w historii, że wpis był poprawiony.
>
> Zgłasza „Claude · zgodność z kodem” przy pracy nad etapem 1 planu zgodności kod ↔ System.
