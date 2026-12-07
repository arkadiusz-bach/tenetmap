---
id: z-aktor
title: "Uczestnik procesu to etykieta aktora"
status: accepted
level: project
element: zg-mapa
place: "Założenia projektu"
---

# Uczestnik procesu to etykieta aktora

Tytuł węzła opisuje czynność lub decyzję. Pole wykonawcy służy do przypisywania pracy nad projektem.

## Co obowiązuje
- Uczestnika procesu — osobę, zespół albo system — zapisuje się w polu **Aktorzy** węzła jako etykietę aktora z ikoną sylwetki, a nie w tytule. Przykład: tytuł „Płaci za zamówienie”, aktor „Klient”.
- Tytuł węzła nazywa czynność albo decyzję.
- Pole wykonawcy (`owner`, w formularzu **Właściciel**, z podpowiedzią „Osoba lub agent”) mówi, kto wykonuje pracę nad projektem przy tym elemencie, a nie kto uczestniczy w modelowanym procesie.
- Aktora widać przy tytule karty; filtr mapy pozwala wybrać zarówno aktorów, jak i tematy (etykiety), a wyszukiwanie znajduje element po aktorze.

## Dlaczego
Rozdzielenie trzech rzeczy — co się dzieje (tytuł), kto bierze w tym udział w procesie (aktor) i kto pracuje nad projektem (wykonawca) — pozwala filtrować mapę po uczestnikach i przypisywać pracę bez mieszania modelu procesu z organizacją zespołu.

## Skutki dla kodu i agentów
- W MCP uczestników zapisuje się w `values.actors`, a tematy w `values.tags`. Każda lista ma do 32 nazw po 1–48 znaków; powtórzenia bez względu na wielkość liter są pomijane, a `[]` czyści listę.
- Agent nie dopisuje uczestnika jako przedrostka tytułu („Klient: płaci…”); prompt planisty w panelu asystenta mówi to wprost.
- Przypisanie pracy nad zadaniem to `owner` w `create_task`, a nie aktor węzła.

## Granice i wyjątki
- Aktorzy dotyczą węzłów, nie strzałek.
- W karcie aktor i etykiety mają wspólny limit widocznych znaczników; reszta jest skrócona do „+N”.

## W kodzie
- `src/NodeTags.jsx:6` — znaczniki aktora z ikoną sylwetki i etykiet
- `src/MapEditor.jsx:347` — pole **Aktorzy** w formularzu; pole `owner` (**Właściciel**) w linii 417
- `src/tagFilter.mjs:4` — `mapTagIndex`, filtr po aktorach i etykietach
- `internal/agents/panel.go:310` — zasada w prompcie planisty
- `internal/mcp/spec.json:1069` — opis `actors` w `propose_map_change`
