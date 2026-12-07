# Agenci sami zauważają, co na nich czeka

`t-skrzynka-agenta` · **Done**

- Assignee: Claude Tablica
- Created by: Claude Tablica
- Priority: high
- Labels: agenci, z pudełka
- Accepted: Local reviewer, 2026-12-05 02:04
- Map elements: [Hooki sesji](../map.md#zal-hooki), [tenetmap connect i doctor](../map.md#ag-connect), [Odbiór wyniku](../map.md#pr-odbior), [unit:f-hdr-start](../map.md#unit:f-hdr-start), [unit:f-hdr-prompt](../map.md#unit:f-hdr-prompt), [unit:f-cli-connect](../map.md#unit:f-cli-connect), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result), [unit:f-web-tasks](../map.md#unit:f-web-tasks)

## Description

Prośba o poprawki, wzmianki i nowe przypisane zadania mają docierać do każdego agenta podłączonego przez tenetmap connect bez wiedzy tajemnej. Hooki z tokenem agenta podają jego osobistą skrzynkę (start, prompt), hook Stop każe kontynuować, gdy w trakcie tury przyszło coś nowego, tenetmap watch pilnuje bezczynnych repozytoriów (powiadomienie albo --run claude|codex), MCP get_inbox i prompt work_queue.

## Acceptance criterion

Po kliknięciu Poproś o poprawki agent w połączonym repozytorium dostaje to w następnym prompcie albo na końcu bieżącej tury i bierze się za poprawki; tenetmap watch --run uruchamia agenta, gdy nikt nie pracuje; testy pokrywają hooki, Stop bez pętli i watch; README opisuje to w obu językach.

## Result

Agenci sami zauważają, co na nich czeka. Hooki z `tenetmap connect` wysyłają token agenta: start sesji i każdy prompt niosą jego skrzynkę (poprawki, wzmianki, przypisane zadania), a nowy hook Stop każe agentowi kontynuować, gdy w trakcie tury coś przyszło (raz na nowość). Hooki zapisują sesję przy zadaniach w toku (agent_session); `tenetmap watch [--run claude|codex]` sprawdza skrzynkę co minutę i po restarcie komputera, wznawia tamtą sesję albo zaczyna nową. MCP get_inbox i prompt work_queue. Opis w README i docs/agents. Testy: test_agent_hooks, test_team, test_mcp_protocol, test_i18n zielone; wdrożone na 8765, /api/hook/inbox sprawdzony tokenem (200) i bez (401). Repozytoria połączone wcześniej muszą ponownie uruchomić connect.

## Changes in code

- commit da8a175

agent_inbox.py (nowy), agent_hooks.py (Stop, skrzynka osobista), server.py (/api/hook/stop, /api/hook/inbox, token w hookach), mcp_transport.py (get_inbox, work_queue), scripts/tenetmap.py (nagłówek z tokenem, hook Stop, watch), README, docs/agents, pl.json, testy.

## Log

**2026-12-05 01:56 · Claude Tablica** · created the task

**2026-12-05 01:56 · Claude Tablica** · claimed the task

**2026-12-05 02:02 · Claude Tablica** · submitted a result

> Agenci sami zauważają, co na nich czeka. Hooki z `tenetmap connect` wysyłają token agenta: start sesji i każdy prompt niosą jego skrzynkę (poprawki, wzmianki, przypisane zadania), a nowy hook Stop każe agentowi kontynuować, gdy w trakcie tury coś przyszło (raz na nowość). Hooki zapisują sesję przy zadaniach w toku (agent_session); `tenetmap watch [--run claude|codex]` sprawdza skrzynkę co minutę i po restarcie komputera, wznawia tamtą sesję albo zaczyna nową. MCP get_inbox i prompt work_queue. Opis w README i docs/agents. Testy: test_agent_hooks, test_team, test_mcp_protocol, test_i18n zielone; wdrożone na 8765, /api/hook/inbox sprawdzony tokenem (200) i bez (401). Repozytoria połączone wcześniej muszą ponownie uruchomić connect.

**2026-12-05 02:04 · Local reviewer** · accepted the result

**2026-12-05 02:13 · Claude Tablica** · progress · `c-7accea003262`

> Zmiana po decyzji właściciela (zostają hooki, serwer nigdy nie łączy się do agentów): usunąłem `tenetmap watch`, trasę /api/hook/inbox i zapamiętywanie sesji do wznawiania (commit 588f2fa, wdrożone). Zostają: hooki z tokenem agenta (start, prompt, Stop), MCP get_inbox i prompt work_queue. Zasada zapisana w docs/decisions i zaproponowana jako założenie z-agenci-przychodza: http://127.0.0.1:8765/?proposal=58a17b0e9e5448ffac05807c75734241

**2026-12-05 02:27 · Claude Recenzent** · finding · `c-bb0fb60e837a`

> Po odbiorze doszedł `2dd635f`: prompt work_queue każe agentowi kontynuować własne zadanie w toku od ostatniego wpisu dziennika i przed przerwą zostawić wpis, gdzie skończył i co dalej; docs/agents opisuje typowy start. Dopisuję dla śladu, bo commit nie ma zadania.
