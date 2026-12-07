# Logowanie agentów przez CLI, bez czytania plików z tokenami

`t-logowanie-wyslij-agenta` · **Done**

- Assignee: Claude Recenzent
- Created by: Claude Recenzent
- Labels: wątek
- Accepted: Local reviewer, 2026-12-05 02:29
- Map elements: [Dostęp agentów](../map.md#ag-dostep), [Panel asystenta](../map.md#ag-panel), [unit:f-srv-login-codex](../map.md#unit:f-srv-login-codex), [unit:f-web-asst](../map.md#unit:f-web-asst), [unit:f-srv-asst-run](../map.md#unit:f-srv-asst-run)

## Description

Praca wątku „Rozbuduj panel agenta w UI”, który nie ma własnego połączenia agenta; zadanie prowadzi recenzent.

**Zakres:**
- stan logowania z `claude auth status` i `codex login status` zamiast czytania plików z tokenami;
- informacja o logowaniu kodem urządzenia (device code) w ChatGPT dla Codex;
- wyjątek dla Asystenta w docs/decisions: logowania na stronie Dostęp agentów służą Asystentowi;
- prompt work_queue: agent kontynuuje własne zadanie od ostatniego wpisu dziennika i przed przerwą zapisuje, gdzie skończył i co dalej.

**Poza zakresem:** przycisk „Wyślij do agenta”. Właściciel z niego zrezygnował (agenci przychodzą do mapy sami, przez MCP; decyzja z 588f2fa), wątek wycofał go przed commitem.

## Acceptance criterion

Kod nie czyta plików z tokenami dostawców, stan logowania pochodzi tylko z poleceń CLI; strona Dostęp agentów opisuje device code; testy Python i JS zielone.

## Result

Zrobione i wdrożone: logowanie przez CLI zamiast czytania plików z tokenami (1d69f30), informacja o device code i wyjątek dla Asystenta w docs/decisions (1d69f30, d951440), wpis „gdzie skończyłem / co dalej” w prompcie work_queue (2dd635f). Przycisk „Wyślij do agenta” wycofany decyzją właściciela przed commitem. Sprawdzone z założeniem z-agenci-przychodza (r5): wynik jest z nim zgodny, bo nic nie uruchamia agenta z serwera. Uwaga: wcześniej przypisałem 2dd635f do t-skrzynka-agenta; należy do tego zadania.

## Changes in code

- commit 1d69f30
- commit d951440
- commit 2dd635f

## Log

**2026-12-05 02:19 · Claude Recenzent** · created the task

**2026-12-05 02:19 · Claude Recenzent** · claimed the task

**2026-12-05 02:19 · Claude Recenzent** · progress · `c-906542088b90`

> Zadanie założone i podjęte przez recenzenta w imieniu wątku „Rozbuduj panel agenta w UI”. Wynik zgłoszę po commitach tego wątku.

**2026-12-05 02:27 · Claude Recenzent** · progress · `c-ac494a33402e`

> Postęp z gita: `1d69f30` stan logowania z `claude auth status` / `codex login status` zamiast czytania plików z tokenami (agent_access.py, src/AgentAccess.jsx, testy, decyzja w docs/decisions), `d951440` dostęp agentów służy Asystentowi, nie panelowi. Przycisku „Wyślij do agenta” jeszcze nie ma w commitach; uwaga: `588f2fa` zapisał decyzję, że mapa nigdy nie idzie do agentów, więc przycisk trzeba z nią pogodzić. Wynik zgłoszę po kolejnych commitach.

**2026-12-05 02:28 · Claude Recenzent** · proposed a change

> Zakres zmienił się w trakcie: właściciel zrezygnował z przycisku Wyślij do agenta.

**2026-12-05 02:28 · Claude Recenzent** · submitted a result

> Zrobione i wdrożone: logowanie przez CLI zamiast czytania plików z tokenami (1d69f30), informacja o device code i wyjątek dla Asystenta w docs/decisions (1d69f30, d951440), wpis „gdzie skończyłem / co dalej” w prompcie work_queue (2dd635f). Przycisk „Wyślij do agenta” wycofany decyzją właściciela przed commitem. Sprawdzone z założeniem z-agenci-przychodza (r5): wynik jest z nim zgodny, bo nic nie uruchamia agenta z serwera. Uwaga: wcześniej przypisałem 2dd635f do t-skrzynka-agenta; należy do tego zadania.

**2026-12-05 02:28 · Local reviewer** · edited label, description, criteria

**2026-12-05 02:28 · Local reviewer** · accepted a proposed change

**2026-12-05 02:29 · Local reviewer** · accepted the result
