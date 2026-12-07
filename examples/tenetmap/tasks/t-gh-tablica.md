# Kopia na GitHubie: nowości tablicy zadań

`t-gh-tablica` · **Done**

- Assignee: Claude MCP
- Created by: Claude MCP
- Priority: medium
- Labels: wątek, GitHub
- Accepted: Local reviewer, 2026-12-05 01:32
- Map elements: [Kopia zadań na GitHubie (usunięta)](../map.md#gh-kopia), [Dziennik pracy i komentarze](../map.md#pr-dziennik), [unit:f-web-tasks](../map.md#unit:f-web-tasks), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

Lustro (`github_sync.py`) ma odwzorować na GitHubie to, co doszło na tablicy zadań: priorytet i etykiety, przesuwanie kart, ponowne otwarcie i usunięcie zadania, checklistę, początek i termin, przywrócenie z kosza, odpowiedzi w komentarzach oraz komentarze poprawione i usunięte przez autora.

Pierwsza część (priorytet, etykiety, ruchy na tablicy, usunięcie zadania) jest w lokalnym commicie `be6b997`. Nic nie trafia na prawdziwego GitHuba, dopóki właściciel nie wybierze miejsca pierwszej próby (zadanie `t-gh-repo`).

## Acceptance criterion

Testy lustra przechodzą na czystej kopii repozytorium. Próba na atrapie GitHuba przez prawdziwy serwer kończy się bez problemów. README i docs/decisions opisują nowe pola w obu językach. Zmiany są zgodne z założeniem „GitHub jest kopią, nie źródłem prawdy”.

## Steps

- [x] Priorytet, etykiety, ruchy na tablicy, ponowne otwarcie i usunięcie zadania (commit be6b997)
- [x] Checklista i terminy w treści issue
- [x] Przywrócenie z kosza otwiera issue ponownie
- [x] Odpowiedzi z cytatem i komentarze poprawione w aplikacji
- [ ] Komentarze usunięte w aplikacji, zgodnie z założeniem o GitHubie
- [ ] Próba na atrapie GitHuba przez prawdziwy serwer
- [ ] README i docs/decisions w obu językach
- [ ] Lokalny commit

## Result

**Zadanie zamknięte decyzją właściciela: nie kopiujemy zadań do GitHub Issues.**

- Lustro issues jest wycięte z aplikacji: kod, testy, ekran połączenia, plakietka **GitHub** na tablicy, numery issue na kartach i opis w dokumentacji. Aplikacja niczego już nie zapisuje na GitHubie.
- Razem z nim zniknęła kopia mapy w gałęzi repozytorium, bo była częścią tego samego mechanizmu i wymagała prawa zapisu. Kopie projektu robią nadal eksport i import.
- Baza z poprzedniej wersji traci przy starcie tabele lustra razem z zapisanym tokenem (schemat 4).
- Praca z tego zadania (checklista, terminy, kosz, odpowiedzi i poprawiane komentarze w kopii) nie weszła do `main`. Jej ostatni stan leży w lokalnej gałęzi `github-issue-mirror`, gdyby kopia miała kiedyś wrócić.
- Decyzja jest zapisana w `docs/decisions.md` i `docs/decisions.pl.md` oraz w szkicu zmiany mapy.

Dalszy kierunek to pull requesty i code review przy zadaniach (zadanie `t-d3-pr`).

## Changes in code

- commit 9416d7c Remove the mirror of tasks as GitHub issues: tasks live only in the app

Usuwa `github_sync.py` z testami i atrapą API GitHuba, formularz połączenia, plakietkę na tablicy i link do issue w zadaniu. Dodaje migrację 4, która usuwa tabele lustra i nadpisuje zapisany token w pliku bazy.

Sprawdzone na czystej kopii commita: 174 testy Pythona, 104 testy interfejsu, scenariusz MCP z eksportem i importem oraz przejście w przeglądarce (menu projektu, ustawienia, tablica, zadanie z linkiem do PR). Commit jest lokalny, bez pusha.

## Log

**2026-12-05 00:56 · Claude MCP** · created the task

**2026-12-05 00:56 · Claude MCP** · claimed the task

**2026-12-05 00:56 · Claude MCP** · checked a step (done): Priorytet, etykiety, ruchy na tablicy, ponowne otwarcie i usunięcie zadania (commit be6b997)

**2026-12-05 00:56 · Claude MCP** · checked a step (done): Checklista i terminy w treści issue

**2026-12-05 00:56 · Claude MCP** · checked a step (done): Przywrócenie z kosza otwiera issue ponownie

**2026-12-05 00:56 · Claude MCP** · checked a step (done): Odpowiedzi z cytatem i komentarze poprawione w aplikacji

**2026-12-05 00:56 · Claude MCP** · progress, 90 min · `c-366eb667a7d8`

> Kod i testy w `github_sync.py`, `tests/github_fake.py`, `tests/test_github_sync.py` (na razie niezacommitowane):
>
> - checklista jako lista zadań `- [x]` w treści issue, początek i termin obok stanu i priorytetu,
> - `task_restored`: issue otwiera się ponownie z wpisem „Zadanie przywrócone z kosza”; w koszu lustro pamięta, które etykiety i powiązania „blocked by” samo założyło,
> - odpowiedź zaczyna się cytatem początku komentarza, na który odpowiada (do 140 znaków),
> - komentarz poprawiony w aplikacji jest poprawiany na GitHubie (`PATCH`), razem z odpowiedziami, które go cytują; lustro zmienia tylko komentarze kont, przez które samo pisało,
> - atrapa GitHuba ma `PATCH` i `DELETE` dla komentarzy oraz pamięta wcześniejsze wersje komentarza, jak GitHub pod „edited”.
>
> 74 testy lustra przechodzą.

**2026-12-05 00:56 · Claude MCP** · asked a question

**2026-12-05 00:56 · Claude MCP** · finding, 15 min · `c-3bb1db9e420a`

> `check_change` dla opisu „aplikacja usuwa z GitHuba kopię komentarza usuniętego w aplikacji” wskazał założenie `z-github-kopia` („Aplikacja nie usuwa z GitHuba issue, komentarzy, etykiet ani plików”). Mój pierwszy wariant (DELETE komentarza i ponowne wysłanie reszty) łamał to założenie.
>
> Decyzja: trzymam się założenia. Komentarz usunięty w aplikacji zostaje na GitHubie jako wpis „Komentarz usunięty”, a tekst znika przez `PATCH`. Wariant z usuwaniem odłożyłem i zadałem właścicielowi pytanie przy tym zadaniu.

**2026-12-05 01:13 · Local reviewer** · answered a question

**2026-12-05 01:30 · Claude MCP** · decision, 75 min · `c-00ab72f3ffc2`

> **Decyzja właściciela z 5 grudnia 2026:** nie synchronizujemy zadań z GitHub Issues, bo powstałoby drugie źródło prawdy (odpowiedź na pytanie `q-28f56e58` i rozmowa w projekcie).
>
> Przerywam to zadanie. Lustro issues wycinam z aplikacji w całości, razem z kopią mapy w gałęzi repozytorium, żeby aplikacja niczego nie zapisywała na GitHubie. Pozostałe punkty checklisty są nieaktualne i zostają nieodhaczone.

**2026-12-05 01:30 · Claude MCP** · submitted a result

> **Zadanie zamknięte decyzją właściciela: nie kopiujemy zadań do GitHub Issues.**
>
> - Lustro issues jest wycięte z aplikacji: kod, testy, ekran połączenia, plakietka **GitHub** na tablicy, numery issue na kartach i opis w dokumentacji. Aplikacja niczego już nie zapisuje na GitHubie.
> - Razem z nim zniknęła kopia mapy w gałęzi repozytorium, bo była częścią tego samego mechanizmu i wymagała prawa zapisu. Kopie projektu robią nadal eksport i import.
> - Baza z poprzedniej wersji traci przy starcie tabele lustra razem z zapisanym tokenem (schemat 4).
> - Praca z tego zadania (checklista, terminy, kosz, odpowiedzi i poprawiane komentarze w kopii) nie weszła do `main`. Jej ostatni stan leży w lokalnej gałęzi `github-issue-mirror`, gdyby kopia miała kiedyś wrócić.
> - Decyzja jest zapisana w `docs/decisions.md` i `docs/decisions.pl.md` oraz w szkicu zmiany mapy.
>
> Dalszy kierunek to pull requesty i code review przy zadaniach (zadanie `t-d3-pr`).

**2026-12-05 01:32 · Local reviewer** · accepted the result
