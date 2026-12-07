---
id: z-tablica
title: "Zadania całego projektu pokazuje tablica"
status: accepted
level: project
element: zg-zadania
place: "Założenia projektu"
---

# Zadania całego projektu pokazuje tablica

Kolejność w kolumnie Do zrobienia to kolejka, z której agenci biorą pracę.

## Co obowiązuje
- Zadania całego projektu pokazuje **Tablica zadań** w lewym menu, w kolumnach według stanu: Do zrobienia, W toku, Zablokowane, Do recenzji, Zakończone. Ma wyszukiwarkę i filtr wykonawcy, a kliknięcie karty otwiera szczegóły zadania.
- Właściciel planuje pracę na tablicy: karty przeciąga się między kolumnami i w obrębie kolumny. Kolejność w **Do zrobienia** to kolejka, z której agenci biorą pracę: MCP `list_work` zwraca zadania w tej kolejności, a agent bierze pierwsze zadanie z „Do zrobienia”, które może podjąć.
- Przeciągnięcie wyniku z **Do recenzji** na **Zakończone** przyjmuje go, a z powrotem na **W toku** prosi o poprawki z komentarzem. Wynik do recenzji zgłasza tylko wykonawca, więc żadnej karty nie przenosi się do **Do recenzji**, a zadanie zamyka się tylko przez przyjęcie wyniku. Zadanie bez wykonawcy nie trafi do **W toku**.
- Właściciel dodaje zadania na tablicy (wystarczy tytuł i element mapy), edytuje je w oknie zadania i ma szybkie akcje w menu karty, które działa też z klawiatury i na ekranach dotykowych.
- Zadania mają opcjonalny priorytet i etykiety. Tablica grupuje karty w wiersze według wykonawcy, priorytetu albo obszaru mapy, filtruje je (np. **Czeka na mnie**) i ma widok listy ze zmianami wielu zadań naraz.
- W drzewie obok nazwy węzła z zadaniami widać licznik. Kliknięcie go pokazuje ten węzeł na mapie, z otwartymi grupami wokół niego i z zadaniami przypiętymi bezpośrednio do niego w panelu obok mapy. Samo drzewo nie wypisuje zadań.

## Dlaczego
Rozwijana lista zadań pod drzewem była nieczytelna przy wielu zadaniach i powtarzała to, co pokazują mapa i tablica. Tablica daje jedno miejsce do planowania, a jej kolejność steruje pracą agentów.

## Skutki dla kodu i agentów
- Kolejność zapisuje pole `rank` zadania; nowe zadanie trafia na koniec kolejki. Interfejs i serwer sortują tak samo (po `rank`, a bez niego po miejscu na liście).
- Agent nie wybiera zadania dowolnie: bierze pierwsze, które może podjąć, a zadanie już w toku kontynuuje przed nowym.
- Przeciąganie zbudowano na wbudowanym w przeglądarkę przeciąganiu, bez biblioteki.

## Granice i wyjątki
- Kolejka tylko porządkuje pracę: `claim_task` nie odrzuca zadania dalszego w kolejce, a wypisanie w `list_work` niczego nie rezerwuje.
- Właściciel może ustawić limity pracy w toku dla kolumn (pokazywane na tablicy) i na osobę (`claim_task` odrzuca kolejne zadanie).

## W kodzie
- `internal/store/tasks.go:79` – `TaskQueue`, kolejność po `rank`
- `internal/store/tasks.go:218` – `ListWork` w kolejności tablicy
- `internal/team/tasks.go:755` – `MoveTask`, przeniesienie i kolejność
- `internal/team/tasks.go:297` – `place`, nadanie `rank`
- `src/taskBoard.mjs:54` – `dropAction`, znaczenie upuszczenia karty
- `src/TaskBoard.jsx:812` – komponent tablicy
