---
id: z-poddiagram
title: "Każdy węzeł może mieć poddiagram"
status: accepted
level: project
element: zg-mapa
place: "Założenia projektu"
---

# Każdy węzeł może mieć poddiagram

Mapę można dowolnie zagnieżdżać. Poddiagram otwiera się w zakładce z własną kamerą.

## Co obowiązuje
- Każdy węzeł może zawierać pełny poddiagram z węzłami i przejściami, a każdy węzeł poddiagramu — kolejny. Użytkownik może wejść także na pusty poziom i dodać pierwszy krok (formularz ma już ustawiony właściwy węzeł nadrzędny).
- Poddiagram otwiera się w zakładce nad mapą. Każda zakładka ma własną kamerę, zaznaczenie, otwarty panel i stan grup; powrót do zakładki odtwarza jej położenie, powiększenie i zaznaczenie. Lista otwartych zakładek zostaje w bieżącej karcie przeglądarki.
- Zwinięta grupa, diagram i karta z poddiagramem mają przy każdym powiększeniu przycisk wejścia do środka. Podwójne kliknięcie karty z poddiagramem otwiera go. Węzły z dziećmi mają też przycisk **Poddiagram** na karcie.
- Ścieżka nawigacji nad mapą prowadzi do poziomów nadrzędnych.

## Dlaczego
Projekt ma jedną mapę, a szczegóły obszarów chowa się w poddiagramach zamiast w osobnych plikach. Własna kamera zakładki pozwala przełączać się między poziomami bez gubienia miejsca, w którym się czytało.

## Skutki dla kodu i agentów
- Agent tworzy poddiagram, dodając węzły z `parent` równym ID węzła nadrzędnego w `propose_map_change`; czyta go przez `get_submap`.
- Jeden szkic może dodać rodzica, węzły w jego poddiagramie i strzałki między nimi; całość publikuje jedno zatwierdzenie.

## Granice i wyjątki
- Diagram sekwencji nie ma węzłów-dzieci (komunikaty są w polu `sequence`), a mapa założeń przyjmuje tylko założenia i nazwane poddiagramy.
- Grupa rozwija się na miejscu i nie otwiera zakładki.
- W widoku **System** zagnieżdżenie jest stałe: usługa → proces → wątek → funkcja → kroki; serwer sprawdza typ rodzica. Dowolne zagnieżdżanie dotyczy mapy, która od 2026-12-07 jest w menu dopiero po włączeniu ustawienia w **Twoich ustawieniach**.

## W kodzie
- `src/app.jsx:799` — `openSubmap`, przejście na poziom i odtworzenie stanu zakładki
- `src/app.jsx:502` — `cameraKey`, kamera osobno dla każdego poziomu
- `src/app.jsx:796` — `rememberTab`, zapis zaznaczenia i panelu zakładki
- `src/MapTabs.jsx:6` — pasek zakładek
- `internal/store/apply.go:121` — `validateDiagrams`, wyjątki sekwencji i mapy założeń
- `internal/store/system.go:43` — `systemParents`, stałe zagnieżdżenie Systemu
