# Tasks of Tenetmap

Grouped by status; To do is in the order agents take the work. Each task has its own file with the description, the acceptance criterion and the log.

## In progress (5)

| Task | Assignee | Priority | Map elements |
|---|---|---|---|
| [Przepisać backend i CLI z Pythona na Go](tasks/t-backend-go.md) `t-backend-go` | Claude · Go | medium | [React, jeden serwer Go, SQLite](map.md#z-stos), [Docker Compose](map.md#wy-docker), [CI w GitHub Actions](map.md#wy-ci), [unit:u-ci](map.md#unit:u-ci) |
| [Wiki: czytelna strona po oddaleniu](tasks/t-wiki-widok-z-daleka.md) `t-wiki-widok-z-daleka` | Claude · widoki | high | [Przegląd projektu](map.md#mapa-przeglad) |
| [Wiki od usług do kroków: jedna spójna wersja prototypu](tasks/t-wiki-od-uslug-do-krokow.md) `t-wiki-od-uslug-do-krokow` | Claude · widoki | high | [Przegląd projektu](map.md#mapa-przeglad) |
| [Etap 1b: odpowiedzi narzędzi mieszczą się w kontekście agenta](tasks/t-etap1b-budzet-kontekstu.md) `t-etap1b-budzet-kontekstu` | Claude · zgodność z kodem | high | [unit:t-srv-http](map.md#unit:t-srv-http), [unit:f-srv-http-rules](map.md#unit:f-srv-http-rules), [Agenci pracują przez MCP](map.md#z-mcp) |
| [Błąd: zapis całego modelu po cichu usuwa założenia i kroki, których zabrakło w elemencie](tasks/t-blad-zapis-modelu-czesci-zagniezdzone.md) `t-blad-zapis-modelu-czesci-zagniezdzone` | Claude · zgodność z kodem | high | [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft) |

## To review (2)

| Task | Assignee | Priority | Map elements |
|---|---|---|---|
| [Model: hooki sesji w Serwerze, mcp-headers z funkcjonalnością „Nagłówki MCP z tokenem”](tasks/t-model-hooki-w-serwerze.md) `t-model-hooki-w-serwerze` | Claude · zgodność z kodem | medium | [unit:u-hdr](map.md#unit:u-hdr), [unit:f-hdr-start](map.md#unit:f-hdr-start), [unit:f-hdr-prompt](map.md#unit:f-hdr-prompt), [unit:t-srv-http](map.md#unit:t-srv-http) |
| [Błąd: ask_owner odrzuca element Systemu podany jako unit:<adres>](tasks/t-blad-pytanie-adres-unit.md) `t-blad-pytanie-adres-unit` | Claude · zgodność z kodem | low | [unit:t-srv-http](map.md#unit:t-srv-http) |

## To do (64)

| Task | Assignee | Priority | Map elements |
|---|---|---|---|
| [Poprawka szkicu przez rozmowę z zakresem](tasks/t-c1-panel.md) `t-c1-panel` |  | high | [Poprawka szkicu na dużej mapie](map.md#ag-panel-duza), [Etap C · Agenci w codziennej pracy](map.md#plan-c), [unit:f-srv-asst-run](map.md#unit:f-srv-asst-run) |
| [Próba połączenia z Codex](tasks/t-c4-codex.md) `t-c4-codex` |  | medium | [Próba z Codex](map.md#ag-codex), [Etap C · Agenci w codziennej pracy](map.md#plan-c), [unit:f-srv-asst-run](map.md#unit:f-srv-asst-run), [unit:f-srv-login-codex](map.md#unit:f-srv-login-codex) |
| [Opcjonalne dopasowanie po znaczeniu](tasks/t-c5-semantyka.md) `t-c5-semantyka` |  | low | [Dopasowanie po znaczeniu](map.md#ag-semantyka), [Etap C · Agenci w codziennej pracy](map.md#plan-c) |
| [Wydania i obraz w GHCR](tasks/t-e1-wydania.md) `t-e1-wydania` |  | high | [Wydania i obraz w GHCR](map.md#wy-wydania), [Etap E · Przygotowanie wydania](map.md#plan-e), [unit:u-ci](map.md#unit:u-ci) |
| [Dokumentacja dla nowych osób](tasks/t-e2-docs.md) `t-e2-docs` |  | medium | [Dokumentacja dla nowych osób](map.md#wy-docs), [Etap E · Przygotowanie wydania](map.md#plan-e) |
| [Demo z założeniami, uczestnikami i szkicem](tasks/t-e3-demo.md) `t-e3-demo` |  | medium | [Demo z założeniami i szkicem](map.md#wy-demo), [Etap E · Przygotowanie wydania](map.md#plan-e) |
| [Wydać 0.1.0](tasks/t-wydanie-010.md) `t-wydanie-010` |  | high | [Wydanie 0.1.0](map.md#plan-010) |
| [Jeden model założeń](tasks/t-b1-jeden-model.md) `t-b1-jeden-model` |  | medium | [Jeden model założeń](map.md#zal-jeden-model), [Etap B · Jeden model założeń i decyzji](map.md#plan-b) |
| [Warianty i skutki przy założeniu](tasks/t-b2-adr.md) `t-b2-adr` |  | low | [Warianty i skutki decyzji](map.md#zal-adr), [Etap B · Jeden model założeń i decyzji](map.md#plan-b) |
| [Zakładka Historia w inspektorze](tasks/t-b3-historia.md) `t-b3-historia` |  | medium | [Historia elementu](map.md#zm-historia-elementu), [Inspektor elementu](map.md#mapa-inspektor), [Etap B · Jeden model założeń i decyzji](map.md#plan-b), [unit:f-web-open](map.md#unit:f-web-open) |
| [Pasek zmian założeń nad mapą](tasks/t-b4-pasek.md) `t-b4-pasek` |  | medium | [Zmiana założeń widoczna dla ludzi](map.md#zal-pasek), [Etap B · Jeden model założeń i decyzji](map.md#plan-b) |
| [Przegląd projektu](tasks/t-b5-przeglad.md) `t-b5-przeglad` |  | medium | [Przegląd projektu](map.md#mapa-przeglad), [Etap B · Jeden model założeń i decyzji](map.md#plan-b) |
| [Własne typy węzłów](tasks/t-b6-typy.md) `t-b6-typy` |  | medium | [Własne typy węzłów](map.md#mapa-typy), [Etap B · Jeden model założeń i decyzji](map.md#plan-b) |
| [Podać repozytorium i token dla kopii na GitHubie](tasks/t-gh-repo.md) `t-gh-repo` |  | medium | [Kopia zadań na GitHubie (usunięta)](map.md#gh-kopia) |
| [Powiązania kodu z mapą](tasks/t-d1-bindings.md) `t-d1-bindings` |  | low | [Powiązania kodu z mapą](map.md#gh-bindings), [Etap D · Kod i GitHub](map.md#plan-d), [unit:f-cli-scan](map.md#unit:f-cli-scan) |
| [tenetmap impact i get_change_impact](tasks/t-d2-impact.md) `t-d2-impact` |  | low | [Analiza wpływu zmian](map.md#gh-impact), [Etap D · Kod i GitHub](map.md#plan-d) |
| [Komentarz z założeniami w PR](tasks/t-d4-ci.md) `t-d4-ci` |  | low | [Kontrola w CI](map.md#gh-ci), [Etap D · Kod i GitHub](map.md#plan-d) |
| [Migracja z SQLite do PostgreSQL](tasks/t-postgres.md) `t-postgres` |  | low | [Migracja do PostgreSQL](map.md#wy-postgres), [unit:u-db](map.md#unit:u-db) |
| [Widok kalendarza i osi czasu zadań](tasks/t-tablica-kalendarz.md) `t-tablica-kalendarz` |  |  | [Tablica zadań](map.md#pr-tablica), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Własne kolumny tablicy](tasks/t-tablica-kolumny.md) `t-tablica-kolumny` |  |  | [Tablica zadań](map.md#pr-tablica), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Opisać ostatnie rundy tablicy w README i decyzjach](tasks/t-tablica-docs.md) `t-tablica-docs` |  |  | [Tablica zadań](map.md#pr-tablica), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [@wzmianka i szybkie dodawanie po krótkiej nazwie](tasks/t-tablica-wzmianka-nazwa.md) `t-tablica-wzmianka-nazwa` |  |  | [Tablica zadań](map.md#pr-tablica), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Ostrzeżenia o jakości zadań na tablicy](tasks/t-jakosc-zadan.md) `t-jakosc-zadan` |  |  | [Tablica zadań](map.md#pr-tablica), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Polecenia zadań w CLI tenetmap](tasks/t-cli-zadania.md) `t-cli-zadania` |  |  | [tenetmap connect i doctor](map.md#ag-connect), [unit:f-cli-connect](map.md#unit:f-cli-connect) |
| [Powiązanie commitów z zadaniami](tasks/t-commity-zadania.md) `t-commity-zadania` |  |  | [Dziennik pracy i komentarze](map.md#pr-dziennik), [Powiązania kodu z mapą](map.md#gh-bindings), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-result](map.md#unit:f-srv-http-result), [unit:f-cli-scan](map.md#unit:f-cli-scan) |
| [Wynik zadania przypisanego do nieistniejącego uczestnika](tasks/t-wynik-osierocone-zadanie.md) `t-wynik-osierocone-zadanie` |  | medium | [Odbiór wyniku](map.md#pr-odbior), [Eksport i import projektu](map.md#wy-transfer), [unit:f-srv-http-result](map.md#unit:f-srv-http-result), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-cli-export](map.md#unit:f-cli-export) |
| [Sesja bez MCP nie może założyć zadania ani komentarza](tasks/t-blad-sesja-bez-mcp.md) `t-blad-sesja-bez-mcp` |  |  | [tenetmap connect i doctor](map.md#ag-connect), [Zadania przypięte do mapy](map.md#pr-zadania), [unit:f-cli-connect](map.md#unit:f-cli-connect), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-claim](map.md#unit:f-srv-http-claim) |
| [team.add_comment zwraca całe zadanie zamiast wpisu komentarza](tasks/t-blad-add-comment-zwraca-zadanie.md) `t-blad-add-comment-zwraca-zadanie` |  |  | [Dziennik pracy i komentarze](map.md#pr-dziennik), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-result](map.md#unit:f-srv-http-result) |
| [tenetmap export --md przy starszym serwerze daje samo „Resource not found”](tasks/t-blad-export-stary-serwer.md) `t-blad-export-stary-serwer` |  |  | [Eksport i import projektu](map.md#wy-transfer), [unit:f-cli-export](map.md#unit:f-cli-export) |
| [Agent poprawia i wycofuje własny komentarz przez MCP](tasks/t-agent-edycja-komentarza.md) `t-agent-edycja-komentarza` |  |  | [Dziennik pracy i komentarze](map.md#pr-dziennik), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-result](map.md#unit:f-srv-http-result) |
| [Zwinięte grupy przy średnim powiększeniu tak duże jak rozwinięte](tasks/t-rozmiar-zwinietych-grup.md) `t-rozmiar-zwinietych-grup` |  |  | [Grupy jako ramki](map.md#mapa-grupy), [Diagram mapy](map.md#mapa-diagram), [unit:f-web-open](map.md#unit:f-web-open) |
| [Sekwencje kroków wiki odczytane z kodu Go](tasks/T-4.md) `T-4` |  |  | [Przegląd projektu](map.md#mapa-przeglad), [Powiązania kodu z mapą](map.md#gh-bindings), [unit:f-cli-scan](map.md#unit:f-cli-scan) |
| [Porównać 5 wymian prototypu ze scenariuszami w laboratorium](tasks/T-5.md) `T-5` |  |  | [Przegląd projektu](map.md#mapa-przeglad) |
| [Rozłożyć założenia wiki na trzy poziomy: projekt, usługa, krok](tasks/T-6.md) `T-6` |  |  | [Przegląd projektu](map.md#mapa-przeglad), [Jeden model założeń](map.md#zal-jeden-model) |
| [Przypinanie zadań do elementów wiki po stałym adresie](tasks/T-7.md) `T-7` |  |  | [Zadania przypięte do mapy](map.md#pr-zadania), [Przegląd projektu](map.md#mapa-przeglad), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-claim](map.md#unit:f-srv-http-claim) |
| [Eksport wiki do Markdown z diagramami Mermaid](tasks/T-8.md) `T-8` |  |  | [Eksport i import projektu](map.md#wy-transfer), [unit:f-cli-export](map.md#unit:f-cli-export) |
| [Okno „Krok po kroku” jako przypinany panel React](tasks/T-9.md) `T-9` |  |  | [Przegląd projektu](map.md#mapa-przeglad) |
| [Roadmapa: serwer w Go, decyzja o internal/py](tasks/T-10.md) `T-10` |  |  | [Dokumentacja dla nowych osób](map.md#wy-docs), [React, jeden serwer Go, SQLite](map.md#z-stos) |
| [Zdecydować o zdarzeniach na żywo: odpytywanie czy SSE](tasks/T-11.md) `T-11` |  |  | [Serwer MCP](map.md#ag-mcp), [Diagram mapy](map.md#mapa-diagram), [unit:f-srv-http-claim](map.md#unit:f-srv-http-claim), [unit:f-srv-http-result](map.md#unit:f-srv-http-result), [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft), [unit:f-srv-http-rules](map.md#unit:f-srv-http-rules), [unit:f-srv-http-wiki](map.md#unit:f-srv-http-wiki), [unit:f-web-open](map.md#unit:f-web-open) |
| [Niewygoda: serwer był zatrzymany 17 h i agent nie mógł czytać zadań](tasks/T-12.md) `T-12` |  |  | [Docker Compose](map.md#wy-docker), [unit:u-ci](map.md#unit:u-ci) |
| [Niewygoda: CLI tenetmap nie jest w PATH w WSL](tasks/T-13.md) `T-13` |  |  | [tenetmap connect i doctor](map.md#ag-connect), [unit:f-cli-connect](map.md#unit:f-cli-connect) |
| [Niewygoda: właściciel nie zamknie zadania, które zrobiono poza MCP](tasks/T-15.md) `T-15` |  |  | [Tablica zadań](map.md#pr-tablica), [Zadania przypięte do mapy](map.md#pr-zadania), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-claim](map.md#unit:f-srv-http-claim) |
| [Pełne opisy założeń w aplikacji i eksport do Markdown](tasks/T-16.md) `T-16` |  |  | [Mapa jest źródłem prawdy dla założeń](map.md#z-zrodlo-prawdy), [unit:u-web](map.md#unit:u-web), [unit:u-cli](map.md#unit:u-cli) |
| [„Zapisz jako założenie” i pole recenzenta zadania](tasks/T-22.md) `T-22` |  |  | [Odpowiedź wiąże dopiero jako założenie](map.md#z-odpowiedz), [Wynik zadania odbiera człowiek](map.md#z-odbior) |
| [Widok startowy w projekcie bez kodu](tasks/T-23.md) `T-23` |  |  | [Narzędzie ogólnego zastosowania](map.md#z-ogolne), [unit:u-web](map.md#unit:u-web) |
| [Wyłączyć approve w put_units po przebudowie](tasks/T-24.md) `T-24` |  |  | [Mapę zmienia tylko zatwierdzenie człowieka](map.md#z-czlowiek-zatwierdza), [Każdy agent ma własny token](map.md#z-token), [unit:u-srv](map.md#unit:u-srv) |
| [Usunąć UI starej mapy projektu](tasks/T-27.md) `T-27` |  |  | [unit:f-web-open](map.md#unit:f-web-open) |
| [Niewygoda: lista weryfikacji bez filtra stanu i bez akcji](tasks/t-niewygoda-weryfikacja-lista.md) `t-niewygoda-weryfikacja-lista` |  |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Niewygoda: legenda stanów na stronach bez stanów](tasks/t-niewygoda-legenda-stanow.md) `t-niewygoda-legenda-stanow` |  |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Niewygoda: agent nie podejmie zadania, gdy poprzednie w łańcuchu czeka na odbiór](tasks/t-niewygoda-podjecie-zaleznosc-w-przegladzie.md) `t-niewygoda-podjecie-zaleznosc-w-przegladzie` |  | medium | [unit:f-srv-http-claim](map.md#unit:f-srv-http-claim), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Niewygoda: test JS przechodzi w repozytorium, a zatrzymuje budowanie obrazu](tasks/t-niewygoda-testy-js-poza-obrazem.md) `t-niewygoda-testy-js-poza-obrazem` |  | low | [unit:u-ci](map.md#unit:u-ci) |
| [Eksport CLI pomija założenia usług](tasks/T-37.md) `T-37` |  | high | [Mapa jest źródłem prawdy dla założeń](map.md#z-zrodlo-prawdy), [unit:u-cli](map.md#unit:u-cli) |
| [Po odmowie zapisu eksportu pokazać nowy podgląd](tasks/T-38.md) `T-38` |  | medium | [Nie zmieniamy cudzych repozytoriów bez zgody](map.md#z-repo-zgoda), [unit:u-web](map.md#unit:u-web) |
| [Link do nieistniejącego szkicu zawiesza podgląd w Systemie](tasks/T-39.md) `T-39` |  | medium | [unit:f-web-open](map.md#unit:f-web-open) |
| [Założenia po usunięciu starej mapy](tasks/T-40.md) `T-40` |  | medium | [unit:u-web](map.md#unit:u-web) |
| [Historia projektu pomija zdarzenia zadań powiązane ze szkicem](tasks/T-41.md) `T-41` |  | low | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Polskie wersje examples/README i AGENTS](tasks/T-42.md) `T-42` |  | low | [unit:u-cli](map.md#unit:u-cli) |
| [Jedno drzewo Systemu pod „Architekturą”](tasks/T-43.md) `T-43` |  | medium | [unit:u-web](map.md#unit:u-web) |
| [Niewygoda: w zmianach szkicu zmiana jednego pola słownika pokazuje cały JSON przed i po](tasks/t-niewygoda-zmiany-szkicu-caly-json.md) `t-niewygoda-zmiany-szkicu-caly-json` |  | low | [unit:f-web-review](map.md#unit:f-web-review) |
| [Niewygoda: założenia usługi nie da się przenieść do innej usługi](tasks/t-niewygoda-zalozenie-uslugi-przeniesienie.md) `t-niewygoda-zalozenie-uslugi-przeniesienie` |  | low | [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft) |
| [Niewygoda: agent nie może zaproponować usunięcia zadania](tasks/t-niewygoda-agent-nie-proponuje-usuniecia.md) `t-niewygoda-agent-nie-proponuje-usuniecia` |  | low | [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Błąd: nowy krok bez założeń blokuje wynik zadań przy jego funkcjonalności i usłudze](tasks/t-blad-blokada-wyniku-nowy-krok.md) `t-blad-blokada-wyniku-nowy-krok` |  | high | [unit:f-srv-http-result](map.md#unit:f-srv-http-result) |
| [Błąd: kotwica unit: w projekcie bez Systemu, w zarysie mapy i w eksporcie Markdown](tasks/t-blad-kotwica-unit-brzegi.md) `t-blad-kotwica-unit-brzegi` |  | medium | [unit:f-srv-http-claim](map.md#unit:f-srv-http-claim), [unit:f-cli-export](map.md#unit:f-cli-export) |
| [Założenia zgodne z kodem po przeglądzie: z-przypiete, z-zmiana-zalozen, z-kod-zgodny](tasks/t-zalozenia-po-przegladzie-kotwic.md) `t-zalozenia-po-przegladzie-kotwic` |  | medium | [unit:f-srv-http-rules](map.md#unit:f-srv-http-rules) |

## Done (58)

| Task | Assignee | Priority | Map elements |
|---|---|---|---|
| [Review widoku mapy i propozycje ulepszeń](tasks/t-review-mapy.md) `t-review-mapy` | Claude · review mapy | high | [Diagram mapy](map.md#mapa-diagram), [Drzewo w menu](map.md#mapa-drzewo), [Inspektor elementu](map.md#mapa-inspektor), [Grupy jako ramki](map.md#mapa-grupy), [unit:f-web-open](map.md#unit:f-web-open) |
| [Tablica zadań jak w Jirze](tasks/t-tablica-jira.md) `t-tablica-jira` | Claude Tablica | medium | [Tablica zadań](map.md#pr-tablica), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [PR i recenzje kodu z GitHuba przy zadaniu](tasks/t-d3-pr.md) `t-d3-pr` | Claude MCP | high | [PR i recenzje przy elemencie](map.md#gh-pr), [Etap D · Kod i GitHub](map.md#plan-d), [unit:f-srv-gh-sync](map.md#unit:f-srv-gh-sync) |
| [Kopia na GitHubie: nowości tablicy zadań](tasks/t-gh-tablica.md) `t-gh-tablica` | Claude MCP | medium | [Kopia zadań na GitHubie (usunięta)](map.md#gh-kopia), [Dziennik pracy i komentarze](map.md#pr-dziennik), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-result](map.md#unit:f-srv-http-result) |
| [Skrzynka @wzmianek dla agentów](tasks/t-wzmianki-agentow.md) `t-wzmianki-agentow` | Claude Tablica |  | [Dziennik pracy i komentarze](map.md#pr-dziennik), [Hooki sesji](map.md#zal-hooki), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-result](map.md#unit:f-srv-http-result), [unit:f-hdr-start](map.md#unit:f-hdr-start), [unit:f-hdr-prompt](map.md#unit:f-hdr-prompt) |
| [Agent proponuje opis i kryterium cudzego zadania](tasks/t-agent-pola-zadan.md) `t-agent-pola-zadan` | Claude Tablica |  | [Zadania przypięte do mapy](map.md#pr-zadania), [unit:f-web-tasks](map.md#unit:f-web-tasks), [unit:f-srv-http-claim](map.md#unit:f-srv-http-claim) |
| [Dzwonek: co czeka na właściciela](tasks/t-czeka-na-wlasciciela.md) `t-czeka-na-wlasciciela` | Claude Recenzent |  | [Odbiór wyniku](map.md#pr-odbior), [Pytania do właściciela](map.md#pr-pytania), [unit:f-srv-http-result](map.md#unit:f-srv-http-result), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Agenci sami zauważają, co na nich czeka](tasks/t-skrzynka-agenta.md) `t-skrzynka-agenta` | Claude Tablica | high | [Hooki sesji](map.md#zal-hooki), [tenetmap connect i doctor](map.md#ag-connect), [Odbiór wyniku](map.md#pr-odbior), [unit:f-hdr-start](map.md#unit:f-hdr-start), [unit:f-hdr-prompt](map.md#unit:f-hdr-prompt), [unit:f-cli-connect](map.md#unit:f-cli-connect), [unit:f-srv-http-result](map.md#unit:f-srv-http-result), [unit:f-web-tasks](map.md#unit:f-web-tasks) |
| [Drzewo w menu bez listy zadań, licznik prowadzi do elementu](tasks/t-drzewo-bez-zadan.md) `t-drzewo-bez-zadan` | Claude Recenzent |  | [Drzewo w menu](map.md#mapa-drzewo), [unit:f-web-open](map.md#unit:f-web-open) |
| [Logowanie agentów przez CLI, bez czytania plików z tokenami](tasks/t-logowanie-wyslij-agenta.md) `t-logowanie-wyslij-agenta` | Claude Recenzent |  | [Dostęp agentów](map.md#ag-dostep), [Panel asystenta](map.md#ag-panel), [unit:f-srv-login-codex](map.md#unit:f-srv-login-codex), [unit:f-web-asst](map.md#unit:f-web-asst), [unit:f-srv-asst-run](map.md#unit:f-srv-asst-run) |
| [Eksport projektu do repo: Markdown, plik danych i przycisk Eksport](tasks/t-eksport-docs.md) `t-eksport-docs` | Claude Recenzent | high | [Eksport i import projektu](map.md#wy-transfer), [Diagram mapy](map.md#mapa-diagram), [unit:f-cli-export](map.md#unit:f-cli-export), [unit:f-web-open](map.md#unit:f-web-open) |
| [Błąd: wpisy modelu Systemu niezgodne z kodem](tasks/t-blad-wpisy-modelu.md) `t-blad-wpisy-modelu` | Claude · zgodność z kodem |  | [unit:f-srv-main-start](map.md#unit:f-srv-main-start), [unit:f-srv-http-api](map.md#unit:f-srv-http-api), [unit:f-srv-login-codex](map.md#unit:f-srv-login-codex), [unit:f-web-open](map.md#unit:f-web-open), [unit:u-hdr](map.md#unit:u-hdr) |
| [Etap 1: narzędzia MCP dla jednego elementu Systemu (list_units, get_unit, propose_unit_change)](tasks/t-etap1-narzedzia-elementu.md) `t-etap1-narzedzia-elementu` | Claude · zgodność z kodem | high | [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft), [unit:f-srv-http-rules](map.md#unit:f-srv-http-rules), [unit:t-srv-http](map.md#unit:t-srv-http), [System i kod są zgodne w obie strony](map.md#z-kod-zgodny) |
| [Etap 1: stan życia elementu oddzielony od stanu weryfikacji](tasks/t-etap1-stan-zycia.md) `t-etap1-stan-zycia` | Claude · zgodność z kodem | medium | [unit:f-web-wiki](map.md#unit:f-web-wiki), [unit:t-srv-http](map.md#unit:t-srv-http), [System i kod są zgodne w obie strony](map.md#z-kod-zgodny) |
| [Etap 1: ręczna edycja pól elementu Systemu w panelu, przez szkic](tasks/t-etap1-edycja-w-panelu.md) `t-etap1-edycja-w-panelu` | Claude · zgodność z kodem | medium | [unit:f-web-wiki](map.md#unit:f-web-wiki), [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft) |
| [Przenieść prototyp wiki według usług do laboratorium](tasks/T-1.md) `T-1` | Claude · przebudowa Systemu |  | [Przegląd projektu](map.md#mapa-przeglad) |
| [Zweryfikować podział wiki na usługi z kodem](tasks/T-2.md) `T-2` | Claude · przebudowa Systemu |  | [Przegląd projektu](map.md#mapa-przeglad) |
| [Zweryfikować tory serwera i punkty styku](tasks/T-3.md) `T-3` | Claude · przebudowa Systemu |  | [Przegląd projektu](map.md#mapa-przeglad) |
| [Niewygoda: zwijany prawy panel i przesuwane duże diagramy w aplikacji](tasks/T-14.md) `T-14` | Claude · przebudowa Systemu |  | [Przegląd projektu](map.md#mapa-przeglad), [Diagram mapy](map.md#mapa-diagram), [unit:f-web-open](map.md#unit:f-web-open) |
| [Diagramy Mermaid w eksporcie .md i w panelu](tasks/T-17.md) `T-17` | Claude · przebudowa Systemu |  | [unit:u-cli](map.md#unit:u-cli), [unit:u-web](map.md#unit:u-web) |
| [Eksport do repozytorium pokazuje pliki i różnice przed zapisem](tasks/T-18.md) `T-18` | Claude · przebudowa Systemu |  | [Nie zmieniamy cudzych repozytoriów bez zgody](map.md#z-repo-zgoda), [unit:u-srv](map.md#unit:u-srv), [unit:u-web](map.md#unit:u-web) |
| [Czytanie założeń bez MCP: polecenie tenetmap rules](tasks/T-19.md) `T-19` | Claude · przebudowa Systemu |  | [Bez dostępu do mapy agent czyta lokalną kopię eksportu tylko do odczytu](map.md#z-export-odczyt), [unit:u-cli](map.md#unit:u-cli) |
| [Roadmapa i README po przejściu na Go](tasks/T-20.md) `T-20` | Claude · przebudowa Systemu |  | [React, jeden serwer Go, SQLite](map.md#z-stos), [Zmiana schematu wchodzi z migracją](map.md#z-migracje), [unit:u-srv](map.md#unit:u-srv) |
| [Stany założeń usług zgodne z kodem](tasks/T-21.md) `T-21` | Claude · przebudowa Systemu |  | [unit:u-srv](map.md#unit:u-srv), [unit:u-hdr](map.md#unit:u-hdr), [unit:u-cli](map.md#unit:u-cli), [unit:u-db](map.md#unit:u-db), [unit:u-web](map.md#unit:u-web) |
| [Przypisywanie funkcji produktu do elementów Systemu ze strony](tasks/T-25.md) `T-25` | Claude · przebudowa Systemu |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Kliknięcie Asystenta przełącza na starą mapę projektu](tasks/T-26.md) `T-26` | Claude · przebudowa Systemu |  | [unit:f-web-asst](map.md#unit:f-web-asst) |
| [Edycja założeń i funkcji produktu w Systemie](tasks/T-28.md) `T-28` | Claude · przebudowa Systemu |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Historia całego projektu w Systemie](tasks/T-29.md) `T-29` | Claude · przebudowa Systemu |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Projekty orders i crease-android-start: przenieść do Systemu albo usunąć](tasks/T-30.md) `T-30` | Claude · przebudowa Systemu |  | [unit:u-srv](map.md#unit:u-srv) |
| [Czytelne krawędzie zwiniętych grup i lepszy wgląd w relacje](tasks/t-krawedzie-zwinietych-grup.md) `t-krawedzie-zwinietych-grup` | Claude · review mapy | high | [Grupy jako ramki](map.md#mapa-grupy), [Diagram mapy](map.md#mapa-diagram), [unit:f-web-open](map.md#unit:f-web-open) |
| [Trzy prototypy innego widoku całego projektu](tasks/t-widoki-prototypy.md) `t-widoki-prototypy` | Claude · widoki |  | [Przegląd projektu](map.md#mapa-przeglad), [Powiązania kodu z mapą](map.md#gh-bindings), [unit:f-cli-scan](map.md#unit:f-cli-scan) |
| [Prototyp: przepływ procesu z kodem i danymi (crease)](tasks/t-widoki-przeplyw.md) `t-widoki-przeplyw` | Claude · widoki |  | [Przegląd projektu](map.md#mapa-przeglad) |
| [Przepływ: kółko myszy powiększa jak na mapie](tasks/t-przeplyw-kolko-zoom.md) `t-przeplyw-kolko-zoom` | Claude · widoki | medium | [Przegląd projektu](map.md#mapa-przeglad) |
| [Przepływ: wszystkie założenia crease przy krokach](tasks/t-przeplyw-zalozenia.md) `t-przeplyw-zalozenia` | Claude · widoki | medium | [Przegląd projektu](map.md#mapa-przeglad) |
| [Wiki projektu: spis i strony funkcjonalności (prototyp na crease)](tasks/t-widoki-wiki.md) `t-widoki-wiki` | Claude · widoki | medium | [Przegląd projektu](map.md#mapa-przeglad) |
| [Wiki: krótkie opisy przy krokach, karteczki z diagramu przy bloczkach](tasks/t-wiki-krotkie-opisy.md) `t-wiki-krotkie-opisy` | Claude · widoki | medium | [Przegląd projektu](map.md#mapa-przeglad) |
| [Plan: wiki projektu wbudowane w aplikację](tasks/t-wiki-plan-aplikacji.md) `t-wiki-plan-aplikacji` | Claude · widoki | medium | [Przegląd projektu](map.md#mapa-przeglad) |
| [Wiki: szczegóły kroku w panelu z prawej](tasks/t-wiki-szczegoly-panel.md) `t-wiki-szczegoly-panel` | Claude · widoki | medium | [Przegląd projektu](map.md#mapa-przeglad) |
| [Ocena Systemu i plan zgodności kod ↔ System](tasks/t-ocena-systemu-kod.md) `t-ocena-systemu-kod` | Claude · zgodność z kodem |  | [unit:f-web-wiki](map.md#unit:f-web-wiki), [unit:f-cli-scan](map.md#unit:f-cli-scan), [Powiązania kodu i PR są odłożone](map.md#z-kod-odlozony) |
| [Błąd: kotwica unit: omija zabezpieczenia zadań](tasks/t-blad-kotwica-unit.md) `t-blad-kotwica-unit` | Claude · zgodność z kodem |  | [unit:k-srv-http-claim-3](map.md#unit:k-srv-http-claim-3), [unit:k-srv-http-result-3](map.md#unit:k-srv-http-result-3), [unit:f-srv-http-rules](map.md#unit:f-srv-http-rules), [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft) |
| [Błąd: zapis całego modelu gubi kroki i listy](tasks/t-blad-zapis-modelu.md) `t-blad-zapis-modelu` | Claude · zgodność z kodem |  | [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft) |
| [Błąd: historia elementu pomija usunięte kroki](tasks/t-blad-historia-elementu.md) `t-blad-historia-elementu` | Claude · zgodność z kodem |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Błąd: krok pokazuje odnośnik funkcjonalności zamiast własnego](tasks/t-blad-odnosnik-kroku.md) `t-blad-odnosnik-kroku` | Claude · zgodność z kodem |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Błąd: opisy narzędzi MCP przeczą sobie w sprawie założeń Systemu](tasks/t-blad-opisy-narzedzi-system.md) `t-blad-opisy-narzedzi-system` | Claude · zgodność z kodem |  | [unit:f-srv-http-rules](map.md#unit:f-srv-http-rules) |
| [Przykładowe dane aplikacji w repo jako kontekst dla agentów](tasks/T-31.md) `T-31` | Claude · przebudowa Systemu |  | [unit:u-cli](map.md#unit:u-cli) |
| [Intuicyjne przejścia między diagramami Systemu](tasks/T-32.md) `T-32` | Claude · przebudowa Systemu |  | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [put_units przez MCP zawsze kończy się błędem 500](tasks/t-blad-put-units-500.md) `t-blad-put-units-500` | Claude · zgodność z kodem | high | [unit:t-srv-http](map.md#unit:t-srv-http), [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft) |
| [Górny pasek wystaje poza ekran telefonu](tasks/T-33.md) `T-33` | Claude · przebudowa Systemu |  | [unit:u-web](map.md#unit:u-web) |
| [Pasek nad diagramem Systemu nachodzi na siebie na telefonie](tasks/T-34.md) `T-34` | Claude · przebudowa Systemu |  | [unit:u-web](map.md#unit:u-web) |
| [Szkice Systemu w crease-android-start: błąd 500 (brakujący rodzic)](tasks/T-35.md) `T-35` | Claude · przebudowa Systemu |  | [unit:u-srv](map.md#unit:u-srv) |
| [Błąd: zmiana jednego elementu dopisuje do szkicu zmianę korzenia Systemu](tasks/t-blad-korzen-przy-zmianie-elementu.md) `t-blad-korzen-przy-zmianie-elementu` | Claude · zgodność z kodem | high | [unit:f-srv-http-draft](map.md#unit:f-srv-http-draft) |
| [Błąd: System zostaje na „Wczytywanie…” po „Porównaj z aktualną mapą”](tasks/t-blad-system-wczytywanie-po-porownaniu.md) `t-blad-system-wczytywanie-po-porownaniu` | Claude · zgodność z kodem | high | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Przerwane żądanie zapisuje się jako błąd serwera (transakcja już zamknięta)](tasks/T-36.md) `T-36` | Claude · zgodność z kodem |  | [unit:u-srv](map.md#unit:u-srv) |
| [Błąd: interfejs i opisy narzędzi proszą o plik i linię, a założenie mówi o ścieżce i symbolu](tasks/t-blad-odnosnik-plik-i-linia.md) `t-blad-odnosnik-plik-i-linia` | Claude · zgodność z kodem | medium | [unit:f-web-wiki](map.md#unit:f-web-wiki), [unit:f-srv-http-rules](map.md#unit:f-srv-http-rules), [System i kod są zgodne w obie strony](map.md#z-kod-zgodny) |
| [Niewygoda: podpis „Jeden wątek…” wychodzi poza ramkę procesu na stronie usługi](tasks/t-niewygoda-podpis-jednego-watku.md) `t-niewygoda-podpis-jednego-watku` | Claude · zgodność z kodem | low | [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Błąd: przyciski paska szkicu wychodzą poza ekran albo chowają się pod panelem](tasks/t-blad-pasek-szkicu-poza-ekranem.md) `t-blad-pasek-szkicu-poza-ekranem` | Claude · zgodność z kodem | medium | [unit:f-web-review](map.md#unit:f-web-review), [unit:f-web-wiki](map.md#unit:f-web-wiki) |
| [Błąd: adres bez project= pyta o projekt orders, którego już nie ma](tasks/t-blad-domyslny-projekt-orders.md) `t-blad-domyslny-projekt-orders` | Claude · zgodność z kodem | low | [unit:f-web-open](map.md#unit:f-web-open), [unit:f-srv-http-api](map.md#unit:f-srv-http-api) |
| [Menu Systemu w dwóch grupach: Architektura oraz Wiedza i zmiany](tasks/T-44.md) `T-44` | Claude · przebudowa Systemu |  | [unit:u-web](map.md#unit:u-web) |

## Deleted

Kept in the trash for 30 days and in project.json.

- `t-blad-plan-rozwoju` Błąd: „Plan rozwoju” nie da się otworzyć, deleted by Local reviewer on 2026-12-07 18:55
- `t-ramki-grup` Ramki grup z tytułem i jeden widok grup, deleted by Local reviewer on 2026-12-07 18:54
