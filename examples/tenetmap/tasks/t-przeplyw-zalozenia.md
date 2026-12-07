# Przepływ: wszystkie założenia crease przy krokach

`t-przeplyw-zalozenia` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: medium
- Labels: laboratorium, widoki
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Na diagramie Przepływ (uruchomienie gry crease) przy każdym kroku widać wszystkie założenia, które go dotyczą, z obu dokumentów: `docs/ZALOZENIA.md` i `docs/zalozenia/1-uruchomienie-gry.md`. Zgłoszenie właściciela z 2026-12-05: „na tym diagramie nie opisaliśmy wszystkich założeń projektu”. Styl diagramu zostaje, bo właścicielowi się spodobał.

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›`: ogólny podział dokumentu markdown na zdania (`md_assumptions.py`), reguły miejsca w `przeplyw/crease-bindings.json`, ekstraktor `crease_flow.py` oraz widok `przeplyw/` (kolumna „Krok i założenia z dokumentów”, pasy poza startem, panel zdania, karta pokrycia). Repozytorium crease tylko do odczytu (klon w `sources/crease`). Aplikacja i mapa bez zmian.

## Acceptance criterion

Każdy akapit, punkt listy, wiersz tabeli i diagram z obu dokumentów ma miejsce na diagramie: przy kroku albo w pasie poza startem. Widok pokazuje pokrycie i listę zdań bez miejsca, a żadna reguła miejsca nie jest martwa. Kliknięte zdanie pokazuje plik i wiersz źródła, regułę, odwołania (R, D, T, L) i pliki kodu. Powiększanie kółkiem działa bez zacięć.

## Result

Przy każdym kroku przepływu widać wszystkie założenia z obu dokumentów crease: 935 z 935 zdań (ZALOZENIA.md 650, 1-uruchomienie-gry.md 285), 0 bez miejsca, każda z 53 reguł miejsca coś łapie. Zdania spoza kroków stoją w ośmiu pasach pod przepływem (m.in. Kraje i terytoria 268, Stan wdrożenia i sprawy otwarte 126, Po starcie 43). Karta pokrycia na górze i panel `?panel=coverage` pokazują, gdzie co stoi. Kliknięte zdanie pokazuje źródło (plik, wiersz), regułę, odwołania R/D/T/L i pliki kodu. Przycisk „Założenia” wyłącza kolumnę zdań.

Powiększanie kółkiem bez zacięć mimo tysięcy zdań: zero długich zadań (wcześniej 0,2–0,4 s na krok kółka).

Widok: http://127.0.0.1:8780/przeplyw/ (parametry `stmt`, `band`, `panel=coverage`, `zal=0`). Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/przeplyw/zal-final/`. Kompromis: pasy są tak wysokie jak dokumenty (cały przepływ ma ok. 27 tys. px wysokości), więc z daleka widok działa jak spis treści z paskiem kroków. Repozytorium crease nietknięte, zmiany tylko w laboratorium.

## Log

**2026-12-05 23:26 · Claude · widoki** · created the task

**2026-12-05 23:26 · Claude · widoki** · claimed the task

**2026-12-05 23:26 · Claude · widoki** · decision, 60 min · `c-6065e80880f7`

> Zdania dzielę ogólnie, bez wiedzy o crease: akapit, punkt listy, wiersz tabeli i blok kodu to jedno zdanie ze ścieżką nagłówków i numerem wiersza (`md_assumptions.py`). Miejsce dają reguły w `crease-bindings.json` (część dokumentu, rodzaj, tekst; pierwsza pasująca wygrywa), razem 53. Miejscem może być numer kroku, pas, „ref” (krok N z treści, a dla ZALOZENIA.md przez mapę numerów, bo ten plik liczy kroki po swojemu), „col:Krok” (kolumna tabeli) albo „code” (krok, którego kod zawiera wymieniony plik). To, co nie należy do żadnego kroku, trafia do pasów: O założeniach, Po starcie, iOS, Stan wdrożenia i sprawy otwarte, Czynności właściciela, Nowa gra wydawcy, Parametry gry, Kraje i terytoria.

**2026-12-05 23:26 · Claude · widoki** · progress, 90 min · `c-67ca6e13adf0`

> Ekstraktor: 935 z 935 zdań na diagramie (ZALOZENIA.md 650, 1-uruchomienie-gry.md 285), 0 problemów, każda z 53 reguł łapie co najmniej jedno zdanie. Doszły też sprawy „do prawnika” (L1–L11) z tabeli w ZALOZENIA.md jako czwarty rodzaj obok R, D i T. Tabele są rysowane jako siatka albo jako rekordy, gdy kolumn jest dużo; „krok N” w tekście to link do kroku przepływu.

**2026-12-05 23:26 · Claude · widoki** · finding, 120 min · `c-fdba43932246`

> Chrome układa tekst SVG od nowa przy każdej zmianie skali, także w grupach ukrytych przez display:none. Przy ~55 tys. elementów dawało to 0,2–0,4 s na każdy krok kółka. Rozwiązanie: grupy zdań daleko od widoku są odpinane od dokumentu, a w czasie kręcenia kółkiem i z daleka zamiast tekstu widać szare bloki (jedna ścieżka na grupę). Pomiar w Chromium bez okna: zero długich zadań przy kółku i przeciąganiu (`perf_przeplyw.py`).

**2026-12-05 23:26 · Claude · widoki** · submitted a result

> Przy każdym kroku przepływu widać wszystkie założenia z obu dokumentów crease: 935 z 935 zdań (ZALOZENIA.md 650, 1-uruchomienie-gry.md 285), 0 bez miejsca, każda z 53 reguł miejsca coś łapie. Zdania spoza kroków stoją w ośmiu pasach pod przepływem (m.in. Kraje i terytoria 268, Stan wdrożenia i sprawy otwarte 126, Po starcie 43). Karta pokrycia na górze i panel `?panel=coverage` pokazują, gdzie co stoi. Kliknięte zdanie pokazuje źródło (plik, wiersz), regułę, odwołania R/D/T/L i pliki kodu. Przycisk „Założenia” wyłącza kolumnę zdań.
>
> Powiększanie kółkiem bez zacięć mimo tysięcy zdań: zero długich zadań (wcześniej 0,2–0,4 s na krok kółka).
>
> Widok: http://127.0.0.1:8780/przeplyw/ (parametry `stmt`, `band`, `panel=coverage`, `zal=0`). Zrzuty: `‹laboratorium widoków, poza repozytorium›/shots/przeplyw/zal-final/`. Kompromis: pasy są tak wysokie jak dokumenty (cały przepływ ma ok. 27 tys. px wysokości), więc z daleka widok działa jak spis treści z paskiem kroków. Repozytorium crease nietknięte, zmiany tylko w laboratorium.

**2026-12-07 18:58 · Local reviewer** · accepted the result
