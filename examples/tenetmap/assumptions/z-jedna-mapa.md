---
id: z-jedna-mapa
title: "Jedna główna mapa projektu"
status: accepted
level: project
element: zg-produkt
place: "Założenia projektu"
---

# Jedna główna mapa projektu

Projekt ma jedną główną mapę, na której można umieszczać i łączyć poddiagramy. Poddiagram należy do węzła na mapie nadrzędnej.

## Co obowiązuje
- Każdy projekt to jeden dokument mapy. Mapa główna to korzeń: węzły z `parent: null`. Wszystko inne jest poddiagramem, czyli zawartością jakiegoś węzła (pole `parent` wskazuje węzeł na poziomie nadrzędnym).
- Nazwy poddiagramów wybiera autor projektu. Karty na mapie głównej reprezentują m.in. diagramy przepływu, zbiory założeń albo sekwencje (węzeł typu `diagram` z `diagram_kind` = `flow`, `assumptions` albo `sequence`), a także zwykłe węzły z dziećmi.
- Poddiagramy można na mapie głównej łączyć strzałkami jak zwykłe węzły (np. **Połącz** między „Założeniami” a „Płatnością”).
- Poddiagram otwiera się w zakładce z własną kamerą, zaznaczeniem i stanem grup; ścieżka nawigacji prowadzi do poziomów nadrzędnych, a kliknięcie **Mapa projektu** wraca do korzenia.
- Nowy poddiagram tworzy przycisk **Dodaj poddiagram** na mapie w trybie edycji.

## Dlaczego
Jedna mapa daje jedno miejsce, z którego czyta się plan, założenia i pracę, oraz jedną rewizję: jeden szkic może objąć mapę główną i dowolną liczbę poddiagramów i zostaje zatwierdzony jako jedna rewizja. Osobne, niepowiązane diagramy rozbiłyby źródło prawdy.

## Skutki dla kodu i agentów
- Agent odkrywa strukturę przez `list_project_diagrams` (korzeń ma `id` null, potem nazwane diagramy, zwykłe węzły z dziećmi i zbiory założeń), czyta poziom przez `get_submap`, a zmienia przez `propose_map_change` z `parent` wskazującym węzeł nadrzędny (`null` = mapa główna).
- Serwer odrzuca zagnieżdżenie z cyklem i `parent`, którego nie ma w dokumencie.
- Widok **System** (model usług) nie jest drugą mapą: jest przechowywany jako elementy tego samego dokumentu mapy, pod grupą `system` na poziomie głównym, i dzieli z mapą szkice, recenzję, rewizje i historię. Od 2026-12-07 aplikacja otwiera się na Systemie, a dawna mapa z drzewem jest w menu dopiero po włączeniu ustawienia w **Twoich ustawieniach** („Pokaż w menu dawną mapę projektu, jej propozycje i historię”); link do mapy albo propozycji nadal ją otwiera.

## Granice i wyjątki
- Diagram sekwencji nie ma węzłów-dzieci: jego treść to komunikaty w polu `sequence`.
- Mapa założeń (`diagram_kind: assumptions`) zawiera tylko założenia i nazwane poddiagramy.
- Grupa nie otwiera osobnej zakładki — rozwija się na miejscu.
- Prompt planisty w panelu asystenta mówi, że rodzicem nazwanego diagramu jest `null`, zwykły węzeł albo diagram przepływu.

## W kodzie
- `internal/store/apply.go:13` — `validateTree`: brak cyklu, rodzic musi istnieć
- `internal/store/apply.go:121` — `validateDiagrams`: ograniczenia sekwencji i mapy założeń
- `internal/store/system.go:1` — opis Systemu jako elementów dokumentu mapy (`SystemRoot = "system"` w linii 31)
- `src/app.jsx:94` — `LEGACY_MAP_KEY`, ustawienie przywracające dawną mapę
- `src/app.jsx:799` — `openSubmap`, otwarcie poziomu w zakładce
- `src/mapHierarchy.mjs:48` — `opensDiagram`: co otwiera poddiagram, a co (grupa) nie
