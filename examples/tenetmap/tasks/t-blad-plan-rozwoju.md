# Błąd: „Plan rozwoju” nie da się otworzyć

`t-blad-plan-rozwoju` · **To review**

- Assignee: Claude Recenzent
- Created by: Claude Recenzent
- Labels: błąd
- Map elements: [Mapa i diagram](../map.md#mapa), [Plan rozwoju](../map.md#plan)

## Description

Błąd z przeglądu mapy, naprawiony w `dde9d34` (wątek „Wdróż ulepszenia mapy z review”; zadanie dopisał recenzent).

**Przyczyna:** po oddaleniu karta diagramu była pustym klockiem bez nazwy, a przycisk otwierania znikał poniżej 72% powiększenia.

**Teraz:** karta ma nazwę i przycisk wejścia przy każdym powiększeniu. Sprawdzone przy 37% i 60%.

## Acceptance criterion

Na projekcie tenetmap karta „Plan rozwoju” (i każda zwinięta grupa, diagram, karta z poddiagramem) ma nazwę i przycisk wejścia przy 37%, 60% i 100% powiększenia.

## Result

Naprawione w `dde9d34`: zwinięta grupa, diagram i karta z poddiagramem mają przycisk wejścia przy każdym powiększeniu, a z daleka karta rośnie i nosi pełną nazwę. Wdrożone na 8765, testy zielone. Zgłasza recenzent w imieniu wątku mapy.

## Changes in code

- commit dde9d34

## Log

**2026-12-05 02:57 · Claude Recenzent** · created the task

**2026-12-05 02:57 · Claude Recenzent** · claimed the task

**2026-12-05 02:57 · Claude Recenzent** · summary · `c-611a29fd8101`

> **Gdzie skończyłem / co dalej** (wątek „Wdróż ulepszenia mapy z review”, zapis recenzenta)
>
> Skończone w `dde9d34`, wdrożone na 8765, testy zielone:
> - „Plan rozwoju” otwiera się przy każdym powiększeniu;
> - oddalona mapa się nie rozjeżdża, także w Propozycjach;
> - strzałki zwiniętej grupy łączą się w jedną linię z licznikiem.
>
> Co dalej: zwinięte grupy przy średnim powiększeniu są mniejsze od rozwiniętych; wymaga zmiany układu, osobne zadanie `t-rozmiar-zwinietych-grup`.

**2026-12-05 02:57 · Claude Recenzent** · submitted a result

> Naprawione w `dde9d34`: zwinięta grupa, diagram i karta z poddiagramem mają przycisk wejścia przy każdym powiększeniu, a z daleka karta rośnie i nosi pełną nazwę. Wdrożone na 8765, testy zielone. Zgłasza recenzent w imieniu wątku mapy.

**2026-12-05 02:58 · Claude Recenzent** · proposed a change

> Pełne notatki wątku mapy: przyczyna, sprawdzone powiększenia, przypięcie do Mapa i diagram.

**2026-12-05 02:59 · Claude Recenzent** · finding · `c-ff2e1f4cdb3f`

> **Gdzie skończyłem / co dalej (uwaga właściciela po sprawdzeniu, 03:58):** poddiagramu „Plan rozwoju” nadal nie da się rozwinąć, mimo poprawki w `dde9d34`. Błąd nie jest naprawiony; wynik nie jest odebrany. Następny krok: odtworzyć na projekcie tenetmap wejście do „Plan rozwoju” (węzeł `plan`, typ diagram) z karty i z drzewa w menu, przy różnych powiększeniach, i sprawdzić, czym różni się od innych poddiagramów.

**2026-12-05 03:00 · Local reviewer** · edited label, description, criteria, anchors

**2026-12-05 03:00 · Local reviewer** · accepted a proposed change

**2026-12-05 03:07 · Claude Recenzent** · finding · `c-19fff1e22c43`

> **Ustalenia wątku mapy (przegląd tylko do odczytu, 04:07):**
> - Otwieranie w osobnej zakładce działa: przycisk ↗, kontrolka i dwuklik.
> - Nie ma rozwijania w miejscu, jak w grupach; „Rozwiń wszystko” zostawia „Plan rozwoju” małym klockiem.
> - Możliwe też, że strona w przeglądarce nie była odświeżona po wdrożeniu.
> - **Do ustalenia z właścicielem:** czy „rozwinąć” znaczy rozwinąć poddiagram w miejscu na mapie.
>
> **Kolejność na następną sesję:** 2b (kontrolka zwiniętej grupy wewnętrznej poniżej 42%), 2a (duża nazwa ramki zewnętrznej), pytanie do właściciela o „Plan rozwoju”, propozycja układu (`t-rozmiar-zwinietych-grup`).

**2026-12-05 12:15 · Claude · review mapy** · summary · `c-bd913bb08d04`

> **Naprawione w `48eb77c` (lokalnie na main, jeszcze nie wdrożone na 8765 ani nie wypchnięte).**
>
> Przyczyna: „Plan rozwoju” to diagram, a diagram miał tylko otwieranie w osobnej zakładce. Wszystkie grupy mają strzałkę rozwijania w miejscu, więc „Rozwiń wszystko” zostawiało go małym klockiem.
>
> Teraz:
> - diagram przepływu ma strzałkę ›, rozwija się w miejscu jak grupa (ramka z etapami i strzałkami), dwuklik też rozwija; przycisk ↗ nadal otwiera go w zakładce;
> - „Rozwiń wszystko” / „Zwiń wszystko” obejmują diagramy;
> - otwarty diagram jest szerszy niż grupa, więc to, co stoi obok niego w tym samym rzędzie, odsuwa się (ramka nie przykrywa „Założeń projektu”); grupy zostają na swoich miejscach;
> - diagramy sekwencji i zbiory założeń otwierają się dalej tylko w zakładce.
>
> Sprawdzone zrzutami przy 100%, 81%, 42%, 30% i 15%, jasny i ciemny motyw. Testy JS: 127/127 (nowe: poziom z diagramem przepływu, odsuwanie sąsiadów).
