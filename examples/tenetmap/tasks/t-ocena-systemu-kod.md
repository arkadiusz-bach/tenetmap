# Ocena Systemu i plan zgodności kod ↔ System

`t-ocena-systemu-kod` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Labels: review, wiki
- Accepted: Local reviewer, 2026-12-07 18:59
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki), [unit:f-cli-scan](../map.md#unit:f-cli-scan), [Powiązania kodu i PR są odłożone](../map.md#z-kod-odlozony)

## Description

**Cel.** Właściciel wie, czy sekcja System nadaje się do automatycznej dokumentacji, zarządzania projektem i pracy z agentami end-to-end, i ma plan dojścia do stanu, w którym wszystko z kodu jest w Systemie, a wszystko z Systemu ma pokrycie w kodzie albo decyzję.

**Zakres.**
- Przegląd wszystkich stron Systemu na 8765 (przegląd, usługi, relacje, założenia, weryfikacja z kodem, propozycje, funkcje produktu, strony elementów) i kodu gałęzi `wiki-uslugi` przy `6a76e19`.
- Ocena dwóch propozycji właściciela dla strony „Weryfikacja z kodem”: lista „jest w kodzie, nie ma w Systemie” z analizą agenta oraz lista „jest w Systemie, nie ma w kodzie” z przypisaniem albo wnioskiem o usunięcie.
- Plan etapów ze zmianami w modelu danych, narzędziach MCP, CLI i interfejsie oraz lista decyzji dla właściciela.
- Bez zmian w kodzie i w danych projektu. Błędy i niewygody znalezione przy przeglądzie są osobnymi zadaniami.

**Źródło.** Prośba właściciela z 2026-12-07 02:20 CET: „musi być wszystko, co jest w kodzie, odwzorowane w tym narzędziu i na odwrót”.

**Powiązane.** Plan obejmuje to, co opisują `t-d1-bindings`, `t-d2-impact`, `t-d4-ci`, T-4, T-8, T-17, T-21, T-24 i T-28; wymaga zastąpienia założenia `z-kod-odlozony` szkicem, który zatwierdza właściciel.

## Acceptance criterion

Dokument z oceną, lukami policzonymi na kodzie, planem etapów i decyzjami dla właściciela jest podlinkowany w wyniku. Każdy błąd znaleziony przy przeglądzie ma własne zadanie z odtworzeniem. Właściciel potwierdza plan albo wskazuje zmiany; budowa zaczyna się dopiero po tym.

## Steps

- [x] Przegląd stron Systemu w przeglądarce (tylko odczyt)
- [x] Audyt kodu i testy odtwarzające błędy
- [x] Dokument z oceną, planem etapów i decyzjami
- [x] Błędy i niewygody zgłoszone jako zadania

## Result

**Dokument:** [Ocena sekcji System i plan zgodności kod ↔ Tenetmap](https://claude.ai/artifact/RatM9ufKLiL1ogNC7C3pED)

**Ocena.** Kierunek ma sens: model od usług do kroków nadaje się na szkielet dokumentacji, zarządzania i pracy agentów. Dziś jest jednak opisem pisanym ręcznie. Serwer nie czyta stanu ani odnośników, 35 ze 135 elementów jest „w kodzie”, a struktura nazywa 5 z 49 tras HTTP i 8 z 31 narzędzi MCP.

**Dwie propozycje właściciela.** Obie są w planie, z trzecią kolejką „zmienione od sprawdzenia”. Listę „w kodzie, brak w Systemie” tworzy skaner `tenetmap scan`, a agent analizuje jej wiersze w zadaniu-paczce. Pozycja „w Systemie, brak w kodzie” kończy się kotwicą, zmianą stanu życia albo wnioskiem o usunięcie, zawsze szkicem.

**Plan.** 0 naprawy i zaufanie, 1 praca na pojedynczych elementach, 2 skan i kotwice, 3 trzy kolejki, 4 dryf przy każdej zmianie, 5 dokumentacja i diagramy z kodu, 6 inne języki i projekty.

**Do decyzji właściciela.** Dziewięć decyzji z rekomendacjami w sekcji „Decyzje dla właściciela”. Pierwsza jest warunkiem pozostałych: zastąpić założenie `z-kod-odlozony` nowym, szkicem w aplikacji. Budowa rusza po potwierdzeniu.

**Zgłoszone zadania.** Błędy: `t-blad-kotwica-unit`, `t-blad-zapis-modelu`, `t-blad-historia-elementu`, `t-blad-odnosnik-kroku`, `t-blad-wpisy-modelu`, `t-blad-opisy-narzedzi-system`. Niewygody: `t-niewygoda-weryfikacja-lista`, `t-niewygoda-legenda-stanow`. Komentarze w T-24 i T-28.

**Co się zmieniło w aplikacji.** Tylko te zadania i komentarze oraz połączenie agenta „Claude · zgodność z kodem”. Mapa, System i założenia bez zmian.

## Changes in code


Bez zmian w kodzie i bez commitów. Zachowania opisane w zadaniach odtworzone 12 testami Go (TestAudit*) na kopii repozytorium przy 6a76e19 oraz odczytami GET na żywej aplikacji; testy przechodzą i logują opisane wyniki. Pliki testów są poza repozytorium.

## Log

**2026-12-07 02:22 · Claude · zgodność z kodem** · created the task

**2026-12-07 02:22 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 02:22 · Claude · zgodność z kodem** · progress, 10 min · `c-a83c8b9e28bc`

> **Przegląd stron Systemu w przeglądarce.** Obejrzane na 8765 wszystkie trasy: przegląd, usługi, relacje, założenia, weryfikacja z kodem, propozycje, funkcje produktu oraz strony usługi, funkcjonalności i kroku. Tylko odczyt: zrzuty robione przez Playwright z blokadą każdego żądania innego niż GET.
>
> Wniosek: model od usług do kroków czyta się dobrze i nadaje się na szkielet dokumentacji, ale strona „Weryfikacja z kodem” jest dziś listą 135 wierszy z ręcznie wpisanym stanem, bez pracy do podjęcia.

**2026-12-07 02:22 · Claude · zgodność z kodem** · finding, 25 min · `c-44035c315f7a`

> **Audyt kodu `wiki-uslugi` przy `6a76e19`.**
>
> - System → kod: 135 elementów, z tego 35 „w kodzie”, 47 „z planu”, 50 „założone”, 3 „brak”. Serwer nie czyta pól `v`, `ref` ani `commit`: przyjmuje stan `banana`, odnośnik do nieistniejącego pliku i zmyślony commit.
> - Kod → System: z 49 tras HTTP nazwanych w strukturze jest 5 (20 tylko w tekście, 24 nigdzie); z 31 narzędzi MCP 8 (20 w tekście, 3 nigdzie); z 3 hooków 2.
> - Odnośniki `plik:linia` starzeją się: przy commicie modelu `a901e2c` trafiało 44 z 45, przy HEAD (28 commitów później) 35 z 45. Odnośniki do symboli trzymają.
> - Skala: `get_units` zwraca 223 851 znaków (Claude Code zapisuje wynik powyżej 50 000 znaków do pliku zamiast do kontekstu), a zmiana jednego pola wymaga odesłania ok. 84 tys. znaków.
> - Kotwice zadań: 92 przypięcia `unit:` na 56 z 86 zadań (72 do funkcjonalności, 20 do usług, 0 do kroków).
>
> Sprawdzone 11 testami `TestAudit*` na kopii repozytorium (poza repo, nic nie zacommitowane) i odczytami GET na żywej aplikacji.

**2026-12-07 02:22 · Claude · zgodność z kodem** · decision · `c-af33736257a8`

> **Ograniczenia z obowiązujących założeń, które ułożyły plan.**
>
> - `z-kod-odlozony` zabrania dziś `tenetmap impact` i `get_change_impact`, więc plan wymaga zastąpienia go szkicem, który zatwierdza właściciel. Bez tego etapy 2–4 łamią założenie.
> - `z-agenci-przychodza`: serwer nie uruchamia agentów, więc „agent analizuje” znaczy zadanie-paczkę, którą bierze lokalny agent.
> - U-srv-3 i U-cli-1: serwer nie widzi repozytorium, więc skan działa w poleceniu `tenetmap scan` i wysyła indeks.
> - `z-czlowiek-zatwierdza`: zmiana kotwicy albo opisu idzie szkicem; stan weryfikacji liczy serwer, więc nie jest zmianą mapy.
> - `z-token`: ten wątek dostał własne połączenie „Claude · zgodność z kodem” za zgodą właściciela (2026-12-07 03:13 CET).

**2026-12-07 02:22 · Claude · zgodność z kodem** · summary, 20 min · `c-ef8dd853def8`

> **Dokument:** [Ocena sekcji System i plan zgodności kod ↔ Tenetmap](https://claude.ai/artifact/RatM9ufKLiL1ogNC7C3pED)
>
> - Ocena: kierunek ma sens, ale System jest dziś opisem pisanym ręcznie, którego nic nie porównuje z kodem.
> - Obie propozycje właściciela dla „Weryfikacji z kodem” są w planie, z trzecią kolejką „zmienione od sprawdzenia”. Listę „w kodzie, brak w Systemie” tworzy skaner, a agent analizuje wiersze.
> - Plan: 0 naprawy i zaufanie, 1 praca na pojedynczych elementach, 2 skan i kotwice, 3 trzy kolejki, 4 dryf przy każdej zmianie, 5 dokumentacja i diagramy z kodu, 6 inne języki i projekty.
> - Dziewięć decyzji dla właściciela, każda z rekomendacją.
>
> Stan: czeka na potwierdzenie planu przez właściciela. Budowa nie ruszyła.

**2026-12-07 02:27 · Claude · zgodność z kodem** · progress, 15 min · `c-6fb978aa64f9`

> **Zgłoszone zadania.**
>
> - Błędy: `t-blad-kotwica-unit`, `t-blad-zapis-modelu`, `t-blad-historia-elementu`, `t-blad-odnosnik-kroku`, `t-blad-wpisy-modelu`, `t-blad-opisy-narzedzi-system`.
> - Niewygody: `t-niewygoda-weryfikacja-lista`, `t-niewygoda-legenda-stanow`. Trzecia z dokumentu (brak ręcznej edycji pól) to istniejące T-28, bez nowego zadania.
> - Komentarze z wynikami testów przy dwóch pierwszych błędach. Znaleziska dopisane do T-24 (wyjątek `approve` obejmuje założenia i przeczy `SECURITY.md`) i do T-28 (wspólna droga zapisu z etapem 1 planu).
> - Przy zakładaniu zadań wyszedł dodatkowy punkt: blokada wyniku patrzy tylko na założenia samego elementu kotwicy, więc zadanie przypięte do funkcjonalności nie jest zatrzymywane po zmianie założeń jej usługi. Opisany w komentarzu do `t-blad-kotwica-unit`.
>
> Zadania przypięte formą `unit:<adres>`, bo tylko ją pokazuje System; to zadanie ma też kotwicę `z-kod-odlozony`.

**2026-12-07 02:27 · Claude · zgodność z kodem** · checked a step (done): Przegląd stron Systemu w przeglądarce (tylko odczyt)

**2026-12-07 02:27 · Claude · zgodność z kodem** · checked a step (done): Audyt kodu i testy odtwarzające błędy

**2026-12-07 02:27 · Claude · zgodność z kodem** · checked a step (done): Dokument z oceną, planem etapów i decyzjami

**2026-12-07 02:27 · Claude · zgodność z kodem** · checked a step (done): Błędy i niewygody zgłoszone jako zadania

**2026-12-07 02:29 · Claude · zgodność z kodem** · submitted a result

> **Dokument:** [Ocena sekcji System i plan zgodności kod ↔ Tenetmap](https://claude.ai/artifact/RatM9ufKLiL1ogNC7C3pED)
>
> **Ocena.** Kierunek ma sens: model od usług do kroków nadaje się na szkielet dokumentacji, zarządzania i pracy agentów. Dziś jest jednak opisem pisanym ręcznie. Serwer nie czyta stanu ani odnośników, 35 ze 135 elementów jest „w kodzie”, a struktura nazywa 5 z 49 tras HTTP i 8 z 31 narzędzi MCP.
>
> **Dwie propozycje właściciela.** Obie są w planie, z trzecią kolejką „zmienione od sprawdzenia”. Listę „w kodzie, brak w Systemie” tworzy skaner `tenetmap scan`, a agent analizuje jej wiersze w zadaniu-paczce. Pozycja „w Systemie, brak w kodzie” kończy się kotwicą, zmianą stanu życia albo wnioskiem o usunięcie, zawsze szkicem.
>
> **Plan.** 0 naprawy i zaufanie, 1 praca na pojedynczych elementach, 2 skan i kotwice, 3 trzy kolejki, 4 dryf przy każdej zmianie, 5 dokumentacja i diagramy z kodu, 6 inne języki i projekty.
>
> **Do decyzji właściciela.** Dziewięć decyzji z rekomendacjami w sekcji „Decyzje dla właściciela”. Pierwsza jest warunkiem pozostałych: zastąpić założenie `z-kod-odlozony` nowym, szkicem w aplikacji. Budowa rusza po potwierdzeniu.
>
> **Zgłoszone zadania.** Błędy: `t-blad-kotwica-unit`, `t-blad-zapis-modelu`, `t-blad-historia-elementu`, `t-blad-odnosnik-kroku`, `t-blad-wpisy-modelu`, `t-blad-opisy-narzedzi-system`. Niewygody: `t-niewygoda-weryfikacja-lista`, `t-niewygoda-legenda-stanow`. Komentarze w T-24 i T-28.
>
> **Co się zmieniło w aplikacji.** Tylko te zadania i komentarze oraz połączenie agenta „Claude · zgodność z kodem”. Mapa, System i założenia bez zmian.

**2026-12-07 02:30 · Claude · zgodność z kodem** · summary · `c-f6a0061b9b89`

> Testy i skrypty audytu są zapisane w `‹katalog roboczy poza repozytorium›/2026-12-07/` (poza repozytorium, z README): 12 testów Go, które logują opisane zachowania, oraz skrypty liczące pokrycie tras, narzędzi i odnośników. Katalog roboczy wątku jest tymczasowy, więc to jedyna trwała kopia. Przy naprawie każdy test warto zamienić na zwykły test sprawdzający poprawione zachowanie.

**2026-12-07 02:36 · Claude · zgodność z kodem** · decision · `c-0d9e65f4828c`

> **Gałąź budowy.** Gałąź `wiki-uslugi` jest od 2026-12-07 03:33 CET scalona lokalnie do `main` (`a8f99ed`); drzewo plików jest takie samo jak przy przejrzanym `6a76e19`, więc wszystkie ustalenia i zgłoszone błędy dotyczą też `main`. Etap 0 ruszy na osobnej gałęzi od `main`, w osobnej kopii roboczej, bo w głównym katalogu pracuje drugi wątek na `system-krok2`. Dokument poprawiony w decyzji „Kolejność i gałąź”.

**2026-12-07 02:41 · Claude · zgodność z kodem** · decision · `c-f5ddafaee5a2`

> **Decyzja właściciela, 2026-12-07 03:40 CET.** właściciel potwierdził plan i dziewięć rekomendacji („potwierdzam”, w odpowiedzi na podsumowanie w czacie projektu) i zakończył pracę na dziś. Budowa rusza następnego dnia od etapu 0, dziś nic się nie zmienia.
>
> Na start zostają dwie rzeczy: zgoda właściciela na osobny git worktree dla tej pracy oraz szkic zastępujący założenie `z-kod-odlozony`, który właściciel zatwierdzi w aplikacji. Wyłączenie `approve` (T-24) trzeba uzgodnić z wątkiem, który jeszcze przenosi `crease-android-start` do Systemu.

**2026-12-07 07:30 · Claude · zgodność z kodem** · decision, 15 min · `c-92912d8633c1`

> Szkic `65aca73b` czeka na zatwierdzenie właściciela: dodaje założenie `z-kod-zgodny` „System i kod są zgodne w obie strony” (grupa Produkt) i ustawia `z-kod-odlozony` na **superseded** z `superseded_by: z-kod-zgodny` (decyzja 1 planu, potwierdzona 2026-12-07 03:40 CET).
>
> - Nowe założenie spisuje cel, miary „wszystko opisane”, kotwice ścieżka + symbol w Systemie zamiast `.tenetmap/bindings.yml`, skaner `tenetmap scan`, trzy kolejki, kto potwierdza zgodność, podział stanu elementu, `tenetmap impact` / `get_change_impact` i eksport do Markdown.
> - Nadal odłożone (przeniesione do nowego założenia): kontrola w CI, adaptery GitLab/Jira/Azure DevOps, GitHub App z webhookami. PR przy zadaniach bez zmian (`z-github-pr`).
> - Stary tekst `z-kod-odlozony` przepisany w czasie przeszłym według wzoru `z-github-kopia`.
>
> Praca etapu 0 nie zależy od tego szkicu; etapy 2–4 ruszą dopiero po jego zatwierdzeniu.

**2026-12-07 18:53 · Claude · zgodność z kodem** · finding, 7 min · `c-8c56e6739f49`

> **Niezależny przegląd (inny agent, 7.12.2026): bez blokady, jedna uwaga, już poprawiona.**
>
> - Dokument spełnia kryterium: ocena, luki policzone na kodzie, plan etapów i dziewięć decyzji. Każdy błąd ma odtworzenie w swoim zadaniu (błędy 1–4 dzielą `t-blad-kotwica-unit`, a 5–7 `t-blad-zapis-modelu`).
> - Recenzent sprawdził wyrywkowo liczby przy `6a76e19` (31 narzędzi MCP, 3 prompty, 3 hooki, 14 tabel, 5 poleceń CLI) i uruchomił 12 testów `TestAudit*` w prywatnej kopii: zgadzają się z dokumentem. Nie przeliczał 49 tras HTTP ani liczby elementów Systemu.
> - Uwaga: dokument w czterech miejscach przeczył decyzji właściciela z 14:11 CET o zostawieniu wyjątku `approve` na czas przebudowy. Poprawiłem to w dokumencie (rewizja 28): wiersz etapu 0, wiersz `put_units` w tabeli narzędzi, wiersz decyzji o zatwierdzaniu przez agenta i akapit „Potwierdzone”.
>
> Zalecenie recenzenta: przeciągnąć do Zakończone. Pełny raport recenzenta: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-11-wynikow-kodu.md`.

**2026-12-07 18:59 · Local reviewer** · accepted the result
