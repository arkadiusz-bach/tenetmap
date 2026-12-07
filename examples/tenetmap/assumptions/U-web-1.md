---
id: U-web-1
title: "Rysunki to własne komponenty React z SVG, bez nowej biblioteki."
status: accepted
level: service
element: u-web
place: "Aplikacja w przeglądarce"
state: in the code
source: "src/SystemPage.jsx:321, :520"
---

# Rysunki to własne komponenty React z SVG, bez nowej biblioteki.

Service [Aplikacja w przeglądarce](../system/web.md)

Diagramy wiki i Systemu rysujemy własnymi komponentami React, które składają SVG; nie dodajemy nowej biblioteki do rysowania.

## Co obowiązuje
- Plan wiki („Co powstaje”): trzy widoki wiki (spis projektu, strona funkcjonalności, strona danych) przenoszą wygląd z prototypu jako własne komponenty React z SVG, bez nowej biblioteki.
- Tak jest już zbudowana sekcja System na gałęzi `wiki-uslugi`: przegląd usług z wymianami, diagram usługi, aktywność funkcjonalności w pasmach i diagram sekwencji to funkcje w `src/SystemPage.jsx`, a przesuwanie i powiększanie daje własny `PanCanvas` wokół jednego `<svg>`.
- Obecne zależności frontendu to React 19, `@xyflow/react` (edytor mapy), Tiptap (edytor Markdown), `react-markdown`, `remark-gfm` i `lucide-react` (ikony); budowa przez esbuild.

## Dlaczego
- Preferencja właściciela: funkcje budujemy sami, a biblioteki tylko do wąskich widżetów, takich jak edytor Tiptap.
- Prototyp ma już sprawdzony wygląd (styl przepływu przyjęty przez właściciela), a rysunki mają powstawać z danych projektu.
- Licencje zależności (MIT, ISC, BSD-3-Clause) i rozmiar paczki pozostają pod kontrolą.

## Skutki dla kodu i agentów
- Nowy rysunek wiki: komponent React zwracający SVG, z klasami w `src/system.css` (jasny i ciemny motyw przez zmienne CSS).
- Nie dodawaj do `package.json` bibliotek do diagramów (np. Mermaid, D3, ELK) do rysowania w aplikacji. Mermaid w planie dotyczy tylko eksportu Markdown (`tenetmap export --md`), nie renderowania w aplikacji.
- Logikę układu trzymaj w czystych funkcjach `.mjs` (jak `src/system.mjs`), żeby testy w `tests/*.test.mjs` mogły ją sprawdzić.

## Granice i wyjątki
- Stan dziś: komponenty SVG Systemu są w kodzie; strony wiki (W1–W4) są w planie.
- Edytor mapy nadal stoi na `@xyflow/react`; to zastana biblioteka, nie nowa.
- Prototyp rysowania to około 93 KB kodu sprawdzonego tylko na Crease, dlatego każdy etap odbiera się na Crease i Tenetmap (plan wiki, ryzyka).

## W kodzie
- `src/SystemPage.jsx:321` `PanCanvas`: przesuwanie i zoom; `:428` element `<svg>`
- `src/SystemPage.jsx:520` `Overview`: usługi jako bloki, wymiany jako strzałki
- `src/SystemPage.jsx:610` `ServiceDiagram`
- `src/SystemPage.jsx:690` `Activity`: kroki w pasmach uczestników
- `src/SystemPage.jsx:742` `Sequence`: diagram sekwencji
- `package.json:8` lista zależności bez biblioteki diagramów
