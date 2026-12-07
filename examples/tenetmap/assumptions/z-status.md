---
id: z-status
title: "Założenie ma status"
status: accepted
level: project
element: zg-zmiany
place: "Założenia projektu"
---

# Założenie ma status

Obowiązuje, Propozycja albo Nieaktualne. Agentów wiążą tylko obowiązujące. Nieaktualne zostaje na mapie jako historia decyzji.

## Co obowiązuje
- `accepted` (domyślny): zwykła karta. Obowiązuje: trafia do spisu na starcie sesji, do `get_rules`, `check_change` i blokady wyniku zadania. Tenetmap zapisuje ten status jako brak pola.
- `proposed`: przerywana ramka i znacznik „Propozycja”. Nie obowiązuje; spis wymienia takie założenia osobno jako propozycje.
- `superseded`: wyblakła, przekreślona karta i znacznik „Nieaktualne”. Nie obowiązuje; spis podaje następcę.
- Nieaktualnego założenia nie trzeba usuwać. Ustawia się `status` na `superseded`, następcę w `superseded_by` oraz `rationale` (dlaczego tak ustalono) i `decided` (data decyzji RRRR-MM-DD). Założenie zostaje na mapie jako historia decyzji, a agenci widzą, co je zastąpiło. Aby przyjąć propozycję, ustawia się `status` na `accepted`.
- W formularzu założenia te pola to **Status założenia**, **Data decyzji**, **Zastąpione przez** i **Uzasadnienie**. Inspektor pokazuje sekcję „Decyzja” z linkami do następcy i do założeń, które to założenie zastępuje.

## Dlaczego
Decyzje się zmieniają, a historia decyzji jest cenna: usunięte założenie nie mówi, co obowiązywało i dlaczego to zmieniono. Status pozwala też pokazać propozycję do dyskusji, która jeszcze nikogo nie wiąże.

## Skutki dla kodu i agentów
- `get_rules` bez filtrów zwraca tylko obowiązujące, a pozostałe wymienia w `not_binding`; w trybie `since_revision` te, które zmieniły się po rewizji N, są w `removed` ze statusem. Zapytanie o konkretne `ids` zwraca też nieobowiązujące, z ich statusem.
- `check_change` bierze pod uwagę tylko obowiązujące.
- Agent nie usuwa ani nie przepisuje po cichu założenia: w `propose_map_change` ustawia `superseded` z następcą albo `proposed` dla reguły do dyskusji. Zmiana statusu jest zmianą założenia i wymaga potwierdzenia w recenzji.

## Granice i wyjątki
- Status i następcę może mieć tylko węzeł typu założenie. Założenie z następcą musi mieć status `superseded`, następca musi być innym założeniem na mapie, a szkic usuwający założenie, które jest czyimś następcą, zostaje odrzucony.
- Listy `assumptions` przy krokach i strzałkach nie mają statusu: obowiązują zawsze.

## W kodzie
- `internal/store/common.go:44` – `RuleStatuses`
- `internal/store/project.go:219` – `Binding`, obowiązuje bez statusu albo z `accepted`
- `internal/store/apply.go:183` – `validateDecision`, reguły statusu i następcy
- `internal/store/apply.go:436` – `accepted` zapisywany jako brak pola
- `internal/store/rules.go:98` – `rules`, podział na obowiązujące i `not_binding`
- `internal/store/check.go:291` – `check_change` tylko dla obowiązujących
- `src/RuleStatus.jsx:7` – etykiety statusów w interfejsie
