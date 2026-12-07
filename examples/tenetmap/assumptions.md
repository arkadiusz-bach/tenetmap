# Assumptions of Tenetmap

35 of 39 assumptions bind the work (status *accepted*). A proposal does not bind yet, a superseded assumption no longer does.

## Produkt

In Założenia projektu.

Do czego służy Tenetmap i czego nie robi.

<a id="z-zrodlo-prawdy"></a>
### Mapa jest źródłem prawdy dla założeń

`z-zrodlo-prawdy` · status: **accepted**

Agenci w repozytoriach projektów dostają spis wiążących założeń z mapy. Pliki dla agentów, np. AGENTS.md, odsyłają do mapy zamiast powielać założenia.

#### Co obowiązuje
- Jedynym miejscem, w którym zapisuje się i zmienia założenia projektu, jest mapa w Tenetmap. Nie kod, nie README ani inne pliki `.md`. Pliki dla agentów w repozytorium projektu (`AGENTS.md`, `CLAUDE.md` itp.) mają tylko odsyłać do mapy.
- Agent dostaje założenia w czterech momentach:
  - **start sesji** (także po `/clear` i streszczeniu kontekstu): hook `SessionStart` (`POST /api/hook/session-start`) wkłada spis wiążących założeń — grupy z ID i nazwy założeń, do 9000 znaków, a na końcu krótką listę założeń, które nie obowiązują. Gdy spis jest dłuższy, hook pokazuje same grupy z liczbą założeń;
  - **przed każdym poleceniem**: hook `UserPromptSubmit` (`POST /api/hook/prompt`) po zmianie założeń daje ostrzeżenie i pełną treść zmienionych lub usuniętych założeń oraz do 4 założeń wyraźnie pasujących do polecenia (próg `min_score=1.35`, co najmniej 2 pasujące słowa, razem do 2500 znaków; `relevant=N` zmienia liczbę, `relevant=0` wyłącza). Sesja, która nie dostała spisu na starcie, dostaje go przy pierwszym poleceniu. Gdy nic się nie zmieniło i nic nie pasuje, hook nic nie dodaje;
  - **przed zmianą**: MCP `check_change` albo `GET /api/check` zwraca założenia, których może dotyczyć opisana zmiana;
  - **na żądanie**: MCP `get_rules` albo `GET /api/rules` — pełna treść wybranych założeń lub grup, wyszukiwanie, zmiany od rewizji.
- Każdy spis zaczyna się zdaniem: „Źródłem prawdy jest mapa projektu w Tenetmap, nie kod ani pliki .md. Nie zmieniaj ani nie omijaj tych założeń samodzielnie. Gdy zadanie wymaga odejścia od założenia, zatrzymaj się: zapytaj człowieka albo zaproponuj zmianę mapy przez MCP `propose_map_change`”. Tę samą zasadę powtarzają instrukcje serwera MCP.
- Agentów wiążą tylko założenia ze statusem **Obowiązuje**; propozycje i nieaktualne są wymienione osobno.
- Rewizję mapy, którą widziała każda sesja, serwer zapisuje w tabeli `hook_sessions` (usuwa ją po 30 dniach bez kontaktu). Polecenie hooka kończy się zawsze kodem 0, bo kod 2 zablokowałby polecenie użytkownika. Gdy Tenetmap nie działa, agent na starcie dostaje ostrzeżenie, żeby zapytał człowieka.

#### Dlaczego
Na dużym projekcie agenci gubią ustalenia albo zmieniają je po cichu. Mapa zbiera plan, założenia i decyzje w jednym miejscu, a agent dostaje z niej wiążące zasady bez czytania całej mapy. Kopia założeń w plikach repozytorium szybko by się rozjechała z mapą i byłaby drugim źródłem, które można zmienić bez recenzji. Limit 9000 znaków wynika z hooków: Claude Code ucina tekst hooka powyżej 10 000 znaków, a Codex domyślnie przyjmuje ok. 2500 tokenów (dlatego `.codex/hooks.json` ustawia `additionalContextLimit`).

#### Skutki dla kodu i agentów
- Agent przed planowaniem czyta `get_rules`, przed konkretną zmianą `check_change`, a gdy chce odejść od założenia — `propose_map_change` albo `ask_owner`. Nie dopisuje założeń do `AGENTS.md`.
- Zmiana założenia nie przechodzi bez śladu: recenzja szkicu pokazuje `rule_changes` i wymaga osobnego potwierdzenia (`/api/decision` odrzuca `approve` bez `confirm_rules: true`); `record_result` odrzuca wynik, gdy założenia zmieniły się po podjęciu zadania — agent czyta zmiany przez `get_rules` i ponawia z `rules_revision`.
- Repozytorium podłącza właściciel poleceniem `tenetmap connect`, które dopisuje hooki i serwer MCP do `.claude/settings.json`, `.codex/hooks.json`, `.mcp.json` i `.codex/config.toml`. Pliku `AGENTS.md` nie tworzy ani nie zmienia. `tenetmap doctor` sprawdza, czy ostatnia sesja agenta dostała spis.
- Bez dostępu do Tenetmap agent może czytać eksport w `docs/export` jako kopię tylko do odczytu, która może być nieaktualna; zmian w niej nie robi.
- W interfejsie założenia widać obecnie przede wszystkim w widoku **System** → **Założenia** (System otwiera się jako pierwszy). System czyta je z tego samego dokumentu mapy (`from: "map"`), więc źródło się nie zmienia.

#### Granice i wyjątki
- Spis na starcie obejmuje tylko założenia projektu, czyli zbiory „Założenia…” i ich grupy. Listy `assumptions` przy krokach agent dostaje przez `get_element_context`; chroni je recenzja i blokada wyniku, ale nie ma ich w spisie (etap B planu ma to ujednolicić).
- `check_change` porównuje rdzenie słów (BM25), nie znaczenie: synonim bez wspólnego rdzenia nie zostanie dopasowany.
- Tenetmap nie sprawdza kodu — agent może zmienić zachowanie aplikacji wbrew założeniu bez zmiany mapy (zob. założenie o odłożonych powiązaniach kodu).

#### W kodzie
- `internal/hooks/hooks.go:40` — `IndexChars = 9000`, limit spisu
- `internal/hooks/hooks.go:205` — `SessionStart`, spis na starcie sesji
- `internal/hooks/hooks.go:283` — `Prompt`, hook przed poleceniem
- `internal/store/rules.go:242` — `ProjectRules`, wiążące założenia
- `internal/store/rules.go:314` — `RulesMarkdown`, tekst spisu ze zdaniem o źródle prawdy
- `internal/store/check.go:255` — `CheckChange`
- `internal/mcp/mcp.go:74` — instrukcje serwera MCP
- `internal/store/system.go:279` — `mapAssumptions`, założenia z mapy w widoku System
- `cmd/tenetmap/connect.go:463` — `tenetmap connect`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-jedna-mapa"></a>
### Jedna główna mapa projektu

`z-jedna-mapa` · status: **accepted**

Projekt ma jedną główną mapę, na której można umieszczać i łączyć poddiagramy. Poddiagram należy do węzła na mapie nadrzędnej.

#### Co obowiązuje
- Każdy projekt to jeden dokument mapy. Mapa główna to korzeń: węzły z `parent: null`. Wszystko inne jest poddiagramem, czyli zawartością jakiegoś węzła (pole `parent` wskazuje węzeł na poziomie nadrzędnym).
- Nazwy poddiagramów wybiera autor projektu. Karty na mapie głównej reprezentują m.in. diagramy przepływu, zbiory założeń albo sekwencje (węzeł typu `diagram` z `diagram_kind` = `flow`, `assumptions` albo `sequence`), a także zwykłe węzły z dziećmi.
- Poddiagramy można na mapie głównej łączyć strzałkami jak zwykłe węzły (np. **Połącz** między „Założeniami” a „Płatnością”).
- Poddiagram otwiera się w zakładce z własną kamerą, zaznaczeniem i stanem grup; ścieżka nawigacji prowadzi do poziomów nadrzędnych, a kliknięcie **Mapa projektu** wraca do korzenia.
- Nowy poddiagram tworzy przycisk **Dodaj poddiagram** na mapie w trybie edycji.

#### Dlaczego
Jedna mapa daje jedno miejsce, z którego czyta się plan, założenia i pracę, oraz jedną rewizję: jeden szkic może objąć mapę główną i dowolną liczbę poddiagramów i zostaje zatwierdzony jako jedna rewizja. Osobne, niepowiązane diagramy rozbiłyby źródło prawdy.

#### Skutki dla kodu i agentów
- Agent odkrywa strukturę przez `list_project_diagrams` (korzeń ma `id` null, potem nazwane diagramy, zwykłe węzły z dziećmi i zbiory założeń), czyta poziom przez `get_submap`, a zmienia przez `propose_map_change` z `parent` wskazującym węzeł nadrzędny (`null` = mapa główna).
- Serwer odrzuca zagnieżdżenie z cyklem i `parent`, którego nie ma w dokumencie.
- Widok **System** (model usług) nie jest drugą mapą: jest przechowywany jako elementy tego samego dokumentu mapy, pod grupą `system` na poziomie głównym, i dzieli z mapą szkice, recenzję, rewizje i historię. Od 2026-12-07 aplikacja otwiera się na Systemie, a dawna mapa z drzewem jest w menu dopiero po włączeniu ustawienia w **Twoich ustawieniach** („Pokaż w menu dawną mapę projektu, jej propozycje i historię”); link do mapy albo propozycji nadal ją otwiera.

#### Granice i wyjątki
- Diagram sekwencji nie ma węzłów-dzieci: jego treść to komunikaty w polu `sequence`.
- Mapa założeń (`diagram_kind: assumptions`) zawiera tylko założenia i nazwane poddiagramy.
- Grupa nie otwiera osobnej zakładki — rozwija się na miejscu.
- Prompt planisty w panelu asystenta mówi, że rodzicem nazwanego diagramu jest `null`, zwykły węzeł albo diagram przepływu.

#### W kodzie
- `internal/store/apply.go:13` — `validateTree`: brak cyklu, rodzic musi istnieć
- `internal/store/apply.go:121` — `validateDiagrams`: ograniczenia sekwencji i mapy założeń
- `internal/store/system.go:1` — opis Systemu jako elementów dokumentu mapy (`SystemRoot = "system"` w linii 31)
- `src/app.jsx:94` — `LEGACY_MAP_KEY`, ustawienie przywracające dawną mapę
- `src/app.jsx:799` — `openSubmap`, otwarcie poziomu w zakładce
- `src/mapHierarchy.mjs:48` — `opensDiagram`: co otwiera poddiagram, a co (grupa) nie

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-ogolne"></a>
### Narzędzie ogólnego zastosowania

`z-ogolne` · status: **accepted**

Aplikacja służy do mapowania projektów z dowolnej dziedziny. Widoki lewego menu są wspólne, a nazwy i hierarchia poddiagramów pochodzą z aktywnego projektu.

#### Co obowiązuje
- Nazwa produktu to **Tenetmap**. Aplikacja nie zakłada żadnej dziedziny: proces zamówienia w demo jest tylko przykładem do demonstracji.
- Lewe menu ma te same pozycje w każdym projekcie: przełącznik projektów, **System**, **Tablica zadań**, **Praca zespołu**, **Zależności zadań**, **Uczestnicy**, **Dostęp agentów** i ustawienia (a po włączeniu ustawienia także dawną **Mapę projektu**, **Propozycje** i **Historię**).
- To, co jest wewnątrz menu — drzewo grup, poddiagramów i kart pod **Mapą projektu** albo spis usług w nawigacji Systemu — budowane jest z danych aktywnego projektu. Nazwy poddiagramów wybiera autor projektu.
- Typy węzłów są ogólne (start, czynność, decyzja, koniec, koniec z blokadą, założenie, notatka, grupa, diagram), a uczestników procesu opisują etykiety aktorów.

#### Dlaczego
Tenetmap ma być otwartym narzędziem ogólnego zastosowania, które można zintegrować z innymi platformami. Mapa ma służyć każdemu projektowi, w którym ludzie i agenci muszą trzymać się wspólnych ustaleń, a nie jednemu rodzajowi procesu.

#### Skutki dla kodu i agentów
- W kodzie interfejsu nie wpisuje się nazw obszarów ani poziomów konkretnego projektu; menu i drzewo czytają je z dokumentu mapy.
- Agent poznaje strukturę projektu przez `list_project_diagrams` i `get_submap`, a nie z założonego z góry schematu.

#### Granice i wyjątki
- Widok **System**, który od 2026-12-07 otwiera się jako pierwszy, jest modelem oprogramowania: usługi, procesy, wątki, funkcje i kroki (typy `service`, `process`, `thread`, `function`). Projekt bez kodu nie ma takiego modelu i System pokazuje wtedy pustą stronę z informacją, że model zapisuje agent przez `put_units`. Dla projektów z innej dziedziny dawna mapa z dowolnymi poddiagramami jest dostępna dopiero po włączeniu ustawienia w **Twoich ustawieniach**. Czy ogólne zastosowanie ma nadal dotyczyć widoku startowego, czy tylko mapy (do weryfikacji).
- Projekt nie może jeszcze zdefiniować własnych typów węzłów — to planowane rozszerzenie (etap B).

#### W kodzie
- `src/SidebarMapTree.jsx:19` — drzewo mapy z węzłów aktywnego projektu
- `src/SystemPage.jsx:816` — `SystemNav`, nawigacja Systemu z modelu projektu (HEAD)
- `src/ProjectSwitcher.jsx:13` — przełącznik projektów
- `src/app.jsx:102` — `homePage`: System albo dawna mapa jako strona startowa
- `src/nodeTypes.js:4` — wspólna lista typów węzłów

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-open-source"></a>
### Samodzielny projekt open source

`z-open-source` · status: **accepted**

Licencja MIT. Brakujące funkcje i kolejność prac opisuje plan rozwoju.

#### Co obowiązuje
- Tenetmap jest samodzielnym projektem open source na licencji MIT (plik `LICENSE`, pole `license` w `package.json`). Kod jest publiczny w repozytorium `github.com/arkadiusz-bach/tenetmap` (nazwa modułu Go).
- To, czego brakuje, i kolejność prac opisuje plan rozwoju (`docs/roadmap.md`, polska wersja `docs/roadmap.pl.md`), a bieżące decyzje — `docs/decisions.md`. Plan aktualizuje się po zakończeniu etapu albo zmianie decyzji.
- Kolejność etapów według planu: A (praca widoczna na mapie) — gotowe; C (panel, `tenetmap connect`, MCP) — podłączenie i protokół gotowe, zostały panel na dużej mapie i próba z Codex; E (wydanie 0.1.0) — licencja, język, migracje, CI i bezpieczeństwo gotowe, zostały wydania, dokumentacja dla nowych osób i demo; B (jeden model założeń i decyzji) — może wejść do 0.2; D (kod i GitHub) — najpierw pull requesty przy zadaniach, reszta po decyzji właściciela.
- Zasady prowadzenia prac z planu: każdy etap kończy się testami i przejściem listy odbioru w przeglądarce; zmiana schematu danych wchodzi z migracją i testem na kopii starszej bazy; Tenetmap nie zmienia repozytoriów projektów bez zgody właściciela.
- Kod pisze po angielsku, polskie tłumaczenie jest w `locales/pl.json`; dokumentacja jest po angielsku z polską wersją obok.

#### Dlaczego
Tenetmap ma być otwartym narzędziem ogólnego zastosowania, które nowa osoba uruchamia i podłącza do swojego repozytorium bez pomocy autora. Licencja MIT i publiczny plan pozwalają innym korzystać z kodu, zgłaszać braki i wiedzieć, co jest planowane.

#### Skutki dla kodu i agentów
- Nowe zależności muszą mieć licencję zgodną z MIT; informacje o licencjach bibliotek frontendu są w `web/app.js.LEGAL.txt`.
- Do repozytorium i obrazu nie mogą trafić tokeny, prywatne mapy ani dane z `.local/` (lista odbioru etapu E).
- Wersje 0.x działają lokalnie dla jednej osoby; interfejsu bez logowania nie wolno wystawiać w sieci (`docs/security.md`).

#### Granice i wyjątki
- Brakuje jeszcze wydań (obraz w GitHub Container Registry, semver, `CHANGELOG.md`), `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md` i szablonów zgłoszeń.
- Plan wymienia pakiet `pipx` dla narzędzi CLI i mówi, że serwer korzysta tylko z biblioteki standardowej Pythona — to opis sprzed przejścia serwera na Go (2026-12-05); dziś CLI to programy Go instalowane przez `install.sh`, a serwer ma zależności Go, m.in. `modernc.org/sqlite`. Zgodność ich licencji z MIT (do weryfikacji).

#### W kodzie
- `LICENSE:1` — tekst licencji MIT
- `package.json:4` — `"license": "MIT"`
- `go.mod:1` — moduł `github.com/arkadiusz-bach/tenetmap`
- `.github/workflows/ci.yml` — CI w GitHub Actions

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-kod-odlozony"></a>
### Powiązania kodu i PR są odłożone

`z-kod-odlozony` · status: **superseded**

Superseded by [System i kod są zgodne w obie strony](#z-kod-zgodny).

Analiza wpływu zmian w kodzie i powiązania kodu z mapą były odłożone do decyzji właściciela (etap D). Od 7 grudnia 2026 zastępuje to założenie „System i kod są zgodne w obie strony” (`z-kod-zgodny`).

#### Co obowiązywało
Do 2026-12-07 etap D planu („Kod i GitHub”) był odłożony, a jego termin wybierał właściciel. Odłożone były: powiązania kodu z mapą w pliku `.tenetmap/bindings.yml`, analiza lokalna `tenetmap impact --base main` z narzędziem MCP `get_change_impact` i filtrem **Wpływ tej zmiany**, kontrola w CI komentarzem w pull requeście, adaptery innych platform (GitLab, Jira, Azure DevOps) oraz GitHub App z webhookami. Agent nie mógł dodać `bindings.yml`, `tenetmap impact` ani `get_change_impact` bez decyzji właściciela. Pull requesty przy zadaniach działały już wtedy (tylko odczyt, od schematu 5), a widok **System** opisywał kod bez powiązania z diffem.

#### Co to zastąpiło i dlaczego
Zastąpiło je założenie „System i kod są zgodne w obie strony” (`z-kod-zgodny`, 2026-12-07). Właściciel chce, żeby wszystko w kodzie było odwzorowane w Systemie i na odwrót. Kotwice kodu żyją teraz w Systemie jako ścieżka i symbol zamiast w pliku `.tenetmap/bindings.yml`, a skaner, kolejki i wpływ zmian powstają według planu etapów zgodności. Kontrola w CI, adaptery i GitHub App są nadal odłożone, teraz w nowym założeniu.

**Rationale:** Zastąpione przez z-kod-zgodny: właściciel wybrał pełną zgodność kodu i Systemu w obie strony (plan z 7 grudnia 2026).

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)
- revision 14, 2026-12-07 13:06: changed description, rationale, status, superseded_by; draft by Claude · zgodność z kodem, approved by Local reviewer. Decyzja 1 planu zgodności kod ↔ System (potwierdzonego przez właściciela 7 grudnia 2026 o 03:40 CET): z-kod-odlozony zastępuje nowe założenie „System i kod są zgodne w obie strony”. Bez tego etapy 2–4 łamią obowiązujące założenie. Zadanie t-ocena-systemu-kod.

<a id="z-kod-zgodny"></a>
### System i kod są zgodne w obie strony

`z-kod-zgodny` · status: **accepted** · decided 2026-12-07

Wszystko, co jest w kodzie, ma swoje miejsce w Systemie, a każdy element Systemu ma pokrycie w kodzie albo zapisaną decyzję. Zgodność utrzymuje pętla: commit, skan, kolejki, szkic agenta i decyzja człowieka.

