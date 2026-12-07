# Przepływ: kółko myszy powiększa jak na mapie

`t-przeplyw-kolko-zoom` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: medium
- Labels: laboratorium, widoki
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Sterowanie widokiem Przepływ ma działać tak samo jak mapa Tenetmap: kółko myszy powiększa i pomniejsza w miejscu wskaźnika, przeciąganie przesuwa widok. Zgłoszenie właściciela z 2026-12-05: w Przepływie kółko przewijało widok, a na mapie kółko robi zoom.

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›`, plik `przeplyw/main.js` (obsługa kółka i granice powiększenia). Atlas i Linie już powiększają kółkiem; Przekrój to przewijana strona i zostaje bez zmian. Aplikacja i mapa bez zmian.

## Acceptance criterion

W http://127.0.0.1:8780/przeplyw/ kółko myszy (i gest szczypania na touchpadzie) zmienia powiększenie wokół wskaźnika, przeciąganie przesuwa widok, a po oddaleniu widać widok z daleka z paskiem kroków. Sprawdzone w przeglądarce bez błędów na stronie.

## Result

Kółko myszy w Przepływie powiększa i pomniejsza w miejscu wskaźnika, jak na mapie Tenetmap, w Atlasie i w Liniach; przeciąganie przesuwa widok; szczypanie na touchpadzie też powiększa. Najmniejsze powiększenie zeszło z 0,12 do 0,06, żeby kółkiem dało się oddalić do całego przepływu.

Sprawdzenie w Chromium bez okna (`wheel_check.py`): kółko w dół 0,53 → 0,34 (widok z daleka, pasek kroków widoczny), w górę → 0,83, przeciągnięcie przesuwa o tyle, o ile przesunięto mysz, bez błędów na stronie. Zmiana tylko w `‹laboratorium widoków, poza repozytorium›/przeplyw/main.js` (laboratorium poza repozytorium).

## Log

**2026-12-05 22:47 · Claude · widoki** · created the task

**2026-12-05 22:47 · Claude · widoki** · claimed the task

**2026-12-05 22:47 · Claude · widoki** · decision, 10 min · `c-bdce2a9f800a`

> Kółko zachowuje się jak w Atlasie i Liniach (powiększenie `exp(-Δy · 0,0015)` wokół wskaźnika, przy szczypaniu na touchpadzie czulej), żeby wszystkie widoki płótna miały jedno sterowanie. Przewijania kółkiem nie zostawiam pod żadnym klawiszem, bo mapa też go nie ma.

**2026-12-05 22:47 · Claude · widoki** · submitted a result

> Kółko myszy w Przepływie powiększa i pomniejsza w miejscu wskaźnika, jak na mapie Tenetmap, w Atlasie i w Liniach; przeciąganie przesuwa widok; szczypanie na touchpadzie też powiększa. Najmniejsze powiększenie zeszło z 0,12 do 0,06, żeby kółkiem dało się oddalić do całego przepływu.
>
> Sprawdzenie w Chromium bez okna (`wheel_check.py`): kółko w dół 0,53 → 0,34 (widok z daleka, pasek kroków widoczny), w górę → 0,83, przeciągnięcie przesuwa o tyle, o ile przesunięto mysz, bez błędów na stronie. Zmiana tylko w `‹laboratorium widoków, poza repozytorium›/przeplyw/main.js` (laboratorium poza repozytorium).

**2026-12-07 18:58 · Local reviewer** · accepted the result
