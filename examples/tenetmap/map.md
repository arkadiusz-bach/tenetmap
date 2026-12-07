# Map of Tenetmap

Revision 18. Elements nest as on the map; arrows are listed at the element they start from. Assumptions are described in [assumptions.md](assumptions.md).

<a id="ag"></a>
## Agenci i MCP

`ag` · group

Jak agenci łączą się z mapą i jak właściciel z nimi pracuje.

<a id="ag-mcp"></a>
### Serwer MCP

`ag-mcp` · action · actors: Agent · tags: działa

Streamable HTTP pod /mcp w wersjach protokołu 2025-11-25 i 2026-07-28. Odczyt mapy i kontekstu elementu, zadania, pytania do właściciela i propozycje zmian. Token agenta nie pozwala zatwierdzić zmiany.

- → [Propozycja agenta](#zm-propozycja) (propose_map_change)
- → [get_rules i check_change](#zal-rules)
- → [Zadania przypięte do mapy](#pr-zadania) (create_task, claim_task)

- task [Zdecydować o zdarzeniach na żywo: odpytywanie czy SSE](tasks/T-11.md) (To do)

<a id="ag-panel"></a>
### Panel asystenta

`ag-panel` · action · actors: Właściciel, Agent · tags: działa

Prawy pasek boczny. Demo lokalne przygotowuje szkice. Z obrazem agents Claude albo Codex prowadzą rozmowę wyłącznie z narzędziami MCP Tenetmap. Panel pokazuje postęp i pozwala zatrzymać pracę.

- → [Propozycja agenta](#zm-propozycja) (szkic z rozmowy)

- task [Logowanie agentów przez CLI, bez czytania plików z tokenami](tasks/t-logowanie-wyslij-agenta.md) (Done)

<a id="ag-dostep"></a>
### Dostęp agentów

`ag-dostep` · action · actors: Właściciel · tags: działa

Strona logowania programów Claude i Codex w obrazie agents. Logowanie subskrypcją przez CLI (claude -p, codex exec), bez kluczy API w aplikacji. Panel asystenta prowadzi tu, gdy dostawca jest niedostępny, i wyjaśnia obraz agents, logowanie i polecenie.

- task [Logowanie agentów przez CLI, bez czytania plików z tokenami](tasks/t-logowanie-wyslij-agenta.md) (Done)

<a id="ag-connect"></a>
### tenetmap connect i doctor

`ag-connect` · action · actors: Właściciel · tags: działa

Jedno polecenie w repozytorium przygotowuje hooki i serwer MCP dla Claude Code i Codex. Najpierw pokazuje różnicę. doctor sprawdza serwer, hooki, MCP i token.

- → [Hooki sesji](#zal-hooki) (instaluje)

- task [Polecenia zadań w CLI tenetmap](tasks/t-cli-zadania.md) (To do)
- task [Sesja bez MCP nie może założyć zadania ani komentarza](tasks/t-blad-sesja-bez-mcp.md) (To do)
- task [Niewygoda: CLI tenetmap nie jest w PATH w WSL](tasks/T-13.md) (To do)
- task [Agenci sami zauważają, co na nich czeka](tasks/t-skrzynka-agenta.md) (Done)

<a id="ag-panel-duza"></a>
### Poprawka szkicu na dużej mapie

`ag-panel-duza` · action · actors: Agent · tags: planowane, Etap C

Dziś poprawka szkicu Claude albo Codex wysyła całą mapę w jednym żądaniu, z limitem 90 sekund i bez postępu. Ma przechodzić przez tę samą rozmowę, z wybranym zakresem i założeniami z check_change.

- task [Poprawka szkicu przez rozmowę z zakresem](tasks/t-c1-panel.md) (To do)

<a id="ag-codex"></a>
### Próba z Codex

`ag-codex` · action · actors: Agent · tags: planowane, Etap C

Claude Code 2.1.334 sprawdzony w wersji protokołu 2026-07-28. Próba z Codex jest jeszcze do zrobienia.

- task [Próba połączenia z Codex](tasks/t-c4-codex.md) (To do)

<a id="ag-semantyka"></a>
### Dopasowanie po znaczeniu

`ag-semantyka` · action · actors: Agent · tags: planowane, Etap C

check_change porównuje słowa i nie łączy synonimów. Opcjonalny lokalny model wektorowy, domyślnie wyłączony.

- task [Opcjonalne dopasowanie po znaczeniu](tasks/t-c5-semantyka.md) (To do)

<a id="zm"></a>
## Zmiany mapy

`zm` · group

Każda zmiana mapy jest szkicem, który ogląda i zatwierdza człowiek.

<a id="zm-edycja"></a>
### Ręczna edycja (szkic)

`zm-edycja` · action · actors: Właściciel · tags: działa

Ołówek włącza edycję. Jeden szkic obejmuje mapę główną i dowolną liczbę poddiagramów. Można cofnąć krok i wrócić z recenzji do pracy.

- → [Recenzja różnic](#zm-recenzja) (szkic)

<a id="zm-propozycja"></a>
### Propozycja agenta

`zm-propozycja` · action · actors: Agent · tags: działa

Agent wysyła zestaw operacji na grafie z uzasadnieniem i bazową rewizją (propose_map_change). Może przysłać poprawioną wersję.

- → [Recenzja różnic](#zm-recenzja) (szkic)

<a id="zm-recenzja"></a>
### Recenzja różnic

`zm-recenzja` · decision · actors: Właściciel · tags: działa

Różnice widać na mapie i na liście. Właściciel zatwierdza konkretną wersję, prosi o poprawki albo odrzuca szkic.

- → [Nowa rewizja mapy](#zm-rewizja) (Zatwierdź)
- → [Propozycja agenta](#zm-propozycja) (Poproś o poprawki)

<a id="zm-rewizja"></a>
### Nowa rewizja mapy

`zm-rewizja` · action · actors: Serwer · tags: działa

Serwer porównuje rewizje, waliduje całość i stosuje zatwierdzony zestaw w jednej transakcji.

- → [Historia projektu](#zm-historia)
- → [Hooki sesji](#zal-hooki) (zmienione założenia)
- → [Kopia zadań na GitHubie (usunięta)](#gh-kopia) (gałąź z mapą)

<a id="zm-historia"></a>
### Historia projektu

`zm-historia` · action · actors: Właściciel · tags: działa

Kto zaproponował zmianę mapy, co zmienił, kto przyjął i kiedy, z odnośnikiem do szkicu (proposal_id) i pełną różnicą. Obejmuje też zdarzenia zadań. Historia pojedynczego elementu to osobny krok etapu B.

<a id="zm-historia-elementu"></a>
### Historia elementu

`zm-historia-elementu` · action · actors: Właściciel · tags: planowane, Etap B

Zakładka Historia w inspektorze: kto, kiedy i w którym szkicu zmienił element, z wartościami przed zmianą i po niej.

- task [Zakładka Historia w inspektorze](tasks/t-b3-historia.md) (To do)

<a id="zal"></a>
## Założenia w pracy agentów

`zal` · group

Mechanizmy, dzięki którym agenci trzymają się założeń z mapy.

<a id="zal-zbiory"></a>
### Zbiory założeń na mapie

`zal-zbiory` · action · actors: Właściciel · tags: działa

Założenie jest węzłem mapy: samodzielnym, w zbiorze albo powiązanym ze zbiorem relacją Założenie.

- → [get_rules i check_change](#zal-rules)

<a id="zal-status"></a>
### Status i historia decyzji

`zal-status` · action · actors: Właściciel · tags: działa

Obowiązuje, Propozycja albo Nieaktualne, z następcą, uzasadnieniem i datą. Agentów wiążą tylko obowiązujące.

<a id="zal-rules"></a>
### get_rules i check_change

`zal-rules` · action · actors: Agent · tags: działa

Agent czyta wiążące założenia i przed zmianą sprawdza, których założeń ona dotyczy.

- → [Hooki sesji](#zal-hooki)

<a id="zal-hooki"></a>
### Hooki sesji

`zal-hooki` · action · actors: Agent · tags: działa

Claude Code i Codex dostają spis założeń na starcie sesji, a ich zmiany i pasujące założenia przy każdym poleceniu.

- task [Skrzynka @wzmianek dla agentów](tasks/t-wzmianki-agentow.md) (Done)
- task [Agenci sami zauważają, co na nich czeka](tasks/t-skrzynka-agenta.md) (Done)

<a id="zal-potwierdzenie"></a>
### Potwierdzenie zmiany założeń

`zal-potwierdzenie` · action · actors: Właściciel · tags: działa

Recenzja wyróżnia zmienione założenia, a zatwierdzenie wymaga osobnego potwierdzenia.

- → [Recenzja różnic](#zm-recenzja) (wymagane przy założeniach)

<a id="zal-dryf"></a>
### Blokada wyniku po zmianie założeń

`zal-dryf` · action · actors: Agent · tags: działa

Agent nie zgłosi wyniku zadania, dopóki nie przeczyta założeń zmienionych w trakcie jego pracy.

- → [Odbiór wyniku](#pr-odbior) (tylko na aktualnych założeniach)

<a id="zal-jeden-model"></a>
### Jeden model założeń

`zal-jeden-model` · action · actors: Serwer · tags: planowane, Etap B

Listy assumptions przy krokach i zbiory założeń to dziś dwa osobne modele. Założenia kroków nie trafiają do spisu na starcie sesji. Zbiór ma dostać własny rodzaj zamiast rozpoznawania po nazwie.

- task [Jeden model założeń](tasks/t-b1-jeden-model.md) (To do)
- task [Rozłożyć założenia wiki na trzy poziomy: projekt, usługa, krok](tasks/T-6.md) (To do)

<a id="zal-adr"></a>
### Warianty i skutki decyzji

`zal-adr` · action · actors: Właściciel · tags: planowane, Etap B

Pola Rozważane warianty i Skutki obok uzasadnienia, daty i następcy. Wpis odpowiada rekordowi ADR.

- task [Warianty i skutki przy założeniu](tasks/t-b2-adr.md) (To do)

<a id="zal-pasek"></a>
### Zmiana założeń widoczna dla ludzi

`zal-pasek` · action · actors: Właściciel · tags: planowane, Etap B

Po zatwierdzeniu zmiany założeń pasek nad mapą mówi, co się zmieniło w rewizji N, i prowadzi do różnicy. Dziś takie ostrzeżenie dostają tylko agenci.

- task [Pasek zmian założeń nad mapą](tasks/t-b4-pasek.md) (To do)

<a id="pr"></a>
## Zadania i praca zespołu

`pr` · group

Praca ludzi i agentów przypięta do elementów mapy.

<a id="pr-zadania"></a>
### Zadania przypięte do mapy

`pr-zadania` · action · actors: Agent, Właściciel · tags: działa

Każde zadanie wskazuje co najmniej jeden węzeł albo strzałkę. Podjęcie zadania jest atomowe.

- → [Dziennik pracy i komentarze](#pr-dziennik) (praca)
- → [Znaczniki i filtry pracy](#mapa-znaczniki) (stan pracy)
- → [Kopia zadań na GitHubie (usunięta)](#gh-kopia) (issue)

- task [Sesja bez MCP nie może założyć zadania ani komentarza](tasks/t-blad-sesja-bez-mcp.md) (To do)
- task [Przypinanie zadań do elementów wiki po stałym adresie](tasks/T-7.md) (To do)
- task [Niewygoda: właściciel nie zamknie zadania, które zrobiono poza MCP](tasks/T-15.md) (To do)
- task [Agent proponuje opis i kryterium cudzego zadania](tasks/t-agent-pola-zadan.md) (Done)

<a id="pr-tablica"></a>
### Tablica zadań

`pr-tablica` · action · actors: Właściciel · tags: działa

Kolumny Do zrobienia, W toku, Do przeglądu, Zrobione i Zablokowane. Do zrobienia to kolejka (rank), z której agenci biorą pracę pierwsze zadanie od góry. Przeciąganie natywne, menu karty dla klawiatury; Do przeglądu → Zrobione przyjmuje wynik, powrót do W toku prosi o poprawki. Priorytety, etykiety, rzędy wg wykonawcy, priorytetu albo obszaru mapy, filtry (w tym Po terminie, Ten tydzień), widok listy ze zmianami zbiorczymi, terminy, limity WIP na kolumnę i wykonawcę (claim_task odmawia ponad limit), zapisane widoki, szybkie dodawanie #etykieta @osoba !priorytet, kosz na 30 dni z Cofnij. Commity: 8c71185, c10efce, a498fb5, dee8c09. Pliki: src/TaskBoard.jsx, src/taskBoard.mjs.

- task [Widok kalendarza i osi czasu zadań](tasks/t-tablica-kalendarz.md) (To do)
- task [Własne kolumny tablicy](tasks/t-tablica-kolumny.md) (To do)
- task [Opisać ostatnie rundy tablicy w README i decyzjach](tasks/t-tablica-docs.md) (To do)
- task [@wzmianka i szybkie dodawanie po krótkiej nazwie](tasks/t-tablica-wzmianka-nazwa.md) (To do)
- task [Ostrzeżenia o jakości zadań na tablicy](tasks/t-jakosc-zadan.md) (To do)
- task [Niewygoda: właściciel nie zamknie zadania, które zrobiono poza MCP](tasks/T-15.md) (To do)
- task [Tablica zadań jak w Jirze](tasks/t-tablica-jira.md) (Done)

<a id="pr-zespol"></a>
### Praca zespołu

`pr-zespol` · action · actors: Właściciel · tags: działa

Ludzie i połączenia agentów oraz ich zadania. Każdy agent ma własny token (pokazany raz, zapisany jako skrót), opcjonalnie ograniczony do jednego projektu, z opiekunem i środowiskiem; token można wyłączyć bez utraty historii. Token nie pozwala zatwierdzić szkicu ani przyjąć wyniku.

<a id="pr-zaleznosci"></a>
### Zależności zadań

`pr-zaleznosci` · action · actors: Właściciel · tags: działa

Graf zadań: pole depends wskazuje zadania wymagane wcześniej; dopóki któreś z nich nie jest Zrobione, graf pokazuje zadanie jako czekające na nie (src/taskGraph.mjs). W kopii na GitHubie zależności to „blocked by”.

<a id="pr-dziennik"></a>
### Dziennik pracy i komentarze

`pr-dziennik` · action · actors: Agent, Właściciel · tags: działa

Zmiany stanu zapisują się same (task_claimed, task_edited z before_after, task_restored, task_checked). Agent dopisuje postęp, ustalenia, decyzje i podsumowania przez comment_task, z czasem pracy. Komentarze mają ID, odpowiedzi (reply_to), poprawki autora i @wzmianki; agent widzi swoje wzmianki w list_mentions i oznacza je ack_mention (open, seen, answered, done), a hooki sesji podają otwarte wzmianki. Komentarze z kopii na GitHubie wracają do dziennika i edytuje się je tylko tam. Commity: a498fb5, 388d4c9.

- → [Odbiór wyniku](#pr-odbior) (record_result)

- task [Powiązanie commitów z zadaniami](tasks/t-commity-zadania.md) (To do)
- task [team.add_comment zwraca całe zadanie zamiast wpisu komentarza](tasks/t-blad-add-comment-zwraca-zadanie.md) (To do)
- task [Agent poprawia i wycofuje własny komentarz przez MCP](tasks/t-agent-edycja-komentarza.md) (To do)
- task [Kopia na GitHubie: nowości tablicy zadań](tasks/t-gh-tablica.md) (Done)
- task [Skrzynka @wzmianek dla agentów](tasks/t-wzmianki-agentow.md) (Done)

<a id="pr-odbior"></a>
### Odbiór wyniku

`pr-odbior` · decision · actors: Właściciel · tags: działa

Agent zgłasza wynik do recenzji. Człowiek wybiera Przyjmij wynik albo Poproś o poprawki.

- → [Dziennik pracy i komentarze](#pr-dziennik) (Poproś o poprawki)

- task [Wynik zadania przypisanego do nieistniejącego uczestnika](tasks/t-wynik-osierocone-zadanie.md) (To do)
- task [Dzwonek: co czeka na właściciela](tasks/t-czeka-na-wlasciciela.md) (Done)
- task [Agenci sami zauważają, co na nich czeka](tasks/t-skrzynka-agenta.md) (Done)

<a id="pr-pytania"></a>
### Pytania do właściciela

`pr-pytania` · action · actors: Agent, Właściciel · tags: działa

Gdy mapa nie rozstrzyga decyzji, agent pyta przy elemencie mapy albo zadaniu.

- → [Zbiory założeń na mapie](#zal-zbiory) (odpowiedź jako założenie)

- task [Dzwonek: co czeka na właściciela](tasks/t-czeka-na-wlasciciela.md) (Done)

<a id="pr-uczestnicy"></a>
### Uczestnicy i tokeny

`pr-uczestnicy` · action · actors: Właściciel · tags: działa

Ludzie i połączenia agentów z osobnymi tokenami, które można wyłączyć.

<a id="mapa"></a>
## Mapa i diagram

`mapa` · group

Widok, w którym człowiek czyta projekt.

<a id="mapa-diagram"></a>
### Diagram mapy

`mapa-diagram` · action · actors: Właściciel · tags: działa

React Flow: karty, strzałki z osobnymi wejściami i wyjściami, trasy omijające karty, animacja kierunku. Mapa startuje dopasowana do całego poziomu, z dala od kontrolek w rogach, i z daleka pokazuje mniej szczegółów. Każda karta pokazuje postęp swoich zadań (zrobione/wszystkie z paskiem: zrobione, w toku, zablokowane, do zrobienia). Commit d30d614.

- task [Zwinięte grupy przy średnim powiększeniu tak duże jak rozwinięte](tasks/t-rozmiar-zwinietych-grup.md) (To do)
- task [Zdecydować o zdarzeniach na żywo: odpytywanie czy SSE](tasks/T-11.md) (To do)
- task [Review widoku mapy i propozycje ulepszeń](tasks/t-review-mapy.md) (Done)
- task [Eksport projektu do repo: Markdown, plik danych i przycisk Eksport](tasks/t-eksport-docs.md) (Done)
- task [Niewygoda: zwijany prawy panel i przesuwane duże diagramy w aplikacji](tasks/T-14.md) (Done)
- task [Czytelne krawędzie zwiniętych grup i lepszy wgląd w relacje](tasks/t-krawedzie-zwinietych-grup.md) (Done)

<a id="mapa-drzewo"></a>
### Drzewo w menu

`mapa-drzewo` · action · actors: Właściciel · tags: działa

Hierarchia grup, poddiagramów i kart pod pozycją Mapa projektu, z licznikami zadań.

- task [Review widoku mapy i propozycje ulepszeń](tasks/t-review-mapy.md) (Done)
- task [Drzewo w menu bez listy zadań, licznik prowadzi do elementu](tasks/t-drzewo-bez-zadan.md) (Done)

<a id="mapa-poddiagramy"></a>
### Poddiagramy i zakładki

`mapa-poddiagramy` · action · actors: Właściciel · tags: działa

Każdy węzeł może mieć poddiagram. Otwiera się w zakładce z własną kamerą, zaznaczeniem i stanem grup.

<a id="mapa-grupy"></a>
### Grupy jako ramki

`mapa-grupy` · action · actors: Właściciel · tags: działa

Jeden widok grup (decyzja właściciela, 11af2eb): otwarta grupa to prostokątna ramka wokół wszystkiego w środku, z tytułem na górnej krawędzi, postępem zadań, znacznikami pracy i strzałką zwijania; zwinięta grupa to karta z sumą zadań i znaczników. Przyciski Zwiń wszystko / Rozwiń wszystko obok zoomu dopasowują kamerę. Drzewko na karcie, obrys na żądanie i przełącznik widoków zostały usunięte; stare linki otwierają mapę normalnie. Commity: d30d614, 11af2eb.

- task [Zwinięte grupy przy średnim powiększeniu tak duże jak rozwinięte](tasks/t-rozmiar-zwinietych-grup.md) (To do)
- task [Review widoku mapy i propozycje ulepszeń](tasks/t-review-mapy.md) (Done)
- task [Czytelne krawędzie zwiniętych grup i lepszy wgląd w relacje](tasks/t-krawedzie-zwinietych-grup.md) (Done)

<a id="mapa-inspektor"></a>
### Inspektor elementu

`mapa-inspektor` · action · actors: Właściciel · tags: działa

Zakładki Szczegóły i Zadania dla węzła i strzałki. Z boku albo u dołu.

- task [Zakładka Historia w inspektorze](tasks/t-b3-historia.md) (To do)
- task [Review widoku mapy i propozycje ulepszeń](tasks/t-review-mapy.md) (Done)

<a id="mapa-szukanie"></a>
### Wyszukiwanie, etykiety, linki

`mapa-szukanie` · action · actors: Właściciel · tags: działa

Wyszukiwanie po nazwach, opisach i założeniach, filtr etykiet i aktorów, link do elementu.

<a id="mapa-znaczniki"></a>
### Znaczniki i filtry pracy

`mapa-znaczniki` · action · actors: Właściciel · tags: działa

Karty i nagłówki zwiniętych grup pokazują zadania w toku, wyniki do odbioru, blokady, pytania i szkice. Filtry Czeka na mnie, Moja praca, Agenci.

<a id="mapa-sekwencje"></a>
### Diagram sekwencji

`mapa-sekwencje` · action · actors: Właściciel · tags: działa

Uczestnicy i komunikaty zapisane w węźle albo w osobnym diagramie.

<a id="mapa-typy"></a>
### Własne typy węzłów

`mapa-typy` · action · actors: Właściciel · tags: planowane, Etap B

Projekt definiuje typy z ikoną i kolorem. Legenda i formularz korzystają z tej listy, a MCP ją udostępnia.

- task [Własne typy węzłów](tasks/t-b6-typy.md) (To do)

<a id="mapa-przeglad"></a>
### Przegląd projektu

`mapa-przeglad` · action · actors: Właściciel · tags: planowane, Etap B

Widok obszarów mapy z liczbą zadań według stanu, otwartych pytań i szkiców oraz z ostatnio zmienionymi założeniami.

- task [Wiki: czytelna strona po oddaleniu](tasks/t-wiki-widok-z-daleka.md) (In progress)
- task [Wiki od usług do kroków: jedna spójna wersja prototypu](tasks/t-wiki-od-uslug-do-krokow.md) (In progress)
- task [Przegląd projektu](tasks/t-b5-przeglad.md) (To do)
- task [Sekwencje kroków wiki odczytane z kodu Go](tasks/T-4.md) (To do)
- task [Porównać 5 wymian prototypu ze scenariuszami w laboratorium](tasks/T-5.md) (To do)
- task [Rozłożyć założenia wiki na trzy poziomy: projekt, usługa, krok](tasks/T-6.md) (To do)
- task [Przypinanie zadań do elementów wiki po stałym adresie](tasks/T-7.md) (To do)
- task [Okno „Krok po kroku” jako przypinany panel React](tasks/T-9.md) (To do)
- task [Przenieść prototyp wiki według usług do laboratorium](tasks/T-1.md) (Done)
- task [Zweryfikować podział wiki na usługi z kodem](tasks/T-2.md) (Done)
- task [Zweryfikować tory serwera i punkty styku](tasks/T-3.md) (Done)
- task [Niewygoda: zwijany prawy panel i przesuwane duże diagramy w aplikacji](tasks/T-14.md) (Done)
- task [Trzy prototypy innego widoku całego projektu](tasks/t-widoki-prototypy.md) (Done)
- task [Prototyp: przepływ procesu z kodem i danymi (crease)](tasks/t-widoki-przeplyw.md) (Done)
- task [Przepływ: kółko myszy powiększa jak na mapie](tasks/t-przeplyw-kolko-zoom.md) (Done)
- task [Przepływ: wszystkie założenia crease przy krokach](tasks/t-przeplyw-zalozenia.md) (Done)
- task [Wiki projektu: spis i strony funkcjonalności (prototyp na crease)](tasks/t-widoki-wiki.md) (Done)
- task [Wiki: krótkie opisy przy krokach, karteczki z diagramu przy bloczkach](tasks/t-wiki-krotkie-opisy.md) (Done)
- task [Plan: wiki projektu wbudowane w aplikację](tasks/t-wiki-plan-aplikacji.md) (Done)
- task [Wiki: szczegóły kroku w panelu z prawej](tasks/t-wiki-szczegoly-panel.md) (Done)

<a id="gh"></a>
## Kod i GitHub

`gh` · group

Powiązanie mapy i zadań z kodem przez pull requesty, commity, wyniki CI i recenzje. Odłożone, termin wybiera właściciel. Aplikacja nie zapisuje niczego na GitHubie; repozytoria projektu są na liście w Ustawieniach projektu.

<a id="gh-kopia"></a>
### Kopia zadań na GitHubie (usunięta)

`gh-kopia` · action · actors: Serwer · tags: działa

Usunięte 5.12.2026 decyzją właściciela (commit 9416d7c, docs/decisions.md). Wcześniej każde zadanie miało issue, dziennik szedł do komentarzy, a mapa do osobnej gałęzi. Issues były drugim miejscem zmiany tej samej pracy, a pilnowanie zgodności kosztowało więcej, niż dawała kopia. Aplikacja niczego nie zapisuje na GitHubie; schemat 4 usuwa tabele lustra i nadpisuje token. Zostaje lista repozytoriów w Ustawieniach projektu. W zamian etap D: powiązanie zadania z PR, commitami, CI i recenzjami. Węzeł zostaje jako ślad decyzji; można go usunąć razem z zadaniami t-gh-repo i t-gh-tablica.

- task [Podać repozytorium i token dla kopii na GitHubie](tasks/t-gh-repo.md) (To do)
- task [Kopia na GitHubie: nowości tablicy zadań](tasks/t-gh-tablica.md) (Done)

<a id="gh-bindings"></a>
### Powiązania kodu z mapą

`gh-bindings` · action · actors: Serwer · tags: planowane, Etap D

Plik .tenetmap/bindings.yml przypisuje wzorce ścieżek do ID elementów i założeń.

- → [Analiza wpływu zmian](#gh-impact)

- task [Powiązania kodu z mapą](tasks/t-d1-bindings.md) (To do)
- task [Powiązanie commitów z zadaniami](tasks/t-commity-zadania.md) (To do)
- task [Sekwencje kroków wiki odczytane z kodu Go](tasks/T-4.md) (To do)
- task [Trzy prototypy innego widoku całego projektu](tasks/t-widoki-prototypy.md) (Done)

<a id="gh-impact"></a>
### Analiza wpływu zmian

`gh-impact` · action · actors: Agent, Właściciel · tags: planowane, Etap D

tenetmap impact --base main wskazuje elementy i założenia dotknięte przez diff. To samo przez MCP i filtr Wpływ tej zmiany.

- → [Kontrola w CI](#gh-ci)

- task [tenetmap impact i get_change_impact](tasks/t-d2-impact.md) (To do)

<a id="gh-pr"></a>
### PR i recenzje przy elemencie

`gh-pr` · action · actors: Właściciel · tags: planowane, Etap D

GitHub App, link_pull_request oraz stan PR, recenzje i scalenie w zakładce Kod i PR.

- → [Inspektor elementu](#mapa-inspektor) (zakładka Kod i PR)

- task [PR i recenzje kodu z GitHuba przy zadaniu](tasks/t-d3-pr.md) (Done)

<a id="gh-ci"></a>
### Kontrola w CI

`gh-ci` · action · actors: Serwer · tags: planowane, Etap D

Akcja GitHub dopisuje do PR komentarz z założeniami, których dotyczy zmiana.

- task [Komentarz z założeniami w PR](tasks/t-d4-ci.md) (To do)

<a id="gh-adaptery"></a>
### Adaptery innych platform

`gh-adaptery` · action · actors: Serwer · tags: planowane, Etap D

Wspólny interfejs dla GitLab, Jira i Azure DevOps.

<a id="wy"></a>
## Wydanie i utrzymanie

`wy` · group

To, czego potrzeba, żeby nowa osoba uruchomiła Tenetmap bez pomocy autora.

<a id="wy-docker"></a>
### Docker Compose

`wy-docker` · action · actors: Serwer · tags: działa

Cała aplikacja z serwerem MCP działa w Dockerze. Opcjonalny obraz agents zawiera Codex CLI i Claude Code.

- task [Przepisać backend i CLI z Pythona na Go](tasks/t-backend-go.md) (In progress)
- task [Niewygoda: serwer był zatrzymany 17 h i agent nie mógł czytać zadań](tasks/T-12.md) (To do)

<a id="wy-baza"></a>
### SQLite i migracje

`wy-baza` · action · actors: Serwer · tags: działa

Numerowane migracje schematu, sprawdzane na zrzutach starszych baz.

<a id="wy-transfer"></a>
### Eksport i import projektu

`wy-transfer` · action · actors: Właściciel · tags: działa

Projekt w jednym pliku JSON, bez tokenów. Import nigdy nie zastępuje istniejącego projektu.

- task [Wynik zadania przypisanego do nieistniejącego uczestnika](tasks/t-wynik-osierocone-zadanie.md) (To do)
- task [tenetmap export --md przy starszym serwerze daje samo „Resource not found”](tasks/t-blad-export-stary-serwer.md) (To do)
- task [Eksport wiki do Markdown z diagramami Mermaid](tasks/T-8.md) (To do)
- task [Eksport projektu do repo: Markdown, plik danych i przycisk Eksport](tasks/t-eksport-docs.md) (Done)

<a id="wy-ci"></a>
### CI w GitHub Actions

`wy-ci` · action · actors: Serwer · tags: działa

GitHub Actions (.github/workflows/ci.yml) tylko dla main i pull requestów (58f067d): testy Python i JS, budowa frontendu i obrazu, na świeżym kontenerze scenariusz MCP z scripts/mcp_client.py w obu wersjach protokołu, eksport i import oraz zatwierdzenie szkicu agenta w przeglądarce (tests/e2e_scenario.py). Dependabot raz w miesiącu, zgrupowane aktualizacje JS, obrazów i akcji.

- task [Przepisać backend i CLI z Pythona na Go](tasks/t-backend-go.md) (In progress)

<a id="wy-i18n"></a>
### Angielski i polski

`wy-i18n` · action · actors: Serwer · tags: działa

Kod po angielsku, polskie tłumaczenie w locales/pl.json, dokumentacja po angielsku z polską wersją.

<a id="wy-bezp"></a>
### Model bezpieczeństwa

`wy-bezp` · action · actors: Właściciel · tags: działa

Pętla zwrotna, nagłówki Host i Origin, tokeny MCP jako skróty, decyzje tylko dla człowieka.

<a id="wy-wydania"></a>
### Wydania i obraz w GHCR

`wy-wydania` · action · actors: Serwer · tags: planowane, Etap E

Obraz dla amd64 i arm64, wersje według semver, CHANGELOG.md, narzędzia przez pipx.

- task [Wydania i obraz w GHCR](tasks/t-e1-wydania.md) (To do)

<a id="wy-docs"></a>
### Dokumentacja dla nowych osób

`wy-docs` · action · actors: Właściciel · tags: planowane, Etap E

Architektura, model danych, kontrakt MCP, CONTRIBUTING.md, CODE_OF_CONDUCT.md, szablony zgłoszeń.

- task [Dokumentacja dla nowych osób](tasks/t-e2-docs.md) (To do)
- task [Roadmapa: serwer w Go, decyzja o internal/py](tasks/T-10.md) (To do)

<a id="wy-demo"></a>
### Demo z założeniami i szkicem

`wy-demo` · action · actors: Właściciel · tags: planowane, Etap E

Demo dostanie wiążące założenia, uczestników i oczekujący szkic.

- task [Demo z założeniami, uczestnikami i szkicem](tasks/t-e3-demo.md) (To do)

<a id="wy-postgres"></a>
### Migracja do PostgreSQL

`wy-postgres` · action · actors: Serwer · tags: planowane

Docelowa baza w osobnym kontenerze. Termin pozostaje otwarty.

- task [Migracja z SQLite do PostgreSQL](tasks/t-postgres.md) (To do)

<a id="plan"></a>
## Plan rozwoju

`plan` · diagram (flow) · tags: plan

Etapy z docs/roadmap.md w kolejności prac. Zadania etapów są przypięte do ich kroków i do funkcji na mapie głównej.

<a id="plan-a"></a>
### Etap A · Praca widoczna na mapie

`plan-a` · start

Gotowe. Uczestnicy z tokenami, zadania przez MCP przypięte do mapy, odbiór wyniku przez człowieka, postęp na mapie, filtry pracy, zależności i pytania do właściciela.

- → [Etap C · Agenci w codziennej pracy](#plan-c)

<a id="plan-c"></a>
### Etap C · Agenci w codziennej pracy

`plan-c` · action

Podłączenie repozytorium i protokół MCP są gotowe. Zostały panel na dużej mapie i próba z Codex.

- → [Etap E · Przygotowanie wydania](#plan-e)

- task [Poprawka szkicu przez rozmowę z zakresem](tasks/t-c1-panel.md) (To do)
- task [Próba połączenia z Codex](tasks/t-c4-codex.md) (To do)
- task [Opcjonalne dopasowanie po znaczeniu](tasks/t-c5-semantyka.md) (To do)

<a id="plan-e"></a>
### Etap E · Przygotowanie wydania

`plan-e` · action

Licencja, język, migracje, CI i bezpieczeństwo są gotowe. Zostały wydania, dokumentacja dla nowych osób i demo.

- → [Wydanie 0.1.0](#plan-010)

- task [Wydania i obraz w GHCR](tasks/t-e1-wydania.md) (To do)
- task [Dokumentacja dla nowych osób](tasks/t-e2-docs.md) (To do)
- task [Demo z założeniami, uczestnikami i szkicem](tasks/t-e3-demo.md) (To do)

<a id="plan-010"></a>
### Wydanie 0.1.0

`plan-010` · end

To, co działa dziś, oraz etapy A, C i E. Działa lokalnie dla jednej osoby.

- → [Etap B · Jeden model założeń i decyzji](#plan-b) (wydanie 0.2)

- task [Wydać 0.1.0](tasks/t-wydanie-010.md) (To do)

<a id="plan-b"></a>
### Etap B · Jeden model założeń i decyzji

`plan-b` · action

Jeden model założeń, pełny zapis decyzji, historia elementu, zmiana założeń widoczna dla ludzi, przegląd projektu, własne typy węzłów. Może wejść do wydania 0.2.

- → [Etap D · Kod i GitHub](#plan-d) (po decyzji właściciela)

- task [Jeden model założeń](tasks/t-b1-jeden-model.md) (To do)
- task [Warianty i skutki przy założeniu](tasks/t-b2-adr.md) (To do)
- task [Zakładka Historia w inspektorze](tasks/t-b3-historia.md) (To do)
- task [Pasek zmian założeń nad mapą](tasks/t-b4-pasek.md) (To do)
- task [Przegląd projektu](tasks/t-b5-przeglad.md) (To do)
- task [Własne typy węzłów](tasks/t-b6-typy.md) (To do)

<a id="plan-d"></a>
### Etap D · Kod i GitHub

`plan-d` · action

Odłożone, termin wybiera właściciel. Kopia zadań w GitHub Issues została usunięta (9416d7c): zadania żyją tylko w aplikacji, a GitHub łączy się przez pull requesty, commity, CI i recenzje.

- task [Powiązania kodu z mapą](tasks/t-d1-bindings.md) (To do)
- task [tenetmap impact i get_change_impact](tasks/t-d2-impact.md) (To do)
- task [Komentarz z założeniami w PR](tasks/t-d4-ci.md) (To do)
- task [PR i recenzje kodu z GitHuba przy zadaniu](tasks/t-d3-pr.md) (Done)

<a id="zalozenia"></a>
## Założenia projektu

`zalozenia` · group

Wiążące decyzje dotyczące Tenetmap, przeniesione z docs/decisions.md. Agenci dostają je przez get_rules i hooki.

<a id="zg-produkt"></a>
### Produkt

`zg-produkt` · group

Do czego służy Tenetmap i czego nie robi.

    - assumption [Mapa jest źródłem prawdy dla założeń](assumptions.md#z-zrodlo-prawdy) `z-zrodlo-prawdy`
    - assumption [Jedna główna mapa projektu](assumptions.md#z-jedna-mapa) `z-jedna-mapa`
    - assumption [Narzędzie ogólnego zastosowania](assumptions.md#z-ogolne) `z-ogolne`
    - assumption [Samodzielny projekt open source](assumptions.md#z-open-source) `z-open-source`
    - assumption [Powiązania kodu i PR są odłożone](assumptions.md#z-kod-odlozony) `z-kod-odlozony` (superseded)
    - assumption [System i kod są zgodne w obie strony](assumptions.md#z-kod-zgodny) `z-kod-zgodny`

<a id="zg-mapa"></a>
### Mapa i interfejs

`zg-mapa` · group

Jak człowiek czyta i edytuje mapę.

    - assumption [Diagram zajmuje prawie całe okno](assumptions.md#z-diagram-okno) `z-diagram-okno`
    - assumption [Mapa otwiera się w trybie przeglądania](assumptions.md#z-przegladanie) `z-przegladanie`
    - assumption [Każdy węzeł może mieć poddiagram](assumptions.md#z-poddiagram) `z-poddiagram`
    - assumption [Uczestnik procesu to etykieta aktora](assumptions.md#z-aktor) `z-aktor`
    - assumption [Czytanie szczegółów nie rusza kamery](assumptions.md#z-kamera) `z-kamera`
    - assumption [Widoki budujemy sami](assumptions.md#z-wlasne-widoki) `z-wlasne-widoki`
    - assumption [Projekt definiuje własne typy węzłów](assumptions.md#z-wlasne-typy) `z-wlasne-typy` (proposed)

<a id="zg-zmiany"></a>
### Zmiany i recenzja

`zg-zmiany` · group

Jak zmiany mapy i założeń przechodzą przez recenzję człowieka.

    - assumption [Mapę zmienia tylko zatwierdzenie człowieka](assumptions.md#z-czlowiek-zatwierdza) `z-czlowiek-zatwierdza`
    - assumption [Jeden szkic obejmuje mapę i poddiagramy](assumptions.md#z-jeden-szkic) `z-jeden-szkic`
    - assumption [Zmiana założenia nie przechodzi niezauważona](assumptions.md#z-zmiana-zalozen) `z-zmiana-zalozen`
    - assumption [Założenie ma status](assumptions.md#z-status) `z-status`
    - assumption [Odpowiedź wiąże dopiero jako założenie](assumptions.md#z-odpowiedz) `z-odpowiedz`

<a id="zg-zadania"></a>
### Zadania

`zg-zadania` · group

Jak zadania łączą się z mapą i kto je zamyka.

    - assumption [Każde zadanie jest przypięte do mapy](assumptions.md#z-przypiete) `z-przypiete`
    - assumption [Zadanie w toku ma jednego wykonawcę](assumptions.md#z-jeden-wykonawca) `z-jeden-wykonawca`
    - assumption [Wynik zadania odbiera człowiek](assumptions.md#z-odbior) `z-odbior`
    - assumption [Praca nad zadaniem zostawia historię](assumptions.md#z-dziennik) `z-dziennik`
    - assumption [Zadania całego projektu pokazuje tablica](assumptions.md#z-tablica) `z-tablica`
    - assumption [Zadania jako rozwijana lista pod drzewem](assumptions.md#z-lista-zadan) `z-lista-zadan` (superseded)

<a id="zg-agenci"></a>
### Agenci

`zg-agenci` · group

Jak agenci łączą się z Tenetmap i co im wolno.

    - assumption [Agenci pracują przez MCP](assumptions.md#z-mcp) `z-mcp`
    - assumption [Każdy agent ma własny token](assumptions.md#z-token) `z-token`
    - assumption [Agent dostaje założenia na starcie sesji](assumptions.md#z-na-starcie) `z-na-starcie`
    - assumption [Nie zmieniamy cudzych repozytoriów bez zgody](assumptions.md#z-repo-zgoda) `z-repo-zgoda`
    - assumption [Agenci przychodzą do mapy, mapa nie idzie do nich](assumptions.md#z-agenci-przychodza) `z-agenci-przychodza`
    - assumption [Bez dostępu do mapy agent czyta lokalną kopię eksportu tylko do odczytu](assumptions.md#z-export-odczyt) `z-export-odczyt`

<a id="zg-technika"></a>
### Technika

`zg-technika` · group

Stos, uruchomienie, dane i język.

    - assumption [React, jeden serwer Go, SQLite](assumptions.md#z-stos) `z-stos`
    - assumption [Diagram rysuje React Flow](assumptions.md#z-react-flow) `z-react-flow`
    - assumption [Całość działa w kontenerach z Linuksem](assumptions.md#z-docker) `z-docker`
    - assumption [Interfejs działa tylko lokalnie](assumptions.md#z-lokalnie) `z-lokalnie`
    - assumption [Zmiana schematu wchodzi z migracją](assumptions.md#z-migracje) `z-migracje`
    - assumption [Kod i dokumentacja po angielsku](assumptions.md#z-jezyk) `z-jezyk`
    - assumption [GitHub jest kopią, nie źródłem prawdy](assumptions.md#z-github-kopia) `z-github-kopia` (superseded)
    - assumption [Docelową bazą jest PostgreSQL](assumptions.md#z-postgres) `z-postgres`
    - assumption [Zadania żyją tylko w aplikacji, GitHub przez PR](assumptions.md#z-github-pr) `z-github-pr`

<a id="system"></a>
## System

`system` · group

<a id="u-srv"></a>
### Serwer tenetmap

`u-srv` · service

Assumptions of this element:
- Go, net/http, SQLite; kontener serwera ma tylko wolumen z danymi.
- MCP przez Streamable HTTP pod /mcp; token agenta nie pozwala zatwierdzić zmiany.
- Serwer niczego nie uruchamia sam na repozytorium; nie widzi repozytorium.
- Serwer jest w Go (go.mod, Go 1.26). docs/roadmap.md:110 nadal mówi o Pythonie, a internal/py/py.go to pozostałość przeniesienia; roadmapę trzeba poprawić.
- Aplikacja nie dostaje zdarzeń na żywo: odpytuje serwer co 3–30 s (setInterval). Brak SSE i WebSocket.

- → [SQLite](#u-db) (SQL): dokument mapy, szkice, zadania, historia, indeks
- → [GitHub](#u-gh) (REST): stan PR, recenzje
- → [claude i codex](#u-ai) (proces potomny + MCP): prośba i zakres → postęp, szkic

<a id="p-srv-serve"></a>
#### proces: tenetmap-server

`p-srv-serve` · process

<a id="t-srv-stop"></a>
##### Zamykanie

`t-srv-stop` · thread

- → [Gorutyna główna](#t-srv-main) (sygnał + Shutdown): Gorutyna zamykania czeka na sygnał i zatrzymuje serwer uruchomiony przez gorutynę główną.

<a id="f-srv-stop"></a>
###### Zamknięcie po sygnale

`f-srv-stop` · function

<a id="k-srv-stop-1"></a>
###### Czekaj na sygnał

`k-srv-stop-1` · action

Osobna gorutyna czeka na SIGINT albo SIGTERM. To punkt styku z gorutyną główną.

<a id="k-srv-stop-2"></a>
###### Zatrzymaj serwer

`k-srv-stop-2` · action

Zamyka serwer HTTP z limitem czasu; do sprawdzenia, czy anuluje pętlę GitHuba i zamyka bazę.

<a id="t-srv-main"></a>
##### Gorutyna główna

`t-srv-main` · thread

- → [Pętla GitHuba](#t-srv-gh) (go): Gorutyna główna uruchamia pętlę GitHuba przez pulls.Start (main.go:68).

<a id="f-srv-main-start"></a>
###### Start serwera

`f-srv-main-start` · function

<a id="k-srv-main-start-1"></a>
###### Wczytaj ustawienia

`k-srv-main-start-1` · action

Serwer czyta adres nasłuchu, katalog danych i tokeny z flag oraz zmiennych środowiska.

Assumptions of this element:
- Domyślny adres to 127.0.0.1:8765 (z adresu projektu w instrukcjach).

<a id="k-srv-main-start-2"></a>
###### Otwórz bazę i migruj

`k-srv-main-start-2` · action

s.Init (w main, cmd/tenetmap-server/main.go) otwiera SQLite (modernc.org/sqlite) w wolumenie danych; do sprawdzenia, jak działają migracje.

Assumptions of this element:
- Zmiana schematu wchodzi razem z migracją i testem na kopii starszej bazy.

<a id="k-srv-main-start-3"></a>
###### Zarejestruj trasy

`k-srv-main-start-3` · action

Router dostaje /api dla aplikacji, /mcp dla agentów i pliki zbudowanej aplikacji React.

<a id="k-srv-main-start-4"></a>
###### Uruchom pętlę GitHuba

`k-srv-main-start-4` · action

pulls.Start (w main, cmd/tenetmap-server/main.go) uruchamia gorutynę pętli; rozmowy asystenta startują dopiero na żądanie (go drive w StartAssistant, internal/agents/assistant.go). To punkt styku.

<a id="k-srv-main-start-5"></a>
###### Nasłuchuj

`k-srv-main-start-5` · action

httpServer.Serve (w main, cmd/tenetmap-server/main.go); każde żądanie dostaje własną gorutynę na torze „Żądania HTTP”.

Assumptions of this element:
- Każde żądanie działa we własnej gorutynie, więc zapis do bazy musi być bezpieczny przy równoległych żądaniach.

<a id="t-srv-gh"></a>
##### Pętla GitHuba

`t-srv-gh` · thread

- → [Żądania HTTP](#t-srv-http) (wspólna baza): Pętla GitHuba i żądania HTTP zapisują przez tę samą warstwę zapisu; SQLite i blokada porządkują zapisy.

<a id="f-srv-gh-sync"></a>
###### Synchronizacja z GitHubem

`f-srv-gh-sync` · function

<a id="k-srv-gh-sync-1"></a>
###### Czekaj na takt

`k-srv-gh-sync-1` · action

Pętla budzi się co 60 s (pulls.go:46); TENETMAP_GITHUB=off ją wyłącza.

<a id="k-srv-gh-sync-2"></a>
###### Pobierz stan PR

`k-srv-gh-sync-2` · action

Odczyt PR, recenzji i scalenia dla zadań, które mają powiązany PR.

<a id="k-srv-gh-sync-3"></a>
###### Zapisz stan

`k-srv-gh-sync-3` · action

Zapis idzie przez tę samą warstwę zapisu co żądania HTTP. To punkt styku z torem żądań.

<a id="k-srv-gh-sync-4"></a>
###### Powiadom

`k-srv-gh-sync-4` · action

Zdarzenie o zmianie PR trafia do aplikacji.

<a id="t-srv-http"></a>
##### Żądania HTTP

`t-srv-http` · thread

- → [Rozmowy asystenta](#t-srv-asst) (kanał + zdarzenia): Żądanie z panelu przekazuje prośbę przez kanał; postęp wraca przez strumień zdarzeń.

<a id="f-srv-http-api"></a>
###### API mapy dla aplikacji

`f-srv-http-api` · function

<a id="k-srv-http-api-1"></a>
###### Sprawdź Host i Origin

`k-srv-http-api-1` · action

Żądanie z obcego hosta albo strony dostaje 403, bo interfejs nie ma logowania.

Assumptions of this element:
- API interfejsu sprawdza nagłówki Host i Origin.

<a id="k-srv-http-api-2"></a>
###### Wczytaj dokument mapy

`k-srv-http-api-2` · action

Warstwa zapisu czyta dokument mapy projektu i bieżącą rewizję założeń.

Assumptions of this element:
- Mapa projektu to jeden dokument JSON (ryzyko przy dużych mapach).

<a id="k-srv-http-api-3"></a>
###### Dołącz pracę

`k-srv-http-api-3` · action

Do odpowiedzi trafiają aktywne zadania, szkice i pytania z licznikami na element; zadanie przypięte do dwóch dzieci grupy liczy się raz.

Assumptions of this element:
- Liczniki zliczają unikalne zadania.

<a id="k-srv-http-api-4"></a>
###### Odeślij; aplikacja odpytuje

`k-srv-http-api-4` · action

Odpowiedź JSON. Aplikacja nie ma strumienia zdarzeń: odpytuje serwer co 3–30 s.

Assumptions of this element:
- Brak SSE i WebSocket; zmiany widać po kolejnym odpytaniu.

<a id="f-srv-http-claim"></a>
###### Podjęcie zadania

`f-srv-http-claim` · function

<a id="k-srv-http-claim-1"></a>
###### Uwierzytelnij agenta

`k-srv-http-claim-1` · action

Token z nagłówka Authorization jest porównywany ze skrótem w bazie; odwołany token daje 401.

Assumptions of this element:
- Baza przechowuje skróty tokenów, nie same tokeny.

<a id="k-srv-http-claim-2"></a>
###### Zajmij zadanie atomowo

`k-srv-http-claim-2` · action

Jedno UPDATE z warunkiem „nikt nie podjął” w transakcji; z dwóch agentów wygrywa dokładnie jeden.

Assumptions of this element:
- Dwaj agenci próbują podjąć to samo zadanie: wygrywa dokładnie jeden.
- Sprawdza też zależności zadania i limit zadań w toku na osobę.

<a id="k-srv-http-claim-3"></a>
###### Zapamiętaj rewizję założeń

`k-srv-http-claim-3` · action

Zadanie dostaje claimed_revision i claimed_assumptions dla swoich kotwic; porównuje je zgłoszenie wyniku.

<a id="k-srv-http-claim-4"></a>
###### Zwróć kontekst

`k-srv-http-claim-4` · action

Agent dostaje opis zadania i założenia elementów, do których zadanie jest przypięte.

<a id="f-srv-http-result"></a>
###### Zgłoszenie wyniku

`f-srv-http-result` · function

<a id="k-srv-http-result-1"></a>
###### Uwierzytelnij agenta

`k-srv-http-result-1` · action

Ten sam mechanizm co przy podjęciu zadania: token, skrót, uczestnik.

<a id="k-srv-http-result-2"></a>
###### Sprawdź wykonawcę

`k-srv-http-result-2` · action

Wynik może zgłosić tylko agent, który podjął zadanie.

<a id="k-srv-http-result-3"></a>
###### Porównaj rewizję założeń

`k-srv-http-result-3` · action

Jeżeli założenia elementów zadania zmieniły się od podjęcia, serwer odrzuca wynik i podaje, co się zmieniło.

Assumptions of this element:
- Wynik zadania jest odrzucany, gdy założenia zmieniły się w trakcie pracy.

<a id="k-srv-http-result-4"></a>
###### Ustaw „Do recenzji”

`k-srv-http-result-4` · action

Token agenta nie może nadać statusu „Zakończone”; wynik czeka na odbiór.

Assumptions of this element:
- update_task ze statusem done zwraca forbidden (tasks.go:510); status review przez update_task też jest odrzucany (:506).

<a id="k-srv-http-result-5"></a>
###### Zapisz w transakcji

`k-srv-http-result-5` · action

Wynik z commitami i testami, komentarz i wpis historii zapisują się razem albo wcale.

<a id="k-srv-http-result-6"></a>
###### Powiadom aplikację

`k-srv-http-result-6` · action

Zdarzenie „wynik do odbioru” trafia do strumienia; aplikacja pokazuje je w „Czeka na mnie”.

Assumptions of this element:
- „Czeka na mnie” zbiera szkice, wyniki do odbioru i pytania.

<a id="f-srv-http-draft"></a>
###### Szkic zmiany i zatwierdzenie

`f-srv-http-draft` · function

<a id="k-srv-http-draft-1"></a>
###### Przyjmij szkic

`k-srv-http-draft-1` · action

propose_map_change zapisuje szkic obejmujący wiele poddiagramów; mapa się nie zmienia.

Assumptions of this element:
- Token agenta nie pozwala zatwierdzić zmiany.

<a id="k-srv-http-draft-2"></a>
###### Policz różnicę

`k-srv-http-draft-2` · action

Serwer liczy różnicę względem bieżącej rewizji i osobno wypisuje zmiany założeń.

<a id="k-srv-http-draft-3"></a>
###### Pokaż recenzję

`k-srv-http-draft-3` · action

Aplikacja pokazuje różnice na mapie i na liście.

<a id="k-srv-http-draft-4"></a>
###### Zatwierdź wersję

`k-srv-http-draft-4` · action

Właściciel zatwierdza konkretną wersję szkicu; zmiana założeń wymaga osobnego potwierdzenia.

Assumptions of this element:
- Decyzja idzie przez API, nie przez MCP; recenzentem jest właściciel (ownerName).
- Bez confirm_rules zmiana założeń jest odrzucana (proposals.go:420); inna base_revision też (:428).

<a id="k-srv-http-draft-5"></a>
###### Podbij rewizję

`k-srv-http-draft-5` · action

Mapa dostaje nową rewizję (proposals.go:438); zadania ze zmienionymi założeniami dostają znacznik „Do ponownego sprawdzenia”.

Assumptions of this element:
- Zadanie pokazuje rewizję, na której agent pracował.

<a id="f-srv-http-rules"></a>
###### Założenia dla agenta

`f-srv-http-rules` · function

<a id="k-srv-http-rules-1"></a>
###### Podaj spis założeń

`k-srv-http-rules-1` · action

get_rules zwraca założenia o statusie „Obowiązuje” z numerem rewizji, dla projektu albo elementu.

<a id="k-srv-http-rules-2"></a>
###### Dopasuj zmianę

`k-srv-http-rules-2` · action

check_change porównuje słowa opisu zmiany z założeniami; synonimów nie łączy.

Assumptions of this element:
- Dopasowanie jest słowne; opcja wektorowa to etap C.5.

<a id="k-srv-http-rules-3"></a>
###### Wskaż elementy wiki

`k-srv-http-rules-3` · action

Plan: odpowiedź check_change poda też elementy wiki, których dotyczy zmiana. Dziś tego nie ma.

Assumptions of this element:
- Ustalenia 6.12, pkt 9.

<a id="f-srv-http-wiki"></a>
###### Strona wiki dla agenta

`f-srv-http-wiki` · function

<a id="k-srv-http-wiki-1"></a>
###### Znajdź element po adresie

`k-srv-http-wiki-1` · action

Stały adres elementu (np. k-srv-http-result-3) jest kotwicą zadania i strony.

Assumptions of this element:
- Każdy element ma stały adres, który jest kotwicą zadania.

<a id="k-srv-http-wiki-2"></a>
###### Zbierz trzy poziomy założeń

`k-srv-http-wiki-2` · action

Do strony trafiają założenia projektu, usługi i kroku, każde ze źródłem.

Assumptions of this element:
- Każde założenie stoi na dokładnie jednym poziomie.

<a id="k-srv-http-wiki-3"></a>
###### Dołącz zadania i rozjazdy

`k-srv-http-wiki-3` · action

Zadania elementu i rozjazdy z kodem, np. plik bez usługi albo krok bez kodu.

<a id="f-hdr-start"></a>
###### Spis założeń na starcie sesji

`f-hdr-start` · function

<a id="k-hdr-start-1"></a>
###### Przyjmij zdarzenie hooka

`k-hdr-start-1` · action

Na starcie sesji Claude Code albo Codex uruchamia polecenie curl zapisane przez tenetmap connect: wysyła ono JSON zdarzenia do serwera. Serwer przyjmuje żądanie tylko z nagłówkiem Origin równym własnemu adresowi: bez tokenu, tak jak z lokalnego interfejsu, albo z ważnym tokenem agenta.

Assumptions of this element:
- Hook pozostaje cienki.

<a id="k-hdr-start-2"></a>
###### Zbierz spis i zapamiętaj sesję

`k-hdr-start-2` · action

Serwer czyta wiążące założenia z bieżącą rewizją, zapisuje w tabeli hook_sessions, którą rewizję dostała ta sesja (wiersze starsze niż 30 dni usuwa), i dobiera to, co czeka na agenta: jego skrzynkę, gdy hook wysłał token, a bez tokenu otwarte wzmianki @agent.

<a id="k-hdr-start-3"></a>
###### Odeślij spis jako kontekst

`k-hdr-start-3` · action

Odpowiedź to zwykły tekst: spis założeń i to, co czeka, razem najwyżej 9000 znaków, bo Claude Code zachowuje pierwsze 10 000 znaków wyjścia hooka. Program agenta dodaje go do kontekstu sesji. Gdy serwer nie odpowiada, polecenie wypisuje ostrzeżenie, że założeń nie wczytano.

<a id="f-hdr-prompt"></a>
###### Podpowiedź przy poleceniu

`f-hdr-prompt` · function

<a id="k-hdr-prompt-1"></a>
###### Przyjmij polecenie

`k-hdr-prompt-1` · action

Przed każdym poleceniem użytkownika program agenta wysyła jego treść z identyfikatorem sesji. Serwer sprawdza żądanie tak jak przy starcie, czyta z hook_sessions, którą rewizję założeń ta sesja już widziała i kiedy pytała ostatnio, i zbiera to, co przyszło do agenta od tamtej chwili.

<a id="k-hdr-prompt-2"></a>
###### Dopasuj założenia

`k-hdr-prompt-2` · action

Słowa polecenia (pierwsze 1500 znaków) są porównywane z założeniami tak jak w check_change. Do odpowiedzi trafiają najwyżej 4 założenia i tylko przy wyraźnym dopasowaniu, więc polecenie bez związku z założeniami zostaje bez podpowiedzi. Parametr relevant w adresie hooka zmienia tę liczbę, a 0 wyłącza dopasowanie.

<a id="k-hdr-prompt-3"></a>
###### Ostrzeż o nowej rewizji

`k-hdr-prompt-3` · action

Gdy założenia zmieniły się od rewizji, którą sesja widziała, odpowiedź zaczyna się ostrzeżeniem i pełną treścią zmienionych założeń, a sesja dostaje nową rewizję. Sesja, która nie dostała spisu na starcie (serwer nie działał albo repozytorium podłączono później), dostaje teraz cały spis.

Assumptions of this element:
- Dziś ostrzeżenie dostają tylko agenci przez hook.

<a id="k-hdr-prompt-4"></a>
###### Odeślij podpowiedź

`k-hdr-prompt-4` · action

Odpowiedź łączy ostrzeżenie o zmianie, pasujące założenia i to, co przyszło do agenta od poprzedniego polecenia, razem najwyżej 9000 znaków. Gdy nic z tego nie ma, jest pusta i agent nie dostaje nic. Polecenie hooka zawsze kończy się kodem 0, więc nie blokuje polecenia użytkownika.

<a id="f-srv-http-stop"></a>
###### Nowości przy zatrzymaniu

`f-srv-http-stop` · function

<a id="k-srv-http-stop-1"></a>
###### Przyjmij zdarzenie zatrzymania

`k-srv-http-stop-1` · action

Gdy agent ma skończyć turę, jego program wysyła zdarzenie Stop. Bez tokenu agenta albo gdy tura trwa już z powodu tego hooka (stop_hook_active), serwer odpowiada pusto: hook wstrzymuje agenta najwyżej raz na każdą nowość.

<a id="k-srv-http-stop-2"></a>
###### Sprawdź, co przyszło w trakcie tury

`k-srv-http-stop-2` · action

Serwer bierze ze skrzynki agenta tylko to, co przyszło po ostatnim kontakcie tej sesji, i zapisuje nowy czas, więc ta sama rzecz nie wstrzyma agenta drugi raz. Sesja, która nie dostała spisu na starcie, zostaje bez odpowiedzi: wszystko dostanie przy następnym poleceniu.

<a id="k-srv-http-stop-3"></a>
###### Każ agentowi pracować dalej

`k-srv-http-stop-3` · action

Gdy coś przyszło, odpowiedź to decyzja „block” z treścią tego, co czeka, i dopiskiem, że prośba użytkownika o zatrzymanie ma pierwszeństwo. Program agenta kontynuuje wtedy turę z tą treścią.

<a id="t-srv-asst"></a>
##### Rozmowy asystenta

`t-srv-asst` · thread

- → [Logowanie Codex](#t-srv-login) (wspólny stan): Tor rozmów czyta stan logowania Codex zapisany przez tor logowania.

<a id="f-srv-asst-run"></a>
###### Rozmowa z asystentem

`f-srv-asst-run` · function

<a id="k-srv-asst-run-1"></a>
###### Przyjmij prośbę

`k-srv-asst-run-1` · action

Żądanie z aplikacji przekazuje prośbę i zakres przez kanał do toru rozmów. To punkt styku.

<a id="k-srv-asst-run-2"></a>
###### Zbierz zakres

`k-srv-asst-run-2` · action

Wybrany zakres, sąsiednie elementy i pasujące założenia zamiast całej mapy.

Assumptions of this element:
- Panel nie wysyła całej mapy (ok. 300 KB przy Crease).

<a id="k-srv-asst-run-3"></a>
###### Uruchom agenta

`k-srv-asst-run-3` · action

Serwer uruchamia claude albo codex jako proces potomny z podłączonym MCP.

Assumptions of this element:
- Dostawca: Claude albo Codex, wybierany w panelu.

<a id="k-srv-asst-run-4"></a>
###### Przekaż postęp

`k-srv-asst-run-4` · action

Linie postępu idą do strumienia zdarzeń aplikacji.

<a id="k-srv-asst-run-5"></a>
###### Pilnuj limitu

`k-srv-asst-run-5` · action

Konfigurowalny limit czasu i anulowanie z aplikacji kończą proces.

Assumptions of this element:
- Dziś limit 90 s; ma być konfigurowalny.

<a id="k-srv-asst-run-6"></a>
###### Zapisz odpowiedź

`k-srv-asst-run-6` · action

Odpowiedź trafia do rozmowy, a zmiany mapy jako szkic do recenzji.

<a id="t-srv-login"></a>
##### Logowanie Codex

`t-srv-login` · thread

<a id="f-srv-login-codex"></a>
###### Logowanie Codex

`f-srv-login-codex` · function

<a id="k-srv-login-codex-1"></a>
###### Rozpocznij logowanie

`k-srv-login-codex-1` · action

Aplikacja prosi o logowanie; serwer startuje osobny tor, żeby nie blokować żądania.

<a id="k-srv-login-codex-2"></a>
###### Pokaż kod urządzenia

`k-srv-login-codex-2` · action

codex podaje adres i kod, które aplikacja pokazuje właścicielowi.

<a id="k-srv-login-codex-3"></a>
###### Czekaj na potwierdzenie

`k-srv-login-codex-3` · action

Tor czeka, aż właściciel potwierdzi logowanie w przeglądarce.

<a id="k-srv-login-codex-4"></a>
###### Zapisz stan

`k-srv-login-codex-4` · action

Stan „zalogowany” czyta potem tor rozmów asystenta. To punkt styku.

<a id="u-web"></a>
### Aplikacja w przeglądarce

`u-web` · service

Assumptions of this element:
- Rysunki to własne komponenty React z SVG, bez nowej biblioteki.
- Każde miejsce, od usługi po krok, ma własny adres.
- Jasny i ciemny motyw; czytelny widok z daleka.

- → [Serwer tenetmap](#u-srv) (HTTP JSON /api, odpytywanie): mapa, szkice, zadania, decyzje co 3–30 s

<a id="p-web-tab"></a>
#### proces: karta przeglądarki

`p-web-tab` · process

<a id="t-web-ui"></a>
##### Wątek główny JS

`t-web-ui` · thread

<a id="f-web-open"></a>
###### Otwarcie mapy

`f-web-open` · function

<a id="k-web-open-1"></a>
###### Odczytaj projekt z adresu

`k-web-open-1` · action

Parametr ?project= wybiera projekt, np. tenetmap.

<a id="k-web-open-2"></a>
###### Pobierz mapę

`k-web-open-2` · action

Jedno żądanie zwraca mapę, zadania, szkice i pytania.

<a id="k-web-open-3"></a>
###### Narysuj widok

`k-web-open-3` · action

Atlas, Przekrój albo Przepływ, z postępem na kartach i nagłówkach grup.

Assumptions of this element:
- Trzy widoki, jasny i ciemny motyw.

<a id="k-web-open-4"></a>
###### Odpytuj o zmiany

`k-web-open-4` · action

Aplikacja nie dostaje zdarzeń: co 2,3 s pyta serwer o stan projektu (GET /api/state, funkcja reload w App) i odświeża widok, gdy stan się zmienił. Bez SSE i WebSocket.

<a id="f-web-review"></a>
###### Recenzja szkicu

`f-web-review` · function

<a id="k-web-review-1"></a>
###### Otwórz „Czeka na mnie”

`k-web-review-1` · action

Lista szkiców, wyników do odbioru i pytań.

<a id="k-web-review-2"></a>
###### Pokaż różnicę

`k-web-review-2` · action

Różnice na mapie i na liście, zmiany założeń osobno.

<a id="k-web-review-3"></a>
###### Zdecyduj

`k-web-review-3` · action

Zatwierdź, poproś o poprawki albo odrzuć; założenia potwierdza się osobno.

<a id="f-web-tasks"></a>
###### Zadania i odbiór wyniku

`f-web-tasks` · function

<a id="k-web-tasks-1"></a>
###### Przypnij zadanie

`k-web-tasks-1` · action

Z karty, strzałki albo wiki: wykonawca, recenzent, cel, zakres, kryterium odbioru, zależności.

Assumptions of this element:
- Zadanie utworzone przez człowieka zapisuje się od razu.

<a id="k-web-tasks-2"></a>
###### Śledź postęp

`k-web-tasks-2` · action

Karta pokazuje aktywne zadania, wyniki do odbioru i blokady; ikona odróżnia człowieka od agenta.

<a id="k-web-tasks-3"></a>
###### Odbierz wynik

`k-web-tasks-3` · action

„Przyjmij wynik” nadaje „Zakończone”; „Poproś o poprawki” wraca do wykonawcy z komentarzem.

<a id="f-web-wiki"></a>
###### Wiki

`f-web-wiki` · function

<a id="k-web-wiki-1"></a>
###### Spis usług

`k-web-wiki-1` · action

Usługi jako klocki ze strzałkami wymian; zoom semantyczny.

<a id="k-web-wiki-2"></a>
###### Zejdź niżej

`k-web-wiki-2` · action

Usługa → wątki → funkcjonalność (aktywność) → krok (sekwencja).

<a id="k-web-wiki-3"></a>
###### Panel z boku

`k-web-wiki-3` · action

Opis strony, założenia trzech poziomów i zadania w panelu, poza diagramem.

<a id="f-web-asst"></a>
###### Panel asystenta

`f-web-asst` · function

<a id="k-web-asst-1"></a>
###### Wybierz zakres i napisz

`k-web-asst-1` · action

Właściciel zaznacza elementy i pisze prośbę.

<a id="k-web-asst-2"></a>
###### Postęp na żywo

`k-web-asst-2` · action

Postęp pracy agenta pojawia się w panelu; można anulować.

<a id="k-web-asst-3"></a>
###### Szkic do recenzji

`k-web-asst-3` · action

Zmiany agenta wracają jako szkic do recenzji.

<a id="u-hdr"></a>
### mcp-headers

`u-hdr` · service

Assumptions of this element:
- Hook jest cienki i nie zależy od ścieżki $HOME/mapaprojektu.

- → [Serwer tenetmap](#u-srv) (docker compose exec): token z /data, gdy nie ma go w zmiennej ani w pliku

<a id="p-hdr-hookp"></a>
#### proces: na połączenie MCP

`p-hdr-hookp` · process

<a id="t-hdr-hook"></a>
##### Jeden wątek

`t-hdr-hook` · thread

<a id="f-hdr-naglowki"></a>
###### Nagłówki MCP z tokenem

`f-hdr-naglowki` · function

<a id="k-hdr-naglowki-1"></a>
###### Przyjmij nazwę połączenia

`k-hdr-naglowki-1` · action

Claude Code uruchamia program, gdy łączy się z serwerem MCP, a .mcp.json podaje go jako headersHelper. Argument to nazwa wbudowanego połączenia agenta (bez argumentu agent-b). Nazwa inna niż małe litery, cyfry i myślnik kończy program błędem.

<a id="k-hdr-naglowki-2"></a>
###### Znajdź token

`k-hdr-naglowki-2` · action

Pierwsze trafienie wygrywa: zmienna TENETMAP_TOKEN, plik .local/<nazwa>.token serwera uruchomionego ze źródeł, na końcu plik /data/<nazwa>.token z działającego kontenera (najwyżej 8 s). Katalog Tenetmap to TENETMAP_ROOT albo pierwszy katalog z compose.yaml nad programem lub nad katalogiem bieżącym.

<a id="k-hdr-naglowki-3"></a>
###### Wypisz nagłówek

`k-hdr-naglowki-3` · action

Program wypisuje JSON z nagłówkiem Authorization, a Claude Code dołącza go do żądań MCP. Gdy tokenu nie da się odczytać albo jest pusty, program kończy się błędem i połączenie MCP nie powstaje.

<a id="u-cli"></a>
### Polecenie tenetmap

`u-cli` · service

Assumptions of this element:
- Czytniki działają w tenetmap na komputerze użytkownika, nie na serwerze.
- connect pokazuje różnicę i zapisuje pliki dopiero po zgodzie.

- → [Serwer tenetmap](#u-srv) (HTTP): indeks repozytorium, eksport
- → [Repozytorium](#u-git) (git, pliki): stan z HEAD

<a id="p-cli-clip"></a>
#### proces: jedno polecenie

`p-cli-clip` · process

<a id="t-cli-cli"></a>
##### Jeden wątek

`t-cli-cli` · thread

<a id="f-cli-scan"></a>
###### tenetmap scan

`f-cli-scan` · function

<a id="k-cli-scan-1"></a>
###### Odczytaj HEAD

`k-cli-scan-1` · action

Czyta pliki w stanie z commita HEAD; niezapisane zmiany nie trafiają do indeksu.

Assumptions of this element:
- Czytniki działają na komputerze użytkownika, nie na serwerze.

<a id="k-cli-scan-2"></a>
###### Uruchom czytniki

`k-cli-scan-2` · action

Markdown, Go (go/parser) i C# dają zdania, funkcje, wywołania i zapytania.

Assumptions of this element:
- Czytniki nic nie wiedzą o konkretnym projekcie.

<a id="k-cli-scan-3"></a>
###### Wyślij indeks

`k-cli-scan-3` · action

Indeks z numerem commita idzie na serwer.

<a id="k-cli-scan-4"></a>
###### Zapisz i przelicz

`k-cli-scan-4` · action

Osobna tabela indeksu; trwałe id zdań; podpisy streszczeń liczone od nowa.

Assumptions of this element:
- Indeks leży w osobnej tabeli, nie w dokumencie mapy.

<a id="f-cli-export"></a>
###### tenetmap export --md

`f-cli-export` · function

<a id="k-cli-export-1"></a>
###### Pobierz mapę i wiki

`k-cli-export-1` · action

Dokument mapy i strony wiki z serwera.

<a id="k-cli-export-2"></a>
###### Złóż Markdown

`k-cli-export-2` · action

Dziś: Markdown i project.json bez diagramów (repoexport/render.go:182). Plan: bloki usług, aktywności i sekwencje jako Mermaid.

Assumptions of this element:
- Eksport rozszerza tenetmap export --md.

<a id="k-cli-export-3"></a>
###### Zapisz pliki

`k-cli-export-3` · action

Pliki trafiają do wskazanego katalogu.

<a id="f-cli-connect"></a>
###### tenetmap connect i doctor

`f-cli-connect` · function

<a id="k-cli-connect-1"></a>
###### Pokaż różnicę

`k-cli-connect-1` · action

Przygotowuje .claude/settings.json, .codex/hooks.json i .mcp.json i pokazuje różnicę.

Assumptions of this element:
- Pliki zapisuje dopiero po zgodzie.

<a id="k-cli-connect-2"></a>
###### Zapisz po zgodzie

`k-cli-connect-2` · action

Zapisuje pliki po potwierdzeniu w terminalu.

<a id="k-cli-connect-3"></a>
###### Sprawdź połączenie

`k-cli-connect-3` · action

doctor sprawdza serwer, token, hooki i to, czy agent dostaje spis założeń.

<a id="u-db"></a>
### SQLite

`u-db` · service

Assumptions of this element:
- Dokument mapy i jego historia osobno od indeksu z repozytorium.
- Numerowane migracje z testem na kopii starszej bazy.

<a id="u-lib"></a>
### Biblioteki wspólne

`u-lib` · service

<a id="u-ci"></a>
### Budowa, testy i CI

`u-ci` · service

<a id="u-owner"></a>
### Właściciel

`u-owner` · service

- → [Aplikacja w przeglądarce](#u-web) (interfejs): kliknięcia, decyzje, recenzje

<a id="u-agent"></a>
### Agenci

`u-agent` · service

- → [Serwer tenetmap](#u-srv) (MCP /mcp i hooki POST /api/hook/*): get_rules, check_change, zadania, wyniki, szkice; hooki: założenia na starcie sesji, ich zmiany przed poleceniem, nowości przy zatrzymaniu
- → [mcp-headers](#u-hdr) (headersHelper): nagłówki MCP z tokenem agenta

<a id="u-git"></a>
### Repozytorium

`u-git` · service

<a id="u-gh"></a>
### GitHub

`u-gh` · service

<a id="u-ai"></a>
### claude i codex

`u-ai` · service

<a id="w-sesja"></a>
### Start sesji agenta

`w-sesja` · diagram (sequence)

Agent zaczyna pracę ze spisem założeń i swoją skrzynką.

<a id="w-zadanie"></a>
### Zadanie od przypięcia do odbioru

`w-zadanie` · diagram (sequence)

Człowiek przypina zadanie, agent je wykonuje, człowiek odbiera wynik.

<a id="w-szkic"></a>
### Zmiana założenia przez szkic

`w-szkic` · diagram (sequence)

Agent proponuje zmianę, właściciel ją zatwierdza, inni agenci dostają ostrzeżenie.

<a id="w-skan"></a>
### Skan repozytorium

`w-skan` · diagram (sequence)

tenetmap scan wysyła indeks; streszczenia do odświeżenia trafiają do skrzynki agenta.

<a id="w-asystent"></a>
### Rozmowa z asystentem w panelu

`w-asystent` · diagram (sequence)

Właściciel prosi agenta w panelu; zmiany wracają jako szkic.
