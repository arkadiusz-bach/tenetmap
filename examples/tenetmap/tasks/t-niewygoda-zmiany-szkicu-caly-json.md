# Niewygoda: w zmianach szkicu zmiana jednego pola słownika pokazuje cały JSON przed i po

`t-niewygoda-zmiany-szkicu-caly-json` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, interfejs
- Map elements: [unit:f-web-review](../map.md#unit:f-web-review)

## Description

**Cel.** Na liście zmian szkicu Systemu widać, co się naprawdę zmieniło: dla pola, które jest słownikiem albo listą, tylko zmienione klucze i pozycje. Tytuł strony szkicu jest krótki.

**Zakres.** `src/SystemPage.jsx`, strona szkicu z tabelą „Element, Rodzaj, Zmiana, Przed, Po”:
1. Zmiana opisu jednego uczestnika w korzeniu Systemu (`participants.hdr.s`) pokazuje cały słownik 18 uczestników przekreślony i cały nowy, oba ucięte wielokropkiem, więc różnicy nie widać. To samo dotyczy list `lanes`, `seq` i `m`. Pokazać różnicę po kluczach słownika i po pozycjach listy, a pełne wartości po rozwinięciu.
2. Tytułem strony jest całe uzasadnienie szkicu („Szkic: …”), więc długie uzasadnienie agenta zajmuje kilka linii nagłówka. Tytuł skracać, a pełny tekst pokazać niżej.

Zmiana UI: najpierw podgląd 8790. Osobno, w etapie 1b: opisy `propose_unit_change` i `propose_map_change` mają mówić, że `reason` jest tytułem szkicu i ma być krótki.

**Skąd.** Zauważone 7.12 przy szkicu hooków c8031e0c: wersja 1 miała uzasadnienie 611 znaków, wersja 2 jest skrócona.

## Acceptance criterion

W szkicu, który zmienia jedno pole uczestnika w korzeniu, wiersz „System” pokazuje tylko ten klucz z wartością przed i po. Tytuł strony szkicu mieści się w dwóch liniach przy 1440 px. Zrzuty przed i po.

## Log

**2026-12-07 18:18 · Claude · zgodność z kodem** · created the task
