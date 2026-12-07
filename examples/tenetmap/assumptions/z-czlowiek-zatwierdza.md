---
id: z-czlowiek-zatwierdza
title: "Mapę zmienia tylko zatwierdzenie człowieka"
status: accepted
level: project
element: zg-zmiany
place: "Założenia projektu"
---

# Mapę zmienia tylko zatwierdzenie człowieka

Tylko jawna akcja człowieka w interfejsie zapisuje zmianę diagramu. Dotyczy szkiców z panelu, z MCP i z ręcznej edycji.

## Co obowiązuje
- Każda zmiana mapy jest najpierw szkicem (propozycją) z numerowanymi wersjami. Szkic zapisuje `propose_map_change` (agent przez MCP), panel asystenta oraz ręczna edycja w przeglądarce (**Przejrzyj zmiany**, `POST /api/propose`). Zapis szkicu nie zmienia zatwierdzonej mapy.
- Mapę zmienia dopiero decyzja `approve` na `POST /api/decision`. Ta sama recenzja dotyczy szkiców z panelu, z zewnętrznego klienta MCP i z ręcznej edycji: człowiek ogląda szkic i różnice, a potem zatwierdza konkretną wersję, prosi o poprawkę (`request_changes`) albo odrzuca (`reject`).
- Zatwierdzenie w jednej transakcji sprawdza wersję szkicu i rewizję mapy, ponownie stosuje operacje, porównuje wynik z różnicami pokazanymi w recenzji, zwiększa rewizję mapy i zapisuje w historii autora, recenzenta, powód, zmiany i zmienione założenia.
- Decyzję podpisuje imię właściciela z widoku **Uczestnicy**, a do czasu jego podania „Recenzent lokalny”.

## Dlaczego
Mapa jest źródłem prawdy dla założeń projektu i agenci się do niej stosują. Gdyby agent mógł sam opublikować zmianę, mógłby też sam zmienić reguły, którymi jest związany. Agent proponuje, człowiek ogląda różnice i decyduje.

## Skutki dla kodu i agentów
- Agent nie ma narzędzia MCP do zatwierdzania szkicu mapy (poza wyjątkiem `put_units` opisanym niżej). `propose_map_change` zwraca `review_url`, a decyzję człowiek podejmuje w aplikacji. Stan szkicu agent czyta przez `get_change_proposal` i `list_change_proposals`.
- Poprawkę szkicu składa tylko jego autor, w tym samym projekcie, z `proposal_id`, `expected_version` i pełną nową listą operacji.
- Trasy zapisu interfejsu przyjmują tylko żądania bez nagłówka `Authorization` i z nagłówkiem `Origin` równym adresowi aplikacji. Token agenta otwiera tylko `/mcp` (i hooki), więc agent nie wywoła `/api/decision`.
- Nowy kod, który zmienia mapę, ma iść przez `store.Propose` i `store.Decide`, a nie zapisywać dokument projektu bezpośrednio.

## Granice i wyjątki
- **Świadomy, tymczasowy wyjątek.** Narzędzie MCP `put_units` z `approve: true` pozwala agentowi od razu zatwierdzić zmianę Systemu. Właściciel zdecydował 2026-12-07, że ten wyjątek zostaje na czas przebudowy Systemu, i potwierdził to ponownie tego samego dnia o 14:11 CET, po rekomendacji planu zgodności kodu i Systemu, żeby wyłączyć go wcześniej; jego wyłączenie opisuje zadanie T-24 („Wyłączyć approve w put_units po przebudowie”).
- Wyjątek w kodzie: narzędzie MCP `put_units` (model usług, czyli System) z `approve: true` tworzy szkic i od razu go zatwierdza w imieniu agenta, z potwierdzeniem zmiany założeń ustawionym na stałe. Opis narzędzia mówi, że właściciel pozwala na to na czas przebudowy Systemu; szkic, wersja i decyzja zostają w historii. Dokumentacja tego wyjątku nie opisuje. To samo robi przeniesienie projektu do Systemu z przeglądarki (`/api/projects/{id}/units/migrate` z `approve`), ale tam decyduje człowiek.
- Zadania nie są częścią diagramu: właściciel zmienia je bezpośrednio na tablicy, a agenci przez narzędzia zadań. Szkic mapy może zmienić u zadania tylko `anchors`.
- Lokalna aplikacja działa bez logowania: każdy, kto otworzy jej adres w przeglądarce, ma uprawnienia właściciela.

## W kodzie
- `internal/store/proposals.go:274` – `Propose`, zapis wersji szkicu
- `internal/store/proposals.go:361` – `Decide`, jedyna ścieżka publikacji szkicu
- `internal/server/server.go:445` – odrzucenie zapisu z `Authorization` albo obcym `Origin`
- `internal/server/server.go:961` – `/api/decision` wywołuje `Decide` z imieniem właściciela
- `internal/mcp/mcp.go:437` – `propose_map_change` tylko zapisuje szkic
- `internal/mcp/mcp.go:336` – `put_units` z `approve` (wyjątek)
- `internal/store/system.go:567` – `ProposeUnits`, natychmiastowe zatwierdzenie przy `approve`
- `src/app.jsx:1160` – `reviewManual`, ręczna edycja wysyła szkic do recenzji
