---
id: z-mcp
title: "Agenci pracują przez MCP"
status: accepted
level: project
element: zg-agenci
place: "Założenia projektu"
---

# Agenci pracują przez MCP

Użytkownik daje polecenie w terminalu albo aplikacji desktopowej, a agent dobiera do niego operacje na mapie i zadaniach. Tenetmap udostępnia te operacje jako narzędzia MCP, a człowiek w aplikacji śledzi pracę i przegląda zgłoszone zmiany.

## Co obowiązuje

- Integracja z zewnętrznymi agentami (Claude Code, Codex, Claude Desktop i inni klienci MCP) odbywa się przez MCP. Jeden serwer w Go udostępnia aplikację i endpoint MCP przez Streamable HTTP pod ścieżką `/mcp` (lokalnie `http://127.0.0.1:8765/mcp`, odpowiedzi JSON). Cała aplikacja, łącznie z serwerem MCP, działa w Dockerze, a Compose publikuje port tylko na `127.0.0.1`.
- Serwer obsługuje dwie wersje protokołu i nie prowadzi sesji w żadnej z nich. Klient 2026-07-28 (np. Claude Code 2.1.334) nie wysyła `initialize`: każde żądanie podaje wersję, możliwości klienta i metodę w `_meta` oraz w nagłówkach `MCP-Protocol-Version`, `Mcp-Method` i `Mcp-Name`, a `server/discover` opisuje serwer; niezgodność nagłówka z treścią żądania daje 400. Klient 2025-11-25, 2025-06-18 albo 2025-03-26 zaczyna od `initialize` i używa `tools/list`, `tools/call` oraz `ping`.
- Każde wywołanie wymaga nagłówka `Authorization: Bearer <token-agenta>`; bez ważnego tokenu odpowiedź to 401. Tenetmap nie obsługuje OAuth: adresy, których klient szuka po 401 (`/.well-known/…`, `/register`, `/authorize`, `/token`), odpowiadają 404 z informacją, że trzeba podać token agenta.
- Serwer daje 31 narzędzi (m.in. `list_projects`, `get_rules`, `check_change`, `get_element_context`, `list_work`, `get_task`, `create_task`, `claim_task`, `update_task`, `comment_task`, `record_result`, `get_inbox`, `ask_owner`, `propose_map_change`) i 3 prompty: `review_queue`, `review_task`, `work_queue`.
- Agent sam dobiera narzędzia do polecenia. „Pokaż otwarte zadania w projekcie Order system” wymaga tylko `list_work`. „Podejmij zadanie dotyczące ponowienia płatności i sprawdź jego warunki” prowadzi do wyboru zadania, `claim_task` i odczytu kontekstu, a po pracy do `record_result`.
- Instrukcje serwera (z `initialize` i `server/discover`) mówią agentowi: mapa jest źródłem prawdy dla założeń; przed planowaniem albo zmianą kodu wywołaj `get_rules`, przed konkretną zmianą `check_change`; nigdy nie zmieniaj ani nie obchodź założeń po cichu; zmiany mapy idą przez `propose_map_change` i recenzję w przeglądarce; podejmij zadanie przez `claim_task`, prowadź stan przez `update_task`, dziennik przez `comment_task`, listę kontrolną przez `check_item`, wynik zgłoś przez `record_result` z opisem kodu; sprawdzaj `list_mentions`; nowe zadanie musi być przypięte do elementów mapy.
- Narzędzia MCP zapisują propozycje mapy i postęp zadań, a decyzje (zatwierdzenie szkicu, przyjęcie wyniku) podejmuje człowiek w przeglądarce. Ta sama recenzja dotyczy szkiców z panelu asystenta i z zewnętrznego klienta MCP.

## Dlaczego

Agent ma móc samodzielnie utworzyć diagram i zaproponować zmiany w istniejącym diagramie przez rzeczywisty, lokalny serwer MCP. Pracę wykonuje agent, z którym użytkownik już rozmawia w terminalu albo aplikacji desktopowej; Tenetmap jest miejscem, w którym człowiek śledzi tę pracę i przegląda zgłoszone zmiany. Bezstanowy serwer i dwie wersje protokołu ograniczają ryzyko zmian transportu w MCP 2026-07-28 (obsługa dwóch wersji i testy zgodności).

## Skutki dla kodu i agentów

- Nowa operacja dla agentów to schemat w `internal/mcp/spec.json` i gałąź w `CallTool`; test zgodności sprawdza, że schematy i prompty zgadzają się z wersją nagraną z wcześniejszej implementacji w Pythonie.
- Autor operacji pochodzi z tokenu, nie z argumentów. Połączenie ograniczone do projektu dostaje odmowę, gdy `project_id` wskazuje inny projekt.
- Bez MCP agent może czytać założenia przez HTTP (`GET /api/rules`, `GET /api/check`), a w CI scenariusz MCP przechodzi w obu wersjach protokołu (`go run ./tests/e2e`).
- Agent, który nie może edytować zadania, proponuje zmianę przez `propose_task_change`; gdy mapa nie rozstrzyga decyzji, pyta przez `ask_owner` zamiast zgadywać.

## Granice i wyjątki

- MCP nie daje narzędzia do przyjęcia wyniku zadania ani do zatwierdzenia zwykłego szkicu mapy. Wyjątek: `put_units` z `approve: true` zatwierdza szkic modelu usług od razu w imieniu agenta (zob. założenie o tokenie).
- `check_change` porównuje słowa, nie znaczenie, i nie ocenia zgodności zmiany z założeniami. Tenetmap nie sprawdza jeszcze kodu.
- Dokumentacja Codex nie mówi, jak uruchamia `http_headers_helper`; `tenetmap connect` zapisuje je jako `sh -c '…'`, a `tenetmap doctor` wykaże, gdy Codex nie połączy się z MCP.

## W kodzie

- `internal/server/server.go:552` — obsługa `/mcp`: token Bearer, 401, zakres projektu połączenia
- `internal/server/server.go:393` — odpowiedź 404 zamiast OAuth
- `internal/mcp/mcp.go:43` — obsługiwane wersje protokołu
- `internal/mcp/mcp.go:74` — instrukcje serwera dla agenta
- `internal/mcp/mcp.go:300` — `CallTool`, wszystkie narzędzia i sprawdzenie zakresu
- `internal/mcp/mcp.go:477` — `GetPrompt`: `review_queue`, `work_queue`, `review_task`
- `internal/mcp/mcp.go:690` — `HandleHTTP`, rozpoznanie wersji protokołu