#### Co obowiązuje
- **Cel.** Każdy plik i każde wejście kodu (trasa HTTP, narzędzie MCP, polecenie CLI, hook, tabela) należy do elementu Systemu albo jest pominięte z podanym powodem. Każdy element Systemu, który działa, ma kotwicę w kodzie, a element bez kodu jest zaplanowany albo czeka na decyzję o usunięciu.
- **Miary „wszystko opisane”**: pliki i wejścia w 100%, krok z kotwicą w każdej działającej funkcjonalności, opis potwierdzony przy znanym commicie. Funkcje pomocnicze są pokryte przez wywołania z kroków, bez osobnego kroku dla każdej.
- **Kotwice żyją w Systemie** jako ścieżka i symbol (`code: [{path, symbol}]`) na elementach i krokach, a nie w pliku `.tenetmap/bindings.yml`. Model nie trzyma numerów linii. Plik z kotwicami może powstać później jako eksport dla CI.
- **Spis kodu liczy maszyna.** Polecenie `tenetmap scan` czyta repozytorium po stronie agenta i wysyła indeks kodu do osobnej tabeli. Listę „w kodzie, brak w Systemie” tworzy skaner, a agent tylko analizuje jej wiersze. Skan wysyła treść tylko zakotwiczonych symboli.
- **Trzy kolejki na stronie „Weryfikacja z kodem”**: w kodzie, brak w Systemie; w Systemie, brak w kodzie (z listą kandydatów do usunięcia); zmienione od sprawdzenia. Pracę z kolejek agent dostaje jako zadanie-paczkę w swojej skrzynce.
- **Kto potwierdza.** Zmiana kotwicy lub opisu i werdykt „nie ma w kodzie” idą szkicem do człowieka. Podpis „opis nadal prawdziwy” składa agent bez szkicu, ze swoją nazwą i commitem. Agent nigdy nie zatwierdza własnego szkicu Systemu.
- **Stan elementu** dzieli się na stan życia (pomysł, planowane, w budowie, działa, wycofane), który zmienia się szkicem, i stan weryfikacji, który serwer liczy z indeksu kodu.
- **Wpływ zmian.** `tenetmap impact` i narzędzie MCP `get_change_impact` wskazują elementy i założenia dotknięte przez diff. Wynik zadania, które zmieniło zakotwiczony kod bez aktualizacji Systemu, jest odrzucany z listą elementów.
- **Dokumentacja z kodu.** System eksportuje się do Markdown z diagramami Mermaid, ze stemplem commita.
- Kolejność budowy wyznaczają etapy 0–6 planu „Ocena sekcji System i plan zgodności kod ↔ Tenetmap” z 7 grudnia 2026.

#### Nadal odłożone
- Kontrola w CI (akcja GitHub, która dopisuje do pull requestu założenia dotknięte zmianą) najwcześniej w etapie 6, z eksportu kotwic.
- Adaptery innych platform (GitLab, Jira, Azure DevOps).
- GitHub App z webhookami.
- Pull requesty przy zadaniach działają jak dotąd, tylko do odczytu (`z-github-pr`).

#### Dlaczego
Właściciel chce, żeby wszystko w kodzie było odwzorowane w Tenetmap i na odwrót, bo narzędzie ma prowadzić projektowanie, pracę agentów i automatyczną dokumentację end-to-end. Przegląd z 7 grudnia 2026 pokazał, że ręcznie pisany model rozjeżdża się z kodem: serwer nie czyta stanów `v`, `ref` ani `commit`, a odnośniki do linii starzeją się po kilkunastu commitach. Kotwice w Systemie zamiast osobnego pliku trzymają wszystko w jednym źródle prawdy (`z-zrodlo-prawdy`), a skaner zamiast agenta daje listę powtarzalną i policzalną.

#### Skutki dla kodu i agentów
- Wolno budować `tenetmap scan`, tabelę indeksu kodu, kotwice `code`, kolejki, `tenetmap impact` i `get_change_impact` według planu etapów.
- Do czasu etapu 2 agent nadal wywołuje `check_change` z opisem zmiany i opisuje kod w `record_result` (`code` z `commits`, `pull_request`, `summary`).
- Serwer nie czyta repozytorium (U-srv-3, U-cli-1): skan działa w poleceniu `tenetmap` po stronie agenta.
- Agenci przychodzą po pracę sami (`z-agenci-przychodza`), każdy pisze własnym tokenem (`z-token`), a zmiany Systemu zatwierdza człowiek (`z-czlowiek-zatwierdza`).

#### Granice i wyjątki
- Kotwica to ścieżka i symbol, nie numer linii. Czytniki: pliki w każdym języku, symbole i wejścia w Go, przybliżone funkcje w JS; C# i Crease dopiero w etapie 6.
- Baza aplikacji trzyma treść kodu tylko dla zakotwiczonych symboli.

#### W kodzie
- `internal/store/system.go` — `UnitsToElements`, `ProposeUnits`: System w mapie i szkice modelu
- `internal/store/units.go` — `IsUnitAnchor`: kotwice zadań `unit:<adres>`
- `cmd/tenetmap/main.go` — polecenia CLI; `scan` i `impact` jeszcze nie istnieją

**Rationale:** Właściciel chce pełnej zgodności kodu i Systemu w obie strony (prośba z 7 grudnia 2026). Przegląd pokazał, że ręcznie pisany model rozjeżdża się z kodem, a odroczenie z z-kod-odlozony blokowało skaner, kotwice i wpływ zmian. Rozważone i odrzucone: plik .tenetmap/bindings.yml (drugie źródło prawdy obok Systemu), lista braków tworzona przez agenta (niepowtarzalna, agent może coś pominąć albo zmyślić), agent uruchamiany przez serwer (sprzeczny z z-agenci-przychodza). Plan i dziewięć rekomendacji właściciel potwierdził 7 grudnia 2026 o 03:40 CET.

Changes:
- revision 14, 2026-12-07 13:06: added; draft by Claude · zgodność z kodem, approved by Local reviewer. Decyzja 1 planu zgodności kod ↔ System (potwierdzonego przez właściciela 7 grudnia 2026 o 03:40 CET): z-kod-odlozony zastępuje nowe założenie „System i kod są zgodne w obie strony”. Bez tego etapy 2–4 łamią obowiązujące założenie. Zadanie t-ocena-systemu-kod.

## Mapa i interfejs

In Założenia projektu.

Jak człowiek czyta i edytuje mapę.

<a id="z-diagram-okno"></a>
### Diagram zajmuje prawie całe okno

`z-diagram-okno` · status: **accepted**

Nad mapą zostają tylko kontrolki potrzebne do pracy. Lewy pasek można zwinąć.

#### Co obowiązuje
- Diagram zajmuje prawie całe okno. Nad mapą zostaje jeden wiersz: nazwa projektu albo ścieżka poziomów, menu projektu **⋯** oraz narzędzia pracy (ołówek edycji, aktywność projektu, w trybie edycji m.in. **Dodaj poddiagram**, filtry, wyszukiwanie, przyciski zwijania i rozwijania grup obok powiększenia). Kafle statystyk zostały usunięte z tego miejsca.
- Lewy pasek nawigacji można zwinąć przyciskiem **Zwiń menu** u dołu paska i rozwinąć przyciskiem **Rozwiń menu**. Wybór zapamiętuje przeglądarka (`localStorage`, klucz `nav-collapsed`); bez zapisanego wyboru pasek startuje zwinięty.
- W rozwiniętym pasku pod małym znakiem i nazwą Tenetmap od razu widać nawigację; drzewo rośnie wraz z liczbą wierszy, a całe menu przewija się wspólnie.
- Panele, które otwiera się podczas pracy, nie zabierają miejsca diagramowi: inspektor szczegółów unosi się nad mapą, a panel asystenta otwiera się jako prawy pasek boczny na pełną wysokość okna.

#### Dlaczego
Mapa jest głównym narzędziem pracy, a na dużym projekcie liczy się każdy piksel diagramu. Kafle statystyk zajmowały miejsce, a te same informacje pokazują znaczniki pracy na kartach, nagłówki grup i widok **Praca zespołu**.

#### Skutki dla kodu i agentów
- Nowych elementów nie dokłada się nad mapą, jeśli nie są potrzebne do pracy na diagramie; informacje zbiorcze trafiają do osobnych widoków albo paneli.
- Widok **System**, który od 2026-12-07 otwiera się jako pierwszy, stosuje tę samą zasadę: diagramy zajmują stronę, a panel szczegółów wysuwa się nad nimi.

#### Granice i wyjątki
- Na telefonie menu otwiera się jako wysuwany panel zamiast paska.
- Przycisk zwijania dotyczy całej aplikacji, nie tylko mapy.

#### W kodzie
- `src/app.jsx:365` — stan zwinięcia paska (`nav-collapsed`)
- `src/app.jsx:1502` — przycisk **Zwiń menu / Rozwiń menu** (blok od linii 1502)
- `src/app.jsx:1698` — `boardtools`, narzędzia nad mapą
- `web/style.css:1505` — `.floating-inspector` z `position: absolute`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-przegladanie"></a>
### Mapa otwiera się w trybie przeglądania

`z-przegladanie` · status: **accepted**

Ołówek włącza i kończy edycję. Wyłączenie edycji zachowuje szkic.

#### Co obowiązuje
- Mapa zawsze otwiera się w trybie przeglądania, także po odświeżeniu strony. Przeciąganie od środka karty przesuwa widok, a karty nie dają się przesunąć.
- Ołówek na pasku narzędzi (**Włącz edycję** / **Zakończ edycję**) włącza i kończy edycję. W trybie edycji można dodawać węzły i strzałki, przeciągać karty tam, gdzie układ nie jest automatyczny, i tworzyć poddiagramy.
- Wyłączenie edycji nie kasuje zmian: zostają w szkicu. Szkic obejmuje mapę główną i dowolną liczbę poddiagramów; **Cofnij** wycofuje ostatni krok. Szkic trzyma pamięć bieżącej karty przeglądarki, więc przetrwa odświeżenie, ale nie przechodzi do innej karty.
- **Przejrzyj zmiany** zapisuje propozycję na serwerze i pokazuje różnice; z recenzji można wrócić przyciskiem **Kontynuuj edycję** albo zatwierdzić cały zestaw jako jedną rewizję.

#### Dlaczego
Większość czasu mapę się czyta. Tryb przeglądania chroni przed przypadkowym przesunięciem karty czy zmianą podczas czytania, a przeciąganie może bezpiecznie przesuwać widok. Zachowanie szkicu po wyłączeniu edycji pozwala przerwać pracę i obejrzeć mapę bez utraty zmian.

#### Skutki dla kodu i agentów
- Edycja jest możliwa tylko dla opublikowanej mapy (rewizja > 0) i poza recenzją szkicu.
- Agent nie korzysta z ołówka: zmiany mapy proponuje przez `propose_map_change`, a człowiek je recenzuje.
- Widok **System**, który otwiera się teraz jako pierwszy, nie ma ołówka: model usług zapisuje agent przez `put_units` albo osoba przez `PUT /api/projects/{id}/units`, a System pokazuje oczekujący szkic do decyzji. Ręczna edycja ołówkiem jest dostępna na dawnej mapie, widocznej w menu po włączeniu ustawienia w **Twoich ustawieniach**.

#### Granice i wyjątki
- Gdy pamięć karty jest niedostępna albo pełna, aplikacja ostrzega, że odświeżenie może zgubić ostatnie zmiany.
- Na poziomie z grupami część kart jest układana automatycznie i nie da się ich przeciągnąć także w trybie edycji.

#### W kodzie
- `src/app.jsx:361` — `editProject`, start bez edycji
- `src/app.jsx:427` — warunek trybu edycji i przycisk ołówka
- `src/useManualDraft.js:98` — `useManualDraft`, szkic w `sessionStorage`
- `src/FlowGraph.jsx:1243` — `nodesDraggable` tylko w trybie edycji
- `src/SystemPage.jsx:1501` — `DraftBar`, szkic w widoku System (HEAD)

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-poddiagram"></a>
### Każdy węzeł może mieć poddiagram

`z-poddiagram` · status: **accepted**

Mapę można dowolnie zagnieżdżać. Poddiagram otwiera się w zakładce z własną kamerą.

#### Co obowiązuje
- Każdy węzeł może zawierać pełny poddiagram z węzłami i przejściami, a każdy węzeł poddiagramu — kolejny. Użytkownik może wejść także na pusty poziom i dodać pierwszy krok (formularz ma już ustawiony właściwy węzeł nadrzędny).
- Poddiagram otwiera się w zakładce nad mapą. Każda zakładka ma własną kamerę, zaznaczenie, otwarty panel i stan grup; powrót do zakładki odtwarza jej położenie, powiększenie i zaznaczenie. Lista otwartych zakładek zostaje w bieżącej karcie przeglądarki.
- Zwinięta grupa, diagram i karta z poddiagramem mają przy każdym powiększeniu przycisk wejścia do środka. Podwójne kliknięcie karty z poddiagramem otwiera go. Węzły z dziećmi mają też przycisk **Poddiagram** na karcie.
- Ścieżka nawigacji nad mapą prowadzi do poziomów nadrzędnych.

#### Dlaczego
Projekt ma jedną mapę, a szczegóły obszarów chowa się w poddiagramach zamiast w osobnych plikach. Własna kamera zakładki pozwala przełączać się między poziomami bez gubienia miejsca, w którym się czytało.

#### Skutki dla kodu i agentów
- Agent tworzy poddiagram, dodając węzły z `parent` równym ID węzła nadrzędnego w `propose_map_change`; czyta go przez `get_submap`.
- Jeden szkic może dodać rodzica, węzły w jego poddiagramie i strzałki między nimi; całość publikuje jedno zatwierdzenie.

#### Granice i wyjątki
- Diagram sekwencji nie ma węzłów-dzieci (komunikaty są w polu `sequence`), a mapa założeń przyjmuje tylko założenia i nazwane poddiagramy.
- Grupa rozwija się na miejscu i nie otwiera zakładki.
- W widoku **System** zagnieżdżenie jest stałe: usługa → proces → wątek → funkcja → kroki; serwer sprawdza typ rodzica. Dowolne zagnieżdżanie dotyczy mapy, która od 2026-12-07 jest w menu dopiero po włączeniu ustawienia w **Twoich ustawieniach**.

#### W kodzie
- `src/app.jsx:799` — `openSubmap`, przejście na poziom i odtworzenie stanu zakładki
- `src/app.jsx:502` — `cameraKey`, kamera osobno dla każdego poziomu
- `src/app.jsx:796` — `rememberTab`, zapis zaznaczenia i panelu zakładki
- `src/MapTabs.jsx:6` — pasek zakładek
- `internal/store/apply.go:121` — `validateDiagrams`, wyjątki sekwencji i mapy założeń
- `internal/store/system.go:43` — `systemParents`, stałe zagnieżdżenie Systemu

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-aktor"></a>
### Uczestnik procesu to etykieta aktora

`z-aktor` · status: **accepted**

Tytuł węzła opisuje czynność lub decyzję. Pole wykonawcy służy do przypisywania pracy nad projektem.

#### Co obowiązuje
- Uczestnika procesu — osobę, zespół albo system — zapisuje się w polu **Aktorzy** węzła jako etykietę aktora z ikoną sylwetki, a nie w tytule. Przykład: tytuł „Płaci za zamówienie”, aktor „Klient”.
- Tytuł węzła nazywa czynność albo decyzję.
- Pole wykonawcy (`owner`, w formularzu **Właściciel**, z podpowiedzią „Osoba lub agent”) mówi, kto wykonuje pracę nad projektem przy tym elemencie, a nie kto uczestniczy w modelowanym procesie.
- Aktora widać przy tytule karty; filtr mapy pozwala wybrać zarówno aktorów, jak i tematy (etykiety), a wyszukiwanie znajduje element po aktorze.

#### Dlaczego
Rozdzielenie trzech rzeczy — co się dzieje (tytuł), kto bierze w tym udział w procesie (aktor) i kto pracuje nad projektem (wykonawca) — pozwala filtrować mapę po uczestnikach i przypisywać pracę bez mieszania modelu procesu z organizacją zespołu.

#### Skutki dla kodu i agentów
- W MCP uczestników zapisuje się w `values.actors`, a tematy w `values.tags`. Każda lista ma do 32 nazw po 1–48 znaków; powtórzenia bez względu na wielkość liter są pomijane, a `[]` czyści listę.
- Agent nie dopisuje uczestnika jako przedrostka tytułu („Klient: płaci…”); prompt planisty w panelu asystenta mówi to wprost.
- Przypisanie pracy nad zadaniem to `owner` w `create_task`, a nie aktor węzła.

#### Granice i wyjątki
- Aktorzy dotyczą węzłów, nie strzałek.
- W karcie aktor i etykiety mają wspólny limit widocznych znaczników; reszta jest skrócona do „+N”.

#### W kodzie
- `src/NodeTags.jsx:6` — znaczniki aktora z ikoną sylwetki i etykiet
- `src/MapEditor.jsx:347` — pole **Aktorzy** w formularzu; pole `owner` (**Właściciel**) w linii 417
- `src/tagFilter.mjs:4` — `mapTagIndex`, filtr po aktorach i etykietach
- `internal/agents/panel.go:310` — zasada w prompcie planisty
- `internal/mcp/spec.json:1069` — opis `actors` w `propose_map_change`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-kamera"></a>
### Czytanie szczegółów nie rusza kamery

`z-kamera` · status: **accepted**

Inspektor otwiera się w osobnym oknie i zachowuje geometrię mapy oraz kamerę.

#### Co obowiązuje
- Kliknięcie węzła lub strzałki pokazuje szczegóły w inspektorze, który unosi się nad mapą. Czytanie opisu, założeń i komunikatów nie zmienia położenia kart, strzałek ani kamery; dokumentację można przewijać.
- Na komputerze inspektor można umieścić z prawej albo u dołu (wybór zapamiętuje przeglądarka) i powiększyć; na telefonie otwiera się u dołu. Klawisz Escape zamyka panel.
- Nagłówek szczegółów pokazuje po lewej etykietę typu elementu, a po prawej przyciski umiejscowienia, rozmiaru i zamknięcia panelu. Nazwa elementu jest bezpośrednio pod tym wierszem.
- Gdy otwarty jest panel asystenta, inspektor staje obok niego, a nie pod nim.
- Grupa ma własny przełącznik rozwijania i zwijania; animowane przejścia pokazują kierunek przepływu.

#### Dlaczego
Czytanie szczegółów nie powinno gubić miejsca na mapie. Gdyby panel zwężał obszar diagramu albo mapa przesuwała się do wybranego elementu, czytelnik traciłby kontekst przy każdym kliknięciu.

#### Skutki dla kodu i agentów
- Panel szczegółów ma być nakładką (`position: absolute`) nad obszarem diagramu, a nie kolumną zmieniającą jego rozmiar.
- Widok **System** stosuje tę samą zasadę: jego panel wysuwa się nad stroną jak asystent, a diagramy zachowują miejsce i skalę; szerokość panelu można zmienić przeciągnięciem.

#### Granice i wyjątki
- Kamerę przesuwa świadoma nawigacja, nie czytanie: wybór karty w drzewie centruje ją w widocznej części diagramu, wybór grupy kadruje jej karty, kliknięcie licznika zadań przechodzi do karty, a recenzja szkicu dopasowuje kamerę do zmian.
- Rozwinięcie gałęzi w drzewie zachowuje położenie kamery.

#### W kodzie
- `src/app.jsx:356` — `detailsAtBottom`, położenie inspektora
- `src/app.jsx:1968` — inspektor `floating-inspector`
- `web/style.css:1505` — `.floating-inspector` jako nakładka
- `src/system.css:386` — `.sys-panel` nad stroną Systemu
- `src/SystemPage.jsx:976` — `usePanelWidth`, szerokość panelu Systemu (HEAD)

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-wlasne-widoki"></a>
### Widoki budujemy sami

`z-wlasne-widoki` · status: **accepted**

Gotowych bibliotek używamy do pojedynczych elementów interfejsu, takich jak edytor tekstu. Widoki w rodzaju tablicy zadań budujemy sami.

#### Co obowiązuje
- Biblioteki wchodzą do aplikacji jako wyspecjalizowane elementy: edytor Markdown w oknie zadania to Tiptap, wyświetlanie Markdownu to `react-markdown` z `remark-gfm`, ikony to `lucide-react`.
- Widoki aplikacji budujemy sami. Tablica zadań — kolumny, kolejka w **Do zrobienia**, przeciąganie kart, wiersze, filtry, widok listy — powstała bez biblioteki; przeciąganie działa na wbudowanym w przeglądarkę przeciąganiu (HTML drag and drop).
- Widok **System** rysuje własne diagramy SVG z własnym przesuwaniem i powiększaniem, bez biblioteki diagramów.

