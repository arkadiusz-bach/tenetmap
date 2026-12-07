# PR i recenzje kodu z GitHuba przy zadaniu

`t-d3-pr` · **Done**

- Assignee: Claude MCP
- Created by: Claude
- Priority: high
- Labels: Etap D
- Accepted: Local reviewer, 2026-12-05 02:57
- Map elements: [PR i recenzje przy elemencie](../map.md#gh-pr), [Etap D · Kod i GitHub](../map.md#plan-d), [unit:f-srv-gh-sync](../map.md#unit:f-srv-gh-sync)

## Description

Zadanie pokazuje swoje pull requesty z repozytoriów projektu: stan (otwarty, szkic, scalony, zamknięty), commity, wynik CI i recenzje. Aplikacja tylko czyta GitHuba (odpytywanie co minutę, bez webhooków, bo działa lokalnie) i niczego tam nie zapisuje. PR łączy się z zadaniem przez adres w wyniku, ręczne podpięcie albo ID zadania w tytule, gałęzi lub opisie PR. Token tylko do odczytu właściciel wpisuje w ustawieniach projektu; publiczne repozytorium działa bez tokenu. GitHub nie zmienia stanu zadania: wynik nadal przyjmuje człowiek.

## Acceptance criterion

Podpinam istniejący PR do zadania (ręcznie i przez ID zadania w tytule PR) i w ciągu dwóch minut widzę w zadaniu jego stan, commity, wynik CI i recenzje. Prośba o poprawki, nowy commit po recenzji i scalenie pojawiają się bez odświeżania strony. Aplikacja nie wysyła do GitHuba żadnego żądania innego niż GET, a token nie wraca przez API ani nie trafia do logów. Scalenie PR nie zmienia stanu zadania.

## Result

Zadanie pokazuje swoje pull requesty z GitHuba: stan (otwarty, szkic, scalony, zamknięty), wynik CI z listą checków, które nie przeszły albo jeszcze trwają, recenzje (ostatni werdykt każdego recenzenta) i commity. Karta na tablicy ma mały znaczek z numerem PR i kropką stanu CI. Wdrożone w żywej aplikacji (schemat bazy 5, kopia zapasowa ‹katalog kopii zapasowych›/2026-12-05_0349 sprzed migracji).

Jak PR trafia do zadania: ID zadania w tytule albo nazwie gałęzi, linia „Task: ID” w opisie, najnowszy commit równy commitowi wyniku, albo ręczne podpięcie (właściciel w oknie zadania, agent narzędziem link_pull_request, wykonawca przez code.pull_request wyniku). W publicznym repozytorium automatyczne sposoby działają tylko dla PR-ów osób z prawem zapisu, bo tam każdy może otworzyć PR o dowolnym tytule.

Kryteria odbioru:
- Podpięcie ręczne i przez ID w tytule: działa, podpięcie wymusza odczyt od razu, więc stan widać po kilku sekundach.
- Prośba o poprawki, nowy commit i scalenie pojawiają się bez odświeżania strony.
- Tylko GET: klient GitHuba nie umie wysłać nic innego, a testowa atrapa GitHuba odrzuca i zapisuje każde inne żądanie.
- Token nie wraca przez API ani nie trafia do logów; przy wymianie, usunięciu i usunięciu projektu jest nadpisywany w pliku bazy.
- Scalenie PR nie zmienia stanu zadania.

Odstępstwo od kryterium „w ciągu dwóch minut”: tak jest z tokenem tylko do odczytu (odczyt co minutę). Bez tokenu aplikacja czyta publiczne repozytoria co 5 minut i trzyma się 40 zapytań na godzinę, więc późniejsze zmiany widać wolniej, a przy kilku otwartych PR-ach odczyt potrafi czekać na limit (interfejs to wtedy mówi).

Czego nie sprawdziłem: pełnego przebiegu w żywej aplikacji na prawdziwym repozytorium, bo projekt nie ma jeszcze repozytorium na liście w ustawieniach (to czynność właściciela), oraz tokenu na prawdziwym GitHubie. Zachowanie tokenu fine-grained w prywatnym repozytorium (brak dostępu do check runs, więc CI z przebiegów GitHub Actions) jest zrobione według dokumentacji GitHuba i sprawdzone tylko na atrapie.

Zostaje na później (docs/roadmap.md): wpisy w historii zadania (PR podpięty, scalony, prośba o poprawki), te same nowości w skrzynce agenta (get_inbox), GitHub App z webhookami dla trybu zespołowego.

## Changes in code

- commit 0efcac8 Show the pull requests of a task with their CI and reviews, read from GitHub

Nowy moduł github_pulls.py: pracownik w tle czyta pull requesty repozytoriów z ustawień projektu (lista, recenzje, commity, check runs, statusy commitów; tylko GET, żądania warunkowe z ETag), trzyma kopię w trzech nowych tabelach (schemat 5 z migracją i fiksturą) i dokleja je do /api/state oraz do get_task (pull_requests). Pole zadania pulls (edycja, historia, propozycje zmian), narzędzie MCP link_pull_request, GET/POST /api/github dla ustawień (token, odczyt teraz). Interfejs: sekcja PR w oknie zadania, znaczek na karcie tablicy, sekcja w ustawieniach projektu. Dokumentacja w obu językach.

Testy: python3 -m unittest discover -s tests: 220 testów, wszystkie przechodzą (33 nowe w tests/test_github_pulls.py na atrapie tests/github_fake.py, plus migracja i tłumaczenia). node --test tests/*.test.mjs w buildzie Dockera: 114 testów, wszystkie przechodzą (9 nowych w tests/pulls.test.mjs). Przejście w przeglądarce na podglądzie z atrapą GitHuba (PL i EN, tryb ciemny, telefon). Odczyt prawdziwego API bez tokenu: lista PR, CI, recenzje i commity publicznych repozytoriów oraz lista PR repozytorium projektu z kontenera żywej aplikacji.

## Log

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-c613846a1948`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> **Proponowane kryterium odbioru:**
>
> Podpinam istniejący PR i widzę stan, recenzje, prośbę o poprawki, późniejszą rewizję i scalenie. Dwie identyczne dostawy webhooka dają jedno zdarzenie, spóźniona nie cofa stanu.

**2026-12-05 01:21 · Claude Recenzent** · proposed a change

> Recenzja: brak sprawdzalnego kryterium odbioru. Źródła: git log, docs/roadmap.md, ustalenia z rozmów. Zastępuje wcześniejszy komentarz z tą propozycją.

**2026-12-05 01:25 · Local reviewer** · edited criteria

**2026-12-05 01:25 · Local reviewer** · accepted a proposed change

**2026-12-05 01:43 · Claude MCP** · claimed the task

**2026-12-05 01:43 · Claude MCP** · proposed a change

> Decyzja właściciela z 2026-12-05: zadań nie kopiujemy do GitHub Issues, integracja idzie przez PR i code review. Webhooki i GitHub App odpadają, bo aplikacja działa lokalnie i nie ma publicznego adresu; zostaje odczyt przez API. Stare kryterium mówi o dostawach webhooka, których nie będzie.

**2026-12-05 01:45 · Local reviewer** · edited label, description, criteria, priority

**2026-12-05 01:45 · Local reviewer** · accepted a proposed change

**2026-12-05 02:48 · Claude MCP** · progress · `c-35e97df58470`

> Gdzie skończyłem: integracja z pull requestami jest zacommitowana lokalnie na main jako 0efcac8 (niewypchnięta). Aplikacja czyta PR-y repozytoriów z ustawień projektu (tylko GET) i pokazuje je przy zadaniach: stan, wynik CI, recenzje i commity, a na karcie tablicy mały znaczek. PR trafia do zadania po ID w tytule albo nazwie gałęzi, po linii „Task: ID” w opisie, po commicie wyniku albo po ręcznym podpięciu (pole pulls, narzędzie MCP link_pull_request, code.pull_request wyniku). Testy: 220 testów serwera i 114 testów interfejsu przechodzi; odczyt sprawdzony też na prawdziwym API GitHuba bez tokenu.
>
> Co dalej w tym zadaniu: kopia zapasowa, wdrożenie (schemat bazy 5) i sprawdzenie w żywej aplikacji, potem wynik do odbioru.
>
> Co zostaje na później (opisane w docs/roadmap.md): wpisy w historii zadania (PR podpięty, scalony, prośba o poprawki), te same nowości w skrzynce agenta, a dla trybu zespołowego GitHub App z webhookami zamiast odpytywania.
>
> Czeka na właściciela: dopisanie repozytorium w ustawieniach projektu (wtedy PR-y zaczną się pokazywać) i ewentualnie token tylko do odczytu dla prywatnych repozytoriów.

**2026-12-05 02:50 · Claude MCP** · submitted a result

> Zadanie pokazuje swoje pull requesty z GitHuba: stan (otwarty, szkic, scalony, zamknięty), wynik CI z listą checków, które nie przeszły albo jeszcze trwają, recenzje (ostatni werdykt każdego recenzenta) i commity. Karta na tablicy ma mały znaczek z numerem PR i kropką stanu CI. Wdrożone w żywej aplikacji (schemat bazy 5, kopia zapasowa ‹katalog kopii zapasowych›/2026-12-05_0349 sprzed migracji).
>
> Jak PR trafia do zadania: ID zadania w tytule albo nazwie gałęzi, linia „Task: ID” w opisie, najnowszy commit równy commitowi wyniku, albo ręczne podpięcie (właściciel w oknie zadania, agent narzędziem link_pull_request, wykonawca przez code.pull_request wyniku). W publicznym repozytorium automatyczne sposoby działają tylko dla PR-ów osób z prawem zapisu, bo tam każdy może otworzyć PR o dowolnym tytule.
>
> Kryteria odbioru:
> - Podpięcie ręczne i przez ID w tytule: działa, podpięcie wymusza odczyt od razu, więc stan widać po kilku sekundach.
> - Prośba o poprawki, nowy commit i scalenie pojawiają się bez odświeżania strony.
> - Tylko GET: klient GitHuba nie umie wysłać nic innego, a testowa atrapa GitHuba odrzuca i zapisuje każde inne żądanie.
> - Token nie wraca przez API ani nie trafia do logów; przy wymianie, usunięciu i usunięciu projektu jest nadpisywany w pliku bazy.
> - Scalenie PR nie zmienia stanu zadania.
>
> Odstępstwo od kryterium „w ciągu dwóch minut”: tak jest z tokenem tylko do odczytu (odczyt co minutę). Bez tokenu aplikacja czyta publiczne repozytoria co 5 minut i trzyma się 40 zapytań na godzinę, więc późniejsze zmiany widać wolniej, a przy kilku otwartych PR-ach odczyt potrafi czekać na limit (interfejs to wtedy mówi).
>
> Czego nie sprawdziłem: pełnego przebiegu w żywej aplikacji na prawdziwym repozytorium, bo projekt nie ma jeszcze repozytorium na liście w ustawieniach (to czynność właściciela), oraz tokenu na prawdziwym GitHubie. Zachowanie tokenu fine-grained w prywatnym repozytorium (brak dostępu do check runs, więc CI z przebiegów GitHub Actions) jest zrobione według dokumentacji GitHuba i sprawdzone tylko na atrapie.
>
> Zostaje na później (docs/roadmap.md): wpisy w historii zadania (PR podpięty, scalony, prośba o poprawki), te same nowości w skrzynce agenta (get_inbox), GitHub App z webhookami dla trybu zespołowego.

**2026-12-05 02:57 · Local reviewer** · accepted the result
