---
id: z-wlasne-typy
title: "Projekt definiuje własne typy węzłów"
status: proposed
level: project
element: zg-mapa
place: "Założenia projektu"
---

# Projekt definiuje własne typy węzłów

Użytkownicy dobierają typom ikony i kolory, żeby diagram sekwencji, aktywności i inne konwencje miały własną legendę.

## Co obowiązuje
To propozycja, nie obowiązujące założenie: agentów nie wiąże i nie trafia do spisu wiążących założeń. Plan: użytkownicy mają móc definiować własne typy węzłów i dobierać im ikony oraz kolory dla danego projektu. Projekt definiuje typy z ikoną i kolorem, legenda i formularz korzystają z tej listy, a MCP ją udostępnia. Dzięki temu diagram sekwencji, diagram aktywności i inne konwencje mogą mieć własną legendę.

## Dlaczego
Planowane rozszerzenie z decisions.md, etap B planu. Stała lista typów (start, czynność, decyzja, koniec, koniec z blokadą, założenie, notatka, grupa, diagram) nie oddaje konwencji z różnych dziedzin, a Tenetmap ma być narzędziem ogólnego zastosowania.

## Skutki dla kodu i agentów
- Dziś typy są zapisane na stałe w dwóch miejscach: lista dozwolonych typów na serwerze i lista z ikonami w interfejsie. Agent może używać tylko tych typów; serwer odrzuci inny.
- Lista odbioru etapu B: „Dodaję typ «Ekran» z własną ikoną. Legenda go pokazuje, a agent tworzy taki węzeł przez MCP”.

## Granice i wyjątki
- Widok **System** dodał cztery nowe typy (`service`, `process`, `thread`, `function`), ale są wbudowane w aplikację, a nie definiowane przez projekt — nie realizują tej propozycji.
- Legenda u dołu mapy już dziś pokazuje tylko symbole widoczne na danym poziomie.

## W kodzie
- `internal/store/common.go:28` — `NodeTypes`, stała lista typów na serwerze
- `src/nodeTypes.js:4` — `nodeTypes`, typy z ikonami w interfejsie
- `src/submaps.mjs:236` — `visibleNodeTypes`, typy do legendy poziomu