#### Dlaczego
Widoki są sercem produktu i muszą zachowywać się dokładnie tak, jak opisują założenia (kolejność kart jako kolejka agentów, przyjęcie wyniku przeciągnięciem, praca na klawiaturze i ekranach dotykowych). Gotowe biblioteki widoków narzucają własny model i trudno je dopasować. Pojedynczy element, jak edytor tekstu, jest dobrze odgraniczony, a napisanie go samemu kosztowałoby dużo przy małym zysku. Opisy, wyniki i komentarze zadań są Markdownem, a edytor z paskiem formatowania zapisuje Markdown czytelny dla agentów.

#### Skutki dla kodu i agentów
- Przed dodaniem zależności sprawdź, czy dotyczy jednego, dobrze odgraniczonego elementu. Na nowy widok (tablica, lista, oś czasu) nie dodaje się biblioteki.
- Nowa zależność musi mieć licencję zgodną z MIT.

#### Granice i wyjątki
- Wyjątkiem jest diagram mapy: do jej rysowania decyzja produktowa wybrała bibliotekę React Flow (`@xyflow/react`), z pomiarami wydajności na dużej mapie (rozwijanie grup, przejście do ukrytego elementu). Układ, trasy strzałek i poziomy szczegółów są jednak liczone własnym kodem.
- Ta sama zasada obowiązuje użytkownika w innych projektach (preferencja właściciela), ale wiąże tylko kod Tenetmap.

#### W kodzie
- `src/MarkdownEditor.jsx:89` — edytor Markdown na Tiptap
- `src/TaskBoard.jsx:812` — tablica zadań, własny widok
- `src/TaskBoard.jsx:943` — przeciąganie przez `dataTransfer` przeglądarki
- `src/FlowGraph.jsx:15` — import React Flow dla mapy
- `src/SystemPage.jsx:321` — `PanCanvas`, własne przesuwanie i powiększanie SVG w Systemie (HEAD)
- `package.json:8` — lista zależności

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-wlasne-typy"></a>
### Projekt definiuje własne typy węzłów

`z-wlasne-typy` · status: **proposed**

Użytkownicy dobierają typom ikony i kolory, żeby diagram sekwencji, aktywności i inne konwencje miały własną legendę.

#### Co obowiązuje
To propozycja, nie obowiązujące założenie: agentów nie wiąże i nie trafia do spisu wiążących założeń. Plan: użytkownicy mają móc definiować własne typy węzłów i dobierać im ikony oraz kolory dla danego projektu. Projekt definiuje typy z ikoną i kolorem, legenda i formularz korzystają z tej listy, a MCP ją udostępnia. Dzięki temu diagram sekwencji, diagram aktywności i inne konwencje mogą mieć własną legendę.

#### Dlaczego
Planowane rozszerzenie z decisions.md, etap B planu. Stała lista typów (start, czynność, decyzja, koniec, koniec z blokadą, założenie, notatka, grupa, diagram) nie oddaje konwencji z różnych dziedzin, a Tenetmap ma być narzędziem ogólnego zastosowania.

#### Skutki dla kodu i agentów
- Dziś typy są zapisane na stałe w dwóch miejscach: lista dozwolonych typów na serwerze i lista z ikonami w interfejsie. Agent może używać tylko tych typów; serwer odrzuci inny.
- Lista odbioru etapu B: „Dodaję typ «Ekran» z własną ikoną. Legenda go pokazuje, a agent tworzy taki węzeł przez MCP”.

#### Granice i wyjątki
- Widok **System** dodał cztery nowe typy (`service`, `process`, `thread`, `function`), ale są wbudowane w aplikację, a nie definiowane przez projekt — nie realizują tej propozycji.
- Legenda u dołu mapy już dziś pokazuje tylko symbole widoczne na danym poziomie.

#### W kodzie
- `internal/store/common.go:28` — `NodeTypes`, stała lista typów na serwerze
- `src/nodeTypes.js:4` — `nodeTypes`, typy z ikonami w interfejsie
- `src/submaps.mjs:236` — `visibleNodeTypes`, typy do legendy poziomu

**Rationale:** Planowane rozszerzenie z decisions.md, etap B planu.

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

## Zmiany i recenzja

In Założenia projektu.

Jak zmiany mapy i założeń przechodzą przez recenzję człowieka.

<a id="z-czlowiek-zatwierdza"></a>
### Mapę zmienia tylko zatwierdzenie człowieka

`z-czlowiek-zatwierdza` · status: **accepted**

Tylko jawna akcja człowieka w interfejsie zapisuje zmianę diagramu. Dotyczy szkiców z panelu, z MCP i z ręcznej edycji.

#### Co obowiązuje
- Każda zmiana mapy jest najpierw szkicem (propozycją) z numerowanymi wersjami. Szkic zapisuje `propose_map_change` (agent przez MCP), panel asystenta oraz ręczna edycja w przeglądarce (**Przejrzyj zmiany**, `POST /api/propose`). Zapis szkicu nie zmienia zatwierdzonej mapy.
- Mapę zmienia dopiero decyzja `approve` na `POST /api/decision`. Ta sama recenzja dotyczy szkiców z panelu, z zewnętrznego klienta MCP i z ręcznej edycji: człowiek ogląda szkic i różnice, a potem zatwierdza konkretną wersję, prosi o poprawkę (`request_changes`) albo odrzuca (`reject`).
- Zatwierdzenie w jednej transakcji sprawdza wersję szkicu i rewizję mapy, ponownie stosuje operacje, porównuje wynik z różnicami pokazanymi w recenzji, zwiększa rewizję mapy i zapisuje w historii autora, recenzenta, powód, zmiany i zmienione założenia.
- Decyzję podpisuje imię właściciela z widoku **Uczestnicy**, a do czasu jego podania „Recenzent lokalny”.

#### Dlaczego
Mapa jest źródłem prawdy dla założeń projektu i agenci się do niej stosują. Gdyby agent mógł sam opublikować zmianę, mógłby też sam zmienić reguły, którymi jest związany. Agent proponuje, człowiek ogląda różnice i decyduje.

#### Skutki dla kodu i agentów
- Agent nie ma narzędzia MCP do zatwierdzania szkicu mapy (poza wyjątkiem `put_units` opisanym niżej). `propose_map_change` zwraca `review_url`, a decyzję człowiek podejmuje w aplikacji. Stan szkicu agent czyta przez `get_change_proposal` i `list_change_proposals`.
- Poprawkę szkicu składa tylko jego autor, w tym samym projekcie, z `proposal_id`, `expected_version` i pełną nową listą operacji.
- Trasy zapisu interfejsu przyjmują tylko żądania bez nagłówka `Authorization` i z nagłówkiem `Origin` równym adresowi aplikacji. Token agenta otwiera tylko `/mcp` (i hooki), więc agent nie wywoła `/api/decision`.
- Nowy kod, który zmienia mapę, ma iść przez `store.Propose` i `store.Decide`, a nie zapisywać dokument projektu bezpośrednio.

#### Granice i wyjątki
- **Świadomy, tymczasowy wyjątek.** Narzędzie MCP `put_units` z `approve: true` pozwala agentowi od razu zatwierdzić zmianę Systemu. Właściciel zdecydował 2026-12-07, że ten wyjątek zostaje na czas przebudowy Systemu, i potwierdził to ponownie tego samego dnia o 14:11 CET, po rekomendacji planu zgodności kodu i Systemu, żeby wyłączyć go wcześniej; jego wyłączenie opisuje zadanie T-24 („Wyłączyć approve w put_units po przebudowie”).
- Wyjątek w kodzie: narzędzie MCP `put_units` (model usług, czyli System) z `approve: true` tworzy szkic i od razu go zatwierdza w imieniu agenta, z potwierdzeniem zmiany założeń ustawionym na stałe. Opis narzędzia mówi, że właściciel pozwala na to na czas przebudowy Systemu; szkic, wersja i decyzja zostają w historii. Dokumentacja tego wyjątku nie opisuje. To samo robi przeniesienie projektu do Systemu z przeglądarki (`/api/projects/{id}/units/migrate` z `approve`), ale tam decyduje człowiek.
- Zadania nie są częścią diagramu: właściciel zmienia je bezpośrednio na tablicy, a agenci przez narzędzia zadań. Szkic mapy może zmienić u zadania tylko `anchors`.
- Lokalna aplikacja działa bez logowania: każdy, kto otworzy jej adres w przeglądarce, ma uprawnienia właściciela.

#### W kodzie
- `internal/store/proposals.go:274` – `Propose`, zapis wersji szkicu
- `internal/store/proposals.go:361` – `Decide`, jedyna ścieżka publikacji szkicu
- `internal/server/server.go:445` – odrzucenie zapisu z `Authorization` albo obcym `Origin`
- `internal/server/server.go:961` – `/api/decision` wywołuje `Decide` z imieniem właściciela
- `internal/mcp/mcp.go:437` – `propose_map_change` tylko zapisuje szkic
- `internal/mcp/mcp.go:336` – `put_units` z `approve` (wyjątek)
- `internal/store/system.go:567` – `ProposeUnits`, natychmiastowe zatwierdzenie przy `approve`
- `src/app.jsx:1160` – `reviewManual`, ręczna edycja wysyła szkic do recenzji

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)
- revision 11, 2026-12-07 00:48: changed description; draft by Local reviewer, approved by Local reviewer. Stany pięciu założeń usług zgodne z kodem: U-srv-2, U-hdr-1, U-cli-2, U-db-2 i U-web-1 z „plan” na „kod”, z odnośnikiem plik:linia (zadanie T-21). W z-czlowiek-zatwierdza, z-token i U-srv-2 notka o świadomym, tymczasowym wyjątku approve w put_units (decyzja właściciela z 2026-12-07, zadanie T-24). (przygotowane przez agenta w imieniu właściciela)
- revision 15, 2026-12-07 13:08: changed description; draft by Claude · zgodność z kodem, approved by Local reviewer. NIE ZATWIERDZAĆ przed decyzją właściciela, czy wyjątek `put_units` z `approve` zostaje na czas przebudowy Systemu (karta „Zostaw na czas przebudowy” z wątku wiki kontra rekomendacja 6 planu zgodności potwierdzona 7 grudnia 2026 o 03:40 CET). Jeśli wyjątek ma zniknąć: ten szkic usuwa notkę o nim z z-czlowiek-zatwierdza i z-token (T-24), najlepiej zatwierdzić go razem z wdrożeniem commita T-24. Jeśli wyjątek zostaje: odrzuć ten szkic, a commit T-24 nie trafi do main. Założenie usługi U-srv-2 zmienię przez `put_units` po wdrożeniu, bo szkic mapy nie zmienia pola `unit`. Szkic 65aca73b ma tę samą rewizję bazową 13: po zatwierdzeniu jednego z nich przeniosę drugi na nową rewizję.
- revision 16, 2026-12-07 13:39: changed description; draft by Claude · zgodność z kodem, approved by Local reviewer. Decyzja właściciela z 7 grudnia 2026, 14:11 CET (czat projektu: „zostawmy ten wyjątek na czas przebudowy”): `put_units` z `approve` zostaje dla agentów na czas przebudowy Systemu. Szkic przywraca teksty z-czlowiek-zatwierdza i z-token sprzed rewizji 15 (zmienił je szkic 57d8c851), z jednym dopiskiem o ponownym potwierdzeniu. Commit T-24 zdjęty z gałęzi claude/project-thread-adyrc9; zadanie T-24 wraca do zrobienia po przebudowie.

<a id="z-jeden-szkic"></a>
### Jeden szkic obejmuje mapę i poddiagramy

`z-jeden-szkic` · status: **accepted**

Cały zestaw zmian publikuje jedno zatwierdzenie konkretnej wersji.

#### Co obowiązuje
- Przy ręcznej edycji jeden szkic obejmuje mapę główną i dowolną liczbę poddiagramów. Poddiagramy są węzłami tego samego dokumentu projektu, więc jedna lista operacji może zmieniać wszystkie poziomy naraz.
- W trakcie edycji można utworzyć rodzica, wejść do jego nowego poddiagramu, dodać w nim węzły i połączyć je strzałką. **Cofnij** wycofuje ostatnią edycję. Robocze zmiany przeglądarka trzyma w pamięci bieżącej karty (`sessionStorage`), także po odświeżeniu.
- **Przejrzyj zmiany** zapisuje szkic na serwerze i pokazuje cały zestaw różnic. Z recenzji można wrócić do pracy (**Kontynuuj edycję**) albo zatwierdzić wersję.
- Każda poprawka szkicu tworzy nową wersję. Zatwierdzenie dotyczy wersji wskazanej w recenzji: gdy istnieje nowsza wersja, gdy mapa zmieniła rewizję albo gdy ponowne zastosowanie operacji daje inne różnice niż pokazane, zatwierdzenie zostaje odrzucone i trzeba odświeżyć porównanie (akcja `rebase` tworzy nową wersję względem bieżącej mapy).
- Zatwierdzenie publikuje cały zestaw jako jedną rewizję mapy, w jednej transakcji, z jednym wpisem historii.

#### Dlaczego
Zmiana w projekcie zwykle dotyka kilku poziomów naraz. Jedno zatwierdzenie konkretnej wersji daje pewność, że opublikowane zostało dokładnie to, co człowiek obejrzał, i że mapa nigdy nie stoi w połowie zmiany.

#### Skutki dla kodu i agentów
- Agent wysyła przez `propose_map_change` pełną listę operacji (od 1 do 10000) względem `base_revision`. Poprawka to pełna nowa lista z `proposal_id` i `expected_version`, a nie dopisanie operacji.
- Gdy mapa zmieni się w międzyczasie, szkic odnosi się do starej rewizji; zatwierdzenie zwraca konflikt, dopóki szkic nie zostanie porównany z bieżącą mapą.
- Kod publikacji nie może dzielić szkicu na części ani zapisywać operacji po jednej.

#### Granice i wyjątki
- Szkic dotyczy jednego projektu. Robocza kopia w przeglądarce jest osobna dla każdego projektu i przepada razem z kartą.
- Usunięcie węzła nadrzędnego obejmuje jego potomków, powiązane strzałki i przypięcia zadań; te skutki są widoczne w różnicach przed zatwierdzeniem.

#### W kodzie
- `internal/store/proposals.go:217` – `checkVersion`, zatwierdza się tylko bieżącą wersję
- `internal/store/proposals.go:361` – `Decide`: rewizja, ponowne zastosowanie, porównanie różnic, jedna rewizja
- `internal/store/apply.go:364` – `Apply`, cały zestaw operacji naraz
- `src/useManualDraft.js:98` – `useManualDraft`, roboczy szkic w `sessionStorage`
- `src/app.jsx:1160` – `reviewManual`, wysłanie szkicu do recenzji

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-zmiana-zalozen"></a>
### Zmiana założenia nie przechodzi niezauważona

`z-zmiana-zalozen` · status: **accepted**

Recenzja wyróżnia zmienione założenia, a ich zatwierdzenie wymaga osobnego potwierdzenia. Agent nie zgłosi też wyniku zadania, dopóki nie przeczyta założeń zmienionych w trakcie jego pracy.

#### Co obowiązuje
- **Recenzja szkicu.** Każda wersja szkicu ma listę `rule_changes`: dodane, zmienione i usunięte założenia projektu oraz zmienione listy założeń kroków i strzałek. Panel recenzji pokazuje ją nad różnicami. Przycisk zatwierdzenia działa dopiero po zaznaczeniu potwierdzenia, a API `/api/decision` odrzuca `approve` bez `confirm_rules: true`.
- **Lista szkiców i historia.** Szkic zmieniający założenia ma znacznik „Założenia: N”. Zdarzenie zatwierdzenia w historii zapisuje, które założenia zmieniono.
- **Zadania.** `record_result` odrzuca wynik, gdy po podjęciu zadania zmieniły się założenia projektu albo założenia elementów, do których przypięto zadanie. Komunikat wymienia zmiany. Agent czyta je przez `get_rules`, sprawdza wynik i ponawia zgłoszenie z `rules_revision` równym bieżącej rewizji. Zadanie zapisuje tę rewizję. Gdy założenie zmieni się po podjęciu pracy, zadanie dostaje w interfejsie znacznik **Do ponownego sprawdzenia**, a `get_task` zwraca te zmiany w `rules_drift`.
- **Co jest zmianą założenia.** Zmiana nazwy, typu, opisu, treści założeń, statusu, następcy, uzasadnienia albo daty decyzji. Także wejście do zbioru założeń lub wyjście z niego, na przykład przez przeniesienie całej grupy. Przesunięcie karty, etykiety i przeniesienie w obrębie zbioru nie są zmianą.

#### Dlaczego
Mapa jest źródłem prawdy dla założeń, więc zmiana założenia zmienia zachowanie wszystkich agentów. Taka zmiana nie może się ukryć wśród przesunięć kart, a praca zaczęta na starych założeniach nie może zostać oddana bez sprawdzenia.

#### Skutki dla kodu i agentów
- Po odrzuceniu `record_result` agent czyta zmienione założenia (`get_rules` z `ids`), sprawdza wynik i wysyła go ponownie z `rules_revision`. Nie wolno obchodzić blokady samym podaniem rewizji bez przeczytania zmian.
- Hooki sesji pokazują agentowi zmienione założenia przed kolejnym poleceniem.
- Kod, który dodaje nowe pole wpływające na treść założenia, musi je dopisać do `RuleFields`, inaczej jego zmiana nie będzie wyróżniana.

#### Granice i wyjątki
- Wyjątek w kodzie: MCP `put_units` z `approve: true` zatwierdza szkic modelu usług z potwierdzeniem ustawionym na stałe, bez akcji człowieka. Opis narzędzia mówi, że model nie zawiera wiążących założeń projektu (te zmienia się przez `propose_map_change`).
- Szkice zapisane przed śledzeniem założeń dostają `rule_changes` wyliczone w przybliżeniu z samych różnic.
- Blokada wyniku nie ocenia, czy wynik jest zgodny z założeniami; wymusza tylko, by agent je przeczytał.

#### W kodzie
- `internal/store/rules.go:486` – `ruleImpact`, lista `rule_changes`
- `internal/store/rules.go:13` – `RuleFields`, pola będące zmianą założenia
- `internal/store/proposals.go:419` – odmowa `approve` bez `confirm_rules`
- `internal/store/tasks.go:776` – `RecordResult`, blokada wyniku przy zmienionych założeniach
- `internal/store/rules.go:611` – `ruleDrift`, zmiany od rewizji podjęcia
- `src/app.jsx:2228` – pole potwierdzenia i zablokowany przycisk zatwierdzenia
- `src/ProposalList.jsx:126` – znacznik „Założenia: N”

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-status"></a>
### Założenie ma status

`z-status` · status: **accepted**

Obowiązuje, Propozycja albo Nieaktualne. Agentów wiążą tylko obowiązujące. Nieaktualne zostaje na mapie jako historia decyzji.

#### Co obowiązuje
- `accepted` (domyślny): zwykła karta. Obowiązuje: trafia do spisu na starcie sesji, do `get_rules`, `check_change` i blokady wyniku zadania. Tenetmap zapisuje ten status jako brak pola.
- `proposed`: przerywana ramka i znacznik „Propozycja”. Nie obowiązuje; spis wymienia takie założenia osobno jako propozycje.
- `superseded`: wyblakła, przekreślona karta i znacznik „Nieaktualne”. Nie obowiązuje; spis podaje następcę.
- Nieaktualnego założenia nie trzeba usuwać. Ustawia się `status` na `superseded`, następcę w `superseded_by` oraz `rationale` (dlaczego tak ustalono) i `decided` (data decyzji RRRR-MM-DD). Założenie zostaje na mapie jako historia decyzji, a agenci widzą, co je zastąpiło. Aby przyjąć propozycję, ustawia się `status` na `accepted`.
- W formularzu założenia te pola to **Status założenia**, **Data decyzji**, **Zastąpione przez** i **Uzasadnienie**. Inspektor pokazuje sekcję „Decyzja” z linkami do następcy i do założeń, które to założenie zastępuje.

#### Dlaczego
Decyzje się zmieniają, a historia decyzji jest cenna: usunięte założenie nie mówi, co obowiązywało i dlaczego to zmieniono. Status pozwala też pokazać propozycję do dyskusji, która jeszcze nikogo nie wiąże.

