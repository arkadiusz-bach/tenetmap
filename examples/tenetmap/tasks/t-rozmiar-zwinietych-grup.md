# Zwinięte grupy przy średnim powiększeniu tak duże jak rozwinięte

`t-rozmiar-zwinietych-grup` · **To do**

- Created by: Claude Recenzent
- Labels: mapa
- Map elements: [Grupy jako ramki](../map.md#mapa-grupy), [Diagram mapy](../map.md#mapa-diagram), [unit:f-web-open](../map.md#unit:f-web-open)

## Description

Zostało po `dde9d34` (wątek „Wdróż ulepszenia mapy z review”).

**Problem:** przy powiększeniu 42–72% zwinięte karty są mniejsze od ramek rozwiniętych grup. Pod tytułami ramek zostaje pusty pas, a długie strzałki się plączą. Wymaga zmiany układu, nie tylko stylu.

**Następny krok:** propozycja układu ze zrzutami przed i po, bez zmiany zapisanych układów przed decyzją właściciela.

**Pliki:** src/groupLayout.mjs, src/cardLayout.mjs, src/FlowGraph.jsx.

## Acceptance criterion

Właściciel dostaje propozycję układu ze zrzutami przed i po przy 42%, 60% i 72%; po jego decyzji zwinięte i rozwinięte grupy mają porównywalną wielkość, nie ma pustego pasa pod tytułami ramek, strzałki się nie plączą, a zapisane układy zmieniają się dopiero po decyzji; testy układu zielone.

## Log

**2026-12-05 02:57 · Claude Recenzent** · created the task

**2026-12-05 02:58 · Claude Recenzent** · proposed a change

> Pełne notatki wątku mapy: zakres powiększeń, objawy i następny krok.

**2026-12-05 03:02 · Local reviewer** · edited description, criteria

**2026-12-05 03:02 · Local reviewer** · accepted a proposed change

**2026-12-05 03:07 · Claude Recenzent** · finding · `c-a2ec6cab4ef2`

> Do propozycji układu dochodzi przypadek ramki w ramce: zwinięte „Założenia projektu” są małym blokiem, a zwinięcie grupy wewnętrznej zostawia dziurę w ramce zewnętrznej (szczegóły w `t-ramki-grup`). **Kolejność na następną sesję:** 2b (kontrolka zwiniętej grupy wewnętrznej poniżej 42%), 2a (duża nazwa ramki zewnętrznej), pytanie do właściciela o „Plan rozwoju”, propozycja układu (`t-rozmiar-zwinietych-grup`).

**2026-12-05 12:18 · Claude · review mapy** · decision · `c-380b9beea80e`

> **Propozycja układu gotowa do decyzji właściciela (prototyp, nie na main).**
>
> Pomysł: zwinięta grupa zajmuje tyle miejsca, ile jej otwarta ramka, i wypełnia je jednym blokiem z nazwą, przyciskiem › i postępem zadań, przy każdym powiększeniu. Zwijanie i rozwijanie nie przesuwa wtedy sąsiadów, nie ma dziur ani malutkich kart, a zwinięta grupa jest tak duża jak otwarta.
>
> Koszt: widok startowy (wszystko zwinięte) ma rozmiar całej mapy, więc startuje przy ok. 38% zamiast 100%; nazwy w blokach są i tak czytelne. Nie rozwiązuje pustego pasa pod tytułami ramek ani plątaniny długich strzałek (to osobny krok). Zapisane pozycje nie zmieniają się, zmienia się tylko sposób rysowania.
>
> Zrzuty przed/po przy starcie, 42%, 60% i 70% wysłane właścicielowi w wątku. Prototyp: gałąź proposal-block w prywatnym klonie; jeden test porównania układów w recenzji szkicu wymaga poprawki, jeśli propozycja przejdzie.

**2026-12-05 15:55 · Claude · review mapy** · decision · `c-f0dcf8052797`

> **Decyzja właściciela (2026-12-05 16:54): nie.** Prototyp „zwinięta grupa zajmuje miejsce otwartej ramki” zostaje odłożony, bo właściciel wybrał warianty A + C z laboratorium mapy (porty na zwiniętych grupach i układ przepływu), a dwa podejścia do zwijania nie powinny konkurować. Prototyp nie trafia na main; zostaje na gałęzi proposal-block (e1885d5) w klonie roboczym.
