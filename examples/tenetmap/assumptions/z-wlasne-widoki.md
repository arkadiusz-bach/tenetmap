---
id: z-wlasne-widoki
title: "Widoki budujemy sami"
status: accepted
level: project
element: zg-mapa
place: "Założenia projektu"
---

# Widoki budujemy sami

Gotowych bibliotek używamy do pojedynczych elementów interfejsu, takich jak edytor tekstu. Widoki w rodzaju tablicy zadań budujemy sami.

## Co obowiązuje
- Biblioteki wchodzą do aplikacji jako wyspecjalizowane elementy: edytor Markdown w oknie zadania to Tiptap, wyświetlanie Markdownu to `react-markdown` z `remark-gfm`, ikony to `lucide-react`.
- Widoki aplikacji budujemy sami. Tablica zadań — kolumny, kolejka w **Do zrobienia**, przeciąganie kart, wiersze, filtry, widok listy — powstała bez biblioteki; przeciąganie działa na wbudowanym w przeglądarkę przeciąganiu (HTML drag and drop).
- Widok **System** rysuje własne diagramy SVG z własnym przesuwaniem i powiększaniem, bez biblioteki diagramów.

## Dlaczego
Widoki są sercem produktu i muszą zachowywać się dokładnie tak, jak opisują założenia (kolejność kart jako kolejka agentów, przyjęcie wyniku przeciągnięciem, praca na klawiaturze i ekranach dotykowych). Gotowe biblioteki widoków narzucają własny model i trudno je dopasować. Pojedynczy element, jak edytor tekstu, jest dobrze odgraniczony, a napisanie go samemu kosztowałoby dużo przy małym zysku. Opisy, wyniki i komentarze zadań są Markdownem, a edytor z paskiem formatowania zapisuje Markdown czytelny dla agentów.

## Skutki dla kodu i agentów
- Przed dodaniem zależności sprawdź, czy dotyczy jednego, dobrze odgraniczonego elementu. Na nowy widok (tablica, lista, oś czasu) nie dodaje się biblioteki.
- Nowa zależność musi mieć licencję zgodną z MIT.

## Granice i wyjątki
- Wyjątkiem jest diagram mapy: do jej rysowania decyzja produktowa wybrała bibliotekę React Flow (`@xyflow/react`), z pomiarami wydajności na dużej mapie (rozwijanie grup, przejście do ukrytego elementu). Układ, trasy strzałek i poziomy szczegółów są jednak liczone własnym kodem.
- Ta sama zasada obowiązuje użytkownika w innych projektach (preferencja właściciela), ale wiąże tylko kod Tenetmap.

## W kodzie
- `src/MarkdownEditor.jsx:89` — edytor Markdown na Tiptap
- `src/TaskBoard.jsx:812` — tablica zadań, własny widok
- `src/TaskBoard.jsx:943` — przeciąganie przez `dataTransfer` przeglądarki
- `src/FlowGraph.jsx:15` — import React Flow dla mapy
- `src/SystemPage.jsx:321` — `PanCanvas`, własne przesuwanie i powiększanie SVG w Systemie (HEAD)
- `package.json:8` — lista zależności
