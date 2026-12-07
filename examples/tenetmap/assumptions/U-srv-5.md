---
id: U-srv-5
title: "Aplikacja nie dostaje zdarzeń na żywo: odpytuje serwer co 3–30 s (setInterval). Brak SSE i WebSocket."
status: accepted
level: service
element: u-srv
place: "Serwer tenetmap"
state: in the code
source: "useAssistant.js:90, AgentAccess.jsx:175, GitHubAccess.jsx:50, AgentUsage.jsx:144"
---

# Aplikacja nie dostaje zdarzeń na żywo: odpytuje serwer co 3–30 s (setInterval). Brak SSE i WebSocket.

Service [Serwer tenetmap](../system/srv.md)

Aplikacja w przeglądarce nie dostaje od serwera zdarzeń na żywo: co kilka sekund sama pyta o stan (`setInterval`). Serwer nie ma SSE ani WebSocket.

## Co obowiązuje
Interwały w kodzie na HEAD:
- stan projektu `/api/state` co 2,3 s, z `since=<generation>`; gdy nic się nie zmieniło, serwer odpowiada od razu `unchanged: true` (to nie jest long polling);
- przebieg Asystenta `/api/assistant?id=…&after=N` co 1 s, tylko gdy tura trwa;
- stan logowania dostawcy co 3 s, tylko gdy otwarty jest przewodnik logowania; logowanie kodem urządzenia odpytywane w osobnym interwale;
- pull requesty z GitHuba co 20 s (serwer sam czyta GitHuba mniej więcej co minutę);
- zużycie limitów agentów co 30 s; szkice zmieniające System co 30 s.
Licznik generacji w tabeli `generation` rośnie przy każdej transakcji, która coś zmieniła, więc zapytanie bez zmian jest tanie.

## Dlaczego
Z kodu: jeden prosty serwer `net/http` na pętli zwrotnej dla jednej osoby; odpytywanie z licznikiem generacji wystarcza do pokazania pracy agentów niemal na bieżąco i nie wymaga trzymania otwartych połączeń. Dokumenty nie podają powodu tej decyzji (do weryfikacji).

## Skutki dla kodu i agentów
- Nowy widok, który ma się odświeżać, korzysta z istniejącego odpytywania (najlepiej z `generation`) i sprząta interwał w `useEffect`.
- Zmiana zapisana przez MCP pojawia się w przeglądarce z opóźnieniem do jednego interwału.
- Wprowadzenie SSE lub WebSocket to zmiana architektury i powinna przejść przez to założenie.

## Granice i wyjątki
- Tytuł podaje zakres 3–30 s; faktycznie najkrótsze interwały to 1 s (Asystent) i 2,3 s (stan mapy).
- Punkt MCP też nie używa strumienia SSE: odpowiada zwykłym JSON, a GET na `/mcp` daje 405. Nagłówek `Accept: text/event-stream` wysyła tylko klient (`internal/mcpclient`, panel).
- Interwał 15 s w `AgentAccess.jsx:326` to tylko zegar do odświeżenia względnych czasów, nie zapytanie do serwera.

## W kodzie
- `src/app.jsx:691` odpytywanie stanu co 2300 ms
- `internal/store/project.go:257` `UISnapshot`: `unchanged` przy tej samej generacji
- `src/useAssistant.js:90` przebieg Asystenta, interwał 1000 ms
- `src/AgentAccess.jsx:175` logowanie dostawcy co 3 s
- `src/GitHubAccess.jsx:50` pull requesty co 20 s
- `src/AgentUsage.jsx:144` zużycie co 30 s
- `src/SystemPage.jsx:118` szkice Systemu co 30 s
