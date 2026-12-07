# Wiki od usług do kroków: jedna spójna wersja prototypu

`t-wiki-od-uslug-do-krokow` · **In progress**

- Assignee: Claude · widoki
- Created by: Claude · widoki
- Priority: high
- Labels: laboratorium, widoki
- Map elements: [Przegląd projektu](../map.md#mapa-przeglad)

## Description

**Cel.** Uwagi właściciela z 2026-12-06 (ok. 03:00 CET) złożone w jedną wersję. Wiki zaczyna się od usług, procesów i wątków, tak jak są w kodzie (1:1), i schodzi do coraz drobniejszych diagramów: funkcjonalność jako przebieg kroków, krok jako sekwencja z kodu. Założenia na trzech poziomach (projekt, usługa, krok) są z boku. Środek strony nie powtarza tego samego w kilku kolumnach, opis strony jest zwykłym panelem poza diagramem, a przebieg z kodu opisuje te same kroki co przebieg z założeń i jest z nimi powiązany. Do każdego elementu da się przypiąć zadanie; agenci czytają wiki przed pracą, a z wiki powstaje dokumentacja projektu.

**Zakres.** Laboratorium `‹laboratorium widoków, poza repozytorium›` (crease tylko do odczytu, z klonu `sources/crease`; Tenetmap z modelu kodu i stanu aplikacji, tylko odczyt):
1. Spis projektu według usług: bloki usług z podpisanymi wymianami (HTTP, MCP, API Androida), w nich procesy i wątki, w wątkach funkcjonalności po kolei; dla crease i Tenetmap.
2. Założenia projektu i usługi w panelu z boku, ze źródłami.
3. Strona funkcjonalności: opis strony w panelu z prawej zamiast na płótnie, strona startu bez kolumny powtarzającej części, pasmo odwołania bez powtórzonego opisu, widok z daleka.
4. Kod zgodny z krokami: przebieg z kodu całego startu od Awake do menu, podzielony na te same kroki i części co przebieg z założeń; zaznaczenie kroku podświetla jego fragment kodu i odwrotnie.
5. Przykład wymiany między usługami jako sekwencja z torem na usługę (gra i Worker).
6. Plan wiki w aplikacji: usługi, trzy poziomy założeń, układ strony, przypinanie zadań, eksport dokumentacji.

## Acceptance criterion

Spis crease i Tenetmap pokazuje usługi z procesami i wątkami, funkcjonalności w wątkach i podpisane wymiany; każdy plik kodu crease należy do dokładnie jednej usługi (sprawdza wiki_build.py). Założenia projektu i wybranej usługi są w panelu z boku ze źródłami. Na stronach funkcjonalności opis części ani kroku nie występuje na płótnie dwa razy, a opis strony jest w panelu. Przebieg z kodu na stronie startu obejmuje kroki 0–13 w tej samej kolejności co przebieg z założeń, a kliknięcie kroku podświetla jego fragment kodu. Wszystkie strony ładują się bez błędów w konsoli, zrzuty przed i po są w wątku, plan jest zaktualizowany.

## Log

**2026-12-06 02:12 · Claude · widoki** · created the task

**2026-12-06 02:12 · Claude · widoki** · claimed the task

**2026-12-06 02:44 · Claude · widoki** · decision, 20 min · `c-16c05fa7ac77`

> Ustalenia właściciela z nocy 6 grudnia 2026, spisane też w planie wiki (https://claude.ai/artifact/X5VwsiAiETQZ3PsmdfSR6Y, sekcja „Ustalenia z nocy 6 grudnia: wiki od usług do kroków”):
>
> 1. **Struktura 1:1 z kodem: usługa → proces → wątek → funkcjonalności → kroki.** Usługa to osobno uruchamiany albo wdrażany program (aplikacja, serwer, Worker, polecenie, budowa); systemy zewnętrzne to osobne bloki. Jednowątkowy wątek wylicza funkcjonalności po kolei, wielowątkowy proces ma równoległe tory. Frontend, backend i CLI to osobne usługi z osobnymi założeniami (diagram Tenetmap nie wyszedł, bo mieszał poziomy). Każdy plik kodu w jednej usłudze i w jakiejś funkcjonalności; serwer to sprawdza.
> 2. **Coraz drobniejsze diagramy:** spis = bloki usług z wątkami i wymianami; funkcjonalność = diagram aktywności z torami; krok = sekwencja z kodu dla tego kroku; wymiana między usługami = sekwencja z torem na usługę.
> 3. **Założenia na trzech poziomach, z boku:** projekt, usługa (np. Go/React, Unity Android), krok; każde ze źródłami, każde założenie mapy na jednym poziomie.
> 4. **Bez powtórzeń:** „Krok i założenia w skrócie” i „Części po kolei” to jedno; pasmo-odnośnik bez treści w lewej kolumnie.
> 5. **Opis strony w zwykłym panelu z prawej** („O stronie”, gdy nic nie zaznaczone), nie na diagramie.
> 6. **Sekwencja z kodu opisuje te same kroki co przepływ:** cały start jednym ciągiem od metody wejścia do menu, kroki z powiązań agenta, przegląd na poziomie części, wycinek kodu na każdy krok; zaznaczenie kroku podświetla kod i odwrotnie.
> 7. **Czytelny widok z daleka:** zoom semantyczny, duże tytuły i liczby, oba motywy.
> 8. **Zadania przypinane do każdego elementu wiki**, jak dziś na mapie; stały adres elementu jako kotwica.
> 9. **Agenci trzymają się wiki przy implementacji:** get_wiki_page przed pracą, check_change wskazuje elementy wiki, rozjazdy w get_inbox.
> 10. **Wiki jako automatyczna dokumentacja:** eksport do Markdown z diagramami Mermaid w tenetmap export --md.
>
> Etapy: W1 poziomy założeń, panel i zadania przy elementach; W3 usługi, procesy, wątki i wymiany jako węzły, sekwencja z kodu jednym ciągiem; W4 spis jako mapa usług, strony wymian, widok z daleka, eksport.

**2026-12-06 02:44 · Claude · widoki** · progress, 150 min · `c-5c4cf7f3b448`

> Stan na 6 grudnia ok. 3:50 (właściciel wyłącza komputer na noc):
>
> Zrobione w laboratorium ‹laboratorium widoków, poza repozytorium›:
> - Przyczyna różnicy przepływu i sekwencji: przegląd pokazywał tylko metodę spinającą kroki 6–9, części przebiegi od metod wejścia. Teraz cs_seq.py idzie za wywołaniami zwrotnymi i obsługą zdarzeń, a wiki_build.py czyta start jednym ciągiem od CreaseApp.Awake do menu i daje każdemu zdarzeniu krok z powiązań (kolejność 3, 4, 5, 6, 8, 9, 10, 11, 9, 12, 9, 12, 13), plus wycinki na kroki dla stron części.
> - units_build.py (ogólny): podział na usługi sprawdzany względem repozytorium (najdłuższy prefiks wygrywa, testy po wzorcu, każdy plik w funkcjonalności, źródła założeń: zdania, linie dokumentów i kodu, elementy mapy).
> - Crease: wiki/crease-units.json, 7 usług, 462/462 pliki, 8 wymian, strona wymiany „konfiguracja”, 0 problemów.
> - Tenetmap: wiki/tenetmap-units.json + tenetmap_wiki.py → data/tenetmap-wiki.json; 10 usług (serwer z torami: gorutyna główna, żądania HTTP, pętla GitHuba, rozmowy asystenta, logowanie Codex; przeglądarka; tenetmap; mcp-headers; biblioteki; budowa/testy/CI; właściciel; agenci; claude/codex; GitHub), 171/171 plików, 17 wymian z listą tras i narzędzi, 5 scenariuszy mapy jako strony wymian, każde z 38 założeń na jednym poziomie, 0 problemów.
>
> Dalej: (1) spis projektu jako mapa usług z panelem założeń i zadań (wiki-next/spis.js), (2) strona funkcjonalności bez powtórzeń z opisem w panelu i kodem powiązanym z krokami, (3) strona wymiany, (4) widok z daleka, ciemny motyw, check_pages, zrzuty przed/po, podmiana wiki-next → wiki, (5) potem W0 na gałęzi claude/project-thread-io4s2d. Laboratorium na 8780 pokazuje jeszcze poprzednią wersję.

**2026-12-06 20:24 · Local reviewer** · comment · `c-b881afd30a95`

> Postęp 2026-12-06: prototyp wiki według usług zaakceptowany co do podstawy (‹laboratorium widoków, poza repozytorium›/wiki-uslugi/index.html, artefakt https://claude.ai/artifact/QszJBknQyeuEEjXZE88tRs). 35 ze 135 elementów potwierdzonych w kodzie (a901e2c). Uwagi właściciela o zwijanym panelu i przesuwanych diagramach są zrobione w prototypie. Dalsza praca w zadaniach T-1 … T-14 (T-2 i T-3 zakończone raportem z kodu).
>
> _(wpisane przez agenta w imieniu właściciela)_

**2026-12-06 20:52 · Local reviewer** · comment · `c-365d1bdb3da7`

> Sekcja „System” wdrożona lokalnie na 8765 z gałęzi wiki-uslugi (bez wypychania, main bez zmian). Commity: 8eb7e3e (tabela project_units, migracja 6, GET/PUT /api/projects/{id}/units, MCP get_units/put_units), 65af7c2 (kotwica zadań unit:<adres>), 8586cd8 (sekcja System w menu: Przegląd usług, Usługi, Relacje, Założenia z filtrem poziomu, Weryfikacja; diagramy SVG z prototypu, panel po prawej, przesuwanie i zoom, okno „Krok po kroku”, stałe adresy w hashu), a329011 (czytelny zoom szerokich diagramów), 821a773 (nazwa „System” po polsku). Model usług projektu tenetmap wgrany (rewizja 1: 12 usług, 21 funkcjonalności, 78 kroków). Testy: JS 148/148, Go zielone poza dwoma testami parytetu agentów, które padają też na main (środowisko). Kopia przed przebudową: ‹katalog kopii zapasowych›/2026-12-06_2149. Zrzuty: ‹laboratorium widoków, poza repozytorium›/wiki-uslugi/zrzuty-app/. Odłożone: pola level i unit_anchor przy założeniach. Ten sam model trafi do wiki kolegi: folder wiki = usługa, strony osadzają diagramy blokiem unit:<adres>.
>
> (wpisane przez agenta w imieniu właściciela)

**2026-12-07 00:11 · Local reviewer** · comment · `c-69884270e0d2`

> Postęp: System (wiki od usług do kroków) zastępuje mapę projektu, propozycje i historię (wariant A). Na gałęzi wiki-uslugi, commity 9ce92a4..52e270f, wdrożone na 8765 2026-12-07 ok. 01:10 po kopii ‹katalog kopii zapasowych›/2026-12-07_0110.
> - Model usług jest elementami mapy (usługi, procesy, wątki, funkcjonalności; kroki ze stałymi id); put_units tworzy szkic mapy.
> - Przegląd szkiców w System: różnice na diagramach i w liście, zatwierdzenie wersji, poprawki, odrzucenie.
> - Jeden model założeń: 38 założeń projektu z mapy ze statusem, założenia usług i kroków jako założenia elementów; get_rules przyjmuje adres elementu Systemu.
> - Historia elementu w panelu.
> - Migracja projektu: szkic 24107a16 (181 operacji) zatwierdzony; liczby przed i po równe (zadania 71, otwarte 60, założenia projektu 38, usług 13, kroków 33, dawne P1–P8 zachowane); 42 zadania dostały adresy unit: obok dotychczasowych kotwic; 20 funkcji produktu czeka na przypisanie (System → Funkcje produktu).
> - Mapa, Propozycje i Historia są schowane za ustawieniem w „Twoich ustawieniach”; nic nie usunięto.
> Testy: JS 157 zielonych; Go zielone poza dwoma znanymi testami zależnymi od środowiska (TestAgentsParity, /api/agents).
>
> (wpisane przez agenta w imieniu właściciela)
