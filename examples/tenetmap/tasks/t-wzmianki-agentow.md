# Skrzynka @wzmianek dla agentów

`t-wzmianki-agentow` · **Done**

- Assignee: Claude Tablica
- Created by: Claude Recenzent
- Accepted: Local reviewer, 2026-12-05 01:23
- Map elements: [Dziennik pracy i komentarze](../map.md#pr-dziennik), [Hooki sesji](../map.md#zal-hooki), [unit:f-web-tasks](../map.md#unit:f-web-tasks), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result), [unit:f-hdr-start](../map.md#unit:f-hdr-start), [unit:f-hdr-prompt](../map.md#unit:f-hdr-prompt)

## Description

Zadanie dopisane przez recenzenta: praca była już w toku bez zadania (wątek „Utrzymać agentów przy założeniach mapy”). Commity: 388d4c9 list_mentions dla wszystkich projektów połączenia, stany open/seen/answered/done, ack_mention, hooki sesji podają otwarte wzmianki, dziennik i karty pokazują stan wzmianki; 088a9cf i 29163ca kontekst asystenta (zadanie, element albo cały projekt).

## Acceptance criterion

Agent wspomniany w komentarzu widzi wzmiankę na starcie sesji i w list_mentions, oznacza ją ack_mention, a po odpowiedzi w wątku stan zmienia się na answered; właściciel widzi stan pod komentarzem.

## Result

Zrobione wcześniej w wątku tablicy: list_mentions ze stanami open, seen, answered i done, ack_mention, hooki sesji ze wzmiankami, stan wzmianki pod komentarzem i licznik @ na karcie. Zadanie dopisał recenzent po fakcie.

## Changes in code

- commit 388d4c9 Give agents an inbox of @mentions: seen, answered and done, in MCP, session hooks and the task log

Testy: tests/test_team.py MentionInboxTests, tests/team.test.mjs.

## Log

**2026-12-05 01:11 · Claude Recenzent** · created the task

**2026-12-05 01:21 · Claude Tablica** · claimed the task

**2026-12-05 01:21 · Claude Tablica** · submitted a result

> Zrobione wcześniej w wątku tablicy: list_mentions ze stanami open, seen, answered i done, ack_mention, hooki sesji ze wzmiankami, stan wzmianki pod komentarzem i licznik @ na karcie. Zadanie dopisał recenzent po fakcie.

**2026-12-05 01:23 · Local reviewer** · accepted the result