#### Skutki dla kodu i agentów
- `get_rules` bez filtrów zwraca tylko obowiązujące, a pozostałe wymienia w `not_binding`; w trybie `since_revision` te, które zmieniły się po rewizji N, są w `removed` ze statusem. Zapytanie o konkretne `ids` zwraca też nieobowiązujące, z ich statusem.
- `check_change` bierze pod uwagę tylko obowiązujące.
- Agent nie usuwa ani nie przepisuje po cichu założenia: w `propose_map_change` ustawia `superseded` z następcą albo `proposed` dla reguły do dyskusji. Zmiana statusu jest zmianą założenia i wymaga potwierdzenia w recenzji.

#### Granice i wyjątki
- Status i następcę może mieć tylko węzeł typu założenie. Założenie z następcą musi mieć status `superseded`, następca musi być innym założeniem na mapie, a szkic usuwający założenie, które jest czyimś następcą, zostaje odrzucony.
- Listy `assumptions` przy krokach i strzałkach nie mają statusu: obowiązują zawsze.

#### W kodzie
- `internal/store/common.go:44` – `RuleStatuses`
- `internal/store/project.go:219` – `Binding`, obowiązuje bez statusu albo z `accepted`
- `internal/store/apply.go:183` – `validateDecision`, reguły statusu i następcy
- `internal/store/apply.go:436` – `accepted` zapisywany jako brak pola
- `internal/store/rules.go:98` – `rules`, podział na obowiązujące i `not_binding`
- `internal/store/check.go:291` – `check_change` tylko dla obowiązujących
- `src/RuleStatus.jsx:7` – etykiety statusów w interfejsie

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-odpowiedz"></a>
### Odpowiedź wiąże dopiero jako założenie

`z-odpowiedz` · status: **accepted**

Odpowiedź na pytanie agenta wiąże agentów po dopisaniu jej do mapy jako założenia i zatwierdzeniu szkicu.

#### Co obowiązuje
- Gdy mapa i założenia nie rozstrzygają decyzji, agent nie zgaduje. `ask_owner` zapisuje pytanie przypięte do elementu mapy (`element_id`), zadania (`task_id`) albo obu. W `options` agent podaje rozważane odpowiedzi (najwyżej 6), a w `context` to, co już wie. Ponowienie z tym samym `request_id` zwraca to samo pytanie.
- Człowiek odpowiada w aplikacji (wybiera jedną z propozycji agenta albo wpisuje własną) albo zamyka pytanie bez odpowiedzi. Pytania widać w sekcji **Pytania do Ciebie** w widoku **Praca zespołu**, w zakładce **Zadania** inspektora i w oknie zadania.
- Agent odczytuje stan i odpowiedź przez `get_question` albo `list_questions` z `mine: true`, a pytania przy elemencie widzi też w `get_element_context`. Do tego czasu wykonuje pracę, która nie zależy od odpowiedzi.
- Odpowiedź wskazuje kierunek, ale nie jest założeniem. Wiąże agentów dopiero wtedy, gdy człowiek dopisze ją do mapy. Przycisk **Zapisz jako założenie** przygotowuje szkic, który dopisuje tekst do założeń elementu, do którego przypięto pytanie; założenie obowiązuje po zatwierdzeniu tego szkicu.

#### Dlaczego
Odpowiedź w wątku dotyczy jednej sytuacji i jednego agenta. Żeby wiązała wszystkich, musi trafić do źródła prawdy, czyli na mapę, i przejść tę samą recenzję co każda zmiana założeń.

#### Skutki dla kodu i agentów
- Agent traktuje odpowiedź jako wskazówkę do bieżącej pracy, a nie jako regułę dla innych zadań. Wiążące są tylko założenia z `get_rules` i z kontekstu elementu.
- Szkic z odpowiedzi to zwykły szkic z panelu (operacja `update` listy `assumptions` elementu); zmienia założenia elementu, więc jego zatwierdzenie wymaga potwierdzenia zmiany założeń. Pytanie zapamiętuje `draft_id`, a interfejs prowadzi do tego szkicu.

#### Granice i wyjątki
- Zapisać jako założenie można tylko odpowiedź (stan `answered`) na pytanie przypięte do elementu, który jest na mapie. Pytanie przypięte wyłącznie do zadania nie ma tej opcji.
- Odpowiedź trafia do listy założeń elementu, a nie jako osobny węzeł założenia projektu. Założenie projektu trzeba dodać zwykłą edycją mapy.

#### W kodzie
- `internal/team/questions.go:112` – `AskOwner`
- `internal/team/questions.go:251` – `AnswerQuestion`, odpowiedź albo zamknięcie
- `internal/team/questions.go:296` – `DraftRule`, szkic z odpowiedzi
- `internal/server/server.go:1100` – akcja `draft_rule` z przeglądarki
- `src/Questions.jsx:21` – `RuleFromAnswer`, przycisk **Zapisz jako założenie**

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

## Zadania

In Założenia projektu.

Jak zadania łączą się z mapą i kto je zamyka.

<a id="z-przypiete"></a>
### Każde zadanie jest przypięte do mapy

`z-przypiete` · status: **accepted**

create_task wymaga co najmniej jednego istniejącego węzła albo strzałki. Szkic, który zostawiłby otwarte zadanie bez przypięcia, zostaje odrzucony.

#### Co obowiązuje
- `create_task` wymaga `anchors`, czyli co najmniej jednego istniejącego węzła albo strzałki, których dotyczy praca. Bez przypięcia albo z nieistniejącym ID zadanie nie powstaje, a komunikat każe odczytać mapę przez `get_project_map`.
- Człowiek dodający zadanie na tablicy też musi wskazać element mapy (wystarczy tytuł i element).
- Przypięcie zmienia się później przez szkic mapy (operacja `update` typu `task` z `values.anchors`; to jedyna zmiana zadania możliwa w szkicu), przez edycję w oknie zadania albo przez propozycję `propose_task_change`. Każda z tych dróg wymaga co najmniej jednego elementu.
- Szkic, który usuwa elementy i zostawiłby otwarte (niezakończone) zadanie bez żadnego elementu, zostaje odrzucony z prośbą o wcześniejsze przypięcie zadania gdzie indziej albo jego zakończenie.
- Przywrócenie usuniętego zadania odrzuca się, gdy żaden z jego elementów już nie istnieje.

#### Dlaczego
Żeby nikt nie tworzył zadań oderwanych od projektu i nie pracował nad czymś, czego mapa nie pokazuje. Przypięcie wiąże zadanie z założeniami jego elementów: na nich opiera się blokada wyniku i znacznik **Do ponownego sprawdzenia**, a zadanie widać przy karcie na mapie.

#### Skutki dla kodu i agentów
- Gdy praca nie pasuje do żadnego elementu, agent nie tworzy zadania, tylko proponuje brakujący element przez `propose_map_change` albo pyta właściciela (`ask_owner`).
- Zadanie przypięte do kilku kart pojawia się przy każdej z nich i raz na tablicy.
- Kod usuwający elementy mapy musi zachować tę kontrolę w `Apply`.

#### Granice i wyjątki
- Zakończone zadanie może stracić wszystkie przypięcia. Kontrola dotyczy też tylko zadań, które przed szkicem miały jakieś przypięcie.
- Adres elementu Systemu (`unit:…`) jest dozwolonym przypięciem i nie jest sprawdzany: zadanie zachowuje adres, nawet gdy model go już nie ma.

#### W kodzie
- `internal/store/tasks.go:258` – `CreateTask`, wymagane `anchors`
- `internal/store/apply.go:500` – odrzucenie szkicu, który osieroca otwarte zadanie
- `internal/store/apply.go:406` – w szkicu zadanie zmienia tylko `anchors`
- `internal/team/tasks.go:165` – `checkAnchors` dla tablicy i edycji
- `internal/store/units.go:34` – `IsUnitAnchor`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-jeden-wykonawca"></a>
### Zadanie w toku ma jednego wykonawcę

`z-jeden-wykonawca` · status: **accepted**

Agent rozpoczyna pracę po udanym claim_task. Przy równoczesnym podjęciu tylko jeden dostaje zadanie.

#### Co obowiązuje
- Każdy niezależny agent korzysta z osobnego tokenu MCP i rozpoczyna pracę po udanym `claim_task`. Samo wypisanie zadania w `list_work` niczego nie rezerwuje.
- `claim_task` w jednej transakcji zapisu (SQLite `BEGIN IMMEDIATE`, blokada zapisu przed odczytem zadania) sprawdza dostępność zadania i zapisuje wykonawcę, stan „W toku”, rewizję mapy z chwili podjęcia, założenia przypiętych elementów i wpis historii. Pierwsza udana transakcja wygrywa, drugi agent dostaje konflikt.
- Ponowienie żądania przez wykonawcę zadania w toku zwraca dotychczasowe przypisanie. Ta sama reguła dotyczy dwóch sesji ze wspólnym tokenem, bo reprezentują jednego wykonawcę.
- Podjąć można tylko zadanie w „Do zrobienia”, bez wykonawcy albo przypisane właśnie temu agentowi, po zakończeniu zadań, od których zależy, i w limicie zadań w toku na osobę, jeśli właściciel go ustawił.
- Zmiany stanu, wynik i dziennik zadania zapisuje tylko jego wykonawca. `update_task` z `todo` oddaje zadanie i czyści wykonawcę.

#### Dlaczego
Dwóch agentów pracujących nad tym samym zadaniem zdublowałoby pracę i nadpisywało swoje wyniki. Transakcja w bazie rozstrzyga wyścig niezależnie od tego, co agenci widzieli wcześniej.

#### Skutki dla kodu i agentów
- Agent czeka na sukces `claim_task`, zanim zacznie pracę. Przy konflikcie odświeża `list_work` i bierze następne zadanie.
- Docelowa migracja na PostgreSQL ma zachować transakcyjne podjęcie zadania przez jednego agenta.

#### Granice i wyjątki
- Właściciel może na tablicy przenieść przypisane zadanie do „W toku” bez `claim_task`; zadanie bez wykonawcy nie może tam trafić, a zadanie w toku nie może stracić wykonawcy.
- Jedno zadanie ma jednego wykonawcę, ale wykonawca może mieć kilka zadań w toku, chyba że właściciel ustawi limit.

#### W kodzie
- `internal/store/tasks.go:421` – `ClaimTask`
- `internal/store/db.go:261` – `Transaction`, zapis z `BEGIN IMMEDIATE`
- `internal/store/tasks.go:485` – `OwnedTask`, zmiany tylko przez wykonawcę
- `internal/store/tasks.go:500` – `UpdateTask`, `todo` oddaje zadanie
- `internal/mcp/mcp.go:389` – narzędzie `claim_task`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-odbior"></a>
### Wynik zadania odbiera człowiek

`z-odbior` · status: **accepted**

Agent zgłasza wynik do recenzji, a człowiek wybiera Przyjmij wynik albo Poproś o poprawki.

#### Co obowiązuje
- Wykonawca zgłasza wynik przez `record_result`, który ustawia stan „Do recenzji”. Wynik może zawierać `code` z `commits`, `pull_request` i `summary` (co robią zmiany i jakie testy przeszły); w oknie zadania widać to jako **Zmiany w kodzie**.
- Zadanie kończy człowiek. **Przyjmij wynik** ustawia stan „Zakończone” i zapisuje, kto i kiedy przyjął. **Poproś o poprawki** wymaga komentarza, przywraca stan „W toku” i przekazuje komentarz agentowi w `review_feedback`. Agent poprawia pracę i zgłasza nowy wynik z nowym `request_id`.
- To samo działa na tablicy: przeciągnięcie karty z „Do recenzji” na „Zakończone” przyjmuje wynik, a z powrotem na „W toku” prosi o poprawki.
- Decyzje w przeglądarce podpisuje imię właściciela z widoku **Uczestnicy**, a do tego czasu „Recenzent lokalny”. Każde połączenie agenta ma własny token, który można wyłączyć, i opcjonalnie dostęp do jednego projektu.

#### Dlaczego
Agent może uznać pracę za skończoną, choć nie spełnia ona kryterium odbioru. O tym, czy praca jest skończona, decyduje człowiek.

#### Skutki dla kodu i agentów
- Agent nie ustawi stanu `done` ani `review` przez `update_task`; wynik zgłasza tylko `record_result`. Po prośbie o poprawki czyta `review_feedback` w `get_task` i wysyła nowy wynik z nowym `request_id` (ten sam `request_id` z tym samym wynikiem zwraca już zapisany wynik).
- Recenzja agenta (`submit_review`, werdykt `ok`, `concerns` albo `blocking`) tylko doradza: wynik nadal odbiera człowiek.
- `create_task` z `reviewer` wskazuje osobę, która odbiera wynik; musi to być aktywna osoba z widoku **Uczestnicy**.

#### Granice i wyjątki
- Scalony pull request na GitHubie nie zamyka zadania; Tenetmap tylko czyta GitHuba.
- Kod nie ogranicza decyzji do osoby z pola `reviewer`: decyzję zapisuje każde działanie z lokalnej przeglądarki, pod imieniem właściciela.
- Zakończone zadanie właściciel może ponownie otworzyć, przenosząc je na tablicy do innej kolumny.

#### W kodzie
- `internal/store/tasks.go:776` – `RecordResult`, stan „Do recenzji”
- `internal/team/tasks.go:19` – `review`, przyjęcie albo poprawki z komentarzem
- `internal/team/tasks.go:74` – `ReviewTask`, decyzja właściciela
- `internal/store/tasks.go:509` – `update_task` odrzuca `review` i `done`
- `src/TaskPanel.jsx:449` – przyciski **Przyjmij wynik** i **Poproś o poprawki**
- `internal/team/members.go:217` – `OwnerName`, podpis decyzji

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-dziennik"></a>
### Praca nad zadaniem zostawia historię

`z-dziennik` · status: **accepted**

Zmiany stanu zapisują się same, a agent dopisuje wpisy dziennika w trakcie pracy.

#### Co obowiązuje
- Każda zmiana stanu zadania (utworzenie, podjęcie, zmiana stanu, wynik, przyjęcie, prośba o poprawki, edycja) sama zapisuje zdarzenie w historii projektu, z autorem i czasem.
- W trakcie pracy agent prowadzi dziennik przez `comment_task`: po każdym ważnym kroku dopisuje krótki wpis rodzaju `progress` (co zrobił), `finding` (co ustalił), `decision` (co wybrał i dlaczego) albo `summary` (stan prac, np. przed przerwą). W `minutes` podaje czas poświęcony na opisany krok (od 1 do 1440), a treść może pisać Markdownem.
- Właściciel dodaje własne komentarze w oknie zadania, w edytorze z paskiem formatowania, który zapisuje Markdown czytelny dla agentów. Komentarz może wołać uczestnika przez `@Nazwa`, a odpowiedź trafia do wątku przez `reply_to`.
- Oś czasu ze stanami, wpisami i czasem pracy widać w szczegółach zadania (**Historia i dziennik pracy**) oraz w zakładce **Zadania** elementu mapy, do którego zadanie jest przypięte.

#### Dlaczego
Stan pracy jest przy zadaniu, a nie w sesji agenta. Zamknięty laptop niczego nie gubi, a nawet świeży agent bez pamięci poprzedniej sesji może ruszyć dalej z opisu, kryterium, dziennika i wyniku. Człowiek widzi, co agent zrobił, ustalił i zdecydował.

#### Skutki dla kodu i agentów
- Zanim agent przerwie albo skończy turę, zostawia wpis, gdzie skończył i co dalej, z gałęzią i commitami.
- Komentarze właściciela i poprzednie wpisy agent czyta w historii zwracanej przez `get_task`.
- Kod, który zmienia zadanie, dopisuje zdarzenie przez `store.History`.

#### Granice i wyjątki
- Komentować może każdy uczestnik projektu, nie tylko wykonawca.
- Dziennik nie zastępuje wyniku: zadanie przechodzi do recenzji tylko przez `record_result`.

#### W kodzie
- `internal/store/tasks.go:578` – `CommentTask`, wpis dziennika
- `internal/store/proposals.go:349` – `History`, zapis zdarzenia
- `internal/store/common.go:32` – `TaskCommentKinds`
- `internal/team/tasks.go:1256` – `GetTask`, historia zadania dla agenta
- `src/TaskTimeline.jsx:196` – oś czasu zadania
- `src/app.jsx:2132` – historia zadań w zakładce elementu

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-tablica"></a>
### Zadania całego projektu pokazuje tablica

`z-tablica` · status: **accepted**

Kolejność w kolumnie Do zrobienia to kolejka, z której agenci biorą pracę.

#### Co obowiązuje
- Zadania całego projektu pokazuje **Tablica zadań** w lewym menu, w kolumnach według stanu: Do zrobienia, W toku, Zablokowane, Do recenzji, Zakończone. Ma wyszukiwarkę i filtr wykonawcy, a kliknięcie karty otwiera szczegóły zadania.
- Właściciel planuje pracę na tablicy: karty przeciąga się między kolumnami i w obrębie kolumny. Kolejność w **Do zrobienia** to kolejka, z której agenci biorą pracę: MCP `list_work` zwraca zadania w tej kolejności, a agent bierze pierwsze zadanie z „Do zrobienia”, które może podjąć.
- Przeciągnięcie wyniku z **Do recenzji** na **Zakończone** przyjmuje go, a z powrotem na **W toku** prosi o poprawki z komentarzem. Wynik do recenzji zgłasza tylko wykonawca, więc żadnej karty nie przenosi się do **Do recenzji**, a zadanie zamyka się tylko przez przyjęcie wyniku. Zadanie bez wykonawcy nie trafi do **W toku**.
- Właściciel dodaje zadania na tablicy (wystarczy tytuł i element mapy), edytuje je w oknie zadania i ma szybkie akcje w menu karty, które działa też z klawiatury i na ekranach dotykowych.
- Zadania mają opcjonalny priorytet i etykiety. Tablica grupuje karty w wiersze według wykonawcy, priorytetu albo obszaru mapy, filtruje je (np. **Czeka na mnie**) i ma widok listy ze zmianami wielu zadań naraz.
- W drzewie obok nazwy węzła z zadaniami widać licznik. Kliknięcie go pokazuje ten węzeł na mapie, z otwartymi grupami wokół niego i z zadaniami przypiętymi bezpośrednio do niego w panelu obok mapy. Samo drzewo nie wypisuje zadań.

#### Dlaczego
Rozwijana lista zadań pod drzewem była nieczytelna przy wielu zadaniach i powtarzała to, co pokazują mapa i tablica. Tablica daje jedno miejsce do planowania, a jej kolejność steruje pracą agentów.

#### Skutki dla kodu i agentów
- Kolejność zapisuje pole `rank` zadania; nowe zadanie trafia na koniec kolejki. Interfejs i serwer sortują tak samo (po `rank`, a bez niego po miejscu na liście).
- Agent nie wybiera zadania dowolnie: bierze pierwsze, które może podjąć, a zadanie już w toku kontynuuje przed nowym.
- Przeciąganie zbudowano na wbudowanym w przeglądarkę przeciąganiu, bez biblioteki.

#### Granice i wyjątki
- Kolejka tylko porządkuje pracę: `claim_task` nie odrzuca zadania dalszego w kolejce, a wypisanie w `list_work` niczego nie rezerwuje.
- Właściciel może ustawić limity pracy w toku dla kolumn (pokazywane na tablicy) i na osobę (`claim_task` odrzuca kolejne zadanie).

#### W kodzie
- `internal/store/tasks.go:79` – `TaskQueue`, kolejność po `rank`
- `internal/store/tasks.go:218` – `ListWork` w kolejności tablicy
- `internal/team/tasks.go:755` – `MoveTask`, przeniesienie i kolejność
- `internal/team/tasks.go:297` – `place`, nadanie `rank`
- `src/taskBoard.mjs:54` – `dropAction`, znaczenie upuszczenia karty
- `src/TaskBoard.jsx:812` – komponent tablicy

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-lista-zadan"></a>
### Zadania jako rozwijana lista pod drzewem

`z-lista-zadan` · status: **superseded**

