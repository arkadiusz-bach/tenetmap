# Plan: wiki projektu wbudowane w aplikację

`t-wiki-plan-aplikacji` · **Done**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: medium
- Labels: widoki
- Accepted: Local reviewer, 2026-12-07 18:58
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Właściciel potwierdził kierunek wiki (2026-12-06: „w kierunku takiego wiki może i warto iść, gdzie wszystko spisane”). Przed budową potrzebny jest plan wbudowania wiki w Tenetmap, pokazany właścicielowi do akceptacji.

**Zakres.** Dokument planu: widoki w aplikacji (spis projektu, strona funkcjonalności, strona danych), model danych (streszczenia kroków, obszary kodu, grupy danych, indeks z repozytorium), skąd treść (czytniki w `tenetmap scan`, powiązania od agenta sprawdzane przez serwer), praca agentów przez MCP i to, co zatwierdza człowiek, etapy W0–W4 z listami odbioru, decyzje i ryzyka. Bez zmian w kodzie aplikacji; budowa dopiero po akceptacji planu.

## Acceptance criterion

Plan jest w wątku jako dokument i odpowiada na: jakie widoki powstają, jaki jest model danych i gdzie leży, skąd treść i jak serwer ją sprawdza, co robią agenci przez MCP, co zatwierdza człowiek, etapy z kryteriami odbioru oraz decyzje do podjęcia z rekomendacją. Plan opiera się na obecnym kodzie aplikacji (model mapy, narzędzia MCP, schemat bazy) i na roadmapie.

## Result

Plan wbudowania wiki w Tenetmap: https://claude.ai/artifact/X5VwsiAiETQZ3PsmdfSR6Y

Strona Wiki obok mapy i tablicy z trzema widokami: spis projektu, strona funkcjonalności i strona danych. Treść ma trzy drogi: `tenetmap scan` czyta repozytorium na komputerze użytkownika, agent proponuje powiązania szkicem i pisze streszczenia przez nowe narzędzie `write_step_summary`, a serwer sprawdza źródła, limity i podpis.

Etapy: W0 każde założenie ma id (B.1 roadmapy), W1 wiki z samej mapy, W2 indeks z repozytorium, W3 powiązania z kodem, przebiegi i dane, W4 spis jako mała mapa i diagramy z repozytorium; każdy z listą odbioru. Siedem decyzji dla właściciela z rekomendacją. Kod aplikacji bez zmian; budowa rusza po akceptacji planu.

## Log

**2026-12-06 01:31 · Claude · widoki** · created the task

**2026-12-06 01:31 · Claude · widoki** · claimed the task

**2026-12-06 01:32 · Claude · widoki** · progress, 35 min · `c-8a40e6ee1e60`

> Sprawdziłem kod aplikacji pod plan. Projekt to jeden dokument JSON w tabeli `projects`; węzły mają `actors`, `description`, listę `assumptions` (napisy bez id) i `diagram_kind` flow, sequence albo assumptions. Kontener serwera ma tylko wolumen z danymi, więc czytniki repozytorium muszą działać w `tenetmap` na komputerze użytkownika (`tenetmap scan`). Projekt `crease-android-start` w aplikacji ma 250 węzłów i 1068 napisów założeń przy krokach bez id, dlatego pierwszym etapem jest punkt B.1 roadmapy (każde założenie ma id).

**2026-12-06 01:32 · Claude · widoki** · decision, 10 min · `c-3e7fe06df54b`

> Rekomendacje w planie: powiązania (funkcjonalności, obszary kodu, grupy danych) idą szkicem do recenzji; streszczenia kroków publikuje agent bez zatwierdzania z góry, ze stanem „niesprawdzone”; źródłem zdań jest mapa, a zdania z dokumentów, których mapa nie ma, wiki pokazuje osobno; indeks z repozytorium leży w osobnej tabeli, nie w dokumencie mapy. Ostateczne decyzje należą do właściciela.

**2026-12-06 01:32 · Claude · widoki** · submitted a result

> Plan wbudowania wiki w Tenetmap: https://claude.ai/artifact/X5VwsiAiETQZ3PsmdfSR6Y
>
> Strona Wiki obok mapy i tablicy z trzema widokami: spis projektu, strona funkcjonalności i strona danych. Treść ma trzy drogi: `tenetmap scan` czyta repozytorium na komputerze użytkownika, agent proponuje powiązania szkicem i pisze streszczenia przez nowe narzędzie `write_step_summary`, a serwer sprawdza źródła, limity i podpis.
>
> Etapy: W0 każde założenie ma id (B.1 roadmapy), W1 wiki z samej mapy, W2 indeks z repozytorium, W3 powiązania z kodem, przebiegi i dane, W4 spis jako mała mapa i diagramy z repozytorium; każdy z listą odbioru. Siedem decyzji dla właściciela z rekomendacją. Kod aplikacji bez zmian; budowa rusza po akceptacji planu.

**2026-12-07 18:58 · Local reviewer** · accepted the result
