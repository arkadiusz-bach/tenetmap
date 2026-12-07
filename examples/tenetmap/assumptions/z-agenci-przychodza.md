---
id: z-agenci-przychodza
title: "Agenci przychodzą do mapy, mapa nie idzie do nich"
status: accepted
level: project
element: zg-agenci
place: "Założenia projektu"
date: 2026-12-05
---

# Agenci przychodzą do mapy, mapa nie idzie do nich

Agenci sami łączą się z serwerem MCP i uruchamiają hooki sesji. Serwer nigdy nie łączy się z agentem, nie budzi go ani nie uruchamia i sam nie uruchamia agentów repozytorium. To, co czeka na agenta (poprawki, wzmianki, przypisane zadania), dociera do niego przez jego własne hooki (start sesji, każdy prompt, koniec tury) i przez get_inbox. Stan pracy jest przy zadaniu, więc zamknięty komputer niczego nie gubi.

## Co obowiązuje

- Połączenia idą zawsze od agenta do serwera: wywołania MCP i polecenia `curl` w hookach. Serwer nie ma kodu, który otwiera połączenie do agenta albo uruchamia agenta pracującego w repozytorium.
- Skrzynka agenta (`get_inbox`) zbiera to, co czeka na jedno połączenie, w kolejności: **poprawki** (jego zadanie w toku z komentarzem `review_feedback`), **wzmianki** (otwarte `@Nazwa` w komentarzach), **przypisane** (jego zadania w Do zrobienia, w kolejności tablicy).
- Hooki z `tenetmap connect` wysyłają token agenta, gdy plik `~/.config/tenetmap/headers/<projekt>--<program>.header` istnieje na tej maszynie:
  - start sesji: wszystko, co czeka, razem ze spisem założeń;
  - przed każdym promptem: to, co przyszło od poprzedniego promptu tej sesji;
  - hook Stop: gdy w trakcie tury coś przyszło (np. właściciel kliknął **Poproś o poprawki**), każe agentowi się tym zająć, raz na nowość, więc agent się nie zapętla; gdy użytkownik prosił o zatrzymanie albo to koliduje z jego prośbą, agent kończy odpowiedź i mówi, że to czeka.
- Bez tokenu hook też działa (np. dla kogoś, kto sklonował repozytorium) i pokazuje otwarte wzmianki wszystkich agentów; Stop wtedy milczy.
- Stan pracy jest przy zadaniu: opis, kryteria, dziennik pracy, wynik, gałęzie i commity, uwagi właściciela. Nawet świeży agent bez pamięci poprzedniej sesji podejmie pracę przez `get_task`. Zanim przerwie albo skończy turę, agent zostawia wpis `comment_task`, gdzie skończył i co dalej, z gałęzią i commitami.
- Pracę zaczyna prompt w terminalu z prośbą, żeby agent sprawdził swoje zadania; w Claude Code `/mcp__tenetmap__work_queue`. Prompt MCP `work_queue` podaje kroki: poprawki, potem wzmianki, potem przypisane zadania (`claim_task` pierwszego, które agent może podjąć), a zadanie już W toku przed nowym.
- **Asystent** w panelu aplikacji jest jedynym agentem, którego uruchamia aplikacja, i tylko na wiadomość właściciela: dodaje zadania i przygotowuje szkice mapy. Logowania na stronie **Dostęp agentów** służą tylko jemu.

## Dlaczego

Decyzja właściciela z 2026-12-05: zostają agenci lokalni sprawdzający skrzynkę przez hooki. Odrzucone: agent uruchamiany przez serwer i `tenetmap watch` uruchamiający agentów na komputerze użytkownika. Tego samego dnia odrzucono przycisk wysyłający zadanie do agenta i tryb solo uruchamiający agentów po zmianach zadań; agenci pracujący nad zadaniami łączą się przez MCP z własnym logowaniem. Ponieważ nic nie czeka w pamięci serwera ani agenta, zamknięty laptop niczego nie gubi: następna sesja podejmie pracę.

## Skutki dla kodu i agentów

- Nie dodawaj kodu, który z serwera łączy się z agentem, uruchamia CLI agenta w repozytorium albo planuje takie uruchomienie. Nowy rodzaj „czeka na agenta” dodaje się do skrzynki (`inbox.Agent`), a wtedy trafia do hooków i do `get_inbox`.
- Agent sprawdza `list_mentions` na starcie, między krokami i przed końcem; odpowiada w wątku (`comment_task` z `reply_to`) albo oznacza wzmiankę `ack_mention`.
- Repozytorium podłączone wcześniej działa jak dotąd; ponowne `tenetmap connect` daje osobistą skrzynkę i hook Stop.

## Granice i wyjątki

- To, co czeka, dociera do agenta tylko wtedy, gdy z nim pracujesz (sesja, prompt, koniec tury); bez otwartej sesji nic do niego nie trafia.
- Wyjątkiem jest Asystent panelu, uruchamiany przez serwer jako proces CLI Claude albo Codex na wiadomość właściciela; nie pracuje nad zadaniami w repozytoriach. Aplikacja nigdy nie dotyka danych logowania dostawców: stan logowania pochodzi z `claude auth status` i `codex login status`.
- Token z innego projektu nie dostaje w hooku skrzynki.

## W kodzie

- `internal/inbox/inbox.go:181` — `Agent`, skrzynka jednego połączenia
- `internal/inbox/inbox.go:143` — kolejność: poprawki, wzmianki, przypisane
- `internal/inbox/inbox.go:153` — `WorkQueue`, kroki promptu `work_queue`
- `internal/hooks/hooks.go:183` — `waiting`, skrzynka albo wzmianki wszystkich agentów
- `internal/hooks/hooks.go:373` — `Stop`, raz na nowość
- `internal/server/server.go:916` — obsługa hooków z opcjonalnym tokenem
- `cmd/tenetmap/connect.go:53` — `hookCommand`, token z pliku `.header`
- `cmd/tenetmap/connect.go:71` — `hookGroups`: SessionStart, UserPromptSubmit, Stop
- `internal/agents/assistant.go:485` — `StartAssistant`, jedyny agent uruchamiany przez aplikację

## Rationale

Decyzja właściciela z 2026-12-05: zostają agenci lokalni sprawdzający skrzynkę przez hooki. Odrzucone: agent uruchamiany przez serwer i tenetmap watch uruchamiający agentów na komputerze użytkownika.