Superseded by [Zadania całego projektu pokazuje tablica](#z-tablica).

Lista Wszystkie zadania w lewym menu.

#### Co obowiązuje
Nie obowiązuje. Wcześniej zadania całego projektu pokazywała rozwijana lista **Wszystkie zadania** pod drzewem mapy w lewym menu.

#### Dlaczego
Przy wielu zadaniach lista była nieczytelna. Zastąpiła ją tablica zadań. Lista pod wierszem drzewa była nieczytelna w wąskim menu i powtarzała to, co pokazują już mapa i tablica.

#### Co ją zastąpiło
Założenie „Zadania całego projektu pokazuje tablica” (`z-tablica`): **Tablica zadań** w lewym menu, z kolumnami według stanu, wyszukiwarką, filtrem wykonawcy i kolejką „Do zrobienia”. Drzewo pokazuje teraz tylko licznik zadań przy nazwie węzła; kliknięcie licznika pokazuje węzeł na mapie i jego zadania w panelu obok mapy.

**Rationale:** Przy wielu zadaniach lista była nieczytelna. Zastąpiła ją tablica zadań.

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

## Agenci

In Założenia projektu.

Jak agenci łączą się z Tenetmap i co im wolno.

<a id="z-mcp"></a>
### Agenci pracują przez MCP

`z-mcp` · status: **accepted**

Użytkownik daje polecenie w terminalu albo aplikacji desktopowej, a agent dobiera do niego operacje na mapie i zadaniach. Tenetmap udostępnia te operacje jako narzędzia MCP, a człowiek w aplikacji śledzi pracę i przegląda zgłoszone zmiany.

#### Co obowiązuje

- Integracja z zewnętrznymi agentami (Claude Code, Codex, Claude Desktop i inni klienci MCP) odbywa się przez MCP. Jeden serwer w Go udostępnia aplikację i endpoint MCP przez Streamable HTTP pod ścieżką `/mcp` (lokalnie `http://127.0.0.1:8765/mcp`, odpowiedzi JSON). Cała aplikacja, łącznie z serwerem MCP, działa w Dockerze, a Compose publikuje port tylko na `127.0.0.1`.
- Serwer obsługuje dwie wersje protokołu i nie prowadzi sesji w żadnej z nich. Klient 2026-07-28 (np. Claude Code 2.1.334) nie wysyła `initialize`: każde żądanie podaje wersję, możliwości klienta i metodę w `_meta` oraz w nagłówkach `MCP-Protocol-Version`, `Mcp-Method` i `Mcp-Name`, a `server/discover` opisuje serwer; niezgodność nagłówka z treścią żądania daje 400. Klient 2025-11-25, 2025-06-18 albo 2025-03-26 zaczyna od `initialize` i używa `tools/list`, `tools/call` oraz `ping`.
- Każde wywołanie wymaga nagłówka `Authorization: Bearer <token-agenta>`; bez ważnego tokenu odpowiedź to 401. Tenetmap nie obsługuje OAuth: adresy, których klient szuka po 401 (`/.well-known/…`, `/register`, `/authorize`, `/token`), odpowiadają 404 z informacją, że trzeba podać token agenta.
- Serwer daje 31 narzędzi (m.in. `list_projects`, `get_rules`, `check_change`, `get_element_context`, `list_work`, `get_task`, `create_task`, `claim_task`, `update_task`, `comment_task`, `record_result`, `get_inbox`, `ask_owner`, `propose_map_change`) i 3 prompty: `review_queue`, `review_task`, `work_queue`.
- Agent sam dobiera narzędzia do polecenia. „Pokaż otwarte zadania w projekcie Order system” wymaga tylko `list_work`. „Podejmij zadanie dotyczące ponowienia płatności i sprawdź jego warunki” prowadzi do wyboru zadania, `claim_task` i odczytu kontekstu, a po pracy do `record_result`.
- Instrukcje serwera (z `initialize` i `server/discover`) mówią agentowi: mapa jest źródłem prawdy dla założeń; przed planowaniem albo zmianą kodu wywołaj `get_rules`, przed konkretną zmianą `check_change`; nigdy nie zmieniaj ani nie obchodź założeń po cichu; zmiany mapy idą przez `propose_map_change` i recenzję w przeglądarce; podejmij zadanie przez `claim_task`, prowadź stan przez `update_task`, dziennik przez `comment_task`, listę kontrolną przez `check_item`, wynik zgłoś przez `record_result` z opisem kodu; sprawdzaj `list_mentions`; nowe zadanie musi być przypięte do elementów mapy.
- Narzędzia MCP zapisują propozycje mapy i postęp zadań, a decyzje (zatwierdzenie szkicu, przyjęcie wyniku) podejmuje człowiek w przeglądarce. Ta sama recenzja dotyczy szkiców z panelu asystenta i z zewnętrznego klienta MCP.

#### Dlaczego

Agent ma móc samodzielnie utworzyć diagram i zaproponować zmiany w istniejącym diagramie przez rzeczywisty, lokalny serwer MCP. Pracę wykonuje agent, z którym użytkownik już rozmawia w terminalu albo aplikacji desktopowej; Tenetmap jest miejscem, w którym człowiek śledzi tę pracę i przegląda zgłoszone zmiany. Bezstanowy serwer i dwie wersje protokołu ograniczają ryzyko zmian transportu w MCP 2026-07-28 (obsługa dwóch wersji i testy zgodności).

#### Skutki dla kodu i agentów

- Nowa operacja dla agentów to schemat w `internal/mcp/spec.json` i gałąź w `CallTool`; test zgodności sprawdza, że schematy i prompty zgadzają się z wersją nagraną z wcześniejszej implementacji w Pythonie.
- Autor operacji pochodzi z tokenu, nie z argumentów. Połączenie ograniczone do projektu dostaje odmowę, gdy `project_id` wskazuje inny projekt.
- Bez MCP agent może czytać założenia przez HTTP (`GET /api/rules`, `GET /api/check`), a w CI scenariusz MCP przechodzi w obu wersjach protokołu (`go run ./tests/e2e`).
- Agent, który nie może edytować zadania, proponuje zmianę przez `propose_task_change`; gdy mapa nie rozstrzyga decyzji, pyta przez `ask_owner` zamiast zgadywać.

#### Granice i wyjątki

- MCP nie daje narzędzia do przyjęcia wyniku zadania ani do zatwierdzenia zwykłego szkicu mapy. Wyjątek: `put_units` z `approve: true` zatwierdza szkic modelu usług od razu w imieniu agenta (zob. założenie o tokenie).
- `check_change` porównuje słowa, nie znaczenie, i nie ocenia zgodności zmiany z założeniami. Tenetmap nie sprawdza jeszcze kodu.
- Dokumentacja Codex nie mówi, jak uruchamia `http_headers_helper`; `tenetmap connect` zapisuje je jako `sh -c '…'`, a `tenetmap doctor` wykaże, gdy Codex nie połączy się z MCP.

#### W kodzie

- `internal/server/server.go:552` — obsługa `/mcp`: token Bearer, 401, zakres projektu połączenia
- `internal/server/server.go:393` — odpowiedź 404 zamiast OAuth
- `internal/mcp/mcp.go:43` — obsługiwane wersje protokołu
- `internal/mcp/mcp.go:74` — instrukcje serwera dla agenta
- `internal/mcp/mcp.go:300` — `CallTool`, wszystkie narzędzia i sprawdzenie zakresu
- `internal/mcp/mcp.go:477` — `GetPrompt`: `review_queue`, `work_queue`, `review_task`
- `internal/mcp/mcp.go:690` — `HandleHTTP`, rozpoznanie wersji protokołu

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-token"></a>
### Każdy agent ma własny token

`z-token` · status: **accepted**

Token wskazuje autora operacji. Nie pozwala zatwierdzić szkicu ani przyjąć wyniku.

#### Co obowiązuje

- Każde połączenie agenta to uczestnik typu agent w widoku **Uczestnicy**: nazwa (np. „Claude · Linux · shop”), opis miejsca pracy, opiekun i opcjonalnie jeden projekt, poza którym agent nie widzi map. Ma własny token Bearer.
- Token pokazuje się raz, razem z poleceniem dla Claude Code i konfiguracją Codex. Baza przechowuje tylko skrót SHA-256, więc zgubiony token się zastępuje, a nie odczytuje. **Nowy token** od razu unieważnia poprzedni. **Wyłącz** od razu odcina token: następne wywołanie dostaje 401. Wyłączone połączenie wraca tylko z nowym tokenem. Właściciela i wewnętrznych połączeń panelu nie da się wyłączyć.
- Nazwa połączenia z tokenu jest autorem każdej operacji MCP: szkicu, wpisu historii, komentarza, wyniku, pytania, recenzji. Agent nie może podać innego autora w argumentach.
- Połączenie ograniczone do projektu dostaje odmowę („This connection has access only to the project …”) przy każdym innym `project_id`, a `list_projects` pokazuje mu tylko ten projekt.
- Wbudowane połączenia mają tokeny w plikach katalogu stanu serwera (`/data/` kontenera, prawa `0600`): `agent.token` („Codex MCP”) i `agent-b.token` („Claude MCP”) działają od pierwszego startu, a `panel-demo.token`, `panel-codex.token` i `panel-claude.token` są autorami propozycji z panelu. Wyłączenie wbudowanego agenta przetrwa restart.
- `tenetmap connect` daje każdemu programowi w repozytorium osobne połączenie (np. „Claude · shop”, „Codex · shop”), ograniczone do projektu. Token trafia do `~/.config/tenetmap/headers/` (katalog `0700`, pliki `0600`), nigdy do repozytorium; Claude Code czyta go przez `headersHelper`, Codex przez `http_headers_helper`, a hooki z pliku `.header`.
- Token nie daje uprawnień człowieka. Lokalne API interfejsu przy zapisie wymaga braku nagłówka `Authorization` i nagłówka `Origin` zgodnego z adresem aplikacji, więc zatwierdzenie szkicu (`/api/decision`, przy zmianie założeń z `confirm_rules: true`) oraz **Przyjmij wynik** i **Poproś o poprawki** działają tylko z lokalnej przeglądarki. Decyzje podpisuje imię właściciela z widoku **Uczestnicy**, a do tego czasu „Recenzent lokalny”.

#### Dlaczego

Zadanie w toku ma jednego wykonawcę. Każdy niezależny agent korzysta z osobnego tokenu MCP i zaczyna pracę po udanym `claim_task`. Baza w jednej transakcji (`BEGIN IMMEDIATE`) sprawdza dostępność zadania i zapisuje wykonawcę, status i wpis historii, więc przy równoczesnym podjęciu tylko jeden agent dostaje zadanie, a drugi konflikt. Dwie sesje ze wspólnym tokenem są jednym wykonawcą, dlatego niezależni agenci muszą mieć osobne tokeny. Wynik zadania odbiera człowiek, a własny token każdego połączenia pozwala wyłączyć jednego agenta bez ruszania innych i wiedzieć, kto co zrobił.

#### Skutki dla kodu i agentów

- Nowe narzędzie MCP bierze autora z tokenu (`actor`), sprawdza zakres projektu i nie podejmuje decyzji za właściciela.
- Agent, który chce zmienić zadanie, proponuje to przez `propose_task_change`; zmianę mapy przez `propose_map_change`; wynik zgłasza `record_result` do stanu „Do recenzji”.
- Serwer zapisuje czas ostatniego użycia połączenia najwyżej raz na 60 s. `tenetmap doctor` sprawdza token bez zmiany tego czasu, żeby nie mylić własnego zapytania z pracą agenta.
- Usunięcie projektu usuwa połączenia agentów przypisane wyłącznie do niego.

#### Granice i wyjątki

- **Świadomy, tymczasowy wyjątek.** Narzędzie MCP `put_units` z `approve: true` pozwala agentowi od razu zatwierdzić zmianę Systemu. Właściciel zdecydował 2026-12-07, że ten wyjątek zostaje na czas przebudowy Systemu, i potwierdził to ponownie tego samego dnia o 14:11 CET, po rekomendacji planu zgodności kodu i Systemu, żeby wyłączyć go wcześniej; jego wyłączenie opisuje zadanie T-24 („Wyłączyć approve w put_units po przebudowie”).
- Wyjątek od zasady: `put_units` z `approve: true` (i `PUT /api/projects/ID/units` z przeglądarki) zatwierdza szkic modelu usług od razu w imieniu autora; właściciel pozwolił na to na czas, gdy System zastępuje mapę, a szkic, wersja i decyzja zostają w historii.
- Interfejs lokalny daje pełne uprawnienia każdemu, kto korzysta z tej maszyny; nie ma ciasteczek ani logowania człowieka. Tokeny dotyczą tylko MCP i hooków.
- Hook działa też bez tokenu (np. po sklonowaniu repozytorium); z tokenem innego projektu dostaje spis założeń, ale nie skrzynkę agenta.

#### W kodzie

- `internal/team/members.go:63` — skrót SHA-256 tokenu
- `internal/team/members.go:257` — `AddMember`, token zwracany raz
- `internal/team/members.go:317` — `IssueToken`, poprzedni przestaje działać
- `internal/team/members.go:345` — `RevokeMember`
- `internal/team/members.go:441` — `Authenticate`, `last_seen` co 60 s
- `internal/server/server.go:38` — wbudowane połączenia
- `internal/server/server.go:387` — `owner`: zapis interfejsu tylko bez `Authorization`
- `internal/server/server.go:961` — `/api/decision` podpisany imieniem właściciela
- `internal/mcp/mcp.go:300` — `CallTool`, zakres projektu
- `internal/store/tasks.go:421` — `ClaimTask` w transakcji zapisu
- `internal/store/system.go:567` — `ProposeUnits` z `approve`
- `cmd/tenetmap/files.go:162` — `writePrivate`, pliki tokenów `0600`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)
- revision 11, 2026-12-07 00:48: changed description; draft by Local reviewer, approved by Local reviewer. Stany pięciu założeń usług zgodne z kodem: U-srv-2, U-hdr-1, U-cli-2, U-db-2 i U-web-1 z „plan” na „kod”, z odnośnikiem plik:linia (zadanie T-21). W z-czlowiek-zatwierdza, z-token i U-srv-2 notka o świadomym, tymczasowym wyjątku approve w put_units (decyzja właściciela z 2026-12-07, zadanie T-24). (przygotowane przez agenta w imieniu właściciela)
- revision 15, 2026-12-07 13:08: changed description; draft by Claude · zgodność z kodem, approved by Local reviewer. NIE ZATWIERDZAĆ przed decyzją właściciela, czy wyjątek `put_units` z `approve` zostaje na czas przebudowy Systemu (karta „Zostaw na czas przebudowy” z wątku wiki kontra rekomendacja 6 planu zgodności potwierdzona 7 grudnia 2026 o 03:40 CET). Jeśli wyjątek ma zniknąć: ten szkic usuwa notkę o nim z z-czlowiek-zatwierdza i z-token (T-24), najlepiej zatwierdzić go razem z wdrożeniem commita T-24. Jeśli wyjątek zostaje: odrzuć ten szkic, a commit T-24 nie trafi do main. Założenie usługi U-srv-2 zmienię przez `put_units` po wdrożeniu, bo szkic mapy nie zmienia pola `unit`. Szkic 65aca73b ma tę samą rewizję bazową 13: po zatwierdzeniu jednego z nich przeniosę drugi na nową rewizję.
- revision 16, 2026-12-07 13:39: changed description; draft by Claude · zgodność z kodem, approved by Local reviewer. Decyzja właściciela z 7 grudnia 2026, 14:11 CET (czat projektu: „zostawmy ten wyjątek na czas przebudowy”): `put_units` z `approve` zostaje dla agentów na czas przebudowy Systemu. Szkic przywraca teksty z-czlowiek-zatwierdza i z-token sprzed rewizji 15 (zmienił je szkic 57d8c851), z jednym dopiskiem o ponownym potwierdzeniu. Commit T-24 zdjęty z gałęzi claude/project-thread-adyrc9; zadanie T-24 wraca do zrobienia po przebudowie.

<a id="z-na-starcie"></a>
### Agent dostaje założenia na starcie sesji

`z-na-starcie` · status: **accepted**

Spis wiążących założeń na starcie, a zmiany i pasujące założenia przed każdym poleceniem.

#### Co obowiązuje

- **Start sesji** (także po `/clear` i streszczeniu kontekstu): hook `SessionStart`, czyli `POST /api/hook/session-start`. Agent dostaje spis wiążących założeń: grupy z ID i nazwy założeń, do 9000 znaków, a na końcu krótką listę założeń, które nie obowiązują (propozycje, nieaktualne z następcą). Gdy spis jest dłuższy, hook pokazuje streszczenie i odsyła do `get_rules` z `ids` albo `query`. Z tokenem agenta dochodzi jego skrzynka.
- **Przed każdym poleceniem**: hook `UserPromptSubmit`, czyli `POST /api/hook/prompt`. Po zmianie założeń od rewizji, którą widziała sesja: ostrzeżenie i pełna treść zmienionych lub usuniętych założeń. Do tego do 4 założeń, które wyraźnie pasują do polecenia, z fragmentami treści (`check_change` na pierwszych 1500 znakach polecenia, próg `min_score=1.35` i co najmniej 2 pasujące słowa, razem do 2500 znaków). Polecenie niezwiązane, np. „Zrefaktoruj HttpClient”, nie dostaje nic. Parametr `relevant=N` (0–30) w adresie hooka zmienia liczbę podpowiedzi, `relevant=0` je wyłącza. Sesja, która nie dostała spisu na starcie, dostaje go przy pierwszym poleceniu z uwagą, żeby sprawdziła dotychczasowy plan. Gdy nic się nie zmieniło i nic nie pasuje, hook nic nie dodaje.
- **Przed zmianą**: `check_change` albo `GET /api/check` zwraca założenia, których może dotyczyć opisana zmiana, od najlepiej pasujących (`reason`: `element`, `id` albo `text`; domyślnie 8, najwyżej 30).
- **Na żądanie**: `get_rules` albo `GET /api/rules`: bez filtrów zwięzły indeks, `ids` pełna treść założeń lub grup, `query` wyszukiwanie, `full` pełna treść, `since_revision` tylko zmienione po rewizji N i lista usuniętych; HTTP także `format=md` i `limit`. Odpowiedzi HTTP mają nagłówki `X-Tenetmap-Revision` i `X-Tenetmap-Count`.
- Rewizję, którą widziała każda sesja, serwer zapisuje w tabeli `hook_sessions` i usuwa po 30 dniach bez kontaktu. Ten zapis nie zmienia mapy i nie odświeża widoków. Polecenie hooka zawsze kończy się kodem 0, bo kod 2 zablokowałby polecenie użytkownika. Gdy Tenetmap nie odpowiada, agent na starcie dostaje ostrzeżenie, żeby poprosił człowieka o uruchomienie mapy albo zgodę na pracę bez niej.

#### Dlaczego

Mapa jest źródłem prawdy dla założeń projektu, a zmiana założenia nie może przejść niezauważona. Pliki dla agentów, np. `AGENTS.md`, odsyłają do mapy zamiast powielać założenia. Limit 9000 znaków wynika z hooków: Claude Code ucina tekst hooka powyżej 10 000 znaków i zostawia początek, a Codex domyślnie przyjmuje ok. 2500 tokenów, dlatego `.codex/hooks.json` ustawia `additionalContextLimit`. Wyższy próg przy poleceniu sprawia, że niezwiązane polecenia przechodzą bez dopisków.

#### Skutki dla kodu i agentów

- Hooki instaluje `tenetmap connect`, a `tenetmap doctor` sprawdza, czy agent łączył się z MCP i czy jego ostatnia sesja dostała spis.
- `record_result` odrzuca wynik, gdy po podjęciu zadania zmieniły się założenia projektu albo elementów, do których przypięto zadanie. Agent czyta zmiany przez `get_rules`, sprawdza wynik i ponawia zgłoszenie z `rules_revision` równym bieżącej rewizji. Gdy założenie zmieni się po podjęciu pracy, zadanie dostaje znacznik **Do ponownego sprawdzenia**, a `get_task` zwraca zmiany w `rules_drift`.
- Zmianą założenia jest zmiana nazwy, typu, opisu, treści założeń, statusu, następcy, uzasadnienia albo daty decyzji, a także wejście do zbioru założeń lub wyjście z niego. Przesunięcie karty, etykiety i przeniesienie w obrębie zbioru nie są zmianą.

#### Granice i wyjątki

