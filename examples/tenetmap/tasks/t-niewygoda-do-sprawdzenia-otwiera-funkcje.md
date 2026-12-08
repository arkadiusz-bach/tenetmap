# Niewygoda: nazwa kroku w ramce „Do ponownego sprawdzenia” otwiera Funkcje zamiast kroku

`t-niewygoda-do-sprawdzenia-otwiera-funkcje` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, interfejs
- Map elements: [unit:f-web-tasks](../map.md#unit:f-web-tasks)

## Description

**Cel.** Kliknięcie nazwy elementu w ramce „Do ponownego sprawdzenia” okna zadania otwiera ten element w Systemie, tak jak przypięcie zadania.

**Zakres.** `src/app.jsx` (`showInSystem`): dla identyfikatora bez przedrostka `unit:` aplikacja otwiera stronę „Funkcje”, chyba że element jest założeniem projektu. Wpisy `rules_drift` o założeniach kroków i usług podają identyfikator elementu Systemu bez przedrostka (na przykład `k-srv-main-start-1`), więc klik prowadzi na „Funkcje”, a nie do kroku. Od poprawki `da2f09b` wpis może też dotyczyć usuniętego kroku (pole `removed`): wtedy nazwa powinna być zwykłym tekstem albo prowadzić do szkicu, który krok usunął, z dopiskiem „usunięty”.

**Skąd.** Zauważone przy pracy nad `t-blad-blokada-wyniku-nowy-krok` (lektura kodu, bez próby w przeglądarce).

## Acceptance criterion

W oknie zadania z ramką „Do ponownego sprawdzenia” klik nazwy kroku albo usługi otwiera stronę tego elementu w Systemie. Wpis o usuniętym elemencie jest oznaczony jako usunięty i nie prowadzi w puste miejsce. Zmiana przechodzi najpierw przez podgląd.

## Log

**2026-12-07 19:09 · Claude · zgodność z kodem** · created the task
