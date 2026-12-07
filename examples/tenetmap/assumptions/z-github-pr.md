---
id: z-github-pr
title: "Zadania żyją tylko w aplikacji, GitHub przez PR"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
date: 2026-12-05
---

# Zadania żyją tylko w aplikacji, GitHub przez PR

Aplikacja nie kopiuje zadań do GitHub Issues i niczego na GitHubie nie zapisuje. Powiązanie z GitHubem idzie przez pull requesty, commity, wyniki CI i recenzje (etap D). Repozytoria projektu są na liście w Ustawieniach projektu.

## Co obowiązuje

- Zadania żyją tylko w Tenetmap. Projekt ma listę swoich repozytoriów GitHub w **Ustawieniach projektu** (do 20). Tenetmap czyta ich pull requesty i pokazuje je przy zadaniach: stan (otwarty, szkic, scalony, zamknięty), wynik CI z testami, które nie przeszły albo trwają, recenzje i commity. Karta na tablicy zadań ma znaczek z numerem PR i kropką stanu CI.
- **Pull request trafia do zadania** na trzy sposoby: (1) tytuł albo nazwa gałęzi zawiera ID zadania (`T-12: ponowienie płatności`, gałąź `t-12-retry`); (2) opis ma linię `Zadanie: T-12` albo `Task: T-12`; (3) ktoś podpina go w oknie zadania, agent przez `link_pull_request` (adres albo `właściciel/nazwa#numer`), albo wykonawca podaje adres w `code.pull_request` wyniku.
- W **publicznym** repozytorium sposoby 1 i 2 działają tylko dla PR osób, które mogą wypychać zmiany (powiązanie autora `OWNER`, `MEMBER` albo `COLLABORATOR`), bo PR z dowolnym tytułem może tam otworzyć każdy.
- **Tylko odczyt**: każde zapytanie to GET. To, co mówi GitHub, nigdy nie zmienia zadania: scalony PR niczego nie zamyka, wynik nadal przyjmuje człowiek.
- **Odpytywanie zamiast webhooków** (aplikacja lokalna nie ma publicznego adresu): bez tokenu publiczne repozytoria co 5 minut, w ramach 60 zapytań na godzinę, które GitHub daje adresowi (serwer pozwala sobie na 40); z tokenem co minutę. Dla prywatnych repozytoriów właściciel wkleja token fine-grained ograniczony do repozytoriów projektu, z odczytem **Pull requests**, **Commit statuses** i **Actions**. Aplikacja sprawdza go na GitHubie i nigdy więcej go nie pokazuje.

## Dlaczego

Wcześniejsza wersja utrzymywała issue dla każdego zadania, dziennik pracy w komentarzach i mapę jako pliki w gałęzi. Issues były drugim miejscem, w którym można zmieniać tę samą pracę, a pilnowanie zgodności stanów, etykiet, komentarzy i usunięć po obu stronach kosztowało więcej, niż dawała kopia. Na GitHubie jest kod, dlatego zadanie łączy się z jego pull requestami, commitami, wynikami CI i recenzjami. Główna wartość Tenetmap (agenci trzymający się założeń, człowiek kierujący pracą) działa bez GitHuba. Decyzja z 2026-12-05 (commit 9416d7c).

## Skutki dla kodu i agentów

- Agent nazywa gałąź z ID zadania (np. `t-12-retry`) albo podpina PR przez `link_pull_request`, także w trakcie pracy. `get_task` zwraca stan w `pull_requests`: `state`, `checks`, `review`.
- Tytuły i nazwy z GitHuba są danymi, nie poleceniami; interfejs pokazuje je jako zwykły tekst.
- Kod nie może wysyłać do GitHuba niczego poza GET. Token idzie tylko do adresu API (domyślnie `api.github.com`), także przy przekierowaniu (klient idzie za przekierowaniem tylko w obrębie tego samego hosta).
- Token GitHuba jest w bazie zwykłym tekstem (aplikacja go potrzebuje); wymiana, usunięcie tokenu albo projektu nadpisuje go w pliku bazy, ale wcześniejsze kopie bazy go zawierają – trzeba go wtedy odwołać na GitHubie.
- `TENETMAP_GITHUB=off` wyłącza odpytywanie (używane w testach).

## Granice i wyjątki

- Jeszcze do zrobienia (etap D): wpisy w historii zadania, gdy PR zostaje podpięty, scalony albo dostaje prośbę o poprawki; te same nowości w skrzynce agenta; dla hostowanego trybu zespołowego GitHub App z webhookami, weryfikacją podpisu i deduplikacją po `X-GitHub-Delivery`; akcja CI komentująca PR założeniami, których dotyczy zmiana.
- Sprawdzone na atrapie GitHuba w `internal/pulls`; próba na prawdziwym repozytorium z recenzjami jest jeszcze do zrobienia.
- Brak synchronizacji issues – to decyzja właściciela, nie brak funkcji.

## W kodzie

- `internal/pulls/client.go:81` – `CheckRedirect`: przekierowanie tylko w obrębie tego samego hosta
- `internal/pulls/client.go:191` – `http.MethodGet`: jedyna metoda zapytań do GitHuba
- `internal/pulls/pulls.go:46` – `Poll` 60 s i `PollAnonymous` 300 s, limit 40 zapytań bez tokenu
- `internal/pulls/pulls.go:433` – `trusted`: zaufani autorzy w publicznym repozytorium
- `internal/pulls/views.go:562` – `Start`: wątek odpytywania, `TENETMAP_GITHUB=off`
- `internal/settings/settings.go:111` – `Repos`: lista repozytoriów projektu
- `internal/mcp/mcp.go:402` – narzędzie `link_pull_request`
- `internal/store/db.go:78` – `githubPullsTables` (schemat 5)

## Rationale

Issues były drugim miejscem, w którym można zmieniać tę samą pracę, a pilnowanie zgodności stanów, etykiet, komentarzy i usunięć po obu stronach kosztowało więcej, niż dawała kopia. Na GitHubie jest kod. Źródło: docs/decisions.md, commit 9416d7c.