- Spis obejmuje założenia projektu, czyli zbiory „Założenia…”. Listy `assumptions` przy krokach agent dostaje przez `get_element_context`; chroni je recenzja i blokada wyniku zadania.
- Wiążą tylko założenia `accepted`; `proposed` i `superseded` są w spisie osobno jako nieobowiązujące.
- `check_change` porównuje rdzenie słów metodą BM25 (nazwa waży trzy razy więcej), nie znaczenie: synonim bez wspólnego rdzenia nie zostanie dopasowany, a wynik może wskazać założenie podobne tylko słownie.
- Codex wczytuje hooki tylko w zaufanym projekcie i po zatwierdzeniu w `/hooks`; każda zmiana pliku hooków wymaga ponownego zatwierdzenia.

#### W kodzie

- `internal/hooks/hooks.go:40` — limity: 9000 znaków, 4 podpowiedzi, próg 1.35, 30 dni
- `internal/hooks/hooks.go:205` — `SessionStart`
- `internal/hooks/hooks.go:283` — `Prompt`: zmiany od rewizji sesji i pasujące założenia
- `internal/hooks/hooks.go:156` — `remember`, tabela `hook_sessions`
- `internal/store/rules.go:242` — `ProjectRules`
- `internal/store/rules.go:314` — `RulesMarkdown`, skracanie spisu
- `internal/store/check.go:255` — `CheckChange`
- `internal/store/tasks.go:776` — `RecordResult`, blokada przy zmianie założeń
- `internal/store/rules.go:641` — `TaskDrift`
- `cmd/tenetmap/connect.go:53` — `hookCommand`, polecenie `curl` kończone `exit 0`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-repo-zgoda"></a>
### Nie zmieniamy cudzych repozytoriów bez zgody

`z-repo-zgoda` · status: **accepted**

Tenetmap przygotowuje pliki i pokazuje różnicę. Zapisuje dopiero po zgodzie właściciela.

#### Co obowiązuje

- Tenetmap nie zmienia repozytoriów projektów bez zgody ich właściciela (zasada prowadzenia prac w planie rozwoju). Repozytorium podłącza jego właściciel jednym poleceniem w katalogu repozytorium, `tenetmap connect --project ID`; Tenetmap sam niczego w nim nie zmienia.
- `tenetmap connect` najpierw pokazuje plan: połączenia agentów, które utworzy na serwerze (nowe połączenie, nowy token albo bez zmian), miejsce zapisu tokenu oraz różnicę (unified diff) każdego pliku, który utworzy lub zmieni: `.claude/settings.json`, `.codex/hooks.json`, `.mcp.json`, `.codex/config.toml`. Zapisuje dopiero po odpowiedzi „y”/„tak” na pytanie „Save these changes? [y/N]”; inna odpowiedź kończy się komunikatem, że nic nie zapisano.
- `--dry-run` tylko pokazuje zmiany. `--yes` zapisuje bez pytania (zgoda z góry). Bez terminala polecenie odmawia i każe użyć `--yes`. `--clients claude` albo `--clients codex` ogranicza zmiany do jednego programu. Ponowne uruchomienie niczego nie zmienia, chyba że czegoś brakuje.
- Inne hooki i ustawienia w tych plikach zostają; zastępowany jest tylko wcześniejszy hook Tenetmap. Pliki w repozytorium są po angielsku i nie zawierają tokenów, więc można je zatwierdzić w git.
- Zgoda działa też w klientach: Claude Code przy pierwszym uruchomieniu pyta o serwer MCP z `.mcp.json`, a Codex wczytuje `.codex/hooks.json` i `.codex/config.toml` tylko w zaufanym projekcie, hooki dopiero po zatwierdzeniu w `/hooks`, i każda zmiana pliku hooków wymaga ponownego zatwierdzenia.
- `tenetmap export --md` pisze tylko do pustego katalogu albo do wcześniejszego eksportu (z `project.json`), więc nigdy nie nadpisuje cudzych plików.
- Na GitHubie Tenetmap tylko czyta (każde zapytanie to GET); niczego tam nie zapisuje, a scalony pull request nie zamyka zadania.

#### Dlaczego

Repozytorium należy do jego właściciela, a pliki, które dodaje Tenetmap, sterują agentami: hooki to polecenia powłoki uruchamiane przez agenta przy każdej sesji, a `.mcp.json` i `.codex/config.toml` wskazują serwer, z którym agent się łączy. Dlatego właściciel widzi różnicę przed zapisem. Dokumentacja nie podaje szerszego uzasadnienia poza samą zasadą.

#### Skutki dla kodu i agentów

- Każda nowa funkcja, która zapisuje do repozytorium projektu, ma ten sam przebieg co `tenetmap connect`: przygotuj pliki, pokaż różnicę, zapisz dopiero po zgodzie (`--dry-run` do podglądu).
- Tenetmap nie robi commitów ani pull requestów. Kod zmienia agent na prośbę człowieka; pull request zadania podpina się przez `link_pull_request`, który tylko zapisuje powiązanie w Tenetmap.

#### Granice i wyjątki

- **Eksport** z menu `⋯` w aplikacji: gdy serwer ma kopię roboczą jednego z repozytoriów z ustawień projektu (katalogi z `TENETMAP_REPOS` albo katalog własnej kopii serwera uruchomionego ze źródeł, rozpoznana po zdalnym repozytorium na GitHubie), zapisuje `docs/export` bezpośrednio w tej kopii, bez pokazania różnicy. Zgodą jest samo kliknięcie, a ochroną to, że zapis idzie tylko do pustego katalogu albo wcześniejszego eksportu; aplikacja potem podaje liczbę zmienionych plików i przypomina, żeby trzymać katalog poza gitem. W Dockerze takiej kopii nie ma, więc przeglądarka pobiera zip.
- `tenetmap connect` zapisuje też pliki tokenów poza repozytorium (`~/.config/tenetmap/headers/`) i tworzy połączenia agentów na serwerze; to też jest w planie pokazanym przed zgodą.

#### W kodzie

- `cmd/tenetmap/connect.go:463` — `connect`: plan, `--dry-run`, pytanie, zapis
- `cmd/tenetmap/connect.go:414` — `showPlan`, różnica plików i połączeń
- `cmd/tenetmap/connect.go:450` — `agree`, pytanie [y/N], odmowa bez terminala
- `cmd/tenetmap/connect.go:102` — `withHooks`, zachowanie cudzych hooków
- `cmd/tenetmap/transfer.go:34` — `writeExport`, tylko pusty katalog albo wcześniejszy eksport
- `internal/repoexport/write.go:187` — `SaveToRepository`, eksport z menu prosto do kopii repozytorium
- `internal/repoexport/write.go:32` — `Write`, ta sama ochrona po stronie serwera
- `src/app.jsx:618` — `exportProject`, przycisk **Eksport**

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-agenci-przychodza"></a>
### Agenci przychodzą do mapy, mapa nie idzie do nich

`z-agenci-przychodza` · status: **accepted** · decided 2026-12-05

Agenci sami łączą się z serwerem MCP i uruchamiają hooki sesji. Serwer nigdy nie łączy się z agentem, nie budzi go ani nie uruchamia i sam nie uruchamia agentów repozytorium. To, co czeka na agenta (poprawki, wzmianki, przypisane zadania), dociera do niego przez jego własne hooki (start sesji, każdy prompt, koniec tury) i przez get_inbox. Stan pracy jest przy zadaniu, więc zamknięty komputer niczego nie gubi.

#### Co obowiązuje

- Połączenia idą zawsze od agenta do serwera: wywołania MCP i polecenia `curl` w hookach. Serwer nie ma kodu, który otwiera połączenie do agenta albo uruchamia agenta pracującego w repozytorium.
- Skrzynka agenta (`get_inbox`) zbiera to, co czeka na jedno połączenie, w kolejności: **poprawki** (jego zadanie w toku z komentarzem `review_feedback`), **wzmianki** (otwarte `@Nazwa` w komentarzach), **przypisane** (jego zadania w Do zrobienia, w kolejności tablicy).
- Hooki z `tenetmap connect` wysyłają token agenta, gdy plik `~/.config/tenetmap/headers/<projekt>--<program>.header` istnieje na tej maszynie:
  - start sesji: wszystko, co czeka, razem ze spisem założeń;
  - przed każdym promptem: to, co przyszło od poprzedniego promptu tej sesji;
  - hook Stop: gdy w trakcie tury coś przyszło (np. właściciel kliknął **Poproś o poprawki**), każe agentowi się tym zająć, raz na nowość, więc agent się nie zapętla; gdy użytkownik prosił o zatrzymanie albo to koliduje z jego prośbą, agent kończy odpowiedź i mówi, że to czeka.
- Bez tokenu hook też działa (np. dla kogoś, kto sklonował repozytorium) i pokazuje otwarte wzmianki wszystkich agentów; Stop wtedy milczy.
- Stan pracy jest przy zadaniu: opis, kryteria, dziennik pracy, wynik, gałęzie i commity, uwagi właściciela. Nawet świeży agent bez pamięci poprzedniej sesji podejmie pracę przez `get_task`. Zanim przerwie albo skończy turę, agent zostawia wpis `comment_task`, gdzie skończył i co dalej, z gałęzią i commitami.
- Pracę zaczyna prompt w terminalu z prośbą, żeby agent sprawdził swoje zadania; w Claude Code `/mcp__tenetmap__work_queue`. Prompt MCP `work_queue` podaje kroki: poprawki, potem wzmianki, potem przypisane zadania (`claim_task` pierwszego, które agent może podjąć), a zadanie już W toku przed nowym.
- **Asystent** w panelu aplikacji jest jedynym agentem, którego uruchamia aplikacja, i tylko na wiadomość właściciela: dodaje zadania i przygotowuje szkice mapy. Logowania na stronie **Dostęp agentów** służą tylko jemu.

#### Dlaczego

Decyzja właściciela z 2026-12-05: zostają agenci lokalni sprawdzający skrzynkę przez hooki. Odrzucone: agent uruchamiany przez serwer i `tenetmap watch` uruchamiający agentów na komputerze użytkownika. Tego samego dnia odrzucono przycisk wysyłający zadanie do agenta i tryb solo uruchamiający agentów po zmianach zadań; agenci pracujący nad zadaniami łączą się przez MCP z własnym logowaniem. Ponieważ nic nie czeka w pamięci serwera ani agenta, zamknięty laptop niczego nie gubi: następna sesja podejmie pracę.

#### Skutki dla kodu i agentów

- Nie dodawaj kodu, który z serwera łączy się z agentem, uruchamia CLI agenta w repozytorium albo planuje takie uruchomienie. Nowy rodzaj „czeka na agenta” dodaje się do skrzynki (`inbox.Agent`), a wtedy trafia do hooków i do `get_inbox`.
- Agent sprawdza `list_mentions` na starcie, między krokami i przed końcem; odpowiada w wątku (`comment_task` z `reply_to`) albo oznacza wzmiankę `ack_mention`.
- Repozytorium podłączone wcześniej działa jak dotąd; ponowne `tenetmap connect` daje osobistą skrzynkę i hook Stop.

#### Granice i wyjątki

- To, co czeka, dociera do agenta tylko wtedy, gdy z nim pracujesz (sesja, prompt, koniec tury); bez otwartej sesji nic do niego nie trafia.
- Wyjątkiem jest Asystent panelu, uruchamiany przez serwer jako proces CLI Claude albo Codex na wiadomość właściciela; nie pracuje nad zadaniami w repozytoriach. Aplikacja nigdy nie dotyka danych logowania dostawców: stan logowania pochodzi z `claude auth status` i `codex login status`.
- Token z innego projektu nie dostaje w hooku skrzynki.

#### W kodzie

- `internal/inbox/inbox.go:181` — `Agent`, skrzynka jednego połączenia
- `internal/inbox/inbox.go:143` — kolejność: poprawki, wzmianki, przypisane
- `internal/inbox/inbox.go:153` — `WorkQueue`, kroki promptu `work_queue`
- `internal/hooks/hooks.go:183` — `waiting`, skrzynka albo wzmianki wszystkich agentów
- `internal/hooks/hooks.go:373` — `Stop`, raz na nowość
- `internal/server/server.go:916` — obsługa hooków z opcjonalnym tokenem
- `cmd/tenetmap/connect.go:53` — `hookCommand`, token z pliku `.header`
- `cmd/tenetmap/connect.go:71` — `hookGroups`: SessionStart, UserPromptSubmit, Stop
- `internal/agents/assistant.go:485` — `StartAssistant`, jedyny agent uruchamiany przez aplikację

**Rationale:** Decyzja właściciela z 2026-12-05: zostają agenci lokalni sprawdzający skrzynkę przez hooki. Odrzucone: agent uruchamiany przez serwer i tenetmap watch uruchamiający agentów na komputerze użytkownika.

Changes:
- revision 5, 2026-12-05 02:26: added; draft by Claude Tablica, approved by Local reviewer. Zasada właściciela: komunikacja tylko w jedną stronę, agenci sami przychodzą do serwera MCP i hooków (docs/decisions, commit 588f2fa). Status accepted: właściciel już to zdecydował.
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-export-odczyt"></a>
### Bez dostępu do mapy agent czyta lokalną kopię eksportu tylko do odczytu

`z-export-odczyt` · status: **accepted** · decided 2026-12-05

Agent najpierw czyta projekt z Tenetmap. Gdy nie ma dostępu do mapy, czyta lokalną kopię eksportu (docs/export poza gitem albo rozpakowany zip od właściciela) wyłącznie do odczytu, bo może być nieaktualna, a postęp zapisuje w opisie commita albo pull requesta. Kopia nie jest źródłem prawdy i nie edytuje się jej ręcznie.

#### Co obowiązuje

- Pierwszym źródłem jest Tenetmap: agent czyta założenia i zadania przez MCP (`get_rules`, `list_work`, `get_task`), a bez MCP przez API HTTP (np. `GET /api/rules`). W podłączonym repozytorium dostaje wiążące założenia na starcie każdej sesji.
- Eksport powstaje przez `tenetmap export --project ID --md docs/export` albo pozycję **Eksport** w menu `⋯` obok nazwy projektu. Zawiera `README.md` ze spisem, `assumptions.md` (każde założenie ze statusem, uzasadnieniem, następcą i zatwierdzonymi szkicami, które je zmieniły), `map.md`, `tasks.md` z plikiem na zadanie w `tasks/` (opis, kryterium, wynik, commity, cały dziennik), `history.md` i `project.json` (pełne dane do importu). Wynik zależy tylko od danych projektu i ma stałą kolejność. Pliki nie zawierają tokenów, połączeń agentów ani ustawień projektu.
- Eksport przekazuje się poza gitem, jako zip albo katalog, który rozpakowuje się w katalogu głównym repozytorium do `docs/export`. Ten katalog jest w `.gitignore` tego repozytorium; w repozytorium projektu trzeba go dodać przed eksportem.
- Gdy `docs/export` jest na miejscu, a agent nie ma dostępu do Tenetmap (np. na komputerze kolegi bez bazy), agent:
  1. czyta eksport jako kopię tylko do odczytu: `docs/export/README.md`, potem `assumptions.md` (wiążą założenia ze statusem *accepted*), `tasks.md` i plik swojego zadania w `tasks/`;
  2. pamięta, że kopia może być nieaktualna: README na początku podaje rewizję mapy i czas ostatniej zapisanej zmiany; przy starej kopii pyta właściciela, zanim się na niej oprze;
  3. nie edytuje eksportu; postęp, decyzje i proponowane zmiany założeń albo zadań zapisuje w opisie commita albo pull requestu, a osoba albo agent z dostępem wpisuje je do Tenetmap.
- Cały projekt da się odtworzyć z kopii: `tenetmap import docs/export` albo `tenetmap import` z plikiem zip. Import nigdy nie zastępuje istniejącego projektu; `--as` tworzy kopię pod innym ID, `--dry-run` tylko sprawdza plik.

#### Dlaczego

Eksport (89170b5) pozwala pracować bez bazy, ale jest migawką; źródłem prawdy pozostaje mapa. Decyzja właściciela z 2026-12-05: eksport nie trafia do repozytorium (`docs/export` w `.gitignore`), projekt przekazuje się zipem, żeby dane projektu nie trafiły do historii repozytorium.

#### Skutki dla kodu i agentów

- Instrukcja dla agenta jest wpisana w generowany `README.md` eksportu (sekcja „Where an agent reads the project”), więc zmiana tej zasady wymaga zmiany generatora i zapisanych wyników testu zgodności.
- `tenetmap export --md` i eksport z menu piszą tylko do pustego katalogu albo do wcześniejszego eksportu i usuwają pliki zadań, których już nie ma.
- Hooki i MCP nie czytają eksportu; kopia nie wpływa na to, co serwer uważa za wiążące.

#### Granice i wyjątki

- Kopia nie synchronizuje się z mapą; aktualizuje ją tylko ponowny eksport.
- Polecenie `tenetmap` ma tylko podkomendy `connect`, `doctor`, `export` i `import`; nie ma osobnej podkomendy do czytania założeń ani zadań, więc „bez MCP” w praktyce oznacza API HTTP albo eksport.

#### W kodzie

- `internal/repoexport/render.go:305` — `readme`: rewizja, „Do not edit”, instrukcja dla agenta
- `internal/repoexport/render.go:201` — `Render`, zestaw plików eksportu
- `internal/repoexport/write.go:32` — `Write`, tylko pusty katalog albo wcześniejszy eksport
- `internal/repoexport/write.go:187` — `SaveToRepository`, eksport z menu
- `cmd/tenetmap/transfer.go:101` — `exportMarkdown`, `tenetmap export --md`
- `cmd/tenetmap/transfer.go:174` — `importFile`, `tenetmap import`
- `cmd/tenetmap/main.go:79` — lista podkomend `tenetmap`
- `.gitignore:8` — `docs/export/`

**Rationale:** Eksport (89170b5) pozwala pracować bez bazy, ale jest migawką; źródłem prawdy pozostaje mapa. Decyzja właściciela z 2026-12-05: eksport nie trafia do repozytorium (docs/export w .gitignore), projekt przekazuje się zipem.

Changes:
- revision 6, 2026-12-05 02:43: added; draft by Claude Recenzent, approved by Local reviewer. Recenzja: commit b2c8343 dodał wiążącą zasadę dla agentów tylko w plikach .md. Mapa jest źródłem prawdy dla założeń, więc proponuję ją jako założenie w grupie Agenci.
- revision 7, 2026-12-05 02:44: changed description, label, rationale; draft by Claude Recenzent, approved by Local reviewer. Recenzja: poprawka przyjętego właśnie założenia po decyzji, że eksport nie trafia do repo i przekazuje się go zipem. Agent czyta lokalną kopię (docs/export poza gitem albo rozpakowany zip).
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

## Technika

In Założenia projektu.

Stos, uruchomienie, dane i język.

<a id="z-stos"></a>
### React, jeden serwer Go, SQLite

`z-stos` · status: **accepted**

Jeden serwer w Go (jeden plik binarny) udostępnia aplikację oraz endpoint MCP pod /mcp. Serwer, CLI (tenetmap, mcp-headers) i narzędzia (mcp-client, testy end-to-end) są w Go i korzystają z biblioteki standardowej; wyjątkiem jest sterownik SQLite (czysty Go, bez cgo). Pythona w projekcie nie używamy.

#### Co obowiązuje

- **Interfejs** jest aplikacją React. `npm run build` (esbuild) składa `src/app.jsx` w `web/app.js` i `web/app.css`. Diagram rysuje React Flow (`@xyflow/react`), edytor tekstu to Tiptap.
- **Serwer** `tenetmap-server` to jeden plik binarny w Go. Udostępnia pliki interfejsu z `web/`, API interfejsu pod `/api/…` oraz endpoint MCP przez Streamable HTTP pod ścieżką `/mcp`. Domyślnie słucha na `127.0.0.1:8765`; `--host` przyjmuje tylko `127.0.0.1` albo `0.0.0.0`. Ma też podpolecenia `health` (sprawdzenie zdrowia kontenera) i `backup` (folder stanu jako tar.gz ze spójnymi bazami).
- **Programy w Go**: `cmd/tenetmap` (CLI: `connect`, `doctor`, `export`, `import`), `cmd/mcp-headers`, `cmd/mcp-client` (klient testowy, m.in. `large-map`) oraz scenariusz end-to-end `go run ./tests/e2e`. Serwer rozdaje `tenetmap` i `mcp-headers` dla Linuksa (amd64, arm64) i macOS (arm64) pod `/download/`, a `/install.sh` je instaluje.
- **SQLite** przechowuje mapy, wersje szkiców, zadania, historię i decyzje. Każdy projekt (mapa z zadaniami i historią) jest jednym dokumentem JSON w tabeli `projects`. Sterownik to `modernc.org/sqlite`, w czystym Go; obraz buduje programy z `CGO_ENABLED=0`.
- W repozytorium nie ma żadnego pliku `.py`.

