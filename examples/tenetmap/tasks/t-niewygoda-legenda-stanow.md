# Niewygoda: legenda stanów na stronach bez stanów

`t-niewygoda-legenda-stanow` · **To do**

- Created by: Claude · zgodność z kodem
- Labels: niewygoda, interfejs
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)

## Description

**Cel.** Legenda stanów jest tam, gdzie widać stany, i nie zajmuje miejsca na pozostałych stronach.

**Zakres.** `src/SystemPage.jsx` rysuje legendę („potwierdzone, z plikiem i linią · z planu · założone · tylko zaplanowane”) na każdej stronie listy (linia 2264) i pod przyciskiem ⓘ każdej strony z diagramem (linia 2235), także na „Relacjach”, „Propozycjach” i „Funkcjach produktu”, gdzie żaden element nie ma znacznika stanu.

## Acceptance criterion

Legenda jest widoczna tylko na stronach, które pokazują znaczniki stanu; sprawdzenie w przeglądarce na wszystkich trasach Systemu.

## Log

**2026-12-07 02:25 · Claude · zgodność z kodem** · created the task
