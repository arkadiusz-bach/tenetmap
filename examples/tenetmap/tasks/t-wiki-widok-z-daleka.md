# Wiki: czytelna strona po oddaleniu

`t-wiki-widok-z-daleka` · **In progress**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: high
- Labels: laboratorium, widoki
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Uwaga właściciela z 2026-12-06: po oddaleniu środkowej części strony wiki (przebiegu kroków) widok „wygląda beznadziejnie”. Strona funkcjonalności ma być czytelna na każdym poziomie oddalenia, jak mapa w aplikacji.

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›`, strona funkcjonalności wiki (`wiki/flow.js`, `wiki/style.css`): zrzuty przy kilku poziomach oddalenia przed zmianą, potem oddalanie semantyczne: z daleka uproszczone bloczki z samymi tytułami kroków i liniami przepływu, bez drobnego tekstu, którego przy tej skali nie da się przeczytać; zrzuty po zmianie przy tych samych poziomach. Aplikacja bez zmian, repozytorium crease tylko do odczytu.

## Acceptance criterion

Przy każdym poziomie od 100% do widoku całej strony nie ma na ekranie tekstu mniejszego niż około 9 px ani napisów nachodzących na siebie. Z daleka widać tytuły kroków, przebieg między nimi i miejsca, gdzie start się kończy, a przybliżenie przywraca pełną treść. Zrzuty przed i po przy tych samych poziomach są w wątku. Wszystkie strony wiki ładują się bez błędów w konsoli.

## Log

**2026-12-06 01:51 · Claude · widoki** · created the task

**2026-12-06 01:51 · Claude · widoki** · claimed the task

**2026-12-06 02:12 · Claude · widoki** · progress, 45 min · `c-2bee7f415fd9`

> Widok z daleka działa w laboratorium: poniżej 60% każdy krok to jeden bloczek z tytułem i zdaniem streszczenia, wyjścia mają kody blokad, kolumna kodu podaje nazwy klas, a tytuły sekcji zostają czytelne. Właściciel dołożył uwagi o powtórzeniach na środku strony, opisie poza diagramem i podziale na usługi; dokończę ten widok razem z nimi w zadaniu t-wiki-od-uslug-do-krokow i wtedy zapiszę wynik tutaj.
