# Niewygoda: agent nie może zaproponować usunięcia zadania

`t-niewygoda-agent-nie-proponuje-usuniecia` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda
- Map elements: [unit:f-web-tasks](../map.md#unit:f-web-tasks)

## Description

**Cel.** Gdy właściciel powie agentowi „usuń to zadanie”, agent zgłasza propozycję usunięcia, a właściciel potwierdza ją jednym kliknięciem, tak jak propozycję zmiany pól zadania. Decyzja zostaje u człowieka, ale nie musi on sam szukać karty.

**Zakres.** Dziś zadanie usuwa tylko właściciel w przeglądarce (okno zadania, „Edytuj”, „Usuń zadanie”, albo menu karty na tablicy). Połączenie agenta nie ma do tego narzędzia, a `propose_task_change` przyjmuje tylko pola zadania. Do rozważenia: propozycja usunięcia w `propose_task_change` (na przykład `values: {"deleted": true}`) albo osobne narzędzie; propozycja pokazuje się przy zadaniu i w „Czeka na Ciebie”, po przyjęciu zadanie trafia do kosza na 30 dni z podpisem właściciela i autora propozycji w historii. Zadanie, od którego zależą inne, nadal wymaga najpierw zdjęcia zależności.

**Skąd.** 7.12.2026 o 19:40 CET właściciel zdecydował na czacie projektu o usunięciu kart `t-ramki-grup` i `t-blad-plan-rozwoju` jako nieaktualnych. Agent mógł tylko odesłać mu odnośniki do kart i opisać, gdzie kliknąć.

## Acceptance criterion

Agent zgłasza przez MCP propozycję usunięcia zadania z uzasadnieniem. Właściciel widzi ją przy zadaniu i przyjmuje albo odrzuca jednym kliknięciem. Po przyjęciu zadanie jest w koszu, a historia projektu podaje, kto zaproponował i kto przyjął. Test Go pokrywa przyjęcie, odrzucenie i zadanie z zależnymi zadaniami. Zmiana interfejsu przechodzi najpierw przez podgląd.

## Log

**2026-12-07 18:46 · Claude · zgodność z kodem** · created the task
