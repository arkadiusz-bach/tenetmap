---
id: z-diagram-okno
title: "Diagram zajmuje prawie całe okno"
status: accepted
level: project
element: zg-mapa
place: "Założenia projektu"
---

# Diagram zajmuje prawie całe okno

Nad mapą zostają tylko kontrolki potrzebne do pracy. Lewy pasek można zwinąć.

## Co obowiązuje
- Diagram zajmuje prawie całe okno. Nad mapą zostaje jeden wiersz: nazwa projektu albo ścieżka poziomów, menu projektu **⋯** oraz narzędzia pracy (ołówek edycji, aktywność projektu, w trybie edycji m.in. **Dodaj poddiagram**, filtry, wyszukiwanie, przyciski zwijania i rozwijania grup obok powiększenia). Kafle statystyk zostały usunięte z tego miejsca.
- Lewy pasek nawigacji można zwinąć przyciskiem **Zwiń menu** u dołu paska i rozwinąć przyciskiem **Rozwiń menu**. Wybór zapamiętuje przeglądarka (`localStorage`, klucz `nav-collapsed`); bez zapisanego wyboru pasek startuje zwinięty.
- W rozwiniętym pasku pod małym znakiem i nazwą Tenetmap od razu widać nawigację; drzewo rośnie wraz z liczbą wierszy, a całe menu przewija się wspólnie.
- Panele, które otwiera się podczas pracy, nie zabierają miejsca diagramowi: inspektor szczegółów unosi się nad mapą, a panel asystenta otwiera się jako prawy pasek boczny na pełną wysokość okna.

## Dlaczego
Mapa jest głównym narzędziem pracy, a na dużym projekcie liczy się każdy piksel diagramu. Kafle statystyk zajmowały miejsce, a te same informacje pokazują znaczniki pracy na kartach, nagłówki grup i widok **Praca zespołu**.

## Skutki dla kodu i agentów
- Nowych elementów nie dokłada się nad mapą, jeśli nie są potrzebne do pracy na diagramie; informacje zbiorcze trafiają do osobnych widoków albo paneli.
- Widok **System**, który od 2026-12-07 otwiera się jako pierwszy, stosuje tę samą zasadę: diagramy zajmują stronę, a panel szczegółów wysuwa się nad nimi.

## Granice i wyjątki
- Na telefonie menu otwiera się jako wysuwany panel zamiast paska.
- Przycisk zwijania dotyczy całej aplikacji, nie tylko mapy.

## W kodzie
- `src/app.jsx:365` — stan zwinięcia paska (`nav-collapsed`)
- `src/app.jsx:1502` — przycisk **Zwiń menu / Rozwiń menu** (blok od linii 1502)
- `src/app.jsx:1698` — `boardtools`, narzędzia nad mapą
- `web/style.css:1505` — `.floating-inspector` z `position: absolute`
