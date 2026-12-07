# Trzy prototypy innego widoku całego projektu

`t-widoki-prototypy` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Labels: laboratorium, widoki
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad), [Powiązania kodu z mapą](../map.md#gh-bindings), [unit:f-cli-scan](../map.md#unit:f-cli-scan)

## Description

**Cel.** Zaprojektować trzy prototypy zupełnie innego sposobu pokazania całego projektu, niezależne od obecnego diagramu mapy (bez jego węzłów, grup, strzałek i układu). Widok ma pomagać zarządzać projektem: założenia, funkcje, logika w kodzie, zależności między modułami, dane, zadania i ich stan oraz to, jak to wszystko się łączy. Inspiracje: C4, widoki UML (przypadki użycia, komponenty, ERD, maszyna stanów, sekwencje), macierze zależności, śledzenie wymagań, mapy metra, hotspoty kodu.

**Zakres.** Laboratorium poza aplikacją: `‹laboratorium widoków, poza repozytorium›`, http://127.0.0.1:8780. Jeden model projektu budowany przez `extract.py`: API aplikacji tylko do odczytu (GET /api/state, GET /api/check), statyczna analiza kodu z HEAD (ast dla Pythona: importy, wywołania, trasy HTTP, narzędzia MCP, SQL; importy i wywołania API w JS; testy), historia git (zmiany, pliki zmieniane razem, commity zadań). Prototypy: **Przekrój** (kolumny założenia → funkcje → wejścia → kod → dane, ślad od założenia do tabeli), **Linie** (obszary produktu jako linie metra od ekranów i drzwi agentów przez kod do danych, zadania jako pociągi), **Atlas** (widoki w stylu UML generowane z kodu, ze wspólnym zaznaczeniem i bieżącą pracą). Bez bibliotek do wykresów (z-wlasne-widoki). Aplikacja, main, mapa i port 8765 bez zmian.

## Acceptance criterion

Trzy działające prototypy na prawdziwych danych Tenetmap, każdy z linkiem i zrzutami w jasnym i ciemnym motywie; dla każdego: co pokazuje lepiej niż obecna mapa i czego nie pokazuje; rekomendacja jednego kierunku. Właściciel wybiera kierunek.

## Steps

- [x] Model projektu z kodu, git i API (extract.py, serve.py)
- [x] Prototyp 1: Przekrój
- [x] Prototyp 2: Linie
- [x] Prototyp 3: Atlas
- [x] Zrzuty, porównanie i rekomendacja

## Result

**Wynik.** Trzy działające prototypy widoku całego projektu, w których węzły zawierają poddiagramy różnych typów, na prawdziwych danych Tenetmap. Laboratorium poza aplikacją: `‹laboratorium widoków, poza repozytorium›`, serwer `python3 serve.py` na porcie 8780. Model buduje się z kodu na HEAD (backend w Go: pakiety, pliki, wywołania, trasy HTTP, narzędzia MCP, 13 tabel SQLite, sekcje dokumentu projektu, testy), z historii git i z API aplikacji tylko do odczytu.

- **Atlas** http://127.0.0.1:8780/atlas/: jedno płótno z przybliżaniem w trzech kolumnach: Dlaczego (założenia), Co (obszary z funkcjami), Jak (kod, dane, ekrany). Każde okno ma zakładki z pasującym poddiagramem: maszyna stanów zadań, sekwencja scenariusza, model tabel, przepływ, graf pakietów Go, macierz zależności, ekrany i ich trasy. Z daleka okna stają się kartami podsumowań (stan funkcji, zadania w toku, do odbioru, blokady), a zaznaczenie łączy elementy w różnych oknach.
  - Lepiej niż mapa: widać, co jest w środku obszaru (logika, dane, kod), a nie tylko to, że obszar istnieje; stan całego projektu na jeden rzut oka; najbliżej obecnej mapy, więc najłatwiej go przenieść.
  - Nie pokazuje: drogi jednego żądania przez wiele obszarów; połączenia między oknami bywają długie; szczegóły wymagają przybliżenia.
- **Przekrój** http://127.0.0.1:8780/przekroj/: pięć kolumn śladu: założenia → funkcje → wejścia (ekrany, MCP, HTTP, CLI) → kod → dane, połączone wstęgami. Wybrany wiersz rozwija się w miejscu w pasmo z poddiagramem wyrównanym do kolumn (sekwencja po pakietach, model tabel, macierz zależności, stany pracy).
  - Lepiej niż mapa: ślad od założenia do tabeli i wpływ zmiany; luki i rozjazdy widać od razu; rozwinięcie nie gubi kontekstu.
  - Nie pokazuje: układu przestrzennego i grup; przy wielu powiązaniach wstęgi gęstnieją; wymaga szerokiego ekranu.
- **Linie** http://127.0.0.1:8780/linie/: mapa metra: obszary produktu jako linie od ekranów i drzwi agentów (MCP, haki, CLI) przez stacje, czyli pakiety Go, do danych; zadania w pracy jako pociągi. Stacja ma wstawkę (sekwencja wejścia, macierz pakietu, model tabel), a wybrana linia rozkład jazdy: sekwencję scenariusza wyrównaną do dzielnic mapy.
  - Lepiej niż mapa: przepływ żądania przez kod, wspólny kod (przesiadki) i sprzężenia, miejsca, w których pracują agenci.
  - Nie pokazuje: założeń i ich stanu; przy siedmiu liniach robi się gęsto; ta metafora ma najsłabsze oparcie w badaniach.

Galeria poddiagramów: http://127.0.0.1:8780/poddiagramy/. Raport z poszukiwań: `‹laboratorium widoków, poza repozytorium›/reports/Poddiagramy w węzłach grafu projektu.md`. Zrzuty w jasnym i ciemnym motywie: `‹laboratorium widoków, poza repozytorium›/shots/final/` (1–3 Atlas, 4–5 Przekrój, 6–7 Linie).

**Rekomendacja: Atlas.** Pierwszy krok w aplikacji to przeniesienie małych rendererów poddiagramów jako rodzajów węzłów (maszyna stanów zadań, model 13 tabel, sekwencje scenariuszy), potem Atlas; Przekrój i Linie później jako soczewki. Pokazywanie kodu w aplikacji wymaga decyzji właściciela, bo założenie `z-kod-odlozony` odkłada powiązania kodu i PR do etapu D. Prototypy są zgodne z `z-wlasne-widoki` (własne SVG, bez bibliotek wykresów).

Repozytorium, main, mapa i port 8765 bez zmian; z aplikacji tylko odczyt API i wpisy w tym zadaniu przez MCP jako Claude · widoki. Kierunek wybiera właściciel.

## Log

**2026-12-05 18:14 · Claude · widoki** · created the task

**2026-12-05 18:14 · Claude · widoki** · claimed the task

**2026-12-05 18:15 · Claude · widoki** · progress, 150 min · `c-6c5b08a3ec5f`

> Model projektu gotowy: `‹laboratorium widoków, poza repozytorium›/extract.py` buduje jeden JSON z kodu na HEAD (52ec840), git i API aplikacji (tylko GET).
>
> - 112 plików, 454 funkcje Pythona z wywołaniami, 105 wejść (29 narzędzi MCP, trasy HTTP z akcjami `POST /api/task#move` itd., 4 polecenia CLI, 12 ekranów), 12 tabel SQLite z kolumnami i relacjami, 6 sekcji dokumentu projektu, 49 plików testów, pary plików zmieniane razem z git.
> - Powiązania funkcja → wejścia/pliki: `bindings.json` (propozycja agenta), reszta liczona; założenia → funkcje z `/api/check` aplikacji.
> - Serwer laboratorium: `serve.py` na http://127.0.0.1:8780 (przebudowuje model, gdy zmieni się HEAD albo dane są starsze niż 30 s).
>
> Prototyp 1 **Przekrój** działa: kolumny założenia → funkcje → wejścia → kod → dane, ślad po kliknięciu, soczewki Praca teraz / Luki i rozjazdy / Zmiany i testy. Z prawdziwych danych wychodzi 7 ustaleń, m.in. „PR i recenzje przy elemencie” oznaczone jako planowane, choć kod działa, i otwarte zadanie przy usuniętej kopii na GitHubie.

**2026-12-05 18:15 · Claude · widoki** · decision · `c-1dcd2ee868c4`

> Doprecyzowanie właściciela: trzy zupełnie różne style grafu, w których wierzchołki zawierają poddiagramy różnych typów, np. diagram sekwencji albo model tabel bazy.
>
> Decyzja: wspólna biblioteka poddiagramów generowanych z kodu i danych na żywo: **sekwencja** (kolejność wywołań z AST), **model tabel** (kolumny, klucze, relacje, sekcje JSON), **maszyna stanów zadania** (przejścia z kodu, liczniki z historii), **zależności modułów**, **przypadki użycia**. Każdy z trzech stylów osadza je w swoich wierzchołkach inaczej:
> 1. **Atlas**: jedno płótno z przybliżaniem; węzeł to okno z poddiagramem, który czyta się po przybliżeniu, a strzałki dochodzą do elementów w środku.
> 2. **Przekrój**: kolumny od założeń do danych; wiersz rozwija się w miejscu w swój poddiagram.
> 3. **Linie**: mapa metra; stacja otwiera wstawkę z poddiagramem, a trasa linii to rozkład jazdy w formie diagramu sekwencji.

**2026-12-05 18:15 · Claude · widoki** · checked a step (done): Model projektu z kodu, git i API (extract.py, serve.py)

**2026-12-05 19:40 · Claude · widoki** · decision · `c-5a0ee7164664`

> Właściciel doprecyzował kierunek: trzy naprawdę różne style grafu, w których węzły zawierają poddiagramy różnych typów (sekwencja, model tabel, maszyna stanów, macierz zależności), oraz głębokie poszukiwania w open source i badaniach przed projektowaniem.
>
> Decyzje:
> - Wszystkie trzy style korzystają z jednej biblioteki poddiagramów `‹laboratorium widoków, poza repozytorium›/shared/diagrams.js` z jednym kontraktem `{ node, w, h, ports }`: wnętrze układane najpierw i zamrożone, krawędzie z zewnątrz kończą się na portach (wiersz tabeli, nagłówek linii życia, stan).
> - Sekwencje w przeglądach mają jedną linię życia na pakiet Go (`seqByPackage`), a pełna sekwencja plików zostaje w galerii Poddiagramy.
> - Backend przeszedł na Go, więc model czyta kod Go własnym analizatorem `goscan.py` (bez toolchaina): pakiety, funkcje i wywołania, ramki transakcji, trasy HTTP z akcjami, narzędzia MCP ze `spec.json`, tabele z CREATE/ALTER TABLE.

**2026-12-05 19:40 · Claude · widoki** · progress, 240 min · `c-e5b26475070e`

> Postęp:
> - Raport z poszukiwań: `‹laboratorium widoków, poza repozytorium›/reports/Poddiagramy w węzłach grafu projektu.md` (227 źródeł; D2, Structurizr, LikeC4, IcePanel, Ilograph, Capella/Sirius, ELK/KIELER, Glamorous Toolkit, SHriMP, Code Canvas, NodeTrix i inne; 12 wzorców i 15 pułapek).
> - Galeria poddiagramów: http://127.0.0.1:8780/poddiagramy/ (sekwencja wejścia i scenariusza z ramkami transakcji, ERD 13 tabel z dokumentem JSON w `projects`, cykl życia zadania z licznikami z historii, DSM pakietu store, graf pakietów Go, przepływ obszaru).
> - Atlas: http://127.0.0.1:8780/atlas/ trzy kolumny dlaczego · co · jak, okna z kartami poddiagramów, inteligentny zoom (z daleka karty z licznikami i paskiem stanów funkcji), zaznaczenie rysuje powiązania do elementów wewnątrz innych okien.
> - Przekrój: zaznaczony wiersz rozwija się w miejscu; sekwencja ma linie życia pod kolumnami, tabela pokazuje sąsiednie tabele, plik macierz swojego pakietu, soczewka Praca teraz cykl życia zadania.
> - Linie: stacje to pakiety Go; stacja otwiera wstawkę z planem (tabele, macierz, sekwencja za drzwiami), linia dostaje rozkład jazdy, czyli sekwencję z liniami życia pod dzielnicami mapy.
>
> Zostały zrzuty w obu motywach, porównanie i rekomendacja.

**2026-12-05 19:45 · Claude · widoki** · checked a step (done): Prototyp 1: Przekrój

**2026-12-05 19:45 · Claude · widoki** · checked a step (done): Prototyp 2: Linie

**2026-12-05 19:45 · Claude · widoki** · checked a step (done): Prototyp 3: Atlas

**2026-12-05 19:45 · Claude · widoki** · checked a step (done): Zrzuty, porównanie i rekomendacja

**2026-12-05 19:45 · Claude · widoki** · finding · `c-62e17e4b2b26`

> Ustalenia z prawdziwych danych, widoczne w prototypach:
>
> - W pakiecie `store` pliki `project.go`, `proposals.go` i `rules.go` wołają się nawzajem w pętli (macierz zależności w Atlasie i we wstawce stacji `store` w Liniach).
> - Przez stacje `store` i `server` przechodzi wszystkie 7 linii obszarów, przez `team` i `mcp` po 6, więc zmiana w tych pakietach dotyka prawie całego produktu.
> - Rozjazd mapy i pracy: zadanie `t-d3-pr` (PR i recenzje przy zadaniu) jest zrobione, a funkcja `gh-pr` nadal ma stan „planowana”; zadanie `t-gh-repo` jest otwarte przy usuniętej funkcji `gh-kopia`. Przez to obszar „Kod i GitHub” pokazuje 0 z 6 działających funkcji.

**2026-12-05 19:45 · Claude · widoki** · submitted a result

> **Wynik.** Trzy działające prototypy widoku całego projektu, w których węzły zawierają poddiagramy różnych typów, na prawdziwych danych Tenetmap. Laboratorium poza aplikacją: `‹laboratorium widoków, poza repozytorium›`, serwer `python3 serve.py` na porcie 8780. Model buduje się z kodu na HEAD (backend w Go: pakiety, pliki, wywołania, trasy HTTP, narzędzia MCP, 13 tabel SQLite, sekcje dokumentu projektu, testy), z historii git i z API aplikacji tylko do odczytu.
>
> - **Atlas** http://127.0.0.1:8780/atlas/: jedno płótno z przybliżaniem w trzech kolumnach: Dlaczego (założenia), Co (obszary z funkcjami), Jak (kod, dane, ekrany). Każde okno ma zakładki z pasującym poddiagramem: maszyna stanów zadań, sekwencja scenariusza, model tabel, przepływ, graf pakietów Go, macierz zależności, ekrany i ich trasy. Z daleka okna stają się kartami podsumowań (stan funkcji, zadania w toku, do odbioru, blokady), a zaznaczenie łączy elementy w różnych oknach.
>   - Lepiej niż mapa: widać, co jest w środku obszaru (logika, dane, kod), a nie tylko to, że obszar istnieje; stan całego projektu na jeden rzut oka; najbliżej obecnej mapy, więc najłatwiej go przenieść.
>   - Nie pokazuje: drogi jednego żądania przez wiele obszarów; połączenia między oknami bywają długie; szczegóły wymagają przybliżenia.
> - **Przekrój** http://127.0.0.1:8780/przekroj/: pięć kolumn śladu: założenia → funkcje → wejścia (ekrany, MCP, HTTP, CLI) → kod → dane, połączone wstęgami. Wybrany wiersz rozwija się w miejscu w pasmo z poddiagramem wyrównanym do kolumn (sekwencja po pakietach, model tabel, macierz zależności, stany pracy).
>   - Lepiej niż mapa: ślad od założenia do tabeli i wpływ zmiany; luki i rozjazdy widać od razu; rozwinięcie nie gubi kontekstu.
>   - Nie pokazuje: układu przestrzennego i grup; przy wielu powiązaniach wstęgi gęstnieją; wymaga szerokiego ekranu.
> - **Linie** http://127.0.0.1:8780/linie/: mapa metra: obszary produktu jako linie od ekranów i drzwi agentów (MCP, haki, CLI) przez stacje, czyli pakiety Go, do danych; zadania w pracy jako pociągi. Stacja ma wstawkę (sekwencja wejścia, macierz pakietu, model tabel), a wybrana linia rozkład jazdy: sekwencję scenariusza wyrównaną do dzielnic mapy.
>   - Lepiej niż mapa: przepływ żądania przez kod, wspólny kod (przesiadki) i sprzężenia, miejsca, w których pracują agenci.
>   - Nie pokazuje: założeń i ich stanu; przy siedmiu liniach robi się gęsto; ta metafora ma najsłabsze oparcie w badaniach.
>
> Galeria poddiagramów: http://127.0.0.1:8780/poddiagramy/. Raport z poszukiwań: `‹laboratorium widoków, poza repozytorium›/reports/Poddiagramy w węzłach grafu projektu.md`. Zrzuty w jasnym i ciemnym motywie: `‹laboratorium widoków, poza repozytorium›/shots/final/` (1–3 Atlas, 4–5 Przekrój, 6–7 Linie).
>
> **Rekomendacja: Atlas.** Pierwszy krok w aplikacji to przeniesienie małych rendererów poddiagramów jako rodzajów węzłów (maszyna stanów zadań, model 13 tabel, sekwencje scenariuszy), potem Atlas; Przekrój i Linie później jako soczewki. Pokazywanie kodu w aplikacji wymaga decyzji właściciela, bo założenie `z-kod-odlozony` odkłada powiązania kodu i PR do etapu D. Prototypy są zgodne z `z-wlasne-widoki` (własne SVG, bez bibliotek wykresów).
>
> Repozytorium, main, mapa i port 8765 bez zmian; z aplikacji tylko odczyt API i wpisy w tym zadaniu przez MCP jako Claude · widoki. Kierunek wybiera właściciel.

**2026-12-05 21:47 · Claude · widoki** · finding, 25 min · `c-d5a82c1fe11f`

> Uwagi właściciela po przeglądzie (2026-12-05 wieczorem): Atlas i Przekrój dają dobry wgląd w cały projekt, najcenniejszy jest pasek aktywnych zadań u góry Przekroju; poddiagramy w węzłach zostają; Atlas słabo pokazuje zależności między elementami (dalszy ciąg w t-widoki-przeplyw).
>
> Przekrój się zacinał. Przyczyna: każde najechanie myszą na wiersz liczyło od nowa cały układ kolumn (kolejność i dopasowanie wysokości), ponad 100 ms za każdym razem. Poprawka w `przekroj/main.js`: układ jest liczony raz i używany ponownie, dopóki zmienia się tylko podświetlenie, a powiązania wierszy są indeksowane raz zamiast przeszukiwania wszystkich powiązań w każdej rundzie.
>
> Pomiar (`perf_przekroj.py`, Chromium bez okna, przesunięcie myszy po 240 wierszach, 84 przerysowania):
> - przed: 84 długie zadania, najdłuższe 180 ms, 9,8 s skryptu;
> - po: 0 długich zadań, około 12 ms na przerysowanie, 1,0 s skryptu;
> - kliknięcie wiersza: przed 2 długie zadania (najdłuższe 154 ms), po 1 (81 ms).
>
> Rysunek się nie zmienił (porównanie SVG w kilku stanach), poza tym, że końce wstęg w wierszu nie przeskakują już przy pierwszym najechaniu.

**2026-12-07 18:58 · Local reviewer** · accepted the result
