---
id: z-ogolne
title: "Narzędzie ogólnego zastosowania"
status: accepted
level: project
element: zg-produkt
place: "Założenia projektu"
---

# Narzędzie ogólnego zastosowania

Aplikacja służy do mapowania projektów z dowolnej dziedziny. Widoki lewego menu są wspólne, a nazwy i hierarchia poddiagramów pochodzą z aktywnego projektu.

## Co obowiązuje
- Nazwa produktu to **Tenetmap**. Aplikacja nie zakłada żadnej dziedziny: proces zamówienia w demo jest tylko przykładem do demonstracji.
- Lewe menu ma te same pozycje w każdym projekcie: przełącznik projektów, **System**, **Tablica zadań**, **Praca zespołu**, **Zależności zadań**, **Uczestnicy**, **Dostęp agentów** i ustawienia (a po włączeniu ustawienia także dawną **Mapę projektu**, **Propozycje** i **Historię**).
- To, co jest wewnątrz menu — drzewo grup, poddiagramów i kart pod **Mapą projektu** albo spis usług w nawigacji Systemu — budowane jest z danych aktywnego projektu. Nazwy poddiagramów wybiera autor projektu.
- Typy węzłów są ogólne (start, czynność, decyzja, koniec, koniec z blokadą, założenie, notatka, grupa, diagram), a uczestników procesu opisują etykiety aktorów.

## Dlaczego
Tenetmap ma być otwartym narzędziem ogólnego zastosowania, które można zintegrować z innymi platformami. Mapa ma służyć każdemu projektowi, w którym ludzie i agenci muszą trzymać się wspólnych ustaleń, a nie jednemu rodzajowi procesu.

## Skutki dla kodu i agentów
- W kodzie interfejsu nie wpisuje się nazw obszarów ani poziomów konkretnego projektu; menu i drzewo czytają je z dokumentu mapy.
- Agent poznaje strukturę projektu przez `list_project_diagrams` i `get_submap`, a nie z założonego z góry schematu.

## Granice i wyjątki
- Widok **System**, który od 2026-12-07 otwiera się jako pierwszy, jest modelem oprogramowania: usługi, procesy, wątki, funkcje i kroki (typy `service`, `process`, `thread`, `function`). Projekt bez kodu nie ma takiego modelu i System pokazuje wtedy pustą stronę z informacją, że model zapisuje agent przez `put_units`. Dla projektów z innej dziedziny dawna mapa z dowolnymi poddiagramami jest dostępna dopiero po włączeniu ustawienia w **Twoich ustawieniach**. Czy ogólne zastosowanie ma nadal dotyczyć widoku startowego, czy tylko mapy (do weryfikacji).
- Projekt nie może jeszcze zdefiniować własnych typów węzłów — to planowane rozszerzenie (etap B).

## W kodzie
- `src/SidebarMapTree.jsx:19` — drzewo mapy z węzłów aktywnego projektu
- `src/SystemPage.jsx:816` — `SystemNav`, nawigacja Systemu z modelu projektu (HEAD)
- `src/ProjectSwitcher.jsx:13` — przełącznik projektów
- `src/app.jsx:102` — `homePage`: System albo dawna mapa jako strona startowa
- `src/nodeTypes.js:4` — wspólna lista typów węzłów
