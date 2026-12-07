---
id: U-web-3
title: "Jasny i ciemny motyw; czytelny widok z daleka."
status: accepted
level: service
element: u-web
place: "Aplikacja w przeglądarce"
state: from the plan
source: "Ustalenia 6.12, pkt 7"
---

# Jasny i ciemny motyw; czytelny widok z daleka.

Service [Aplikacja w przeglądarce](../system/web.md)

Wiki i System działają w jasnym i ciemnym motywie, a po oddaleniu diagram zostaje czytelny: widać duże nazwy i liczby zamiast drobnego tekstu.

## Co obowiązuje
- Ustalenia z nocy 6 grudnia 2026, pkt 7: po oddaleniu zostają duże tytuły usług, wątków i kroków oraz liczby, bez drobnego tekstu (zoom semantyczny), w jasnym i ciemnym motywie.
- Motyw wybiera się w aplikacji: jasny, ciemny albo systemowy (`prefers-color-scheme`); wybór zapisuje `localStorage`, a aplikacja ustawia `data-theme` na `<html>`. Kolory Systemu są zmiennymi CSS z osobnym zestawem dla `:root[data-theme='dark']`.
- Dziś zoom semantyczny ma przegląd usług: gdy skala spada poniżej 0,5, SVG dostaje klasę `far`; elementy `.farv` pokazują wtedy duże nazwy (rozmiar liczony jako 15/skala), a drobny tekst `.near` znika.
- Pozostałe diagramy przy dopasowaniu do szerokości nie schodzą poniżej skali 0,72 (`READABLE`) i przesuwają się w bok.

## Dlaczego
- Duży projekt ogląda się z daleka; drobny tekst przy małej skali jest nieczytelny i zasłania strukturę.
- Właściciel pracuje w obu motywach, a roadmapa wymienia jasny i ciemny motyw jako coś, co już działa na mapie.

## Skutki dla kodu i agentów
- Nowy element diagramu dostaje kolory ze zmiennych CSS z wersją ciemną, nie kolory wpisane na stałe w SVG.
- Tekst, który ma być widoczny z daleka, oznacz `farv`, a szczegóły `near`; sprawdź oba motywy i małą skalę na zrzutach.

## Granice i wyjątki
- Stan dziś: oba motywy działają w całej aplikacji; zoom semantyczny tylko na przeglądzie usług. Wiki z planu W4 („widok z daleka”) i zoom semantyczny na diagramach usług, aktywności i sekwencji jeszcze nie istnieją.
- Laboratorium `‹laboratorium widoków, poza repozytorium›` ma swoje prototypy; ta reguła dotyczy aplikacji.

## W kodzie
- `src/app.jsx:713` ustawienie `data-theme` z wyboru albo z systemu
- `src/system.css:16` kolory Systemu dla ciemnego motywu
- `src/SystemPage.jsx:354` klasa `far` poniżej skali 0,5 i rozmiar `--fs`
- `src/SystemPage.jsx:285` `READABLE = 0.72`
- `src/system.css:321` style `.farv` i `.near` przy oddaleniu
