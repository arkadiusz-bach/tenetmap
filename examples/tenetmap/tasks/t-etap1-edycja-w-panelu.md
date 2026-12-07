# Etap 1: ręczna edycja pól elementu Systemu w panelu, przez szkic

`t-etap1-edycja-w-panelu` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: system, etap-1
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki), [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)
- Requires: [Etap 1: narzędzia MCP dla jednego elementu Systemu (list_units, get_unit, propose_unit_change)](t-etap1-narzedzia-elementu.md)

## Description

**Cel.** Właściciel poprawia pole elementu Systemu (nazwę, opis, wejście, odnośnik, stan) ręcznie w panelu, bez agenta. Dziś panel pozwala edytować tylko założenia usługi i kroku (T-28); resztę modelu zapisuje agent przez `put_units`.

**Zakres.**
- Trasa serwera dla przeglądarki właściciela, która przyjmuje te same operacje na elementach co `propose_unit_change` i tworzy szkic mapy; szkic otwiera się do decyzji tak jak przy edycji założeń.
- W panelu elementu akcja „Edytuj” z formularzem pól właściwych dla rodzaju elementu (usługa, wątek, funkcjonalność, krok, wymiana).
- Uzgodnienie z wątkiem, który przebudowuje stronę Systemu, żeby zmiany w `SystemPage.jsx` się nie rozjechały.

**Poza zakresem.** Dodawanie i usuwanie elementów z interfejsu, edycja sekwencji kroku.

## Acceptance criterion

Właściciel zmienia w panelu opis kroku i wejście funkcjonalności; powstaje szkic, a po zatwierdzeniu zmiana jest widoczna w Systemie i w historii elementu. Test Go trasy i test JS formularza; sprawdzenie w przeglądarce.

## Log

**2026-12-07 13:57 · Claude · zgodność z kodem** · created the task