#### Dlaczego

Do 2026-12-05 serwer i wiersz poleceń były w Pythonie. Właściciel zdecydował 5 grudnia 2026 r. o przejściu na Go dla wydajności i stabilności: statyczne typy, jeden plik binarny i wiersz poleceń, który nie wymaga python3 na komputerze użytkownika. Zgodził się też na sterownik SQLite spoza biblioteki standardowej (bez cgo). Plik bazy i jej schemat zostały bez zmian, więc żywe dane nie wymagały migracji.

Przejście odbyło się „za testami”: testy zgodności uruchamiają kod w Go na danych, które dostał Python, i wymagają tych samych odpowiedzi (zapisanych w `testdata/`), a testy kontraktowe w `contract/` rozmawiają z serwerem tylko po HTTP i MCP. Obraz Dockera od 2026-12-05 uruchamia serwer w Go na Debianie slim, bez Pythona; serwer w Pythonie, `scripts/*.py` i `tests/*.py` usunięto tego samego dnia.

#### Skutki dla kodu i agentów

- Nowy kod serwera i narzędzi piszemy w Go, nie w Pythonie; skrypty pomocnicze też (np. `mcp-client` zastąpił `scripts/mcp_client.py` i `scripts/large_map.py`).
- Testy: `go test ./...` (Go 1.26+) i `node --test tests/*.test.mjs` (Node.js 22). Przy zamierzonej zmianie zachowania `PARITY_UPDATE=1 go test ./...` zapisuje nowe odpowiedzi testów zgodności; różnice trzeba przejrzeć.
- Pakiety `internal/py`, `internal/ojson`, `internal/pydiff` i `internal/toml` odtwarzają semantykę i formaty Pythona (kolejność kluczy JSON, zapis liczb, `difflib`, `tomllib`), żeby odpowiedzi zostały identyczne. Dane projektu są dokumentami JSON o zmiennych polach, więc serwer pracuje na wartościach `py.Dict`, a nie na stałych strukturach.
- Agent dodający zależność Go powinien pamiętać, że założenie dopuszcza tylko sterownik SQLite (zob. niżej wyjątek).

#### Granice i wyjątki

- Biblioteka standardowa nie jest jedyną zależnością: `internal/team/members.go` importuje `golang.org/x/text/unicode/norm` (normalizacja NFKD nazw). To odstępstwo od opisu założenia.
- Frontend korzysta z pakietów npm (React, React Flow, Tiptap, lucide-react, react-markdown, remark-gfm); założenie o bibliotece standardowej dotyczy części w Go. Test w przeglądarce `tests/e2e/browser.mjs` jest w Node.js.
- PostgreSQL jako docelowa baza to osobny, późniejszy krok (zob. założenie o PostgreSQL).

#### W kodzie

- `cmd/tenetmap-server/main.go:29` – `main`: podpolecenia `health` i `backup`, flagi `--port`, `--host`, `--root`
- `cmd/tenetmap-server/main.go:50` – `--host` tylko `127.0.0.1` albo `0.0.0.0`
- `internal/server/server.go:389` – `route`: `/mcp` i API interfejsu w jednym serwerze
- `internal/store/db.go:22` – import sterownika `modernc.org/sqlite`
- `internal/team/members.go:26` – import `golang.org/x/text/unicode/norm` (wyjątek od biblioteki standardowej)
- `go.mod:3` – `go 1.26.0`
- `Dockerfile:19` – `CGO_ENABLED=0` przy budowaniu programów
- `Dockerfile:23` – programy dla linux/amd64, linux/arm64, darwin/arm64 do `/download/`
- `package.json:6` – skrypt `build` (esbuild)

Changes:
- revision 8, 2026-12-05 20:54: changed description, label; draft by Claude · Go, approved by Local reviewer. Właściciel: „usuwajmy python ma byc go” oraz „nie będziemy używać Windows, uruchamiamy to w Go w kontenerach”. Serwer, CLI i narzędzia są w Go, kod w Pythonie jest usunięty (zadanie t-backend-go), a obraz i CI budują tylko Linuksa (plus CLI dla macOS do pobrania).
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-react-flow"></a>
### Diagram rysuje React Flow

`z-react-flow` · status: **accepted**

Wydajność sprawdzamy na dużej mapie, m.in. przy rozwijaniu grup i przechodzeniu do ukrytego elementu. Do rysowania diagramu używamy biblioteki React Flow (`@xyflow/react`).

#### Co obowiązuje

- Diagram mapy (karty, strzałki, grupy, poziomy szczegółów) rysuje React Flow w wersji `@xyflow/react` 12.12.1. Biblioteki używa tylko `src/FlowGraph.jsx` (komponenty `ReactFlow`, `ReactFlowProvider`, `ViewportPortal`, `BaseEdge`, `EdgeLabelRenderer`, `Handle` i inne).
- Przy mapach z ponad 100 węzłami widocznymi na poziomie React Flow renderuje tylko elementy w kadrze (`onlyRenderVisibleElements`).
- Wydajność sprawdza próba dużej mapy: `docker compose exec tenetmap mcp-client large-map` składa przez MCP propozycję diagramu z 1000 węzłami i 899 strzałkami jako nowy projekt. Po otwarciu linku i akceptacji szkicu wyszukuje się np. `step-900`; kliknięcie wyniku rozwija jego grupy.

#### Dlaczego

React Flow daje gotowe przesuwanie, powiększanie, uchwyty i warstwy strzałek, a reszta (układ grup, trasy strzałek, poziomy szczegółów) jest budowana w projekcie. Duża mapa to przypadek graniczny, więc jest mierzona. Wyniki z README (Chromium 141 headless pod WSL, mediany z pięciu lokalnych prób, widok 1024 × 640, czas od renderowania lub kliknięcia do aktualizacji DOM i dwóch kolejnych klatek, bez sieci):

- wyświetlenie zwiniętej mapy (10 węzłów / 9 strzałek widocznych): 66 ms,
- rozwinięcie grupy (19 / 17): 50 ms,
- wyszukanie i podświetlenie grupy: 50 ms,
- przejście do ukrytego kroku (38 / 34): 50 ms,
- pełne otwarcie linku do ukrytego elementu w świeżej sesji przy 1280 × 800: 283 ms.

#### Skutki dla kodu i agentów

- Zmiany w rysowaniu mapy idą przez `src/FlowGraph.jsx` i jego moduły pomocnicze (układ, trasy strzałek), a nie przez drugą bibliotekę grafów.
- Po większej zmianie rysowania warto powtórzyć próbę dużej mapy: rozwijanie grup i przejście do ukrytego elementu to scenariusze, które mają pozostać szybkie.
- Zgodnie z preferencją projektu gotowe biblioteki służą do pojedynczych elementów (diagram, edytor Tiptap); widoki w rodzaju tablicy zadań i przeciąganie kart są budowane samodzielnie.

#### Granice i wyjątki

- Pomiary wykonano przed dodaniem osadzonych sekwencji i widoku pojedynczego poddiagramu; dla obecnego kodu nie zostały powtórzone (stan na README).
- Inne widoki (tablica zadań, graf zależności zadań, strona System) nie importują `@xyflow/react`.

#### W kodzie

- `src/FlowGraph.jsx:3` – import komponentów z `@xyflow/react`
- `src/FlowGraph.jsx:1235` – komponent `<ReactFlow>` mapy
- `src/FlowGraph.jsx:1249` – `onlyRenderVisibleElements` przy ponad 100 węzłach
- `src/FlowGraph.jsx:1397` – klasa `Graph`, którą tworzy `src/app.jsx`
- `internal/mcpclient/client.go:387` – `LargeMap`: generator mapy z 1000 węzłami
- `cmd/mcp-client/main.go:115` – polecenie `large-map`
- `package.json:17` – zależność `@xyflow/react` 12.12.1

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-docker"></a>
### Całość działa w kontenerach z Linuksem

`z-docker` · status: **accepted**

Aplikacja razem z serwerem MCP działa w Dockerze, w obrazach z Linuksem. Dane projektu i konfiguracja kont dostawców mają osobne wolumeny. Windows nie jest obsługiwany: nie budujemy ani nie testujemy wersji dla niego.

#### Co obowiązuje

- **Uruchomienie**: `docker compose up --build -d --wait` (Docker Compose v2). Pierwsze budowanie pobiera obrazy Node.js, Go i Debiana. Gotowy kontener uruchamia serwer w Go, SQLite, interfejs i endpoint MCP; lokalny tryb demonstracyjny działa offline. Gotowość pokazuje `/healthz`, a kontener ma `HEALTHCHECK` z `tenetmap-server health`.
- **Obraz** (`Dockerfile`) ma etapy: `frontend` (node:22-bookworm-slim; uruchamia testy JS i buduje `web/`), `server` (golang:1.26-bookworm; buduje programy z `CGO_ENABLED=0`), `runtime` (debian:bookworm-slim), `providers` i `agents` (Codex CLI 0.174.0 i Claude Code 2.1.336) oraz `standalone`, czyli domyślne demo offline.
- **Runtime na Debianie**, a nie pustym obrazie: agenci w panelu potrzebują powłoki, a przywrócenie kopii zapasowej potrzebuje `sh` i `tar`.
- **`compose.yaml`**: usługa `tenetmap` z celem `standalone`, port `127.0.0.1:8765:8765` (tylko pętla zwrotna hosta), wolumen `data:/data` (w projekcie Compose `tenetmap_data`), system plików tylko do odczytu, `tmpfs` na `/tmp`, `init`, `no-new-privileges`. Proces działa jako użytkownik `tenetmap` (UID 10001); baza to `/data/map.sqlite3`, kod i zbudowany frontend są w obrazie.
- **`compose.agents.yaml`** (dokładany przez `-f`): obraz `tenetmap-agents:local` z celem `agents` i osobny wolumen `agent-home` (`tenetmap_agent-home`) w `/home/tenetmap` z prawami `0700`. Tam CLI dostawców trzymają swoje logowania; mapy zostają w wolumenie danych.
- **Windows**: nie jest obsługiwany. CI buduje programy tylko dla linux/amd64, linux/arm64 i darwin/arm64, a ze źródeł uruchamia się na Linuksie albo macOS.

#### Dlaczego

Jedno polecenie daje identyczne środowisko z serwerem, bazą i (opcjonalnie) CLI dostawców, a osobne wolumeny pozwalają przebudować obraz bez utraty map i logowań. Rozdzielenie danych od kont dostawców oznacza, że powrót do obrazu demo (`docker compose up --build -d --wait`) zachowuje i mapy, i sesje CLI. Ograniczenie do Linuksa (i macOS dla CLI) zmniejsza powierzchnię testów; decyzja zapadła przy przejściu na Go 2026-12-05.

#### Skutki dla kodu i agentów

- Po zmianie kodu: `docker compose up --build -d --wait`; budowanie obrazu uruchamia `npm ci`, testy JS i build frontendu, więc nieprzechodzący test JS zatrzymuje obraz.
- Kod nie może zakładać zapisu poza `/data` i `/tmp` (system plików tylko do odczytu).
- Drugie, czyste demo: `docker compose -p tenetmap-drugie up --build -d --wait` (po zatrzymaniu pierwszej usługi, bo port jest ten sam).
- Nie dodajemy ścieżek, skryptów ani testów specyficznych dla Windows.

#### Granice i wyjątki

- Praca bez kontenera jest możliwa (Node.js 22, Go 1.26+, Linux albo macOS): `npm ci`, `npm run build`, `go run ./cmd/tenetmap-server --root .`; dane trafiają wtedy do `.local/` (`MAP_STATE_DIR`, `MAP_DB`).
- Kod ma pliki z ograniczeniami kompilacji dla systemów spoza Uniksa (`owner_other.go`, `term_other.go`), ale nie oznacza to obsługi Windows.
- Opublikowanego obrazu (GHCR, amd64 i arm64) jeszcze nie ma; to etap E planu rozwoju.

#### W kodzie

- `compose.yaml:9` – port tylko na `127.0.0.1`
- `compose.yaml:11` – wolumen danych `data:/data`
- `compose.yaml:12` – `read_only: true`
- `compose.agents.yaml:8` – wolumen `agent-home:/home/tenetmap`
- `Dockerfile:31` – etap `runtime` na debian:bookworm-slim
- `Dockerfile:46` – `HEALTHCHECK` z `tenetmap-server health`
- `Dockerfile:53` – etap `agents` z CLI dostawców
- `Dockerfile:59` – etap `standalone` (domyślne demo)

Changes:
- revision 8, 2026-12-05 20:54: changed description, label; draft by Claude · Go, approved by Local reviewer. Właściciel: „usuwajmy python ma byc go” oraz „nie będziemy używać Windows, uruchamiamy to w Go w kontenerach”. Serwer, CLI i narzędzia są w Go, kod w Pythonie jest usunięty (zadanie t-backend-go), a obraz i CI budują tylko Linuksa (plus CLI dla macOS do pobrania).
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-lokalnie"></a>
### Interfejs działa tylko lokalnie

`z-lokalnie` · status: **accepted**

Interfejs nie ma logowania, więc nie wolno go wystawiać w sieci. Tryb zespołowy wymaga logowania i TLS.

#### Co obowiązuje

- Człowiek otwiera lokalny adres aplikacji (np. `http://127.0.0.1:8765/`) i od razu ma wszystkie operacje interfejsu: edycję, panel asystenta, zatwierdzanie szkiców, przyjmowanie wyników, zarządzanie połączeniami agentów, eksport i import. Uwierzytelnianie tokenami dotyczy tylko połączeń MCP. Aplikacja nie używa ciasteczek do uwierzytelniania człowieka (ciasteczko służy tylko wyborowi języka).
- **Tylko pętla zwrotna**: serwer przyjmuje żądania z nagłówkiem `Host` równym `127.0.0.1:PORT` albo `localhost:PORT` (ochrona przed DNS rebinding); jeśli żądanie ma `Origin`, też musi wskazywać jeden z tych adresów przez `http://`. Compose publikuje port tylko na `127.0.0.1` hosta.
- **Zapisy tylko z interfejsu**: zapis przez API interfejsu wymaga nagłówka `Origin` równego `http://<Host>`, treści `application/json` i braku nagłówka `Authorization`. Przeglądarka ustawia `Origin` przy zapisie ze strony aplikacji, więc obca strona nie wyśle zmiany w imieniu właściciela.
- Odczyty przeznaczone dla właściciela (np. eksport projektu, ustawienia projektu, stan dostępu agentów, rozmowy z asystentem) odrzucają żądania z tokenem.
- **MCP** (`POST /mcp`) wymaga `Authorization: Bearer <token-agenta>`; baza trzyma tylko skrót SHA-256 tokenu, a wyłączony token dostaje 401. Hooki sesji (`/api/hook/…`) wymagają zgodnego `Origin` i albo braku tokenu, albo ważnego tokenu agenta.

#### Dlaczego

Tenetmap 0.x to aplikacja lokalna dla jednej osoby. Brak logowania upraszcza pracę właściciela, ale oznacza, że **dostęp do portu daje uprawnienia właściciela**. Dlatego portu nie wolno wystawiać w sieci, przez tunel ani przez odwrotne proxy. Interfejs ufa każdemu, kto ma dostęp do lokalnego portu, co plan rozwoju wymienia jako ryzyko.

#### Skutki dla kodu i agentów

- Nowa trasa zapisu w API interfejsu przechodzi przez to samo sprawdzenie `Origin` i braku `Authorization`; trasa tylko dla właściciela odrzuca token.
- Agent działa wyłącznie przez MCP i swój token; narzędzia MCP nie zatwierdzają szkiców ani nie przyjmują wyników zadań.
- **Granica ochrony**: nagłówki `Host` i `Origin` chronią przed stronami w przeglądarce, ale lokalny proces (np. `curl`) ustawi je dowolnie. Agent z powłoką, który celowo obejdzie MCP, mógłby zatwierdzić własny szkic. Zatwierdzanie przez człowieka chroni przed pomyłkami agentów, nie przed agentem działającym wbrew poleceniom. Ryzyko ogranicza piaskownica bez sieci dla poleceń powłoki agenta (Codex `workspace-write` domyślnie wyłącza sieć, Claude Code ma tryb sandbox z listą dozwolonych adresów). Hooki i MCP uruchamia klient, nie polecenia agenta; po włączeniu piaskownicy `tenetmap doctor` sprawdza, czy nadal łączą się z mapą.
- Sprawdzenie `Host` porównuje port z portem serwera, więc przy publikacji pod innym portem hosta niż port serwera żądania z przeglądarki zostaną odrzucone (wniosek z kodu).

#### Granice i wyjątki

- Procesy tego samego użytkownika mogą odczytać pliki tokenów, bazę i kopie eksportu.
- Treść mapy trafia do dostawców modeli, z których korzystają agenci; na mapie nie zapisuje się haseł ani kluczy.
- **Tryb zespołowy** (serwer dla wielu osób) wymaga logowania i TLS. Nie jest zbudowany: plan rozwoju zapowiada serwer zespołowy z logowaniem po pierwszych użytkownikach, a hostowany tryb zespołowy dla GitHuba z GitHub App i webhookami.

#### W kodzie

- `internal/server/server.go:375` – `local`: dozwolone `Host` i `Origin` (pętla zwrotna, port serwera)
- `internal/server/server.go:387` – `owner`: żądanie bez nagłówka `Authorization`
- `internal/server/server.go:445` – zapis wymaga `owner(r)` i `Origin == http://<Host>`
- `internal/server/server.go:530` – `body`: wymagane `application/json` i limit rozmiaru
- `internal/server/server.go:552` – `mcp`: token Bearer dla `/mcp`
- `internal/server/server.go:599` – `get`: `ownerOnly` dla odczytów właściciela
- `internal/server/server.go:916` – `hook`: `Origin` i token albo jego brak
- `internal/server/server.go:192` – nagłówki CSP, `X-Frame-Options: DENY`, `nosniff`, `no-store`
- `compose.yaml:9` – port tylko na `127.0.0.1`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-migracje"></a>
### Zmiana schematu wchodzi z migracją

`z-migracje` · status: **accepted**

Razem z migracją i testem na kopii starszej bazy. Każda zmiana schematu bazy SQLite dostaje numerowaną migrację oraz zrzut poprzedniego schematu, na którym test sprawdza, że dane przechodzą aktualizację bez zmian.

#### Co obowiązuje

- Schemat ma numer zapisany w `PRAGMA user_version`. `store.SchemaVersion` to najnowszy schemat (obecnie 6), a `store.Migrations[n]` podnosi bazę ze schematu n − 1 do n.
- Migracje działają przy pierwszym połączeniu procesu z bazą, w jednej transakcji inicjalizacji: po kolei od wersji bazy + 1 do `SchemaVersion`, z zapisem `user_version` po każdej. Pusta baza (wersja 0) dostaje projekt demonstracyjny i schemat 1. Baza nowsza niż kod kończy start błędem („baza ma schemat X, a ta wersja obsługuje Y”).
- Dotychczasowe migracje: 2 – tabela `members` (ludzie i połączenia agentów, tokeny jako SHA-256); 3 – `hook_sessions`; 4 – usunięcie tabel lustra GitHub Issues z `secure_delete`, żeby token został nadpisany; 5 – tabele pull requestów (`github_access`, `github_repos`, `github_pulls`); 6 – `project_units` (model usług).
- **Test na kopii starszej bazy**: `internal/upgrade` ma zrzut bazy dla każdego schematu (`internal/upgrade/testdata/schema-N.sql`, dziś 1–6), zapisany przez kod tamtej wersji. Testy otwierają każdy zrzut bieżącym kodem i sprawdzają, że mapy, szkice, historia, wyniki zadań, połączenia agentów, sesje i kopia GitHuba zostają bez zmian, a obecny kod czyta i kontynuuje starą pracę. `TestEverySchemaHasADump` nie przejdzie, dopóki brakuje zrzutu dla któregoś schematu.

#### Dlaczego

