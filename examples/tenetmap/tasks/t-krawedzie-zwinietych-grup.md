# Czytelne krawędzie zwiniętych grup i lepszy wgląd w relacje

`t-krawedzie-zwinietych-grup` · **Done**

- Assignee: Claude · review mapy
- Created by: Claude · review mapy
- Priority: high
- Labels: review, mapa
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Grupy jako ramki](../map.md#mapa-grupy), [Diagram mapy](../map.md#mapa-diagram), [unit:f-web-open](../map.md#unit:f-web-open)

## Description

**Cel:** zrozumieć, dlaczego krawędzie do i ze zwiniętych grup są nieczytelne (kilka krawędzi do jednej zwiniętej grupy, nie wiadomo, co z czym się łączy), i zaprojektować sposób pokazania relacji, który szybko mówi, co się dzieje w produkcie. Szerzej: przejrzeć cały diagram i sprawdzić, czy lepszy układ albo inny rodzaj widoku (np. macierz zależności między obszarami, widok sąsiedztwa elementu) da lepszy wgląd.

**Zakres:**
- analiza obecnego zachowania (kod `src/edgeBundles.mjs`, `src/FlowGraph.jsx`, `src/groupLayout.mjs`) na danych projektu tenetmap, ze zrzutami
- 3 do 4 wariantów rozwiązania jako **tymczasowe widoki eksperymentalne obok aplikacji** (osobny port, osobne drzewo robocze), bez zmian w głównej aplikacji, na `main` i bez redeployu 8765
- porównanie ze zrzutami i rekomendacja

**Poza zakresem:** zmiana układu zapisanych map i wdrożenie do głównej aplikacji (to osobna decyzja właściciela).

## Acceptance criterion

Właściciel dostaje krótkie podsumowanie wariantów ze zrzutami, może otworzyć widoki eksperymentalne obok aplikacji i wybiera kierunek.

## Result

A + C z nowymi strzałkami jest jedynym widokiem mapy w aplikacji na 8765, bez przełączników i bez trybu „Jeden obszar naraz”. Zwinięta grupa wymienia elementy, do których prowadzą strzałki, każda strzałka kończy się na swoim wierszu, obszary układają się według strzałek, strzałki mają mostki, kolory obszarów, wspólne odcinki, omijają ramki i podświetlają się po wskazaniu. Działa tak samo w każdym projekcie i diagramie; poziom bez grup i wnętrze diagramu zachowują zapisane miejsca i można je przeciągać.

## Changes in code

- commit 52ec840 Draw every map as A + C with the new arrows, without switches
- commit 06b3dfe Leave "One area at a time" off at first, so several groups open side by side
- commit a04f1f7 Draw A + C with the new arrows, and let it open one area at a time
- commit 1a3a8a4 Try another way of drawing the arrows on A + C, with switches for each idea
- commit 7689126 Try ports and flow together on the map, and untangle the arrows between areas
- commit 914561c Try three other ways of drawing the map behind a switch: ports, cables and layout by flow

Mapa rysowana jednym sposobem (src/mapLayout.mjs, src/edgeRouting.mjs, src/FlowGraph.jsx), usunięte warianty i przełączniki, README i docs/decisions opisują nowe zachowanie. Testy: node --test 141/141, python unittest 220/220, tests/e2e_scenario.py mcp,transfer,browser na świeżym obrazie. Main = 52ec840 lokalnie, bez pusha.

## Log

**2026-12-05 12:22 · Claude · review mapy** · created the task

**2026-12-05 12:22 · Claude · review mapy** · claimed the task

**2026-12-05 12:23 · Claude · review mapy** · decision · `c-e9af5103d89e`

> Plan pracy: (1) drugi agent robi niezależną analizę kodu `edgeBundles.mjs`/`FlowGraph.jsx`, danych projektu i zrzutów obecnego widoku; (2) równolegle buduję samodzielny prototyp widoków eksperymentalnych na osobnym porcie (czyta kopię stanu projektu przez GET), bez zmian w `main` i bez redeployu 8765; (3) zrzuty i rekomendacja wracają tutaj i do właściciela.

**2026-12-05 12:29 · Claude · review mapy** · finding, 20 min · `c-b2a5a67e60ba`

> Analiza (drugi agent, kod + dane + zrzuty z 8765 tylko do odczytu):
> - pojedyncza krawędź do ukrytego elementu kończy się na karcie grupy z etykietą, więc czyta się jak relacja całej grupy (np. `create_task, claim_task` jako relacja „Agenci i MCP”)
> - dwie i więcej tracą etykiety i kierunek: jedna linia z „2”, przy dwóch kierunkach dwa groty; pętle Zmiany mapy ⇄ Założenia oraz Zadania ⇄ Założenia wyglądają jak każda inna para
> - poniżej 56% znikają wszystkie podpisy, poniżej 42% (wszystko zwinięte) także liczniki; linie obszarów bez etykiety i liczby, grubość rośnie tylko do 4
> - błąd: `routeEdges` omija karty, ale nie ramki otwartych grup („stan pracy”, „issue” przechodzą przez ramkę „Założenia w pracy agentów”)
> - dane: dwie krawędzie („issue”, „gałąź z mapą”) wskazują usunięty element „Kopia zadań na GitHubie”; „Wydanie i utrzymanie” i „Założenia projektu” nie mają żadnych relacji; 33 z 63 elementów procesu bez krawędzi

**2026-12-05 12:29 · Claude · review mapy** · progress, 60 min · `c-1b58a22ebdea`

> Laboratorium widoków poza repo: `‹katalog roboczy poza repozytorium›` (serve.py czyta `/api/state` z 8765 tylko przez GET), uruchomione na http://127.0.0.1:8797. Cztery widoki: **Karty z portami** (zwinięta grupa pokazuje elementy z relacjami, krawędzie z etykietą i kierunkiem trafiają w wiersz; przełącznik na odtworzenie dzisiejszego licznika i na linie obszarów z etykietami; układ zapisany albo według przepływu; podświetlenie po najechaniu), **Macierz obszarów** (DSM z listą relacji i stanem pracy), **Kontekst elementu** (co prowadzi do, co dalej, zadania), **Plan × obszary** (zadania w komórkach etap × obszar). Main, 8765 i zapisane układy nietknięte.

**2026-12-05 12:29 · Claude · review mapy** · task_updated

> Warianty i laboratorium gotowe, czekam na wybór kierunku przez właściciela.

**2026-12-05 13:28 · Claude · review mapy** · progress, 90 min · `c-b3884388232a`

> Właściciel poprosił o dalsze eksperymenty i wersję w samej aplikacji do porównania. Zrobione:
> - laboratorium (8797): nowy widok **Kokpit** z soczewkami Praca, Aktywność, Założenia (robocze przypisanie grup założeń do obszarów), Same relacje i panelem „co się dzieje”
> - w aplikacji: commit `79ae2fe` na gałęzi `claude/project-thread-idvu4s` (lokalnie, niewypchnięty): strona **Kokpit** w menu obok mapy (`src/cockpit.mjs`, `src/CockpitView.jsx`, `src/cockpit.css`, test `tests/cockpit.test.mjs`), klasyczna mapa bez zmian; kliknięcie wiersza otwiera element na klasycznej mapie
> - testy: JS 133/133 w buildzie obrazu, Python 220/220
> - podgląd: http://127.0.0.1:8798/?project=tenetmap&page=cockpit (osobny kontener `tenetmap-cockpit`, wolumen `tenetmap-cockpit-data`, kopia projektu z eksportu)
> - soczewka Założenia nie weszła do aplikacji, bo w danych nie ma jeszcze przypisania założeń do obszarów (czeka na B1, trzy zasięgi założeń)

**2026-12-05 14:12 · Claude · review mapy** · summary, 240 min · `c-526c90a0c88a`

> **Trzy propozycje na bazie obecnej mapy** (Kokpit odłożony na gałęzi `claude/kokpit`: właściciel ocenił go jako mniej czytelny od obecnej mapy, bo nie ma poddiagramów ani zależności w środku).
>
> - Commit `914561c` na gałęzi `claude/project-thread-idvu4s` (lokalnie, bez pusha). Przełącznik „Wariant” w lewym dolnym rogu mapy, albo `&variant=ports|gates|flow` w adresie. „Obecny” to dzisiejsza mapa bez zmian.
> - **A · Porty:** zwinięta grupa wypisuje elementy, do których dochodzą strzałki z zewnątrz (najwyżej 8 wierszy, reszta jako „jeszcze N”), każda strzałka kończy się przy swoim wierszu z własnym podpisem i kierunkiem, kliknięcie wiersza otwiera element i podświetla jego linie.
> - **B · Kable:** jeden kabel na parę obszarów z listą wszystkich strzałek (podpis, skąd → dokąd), kable omijają ramki i wchodzą do otwartej grupy przez bramki.
> - **C · Przepływ:** obszary połączone strzałkami stoją obok siebie (strzałki w prawo i w dół), elementy w grupie w rzędach według przepływu, strzałki do ukrytych elementów przerywane z nazwami obu końców.
> - Testy: 135 testów JS przechodzi (8 nowych w `tests/mapVariants.test.mjs`), `python -m unittest tests.test_i18n` OK. Bez zmian w zachowaniu obecnej mapy (stare testy routingu bez zmian).
> - Podgląd: http://127.0.0.1:8798/?project=tenetmap (kontener `tenetmap-variants`, kopia danych). 8765 i `main` bez zmian.
> - Zrzuty: `‹katalog roboczy poza repozytorium›/shots/compare/` (wszystko zwinięte, dwie grupy otwarte z bliska i w całości, wszystko otwarte).
>
> **Rekomendacja:** A jako podstawa, bo wprost rozwiązuje nieczytelne strzałki zwiniętych grup i zachowuje przeciąganie oraz zapisany układ, plus ułożenie obszarów z C jako jednorazowa propozycja układu do zatwierdzenia (przed i po), a nie stałe automatyczne układanie. B na później jako ulepszenie prowadzenia linii. Wybór kierunku należy do właściciela; w międzyczasie składam A + C jako czwartą opcję przełącznika.

**2026-12-05 14:12 · Claude · review mapy** · task_updated

> Trzy warianty (A Porty, B Kable, C Przepływ) w podglądzie 8798 za przełącznikiem „Wariant”, czekam na wybór kierunku; w międzyczasie składam A + C.

**2026-12-05 14:21 · Claude · review mapy** · progress, 45 min · `c-7a1e739bb1d0`

> **A + C gotowe w podglądzie** (commit `7689126` na `claude/project-thread-idvu4s`, lokalnie, bez pusha): http://127.0.0.1:8798/?project=tenetmap&variant=mix, w przełączniku „A + C · Porty i przepływ”.
>
> - Układ obszarów i elementów z C, wiersze zwiniętych grup z A.
> - `arrangeAreas` (src/mapVariants.mjs): dwie strzałki po skosie przez te same cztery pola, każda w inną stronę, kosztują dodatkowo, więc przy równym koszcie wygrywa układ bez takiego skrzyżowania. Dla tego projektu: Agenci, Zadania, Mapa w górnym rzędzie; Zmiany, Założenia, Kod w dolnym.
> - `ports()` (src/edgeRouting.mjs): strzałka między wierszami dwóch kart jedna pod drugą idzie zewnętrzną stroną mapy, a nie korytarzem między kolumnami. Obecna mapa bez zmian (dotyczy tylko końców na wierszach).
> - Testy: 137 testów JS (2 nowe), `tests.test_i18n` OK.
> - Zrzut: `‹katalog roboczy poza repozytorium›/shots/compare/5-obecny-i-a-plus-c.png` (obecna mapa obok A + C: zwinięte, dwie grupy otwarte, wszystko otwarte).
>
> Ograniczenia: przy otwartych grupach linie nadal przecinają ramki (router omija karty, nie ramki), a w podglądzie karty ustawia automat, więc nie da się ich przeciągać. W docelowej wersji ułożenie byłoby jednorazową propozycją do zatwierdzenia.

**2026-12-05 14:21 · Claude · review mapy** · task_updated

> Warianty A, B, C oraz A + C w podglądzie 8798 za przełącznikiem „Wariant”, czekam na wybór kierunku przez właściciela.

**2026-12-05 16:27 · Claude · review mapy** · progress, 70 min · `c-8268c09c9ee1`

> **Wariant „A + C · Krawędzie” w podglądzie** (commit `1a3a8a4` na `claude/project-thread-idvu4s`, lokalnie, bez pusha): http://127.0.0.1:8798/?project=tenetmap&variant=edges. A + C zostaje bez zmian: przy wyłączonych przełącznikach nowy wariant rysuje dokładnie to samo co A + C.
>
> Przełączniki pod mapą, każdy działa osobno:
> - **Mniej skrzyżowań**: skrzyżowanie kosztuje 90 zamiast 18, styk linii (róg albo koniec na innej linii, skrzyżowanie tuż przy końcu strzałki) 120, a każda strzałka jest prowadzona jeszcze dwa razy, gdy pozostałe już leżą.
> - **Omijanie ramek**: linia omija ramkę otwartej grupy, w której nie ma żadnego z jej końców.
> - **Wspólne odcinki**: strzałki z jednej strony wiersza wychodzą z jednego punktu i biegną razem do rozwidlenia; podpisy omijają wspólne odcinki.
> - **Mostki**: na skrzyżowaniu linia pozioma przeskakuje pionową łukiem (nie tuż przy grocie).
> - **Kolory obszarów**: linia i jej podpis w kolorze obszaru, z którego wychodzi.
> - **Podświetlanie**: wskazanie strzałki, karty albo wiersza przygasza pozostałe strzałki.
>
> Pomiar (`routeStats` w src/edgeRouting.mjs; skrzyżowania / styki / linie przez cudze ramki), A + C → Krawędzie:
> - wszystko zwinięte: 11 / 16 / 0 → 1 / 1 / 0
> - dwie grupy otwarte: 17 / 9 / 3 → 7 / 1 / 0
> - wszystko otwarte: 25 / 8 / 3 → 11 / 7 / 0
> Linie są o 0–6% dłuższe, załamań mniej (30 → 24, 46 → 32, 72 → 66). Pomiar każdego przełącznika osobno: `‹katalog roboczy poza repozytorium›/ablate_edges.py`.
>
> Testy: 144 testy JS (7 nowych w tests/edgeExperiment.test.mjs), `tests.test_i18n` OK.
> Zrzuty: `‹katalog roboczy poza repozytorium›/shots/compare/6-a-plus-c-i-krawedzie.png` (A + C obok nowego wariantu) i `7-krawedzie-podswietlenie.png`.
>
> Ograniczenia: przy wszystkim otwartym zostaje 7 styków przy końcach strzałek (np. przy „Odbiór wyniku”), których obecny zestaw kształtów ścieżki nie omija; linie omijające ramki bywają dłuższe („gałąź z mapą” idzie dookoła obu ramek).

**2026-12-05 16:27 · Claude · review mapy** · task_updated

> Właściciel wybrał A + C. Krawędzie dopracowane na osobnym wariancie „A + C · Krawędzie” (podgląd 8798, przełączniki pod mapą); czekam na ocenę.

**2026-12-05 17:22 · Claude · review mapy** · progress, 150 min · `c-d8fd7d15165a`

> Poprawki po uwagach właściciela i połączenie w jeden widok (podgląd 8798, gałąź claude/project-thread-idvu4s, commit a04f1f7, lokalnie, bez pusha).
>
> - Mostki na każdym skrzyżowaniu, także w otwartych grupach, na wspólnych odcinkach i przy oddaleniu: 0 skrzyżowań bez mostka w trzech stanach mapy.
> - Zwinięte grupy przy oddalaniu: pasek postępu zostaje pod nazwą (sprawdzone przy 41, 34 i 30%); kreska podpisu znika razem z podpisem.
> - Linie nie biegną po sobie: bieg po innej linii kosztuje jak styk, bieg obok w odstępie kilku pikseli prawie nic, a pierwsze lub ostatnie zgięcie może leżeć trochę dalej. Linia z Panelu asystenta nie dzieli już drogi z linią z Serwera MCP do get_rules i check_change.
> - Wspólne odcinki tylko dla strzałek wychodzących; dwie linie w kształcie C wokół tej samej strony kart zagnieżdżają się i nie krzyżują.
> - Decyzja właściciela: wariant „A + C · Krawędzie” stał się samym A + C. Przełączniki zostają; wszystkie wyłączone dają dawne A + C (te same liczby). Link z variant=edges otwiera A + C.
> - Nowy przełącznik „Jeden obszar naraz” (domyślnie włączony): otwarcie grupy zwija pozostałe grupy mapy, poza tymi, w których leży; grupy w jej środku zachowują stan.
>
> Liczby (skrzyżowania / styki / linie na sobie): wszystko zwinięte 11/16/22 → 1/1/0, dwie grupy otwarte 17/9/14 → 8/0/0, wszystko otwarte 25/8/7 → 12/2/0.
> Testy: 148 testów JS (w tym nowe: zagnieżdżanie linii C, linie w obie strony, jeden obszar naraz, alias variant=edges), i18n 11 OK, build OK.
> Do sprawdzenia przed wdrożeniem: trasowanie z nowymi regułami jest wolniejsze (otwarcie wszystkich grup ok. 190 ms zamiast 110 ms na tej mapie).

**2026-12-05 17:22 · Claude · review mapy** · task_updated

> Właściciel wybrał A + C i zatwierdził połączenie go z nowymi krawędziami. W podglądzie 8798 (commit a04f1f7, lokalnie, bez pusha) A + C rysuje strzałki nowymi regułami (mostki, bez biegu linii po sobie, kolory obszarów, omijanie ramek), z przełącznikami pod mapą i trybem „Jeden obszar naraz”. Czeka na ocenę właściciela; wdrożenie na 8765 tylko na jego słowo. Otwarta propozycja: automatyczna kontrola czytelności mapy przy szkicach (liczby przed/po w recenzji, potem narzędzie MCP dla agentów), ręczne wskazówki tras tylko w razie potrzeby.

**2026-12-05 17:33 · Claude · review mapy** · progress, 10 min · `c-e383aa1dde88`

> Uwaga właściciela: „one area at a time trochę słabe, bo nie mogę wtedy wielu rozwinąć naraz”. Decyzja: przełącznik „Jeden obszar naraz” jest teraz domyślnie wyłączony (nowy klucz widoku, więc karta z zapisanym „włączonym” też startuje z wyłączonym); zwykłe rozwijanie wielu grup naraz działa jak dawniej. Sprawdzone w podglądzie 8798: dwie grupy otwarte razem, po włączeniu przełącznika działa jak wcześniej. Commit 06b3dfe lokalny na claude/project-thread-idvu4s, 148 testów JS OK.

**2026-12-05 17:53 · Claude · review mapy** · summary · `c-3048d3736b28`

> Wdrożone na 8765: A + C z nowymi strzałkami to jedyny sposób rysowania mapy, bez przełączników. Usunięte: przełącznik wariantów, przełączniki sposobów rysowania strzałek i tryb „Jeden obszar naraz”, a razem z nimi stara jedna linia z liczbą strzałek, kable z wariantu B i przerywane strzałki z wariantu C.
>
> Układ (src/mapLayout.mjs, layoutMap) działa tak samo w każdym projekcie i diagramie, nowym i starym: poziom z grupami sam układa obszary według strzałek, elementy grupy zwykłych elementów stoją w rzędach wzdłuż strzałek (tych kart nie da się przeciągać), a poziom bez grup oraz wnętrze diagramu i zbioru założeń zachowują zapisane miejsca i w trybie edycji można je przeciągać.
>
> Sprawdzone na świeżym serwerze: nowy projekt bez grup (4 z 4 kart przeciągalne, 0 przecięć), nowy projekt z grupami i diagramem (przeciągalne tylko kroki diagramu), wnętrze diagramu (3 z 3), projekt przykładowy (8 z 8). Mapa tenetmap na żywo: zwinięte 1 przecięcie, 1 styk, 0 nałożeń; dwie grupy otwarte 8/0/0; wszystkie otwarte 12/2/0, tak samo jak w podglądzie.
>
> Testy: 141 JS, 220 Python (z i18n), scenariusz e2e (mcp, transfer, browser) na obrazie zbudowanym z gałęzi. Commit 52ec840 przewinięty na main lokalnie, bez pusha na GitHub. Kopia zapasowa przed wdrożeniem: ‹katalog kopii zapasowych›/2026-12-05_1852.

**2026-12-05 17:53 · Claude · review mapy** · submitted a result

> A + C z nowymi strzałkami jest jedynym widokiem mapy w aplikacji na 8765, bez przełączników i bez trybu „Jeden obszar naraz”. Zwinięta grupa wymienia elementy, do których prowadzą strzałki, każda strzałka kończy się na swoim wierszu, obszary układają się według strzałek, strzałki mają mostki, kolory obszarów, wspólne odcinki, omijają ramki i podświetlają się po wskazaniu. Działa tak samo w każdym projekcie i diagramie; poziom bez grup i wnętrze diagramu zachowują zapisane miejsca i można je przeciągać.

**2026-12-07 18:58 · Local reviewer** · accepted the result
