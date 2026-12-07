---
id: z-przypiete
title: "Każde zadanie jest przypięte do mapy"
status: accepted
level: project
element: zg-zadania
place: "Założenia projektu"
---

# Każde zadanie jest przypięte do mapy

create_task wymaga co najmniej jednego istniejącego węzła albo strzałki. Szkic, który zostawiłby otwarte zadanie bez przypięcia, zostaje odrzucony.

## Co obowiązuje
- `create_task` wymaga `anchors`, czyli co najmniej jednego istniejącego węzła albo strzałki, których dotyczy praca. Bez przypięcia albo z nieistniejącym ID zadanie nie powstaje, a komunikat każe odczytać mapę przez `get_project_map`.
- Człowiek dodający zadanie na tablicy też musi wskazać element mapy (wystarczy tytuł i element).
- Przypięcie zmienia się później przez szkic mapy (operacja `update` typu `task` z `values.anchors`; to jedyna zmiana zadania możliwa w szkicu), przez edycję w oknie zadania albo przez propozycję `propose_task_change`. Każda z tych dróg wymaga co najmniej jednego elementu.
- Szkic, który usuwa elementy i zostawiłby otwarte (niezakończone) zadanie bez żadnego elementu, zostaje odrzucony z prośbą o wcześniejsze przypięcie zadania gdzie indziej albo jego zakończenie.
- Przywrócenie usuniętego zadania odrzuca się, gdy żaden z jego elementów już nie istnieje.

## Dlaczego
Żeby nikt nie tworzył zadań oderwanych od projektu i nie pracował nad czymś, czego mapa nie pokazuje. Przypięcie wiąże zadanie z założeniami jego elementów: na nich opiera się blokada wyniku i znacznik **Do ponownego sprawdzenia**, a zadanie widać przy karcie na mapie.

## Skutki dla kodu i agentów
- Gdy praca nie pasuje do żadnego elementu, agent nie tworzy zadania, tylko proponuje brakujący element przez `propose_map_change` albo pyta właściciela (`ask_owner`).
- Zadanie przypięte do kilku kart pojawia się przy każdej z nich i raz na tablicy.
- Kod usuwający elementy mapy musi zachować tę kontrolę w `Apply`.

## Granice i wyjątki
- Zakończone zadanie może stracić wszystkie przypięcia. Kontrola dotyczy też tylko zadań, które przed szkicem miały jakieś przypięcie.
- Adres elementu Systemu (`unit:…`) jest dozwolonym przypięciem i nie jest sprawdzany: zadanie zachowuje adres, nawet gdy model go już nie ma.

## W kodzie
- `internal/store/tasks.go:258` – `CreateTask`, wymagane `anchors`
- `internal/store/apply.go:500` – odrzucenie szkicu, który osieroca otwarte zadanie
- `internal/store/apply.go:406` – w szkicu zadanie zmienia tylko `anchors`
- `internal/team/tasks.go:165` – `checkAnchors` dla tablicy i edycji
- `internal/store/units.go:34` – `IsUnitAnchor`