Aktualizacja Tenetmap ma zachować bazę użytkownika: nie ma osobnego kroku migracji, więc błąd w migracji dotknąłby żywych danych przy pierwszym starcie. Zrzut z prawdziwego, starszego kodu pokazuje, czy migracja radzi sobie z danymi, które naprawdę istnieją, a nie tylko z czystą bazą.

#### Skutki dla kodu i agentów

1. **Przed** dodaniem migracji zapisz zrzut bieżącego schematu: `UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture` (ścieżka jest względna wobec katalogu pakietu).
2. Dopisz funkcję migracji w `internal/store/db.go`, dodaj ją do `Migrations` i podnieś `SchemaVersion`.
3. Uzupełnij testy w `internal/upgrade`, jeśli migracja przenosi albo usuwa dane (jak `TestUpgradeDropsTheGitHubMirrorAndItsToken`).
4. Uruchom `go test ./...`. Przed wdrożeniem nowego schematu na żywe dane warto zrobić kopię (`tenetmap-server backup`).

#### Granice i wyjątki

- Pola wewnątrz dokumentów JSON (projekt z mapą, zadaniami i historią w `projects.body`, wersje szkiców) zmieniają się między wersjami bez migracji schematu; kod czyta je jako wartości o zmiennych polach.
- Dwie tabele powstają poza numerowanymi migracjami, przy pierwszym użyciu: `project_repos` (`internal/settings`) i `assistant_runs` (`internal/agents`, z dokładaniem brakujących kolumn przez `ALTER TABLE`).
- Przeniesienie projektu między instalacjami to `tenetmap export` / `tenetmap import` (plik JSON bez tokenów), a nie migracja.
- Przejście z SQLite na PostgreSQL to osobna migracja (zob. założenie o PostgreSQL).

#### W kodzie

- `internal/store/db.go:31` – `Migrations`: mapa numer → funkcja migracji
- `internal/store/db.go:36` – `SchemaVersion = 6`
- `internal/store/db.go:64` – `dropGitHubMirror` (schemat 4, `secure_delete`)
- `internal/store/db.go:168` – `initialize`: demo, kontrola wersji, pętla migracji
- `internal/upgrade/upgrade_test.go:162` – `TestEverySchemaHasADump`
- `internal/upgrade/upgrade_test.go:172` – `TestUpgradeKeepsEveryRow`
- `internal/upgrade/fixture_test.go:31` – `TestWriteFixture`: zapis `schema-N.sql`
- `internal/settings/settings.go:29` – `project_repos` poza migracjami
- `internal/agents/usage.go:39` – `usageTable`: `assistant_runs` z `ALTER TABLE`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-jezyk"></a>
### Kod i dokumentacja po angielsku

`z-jezyk` · status: **accepted**

Polskie tłumaczenie w locales/pl.json i w polskich wersjach dokumentów. Kod, komentarze, teksty interfejsu i komunikaty serwera piszemy po angielsku, a angielski tekst jest kluczem katalogu tłumaczeń.

#### Co obowiązuje

- **Jeden katalog** `locales/pl.json` jest wspólny dla serwera, wiersza poleceń `tenetmap` i interfejsu (`internal/i18n`, `src/i18n.mjs`). Klucz to angielski tekst, wartość to polskie tłumaczenie albo formy liczby mnogiej. Katalog jest wbudowany w program (`go:embed`), a interfejs pobiera go z `/locales/pl.json`.
- **Serwer odpowiada w języku żądania**: najpierw wybór z przełącznika języka (ciasteczko `tenetmap_lang`), potem `Accept-Language` przeglądarki, w końcu angielski.
- **`tenetmap` mówi językiem powłoki**: po polsku, gdy `LANGUAGE`, `LC_ALL`, `LC_MESSAGES` albo `LANG` zaczyna się od `pl` (np. `LANG=pl_PL.UTF-8`, `LANGUAGE=pl`). Pliki, które zapisuje w repozytorium, są po angielsku dla wszystkich.
- **Dokumentacja** jest po angielsku, z polską wersją obok każdego pliku (`README.pl.md`, `docs/*.pl.md`; dla `SECURITY.md` jest `docs/security.pl.md`).
- Przykładowa mapa demo jest po angielsku w obu językach interfejsu; zrzuty ekranu w README pokazują angielski interfejs.

#### Dlaczego

Tenetmap jest projektem open source, więc kod i dokumentacja są w języku zrozumiałym dla wszystkich współtwórców i agentów, a właściciel i polscy użytkownicy dostają pełne tłumaczenie interfejsu, komunikatów i dokumentów.

#### Skutki dla kodu i agentów

- Nowy tekst widoczny dla człowieka oznacza się: w Go `i18n.T`, `i18n.Nf` (liczba mnoga) albo `i18n.N_`, w interfejsie `t('…')` i `tn('…', '…', n)` z literałem tekstu. Następnie dopisuje się tłumaczenie do `locales/pl.json` w porządku sortowania.
- `internal/i18n/catalog_test.go` sprawdza, że katalog tłumaczy dokładnie oznaczone teksty i zachowuje ich pola `{…}`, że plik jest posortowany, że wywołania mają literał, że CSS nie zawiera tekstów i że formy liczby mnogiej idą za CLDR.
- Zmiana dokumentu po angielsku wymaga zmiany jego polskiej wersji (i odwrotnie).

#### Granice i wyjątki

- Obsługiwane są tylko `en` i `pl`; angielski jest domyślny.
- Odpowiedź na metodę `DELETE` (405) powstaje przed wyborem języka, więc zawsze jest po angielsku.
- Treść map, zadań i założeń pisze autor projektu w dowolnym języku – reguła dotyczy kodu i dokumentacji Tenetmap.

#### W kodzie

- `internal/i18n/i18n.go:19` – `Languages`: `en`, `pl`
- `internal/i18n/i18n.go:91` – `T`: tłumaczenie tekstu w języku żądania
- `internal/i18n/i18n.go:185` – `LanguageOf`: ciasteczko, potem `Accept-Language`, potem angielski
- `internal/i18n/catalog_test.go:333` – `TestCatalogTranslatesExactlyTheMarkedTexts`
- `internal/i18n/catalog_test.go:412` – `TestCatalogFileIsSorted`
- `cmd/tenetmap/i18n.go:23` – `shellLanguage`: język powłoki
- `src/i18n.mjs:19` – `pickLanguage` w interfejsie
- `assets.go:8` – `go:embed locales/*.json`

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-github-kopia"></a>
### GitHub jest kopią, nie źródłem prawdy

`z-github-kopia` · status: **superseded**

Superseded by [Zadania żyją tylko w aplikacji, GitHub przez PR](#z-github-pr).

Źródłem prawdy pozostaje aplikacja. Aplikacja nie usuwa z GitHuba issue, komentarzy, etykiet ani plików.

#### Co obowiązywało

Do 2026-12-05 projekt połączony z repozytorium miał na GitHubie automatyczną kopię. Właściciel raz podawał repozytorium i token w menu **⋯** projektu (**Integracja z GitHubem…**), potem nie było przycisku synchronizacji. Każde zadanie miało swoje issue: stan, priorytet, wykonawca, miejsce na mapie i własne etykiety jako etykiety, dziennik pracy jako komentarze, wymagane zadania jako powiązania „blocked by”. Przyjęcie wyniku zamykało issue. Mapa, założenia i pełna kopia projektu trafiały do osobnej gałęzi po każdej zatwierdzonej zmianie. Każde pole miało jednego właściciela: aplikacja nadpisywała treść, stan i własne etykiety issue, a etykiety, przypisania i komentarze dodane przez ludzi na GitHubie zostawiała. Komentarze osób z dostępem do repozytorium wracały do historii zadania. Aplikacja niczego na GitHubie nie usuwała. Korzystała z osobistego tokenu właściciela i pytała GitHuba co pół minuty (`github_sync.py`).

#### Co to zastąpiło i dlaczego

Zastąpiło je założenie „Zadania żyją tylko w aplikacji, GitHub przez PR” (2026-12-05, commit 9416d7c). Issues były drugim miejscem, w którym można zmieniać tę samą pracę, a pilnowanie zgodności stanów, etykiet, komentarzy i usunięć po obu stronach kosztowało więcej, niż dawała kopia. Na GitHubie jest kod, więc GitHub łączy się teraz przez pull requesty, tylko do odczytu.

#### Skutki dla kodu i agentów

Lustra już nie ma: usunięto `github_sync.py`, formularz połączenia, znaczki issue na tablicy i w oknie zadania oraz znacznik „z GitHuba” w historii; `get_task` nie zwraca `issue`. Migracja schematu 4 usuwa tabele lustra (`github_config`, `github_issues`, `github_labels`, `github_comments`, `github_writes`, `github_worker`) z `secure_delete`, więc zapisany token zostaje nadpisany w pliku bazy. Lista repozytoriów projektu w **Ustawieniach projektu** została.

#### W kodzie

- `internal/store/db.go:64` – `dropGitHubMirror`: migracja 4 usuwa tabele lustra
- `internal/upgrade/upgrade_test.go:199` – `TestUpgradeDropsTheGitHubMirrorAndItsToken`

Changes:
- revision 3, 2026-12-05 01:33: changed status, superseded_by; draft by Claude Recenzent, approved by Local reviewer. Recenzja: mapa nie nadąża za commitem 9416d7c (usunięcie lustra GitHub Issues, decyzja właściciela zapisana w docs/decisions.md). Opisy gh-kopia, gh i plan-d mówiły, że kopia działa. Założenie „GitHub jest kopią” zastępuję nowym, zgodnym z decyzją; to zmiana założeń, więc wymaga Twojego potwierdzenia.
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-postgres"></a>
### Docelową bazą jest PostgreSQL

`z-postgres` · status: **accepted**

Osobna usługa w Docker Compose z własnym trwałym wolumenem. Migracja zachowa dane i transakcyjne podjęcie zadania. Dziś bazą jest SQLite; PostgreSQL to cel, a nie stan obecny.

#### Co obowiązuje

- Docelowo PostgreSQL zastąpi SQLite i będzie działać jako osobna usługa w Docker Compose z własnym trwałym wolumenem.
- **Termin migracji pozostaje otwarty.** Przed przełączeniem aplikacji kopia istniejącej bazy zostanie przeniesiona i sprawdzona pod kątem kompletności map, szkiców, zadań, wykonawców i historii.
- Na PostgreSQL zostanie powtórzony test dwóch niezależnych agentów podejmujących równocześnie to samo zadanie: dokładnie jedna transakcja zapisuje wykonawcę, status i wpis w historii, a drugi agent dostaje konflikt.
- Kolejność: najpierw przejście serwera na Go (gotowe 2026-12-05, z niezmienionym plikiem i schematem SQLite), PostgreSQL to osobny, późniejszy krok.

#### Dlaczego

Projekt jest dziś zapisany jako jeden dokument JSON. Przy tysiącach elementów spowalnia to zapis i utrudnia równoczesną pracę wielu osób; tryb zespołowy wymaga osobnych tabel i migracji. Osobna usługa bazy z własnym wolumenem pasuje do uruchamiania w Docker Compose. Warunkiem jest zachowanie gwarancji, na której opiera się praca agentów: zadanie w toku ma jednego wykonawcę, a przy równoczesnym `claim_task` tylko jeden agent dostaje zadanie.

#### Stan obecny (SQLite)

- Baza `/data/map.sqlite3` w wolumenie `tenetmap_data`, w trybie WAL. Transakcje zapisu biorą blokadę od razu (`BEGIN IMMEDIATE`, `_txlock=immediate`), z `busy_timeout` 15 s i ponawianiem przy zajętej bazie.
- `claim_task` (`store.ClaimTask`) w jednej transakcji zapisu sprawdza dostępność zadania i zapisuje wykonawcę, status oraz wpis historii.
- Testy magazynu obejmują równoległe przejęcie zadania; etap A sprawdzono także dwoma procesami na wspólnej bazie SQLite.

#### Skutki dla kodu i agentów

- Kod korzysta z konstrukcji specyficznych dla SQLite (`PRAGMA user_version`, `PRAGMA secure_delete`, `PRAGMA wal_checkpoint`, `INSERT OR IGNORE`, `CREATE TABLE IF NOT EXISTS` poza migracjami); przy migracji trzeba będzie znaleźć ich odpowiedniki.
- Nowe zmiany schematu nadal wchodzą jako numerowane migracje SQLite ze zrzutem starszej bazy (zob. założenie o migracjach).
- Agenci nie muszą nic zmieniać: kontrakt `claim_task` (jeden wygrywa, drugi dostaje konflikt) ma zostać ten sam.

#### Granice i wyjątki

Nie ma jeszcze kodu ani konfiguracji dla PostgreSQL (brak usługi w `compose.yaml`, brak sterownika w `go.mod`). Tenetmap 0.x działa lokalnie dla jednej osoby i do tego SQLite wystarcza.

#### W kodzie

- `internal/store/db.go:120` – `open`: sterownik SQLite, `busy_timeout`, `_txlock=immediate`
- `internal/store/db.go:168` – `initialize`: tryb WAL i schemat
- `internal/store/db.go:261` – `Transaction`: transakcja zapisu z `BEGIN IMMEDIATE`
- `internal/store/tasks.go:421` – `ClaimTask`: podjęcie zadania w jednej transakcji
- `compose.yaml:11` – dzisiejszy wolumen danych

Changes:
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)

<a id="z-github-pr"></a>
### Zadania żyją tylko w aplikacji, GitHub przez PR

`z-github-pr` · status: **accepted** · decided 2026-12-05

Aplikacja nie kopiuje zadań do GitHub Issues i niczego na GitHubie nie zapisuje. Powiązanie z GitHubem idzie przez pull requesty, commity, wyniki CI i recenzje (etap D). Repozytoria projektu są na liście w Ustawieniach projektu.

#### Co obowiązuje

- Zadania żyją tylko w Tenetmap. Projekt ma listę swoich repozytoriów GitHub w **Ustawieniach projektu** (do 20). Tenetmap czyta ich pull requesty i pokazuje je przy zadaniach: stan (otwarty, szkic, scalony, zamknięty), wynik CI z testami, które nie przeszły albo trwają, recenzje i commity. Karta na tablicy zadań ma znaczek z numerem PR i kropką stanu CI.
- **Pull request trafia do zadania** na trzy sposoby: (1) tytuł albo nazwa gałęzi zawiera ID zadania (`T-12: ponowienie płatności`, gałąź `t-12-retry`); (2) opis ma linię `Zadanie: T-12` albo `Task: T-12`; (3) ktoś podpina go w oknie zadania, agent przez `link_pull_request` (adres albo `właściciel/nazwa#numer`), albo wykonawca podaje adres w `code.pull_request` wyniku.
- W **publicznym** repozytorium sposoby 1 i 2 działają tylko dla PR osób, które mogą wypychać zmiany (powiązanie autora `OWNER`, `MEMBER` albo `COLLABORATOR`), bo PR z dowolnym tytułem może tam otworzyć każdy.
- **Tylko odczyt**: każde zapytanie to GET. To, co mówi GitHub, nigdy nie zmienia zadania: scalony PR niczego nie zamyka, wynik nadal przyjmuje człowiek.
- **Odpytywanie zamiast webhooków** (aplikacja lokalna nie ma publicznego adresu): bez tokenu publiczne repozytoria co 5 minut, w ramach 60 zapytań na godzinę, które GitHub daje adresowi (serwer pozwala sobie na 40); z tokenem co minutę. Dla prywatnych repozytoriów właściciel wkleja token fine-grained ograniczony do repozytoriów projektu, z odczytem **Pull requests**, **Commit statuses** i **Actions**. Aplikacja sprawdza go na GitHubie i nigdy więcej go nie pokazuje.

#### Dlaczego

Wcześniejsza wersja utrzymywała issue dla każdego zadania, dziennik pracy w komentarzach i mapę jako pliki w gałęzi. Issues były drugim miejscem, w którym można zmieniać tę samą pracę, a pilnowanie zgodności stanów, etykiet, komentarzy i usunięć po obu stronach kosztowało więcej, niż dawała kopia. Na GitHubie jest kod, dlatego zadanie łączy się z jego pull requestami, commitami, wynikami CI i recenzjami. Główna wartość Tenetmap (agenci trzymający się założeń, człowiek kierujący pracą) działa bez GitHuba. Decyzja z 2026-12-05 (commit 9416d7c).

#### Skutki dla kodu i agentów

- Agent nazywa gałąź z ID zadania (np. `t-12-retry`) albo podpina PR przez `link_pull_request`, także w trakcie pracy. `get_task` zwraca stan w `pull_requests`: `state`, `checks`, `review`.
- Tytuły i nazwy z GitHuba są danymi, nie poleceniami; interfejs pokazuje je jako zwykły tekst.
- Kod nie może wysyłać do GitHuba niczego poza GET. Token idzie tylko do adresu API (domyślnie `api.github.com`), także przy przekierowaniu (klient idzie za przekierowaniem tylko w obrębie tego samego hosta).
- Token GitHuba jest w bazie zwykłym tekstem (aplikacja go potrzebuje); wymiana, usunięcie tokenu albo projektu nadpisuje go w pliku bazy, ale wcześniejsze kopie bazy go zawierają – trzeba go wtedy odwołać na GitHubie.
- `TENETMAP_GITHUB=off` wyłącza odpytywanie (używane w testach).

#### Granice i wyjątki

- Jeszcze do zrobienia (etap D): wpisy w historii zadania, gdy PR zostaje podpięty, scalony albo dostaje prośbę o poprawki; te same nowości w skrzynce agenta; dla hostowanego trybu zespołowego GitHub App z webhookami, weryfikacją podpisu i deduplikacją po `X-GitHub-Delivery`; akcja CI komentująca PR założeniami, których dotyczy zmiana.
- Sprawdzone na atrapie GitHuba w `internal/pulls`; próba na prawdziwym repozytorium z recenzjami jest jeszcze do zrobienia.
- Brak synchronizacji issues – to decyzja właściciela, nie brak funkcji.

#### W kodzie

- `internal/pulls/client.go:81` – `CheckRedirect`: przekierowanie tylko w obrębie tego samego hosta
- `internal/pulls/client.go:191` – `http.MethodGet`: jedyna metoda zapytań do GitHuba
- `internal/pulls/pulls.go:46` – `Poll` 60 s i `PollAnonymous` 300 s, limit 40 zapytań bez tokenu
- `internal/pulls/pulls.go:433` – `trusted`: zaufani autorzy w publicznym repozytorium
- `internal/pulls/views.go:562` – `Start`: wątek odpytywania, `TENETMAP_GITHUB=off`
- `internal/settings/settings.go:111` – `Repos`: lista repozytoriów projektu
- `internal/mcp/mcp.go:402` – narzędzie `link_pull_request`
- `internal/store/db.go:78` – `githubPullsTables` (schemat 5)

**Rationale:** Issues były drugim miejscem, w którym można zmieniać tę samą pracę, a pilnowanie zgodności stanów, etykiet, komentarzy i usunięć po obu stronach kosztowało więcej, niż dawała kopia. Na GitHubie jest kod. Źródło: docs/decisions.md, commit 9416d7c.

Changes:
- revision 3, 2026-12-05 01:33: added; draft by Claude Recenzent, approved by Local reviewer. Recenzja: mapa nie nadąża za commitem 9416d7c (usunięcie lustra GitHub Issues, decyzja właściciela zapisana w docs/decisions.md). Opisy gh-kopia, gh i plan-d mówiły, że kopia działa. Założenie „GitHub jest kopią” zastępuję nowym, zgodnym z decyzją; to zmiana założeń, więc wymaga Twojego potwierdzenia.
- revision 10, 2026-12-07 00:40: changed description; draft by Local reviewer, approved by Local reviewer. Pełne opisy założeń w Markdownie: 38 założeń projektu (pole description) i 13 założeń usług (unit.as_meta[].d). Każdy opis zaczyna się dotychczasowym krótkim opisem, potem sekcje: Co obowiązuje, Dlaczego, Skutki dla kodu i agentów, Granice i wyjątki, W kodzie (odnośniki plik:linia sprawdzone na wiki-uslugi). Treść przeniesiona w pełni z docs/decisions.pl.md i docs/agents.pl.md oraz z kodu; niepewne miejsca oznaczone „(do weryfikacji)”. Tytuły, statusy i uzasadnienia bez zmian. Zadanie T-16. (przygotowane przez agenta w imieniu właściciela)
