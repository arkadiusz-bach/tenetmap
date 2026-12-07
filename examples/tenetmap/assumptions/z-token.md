---
id: z-token
title: "Każdy agent ma własny token"
status: accepted
level: project
element: zg-agenci
place: "Założenia projektu"
---

# Każdy agent ma własny token

Token wskazuje autora operacji. Nie pozwala zatwierdzić szkicu ani przyjąć wyniku.

## Co obowiązuje

- Każde połączenie agenta to uczestnik typu agent w widoku **Uczestnicy**: nazwa (np. „Claude · Linux · shop”), opis miejsca pracy, opiekun i opcjonalnie jeden projekt, poza którym agent nie widzi map. Ma własny token Bearer.
- Token pokazuje się raz, razem z poleceniem dla Claude Code i konfiguracją Codex. Baza przechowuje tylko skrót SHA-256, więc zgubiony token się zastępuje, a nie odczytuje. **Nowy token** od razu unieważnia poprzedni. **Wyłącz** od razu odcina token: następne wywołanie dostaje 401. Wyłączone połączenie wraca tylko z nowym tokenem. Właściciela i wewnętrznych połączeń panelu nie da się wyłączyć.
- Nazwa połączenia z tokenu jest autorem każdej operacji MCP: szkicu, wpisu historii, komentarza, wyniku, pytania, recenzji. Agent nie może podać innego autora w argumentach.
- Połączenie ograniczone do projektu dostaje odmowę („This connection has access only to the project …”) przy każdym innym `project_id`, a `list_projects` pokazuje mu tylko ten projekt.
- Wbudowane połączenia mają tokeny w plikach katalogu stanu serwera (`/data/` kontenera, prawa `0600`): `agent.token` („Codex MCP”) i `agent-b.token` („Claude MCP”) działają od pierwszego startu, a `panel-demo.token`, `panel-codex.token` i `panel-claude.token` są autorami propozycji z panelu. Wyłączenie wbudowanego agenta przetrwa restart.
- `tenetmap connect` daje każdemu programowi w repozytorium osobne połączenie (np. „Claude · shop”, „Codex · shop”), ograniczone do projektu. Token trafia do `~/.config/tenetmap/headers/` (katalog `0700`, pliki `0600`), nigdy do repozytorium; Claude Code czyta go przez `headersHelper`, Codex przez `http_headers_helper`, a hooki z pliku `.header`.
- Token nie daje uprawnień człowieka. Lokalne API interfejsu przy zapisie wymaga braku nagłówka `Authorization` i nagłówka `Origin` zgodnego z adresem aplikacji, więc zatwierdzenie szkicu (`/api/decision`, przy zmianie założeń z `confirm_rules: true`) oraz **Przyjmij wynik** i **Poproś o poprawki** działają tylko z lokalnej przeglądarki. Decyzje podpisuje imię właściciela z widoku **Uczestnicy**, a do tego czasu „Recenzent lokalny”.

## Dlaczego

Zadanie w toku ma jednego wykonawcę. Każdy niezależny agent korzysta z osobnego tokenu MCP i zaczyna pracę po udanym `claim_task`. Baza w jednej transakcji (`BEGIN IMMEDIATE`) sprawdza dostępność zadania i zapisuje wykonawcę, status i wpis historii, więc przy równoczesnym podjęciu tylko jeden agent dostaje zadanie, a drugi konflikt. Dwie sesje ze wspólnym tokenem są jednym wykonawcą, dlatego niezależni agenci muszą mieć osobne tokeny. Wynik zadania odbiera człowiek, a własny token każdego połączenia pozwala wyłączyć jednego agenta bez ruszania innych i wiedzieć, kto co zrobił.

## Skutki dla kodu i agentów

- Nowe narzędzie MCP bierze autora z tokenu (`actor`), sprawdza zakres projektu i nie podejmuje decyzji za właściciela.
- Agent, który chce zmienić zadanie, proponuje to przez `propose_task_change`; zmianę mapy przez `propose_map_change`; wynik zgłasza `record_result` do stanu „Do recenzji”.
- Serwer zapisuje czas ostatniego użycia połączenia najwyżej raz na 60 s. `tenetmap doctor` sprawdza token bez zmiany tego czasu, żeby nie mylić własnego zapytania z pracą agenta.
- Usunięcie projektu usuwa połączenia agentów przypisane wyłącznie do niego.

## Granice i wyjątki

- **Świadomy, tymczasowy wyjątek.** Narzędzie MCP `put_units` z `approve: true` pozwala agentowi od razu zatwierdzić zmianę Systemu. Właściciel zdecydował 2026-12-07, że ten wyjątek zostaje na czas przebudowy Systemu, i potwierdził to ponownie tego samego dnia o 14:11 CET, po rekomendacji planu zgodności kodu i Systemu, żeby wyłączyć go wcześniej; jego wyłączenie opisuje zadanie T-24 („Wyłączyć approve w put_units po przebudowie”).
- Wyjątek od zasady: `put_units` z `approve: true` (i `PUT /api/projects/ID/units` z przeglądarki) zatwierdza szkic modelu usług od razu w imieniu autora; właściciel pozwolił na to na czas, gdy System zastępuje mapę, a szkic, wersja i decyzja zostają w historii.
- Interfejs lokalny daje pełne uprawnienia każdemu, kto korzysta z tej maszyny; nie ma ciasteczek ani logowania człowieka. Tokeny dotyczą tylko MCP i hooków.
- Hook działa też bez tokenu (np. po sklonowaniu repozytorium); z tokenem innego projektu dostaje spis założeń, ale nie skrzynkę agenta.

## W kodzie

- `internal/team/members.go:63` — skrót SHA-256 tokenu
- `internal/team/members.go:257` — `AddMember`, token zwracany raz
- `internal/team/members.go:317` — `IssueToken`, poprzedni przestaje działać
- `internal/team/members.go:345` — `RevokeMember`
- `internal/team/members.go:441` — `Authenticate`, `last_seen` co 60 s
- `internal/server/server.go:38` — wbudowane połączenia
- `internal/server/server.go:387` — `owner`: zapis interfejsu tylko bez `Authorization`
- `internal/server/server.go:961` — `/api/decision` podpisany imieniem właściciela
- `internal/mcp/mcp.go:300` — `CallTool`, zakres projektu
- `internal/store/tasks.go:421` — `ClaimTask` w transakcji zapisu
- `internal/store/system.go:567` — `ProposeUnits` z `approve`
- `cmd/tenetmap/files.go:162` — `writePrivate`, pliki tokenów `0600`
