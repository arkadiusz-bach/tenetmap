---
id: U-srv-2
title: "MCP przez Streamable HTTP pod /mcp; token agenta nie pozwala zatwierdzić zmiany."
status: accepted
level: service
element: u-srv
place: "Serwer tenetmap"
state: in the code
source: "internal/server/server.go:398, internal/mcp/mcp.go:690"
---

# MCP przez Streamable HTTP pod /mcp; token agenta nie pozwala zatwierdzić zmiany.

Service [Serwer tenetmap](../system/srv.md)

Agenci łączą się z Tenetmap przez MCP w transporcie Streamable HTTP pod adresem `/mcp`, każdy z własnym tokenem. Token agenta pozwala czytać i proponować, ale zatwierdzenie zmiany należy do człowieka.

## Co obowiązuje
- `POST /mcp` wymaga nagłówka `Authorization: Bearer <token>`; bez ważnego tokenu odpowiedź 401 z `WWW-Authenticate: Bearer`. Serwer nie obsługuje OAuth: ścieżki `/.well-known/…`, `/register`, `/authorize`, `/token` dostają 404 z wyjaśnieniem, jak podłączyć token.
- Obsługiwane są dwie epoki protokołu: 2025-03-26 do 2025-11-25 (z `initialize`) i 2026-07-28 (żądania bez stanu, `server/discover`, nagłówki `MCP-Protocol-Version`, `Mcp-Method`, `Mcp-Name` sprawdzane z treścią). GET i DELETE na `/mcp` dają 405.
- Połączenie agenta może być ograniczone do jednego projektu; przy innych mapach dostaje odmowę. Baza trzyma tylko skrót SHA-256 tokenu.
- Decyzje są w API interfejsu: `/api/decision` (zatwierdzenie szkicu) i odbiór wyniku zadania działają tylko z lokalnej przeglądarki, czyli bez nagłówka `Authorization` i z `Origin` równym adresowi aplikacji. Zatwierdzenie szkicu, który zmienia założenia, wymaga `confirm_rules: true`.
- Narzędzia MCP tylko proponują: `propose_map_change`, `propose_task_change`, `record_result` (wynik czeka na odbiór), `submit_review` („only a person accepts a result”).

## Dlaczego
- Decyzje należą do człowieka (SECURITY.md, „Decisions belong to a person”): agent nie może po cichu zmienić założeń ani sam przyjąć swojej pracy.
- Jeden punkt MCP obsługuje zarówno zewnętrznych agentów, jak i Asystenta w panelu, więc ta sama recenzja dotyczy szkiców z obu źródeł (decisions.pl.md).

## Skutki dla kodu i agentów
- Nowe narzędzie MCP nie może zmieniać stanu „zatwierdzony” ani „zakończony”; ma tworzyć szkic albo propozycję.
- Agent po `propose_map_change` czeka na decyzję w aplikacji (`review_url`), a po `record_result` na **Przyjmij wynik** albo **Poproś o poprawki**.

## Granice i wyjątki
- **Świadomy, tymczasowy wyjątek.** Narzędzie MCP `put_units` z `approve: true` pozwala agentowi od razu zatwierdzić zmianę Systemu. Właściciel zdecydował 2026-12-07, że ten wyjątek zostaje na czas przebudowy Systemu; jego wyłączenie opisuje zadanie T-24 („Wyłączyć approve w put_units po przebudowie”).
- Stan dziś: wszystko powyżej jest w kodzie (oznaczenie „plan” jest nieaktualne).
- Wyjątek w kodzie: `put_units` z `approve: true` zatwierdza szkic modelu usług od razu, w imieniu agenta (`store.ProposeUnits` woła `Decide`). Opis narzędzia mówi, że to zgoda właściciela na czas przebudowy Systemu, ale kod nie sprawdza żadnego ustawienia ani flagi.
- Agent z powłoką na tym samym komputerze może wysłać żądanie bez tokenu i z dobrym `Origin`, czyli podać się za właściciela; dlatego polecenia agentów powinny działać w piaskownicy bez sieci (SECURITY.md).

## W kodzie
- `internal/server/server.go:398` ścieżka `/mcp`
- `internal/server/server.go:552` `mcp`: token Bearer, 401, zakres projektu
- `internal/server/server.go:387` `owner`: brak `Authorization`; `:445` zapisy tylko z interfejsu
- `internal/server/server.go:961` `/api/decision` z `confirm_rules`
- `internal/mcp/mcp.go:37` wersje 2025, `:40` wersja 2026-07-28, `:690` `HandleHTTP`
- `internal/mcp/mcp.go:336` `put_units` z `approve`
- `internal/store/system.go:567` `ProposeUnits`; `:603` natychmiastowe zatwierdzenie
