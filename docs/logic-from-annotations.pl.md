# Widok Logika generowany z adnotacji w kodzie

[English](logic-from-annotations.md) · Polski

Stan: propozycja z działającym dowodem (gałąź `claude/logika-z-adnotacji`, zadanie TEN-63). Nic z tego nie jest
wdrożone.

## Problem

Widok Logika mapy scenariuszy (`src/scenarioLogic.mjs`) rysuje scenariusz jako diagram aktywności UML z torem dla
każdej klasy lub funkcji, decyzjami, pętlami, transakcjami i wierszem kodu obok każdego węzła. Dziś agent pisze jego
dane, `logic {lanes, nodes}`, ręcznie po przeczytaniu kodu: dla złożenia zamówienia w sklepie testowym to 33 węzły,
każdy z numerem wiersza i jego tekstem. Gdy ktoś zmieni kod, wiersze się przesuwają, teksty zmieniają, a agent musi
czytać wszystko od nowa. Nic nie mówi, że diagram przestał pasować.

Kod piszą agenci, w języku, jakiego używa projekt, i w chwili pisania wiedzą, co robi każda część. Opis powinien więc
powstawać u nich, tam, przy kodzie, w formie niezależnej od języka, a diagram powinien się z niego generować.

## Opcje

| | Koszt dla agenta piszącego kod | Przesuwanie wierszy | Wykrywanie dryfu | Języki |
|---|---|---|---|---|
| **(a) Adnotacje w komentarzach** (`// @logic if "koszyk pusty?"`) | jeden komentarz na każdy węzeł, który chce pokazać; zna je, pisząc kod | kotwica w następnym wierszu kodu, liczona przy każdym generowaniu | osierocone i błędne adnotacje, wywołania, które już nie wołają, nowe gałęzie bez adnotacji (heurystyka), zapisana logika ≠ wygenerowana | każdy język z komentarzami: różni się tylko znak komentarza |
| **(b) Parser (AST, tree-sitter) buduje przepływ**, adnotacje dają tylko nazwy | mały: nazwy ważnych kroków | dokładnie | dokładnie dla struktury | gramatyka i mapowanie przepływu dla każdego języka osobno; przepływ prawdziwego kodu jest zaszumiony (każde `if err != nil`), i tak trzeba wybierać |
| **(c) Ślady testów lub OpenTelemetry** | instrumentacja, testy przechodzące każdą gałąź | niepotrzebne (prawdziwe wywołania) | tylko dla ścieżek, które testy przechodzą | każdy język z SDK; pokazuje, co się wykonało, a nie decyzje i ich pytania; wymaga działającego systemu |
| **(d) Hybryda** | (a), parser lub ślady tylko do sprawdzania | jak (a) | (a) + dokładne sprawdzenia, gdzie jest parser | jak (a) |

**Rekomendacja: (a) teraz, (d) później.** Jedna konwencja adnotacji w komentarzach, taka sama w każdym języku;
generator czyta tylko komentarze i wcięcia. Parser nigdy nie jest wymagany: tam, gdzie jest gramatyka (tree-sitter,
`go/ast`), może dojść jako opcjonalne, ostrzejsze sprawdzenie, a ślady testów mogą później potwierdzać, że gałąź
naprawdę się wykonuje. Adnotacje niosą to, czego żaden parser nie wie (biznesową nazwę kroku, pytanie decyzji, który
wariant błędu scenariusza jest gałęzią, kroki sekwencji), a kodowi zostawiają to, co kod wie (wiersz, jego tekst, plik).

### Decyzja (2026-12-09): adnotacje zostają w kodzie

Właściciel wybrał adnotacje w kodzie, wszystkie w komentarzach `@logic`. Rozważone i odrzucone: osobny plik obok kodu
(sidecar, np. `service.logic.yaml` kotwiczony symbolem funkcji i wzorcem wiersza) oraz hybryda (krótkie kotwice w kodzie,
kroki, warianty i etykiety w sidecarze):

- **Kotwiczenie gałęzi.** Sidecar musi wskazać „ten `if`” wzorcem warunku albo numerem w funkcji. Zmieniony warunek albo
  nowy `if` nad nim zrywa kotwicę albo, gorzej, po cichu przenosi ją na inną gałąź. Adnotacja w kodzie stoi przy swoim
  wierszu i przesuwa się z nim, a zagnieżdżenie wynika z wcięcia.
- **Dryf.** Agent zmieniający funkcję widzi komentarz nad zmienianym wierszem, nie drugi plik; przegląd zmiany pokazuje
  logikę obok kodu. Przy sidecarze check znajduje dryf dopiero po fakcie.
- Koszt to około jednego wiersza adnotacji na 5–10 wierszy kodu ścieżki scenariusza (funkcje Tenetmap z adnotacjami: 114
  adnotacji na 1180 wierszy kodu; sklep testowy, gdzie prawie każdy wiersz jest krokiem: 39 na 98), blisko zwykłych
  komentarzy objaśniających.

Wiersze poziomu kodu modelu (klasy, funkcje i metody, także bez `@logic`) gen z `--model` liczy z kodu (`defs`), więc
model nie trzyma wierszy ze starszej budowy.

## Format

Pełny opis języka, jego gramatyka w EBNF, znaki komentarzy każdego języka, walidacja i pomiary na dużym kodzie są w
[logic-annotation-spec.pl.md](logic-annotation-spec.pl.md).

Adnotacja to komentarz zaczynający się od `@logic`. Działa każdy znak komentarza: `//`, `#`, `--`, `/* … */`, `;`,
`%`, `'`, `<!-- … -->`, ` * ` w komentarzu blokowym.

```text
@logic <rodzaj> [słowa] ["tekst"] [-> Cel] [klucz=wartość …]
```

**Za co stoi.** Komentarz w osobnym wierszu stoi za następnym wierszem kodu pod nim (puste wiersze i inne komentarze
są pomijane). Komentarz na końcu wiersza kodu stoi za tym wierszem. Generator przy każdym uruchomieniu wpisuje numer i
tekst tego wiersza do węzła, więc żadnego z nich nie pisze się ręcznie.

**Zagnieżdżenie.** Adnotacja należy do najbliższego kontenera nad nią o mniejszym wcięciu (wcięcie samego komentarza,
a gdy stoi na końcu kodu — jego wiersza). Tak wygląda każdy sformatowany język, więc parser nie jest potrzebny: klamry,
`end` czy wcięcia Pythona dają ten sam obraz. Adnotacja należy do kontenera tylko, dopóki trwa jego blok: blok kończy
się na pierwszym wierszu kodu wciętym nie głębiej niż wiersz kontenera (zamykająca klamra, `else`, `case`, dedent).

| Rodzaj | Przykład | Węzeł |
|---|---|---|
| `fn Nazwa [start=ID] [lane=…] [el=…]` | `// @logic fn OrderService.Create` | otwiera funkcję; jej tor to część przed kropką (`OrderService`) albo nazwa zwykłej funkcji. `start=zamowienie` czyni ją wejściem scenariusza. `el=` wskazuje element mapy, gdy model nie znajdzie go po nazwie. |
| `act "tekst"` | `// @logic act "Wczytaj koszyk" s=6` | akcja |
| `call "tekst" -> Klasa.metoda` | `// @logic call "Utwórz zamówienie" -> OrderService.Create s=5` | wywołanie; po nim idzie logika wołanej funkcji w jej torze |
| `if "pytanie" [then=…] [else=…] [v=…] [ev=…]` | `// @logic if "koszyk pusty?" v="Pusty koszyk"` | decyzja; adnotacje wcięte pod nią to gałąź `then`, te pod `else` o tym samym wcięciu — druga. `then`/`else` to strażnicy (domyślnie `tak`/`nie`), `v`/`ev` nazywają wariant błędu scenariusza. Gałąź, która wychodzi (end, raise), rysuje się z boku, ta, która idzie dalej — prosto w dół. |
| `else` | `} else { // @logic else` | druga gałąź `if` powyżej o tym samym wcięciu |
| `loop "warunek"` | `// @logic loop "dla każdej pozycji"` | pętla nad adnotacjami pod nią |
| `tx "tekst"` | `// @logic tx "transakcja"` | transakcja lub inny obszar |
| `catch` | `if err != nil { // @logic catch` | obsługa błędów ostatniego `call` nad nią; rysuje się tylko wtedy, gdy dotrze do niej błąd |
| `raise Błąd ["tekst"] [up=…]` | `// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22` | funkcja wychodzi z błędem: generator idzie w górę wywołań i rysuje każdy `catch` po drodze, aż któryś się skończy |
| `end ok\|err "tekst"` | `// @logic end err "{status} {code}"` | koniec aktywności |
| `error Nazwa klucz=wartość…` | `case errors.Is(err, ErrEmptyCart): // @logic error ErrEmptyCart status=422 code=empty_cart` | wartości, które błąd daje tekstom obsługi (`{status}`, `{code}`, `{err}`) |
| `ignore[: powód]` | `if !post { // @logic ignore: 405 dla GET` | wiersz celowo pominięty w logice (ucisza check) |
| `from Element "tekst"` | `// @logic from agent "POST /mcp put_units" s=1,10` | skąd przychodzi żądanie: tor osoby lub systemu z modelu i jego wywołanie tej funkcji, więc logika zaczyna się od tych samych kroków co scenariusz |

Dalej w `fn`: `entry=KLUCZ` (klucze kontraktu, po których woła ją inny kod, np. inne repozytorium) i `partial` (tylko część
gałęzi należy do scenariuszy, check nie żąda reszty). W `call`: `into=callTool` (przejście przez nierysowaną funkcję
pośrednią), `into=none` (bez wnętrza), funkcja bez `@logic fn` rysuje się bez wnętrza, a celem może być klucz kontraktu
`-> "http:POST /v1/payments"`. `s.model=2,11` podaje kroki w jednym scenariuszu, `only=podjecie` zostawia adnotację tylko
w wybranych scenariuszach.

`s=4,5` podaje kroki sekwencji scenariusza, do których należy węzeł (podświetla węzeł przy wybranym kroku). `up=`
podaje kroki węzłów obsługi, przez które przechodzi raise, po kolei, tym, które nie mają własnych.

Przykłady w Go (sklep testowy), Pythonie (próbka w testach `internal/logicgen`) i JavaScripcie są w
[wersji angielskiej](logic-from-annotations.md#example-go-the-test-shop); kod sklepu leży w
`examples/sklep-testowy/kod`, skrypt w `scripts/podglad_porownanie.mjs`.

Adnotacje sklepu testowego są po polsku; ten sam kod z adnotacjami po angielsku leży w `examples/test-shop/code`.

## Model danych

Generator daje dokładnie model, który czyta widok (`src/scenarioLogic.mjs`), z wyliczonymi wierszami:
`{"scenarios": {ID: {lanes, nodes}}, "symbols": {"Klasa.metoda": {file, line}}}`.

- Tor to klasa lub funkcja z `fn`; z modelem (`--model`) jego `el` to element poziomu kodu o tej samej nazwie
  (`api/zam-svc#OrderService`), a węzeł podaje `file` tylko wtedy, gdy różni się od pliku toru.
- `symbols` daje wiersz każdej opisanej funkcji, więc liczą się też wiersze metod na poziomie kodu (bierze je
  `examples/sklep-testowy/model`).
- Kotwice to symbole i adnotacje, nigdy numery: scenariusz zaczyna się w `start=ID`, wywołanie wskazuje `Klasa.metoda`.

## Utrzymanie aktualności

1. **Agent pisze adnotacje razem z kodem.** Reguła w `AGENTS.md`/`CLAUDE.md` i w założeniach: funkcja, przez którą
   przechodzi scenariusz, dostaje `@logic fn`; decyzja, pętla, wywołanie innej klasy, błąd lub koniec, który czytelnik
   scenariusza powinien zobaczyć, dostaje adnotację w tym samym commicie.
2. **`tenetmap-logic check`** (później `tenetmap logic check`) zgłasza: adnotacje poza `@logic fn` (osierocone), bez
   wiersza kodu pod sobą, nieznany rodzaj, `else` bez `if`, `catch` bez wywołania, funkcję opisaną dwa razy; `call`,
   którego wiersz już nie woła wskazanej metody; `call` funkcji bez `@logic fn`, `raise` błędu bez `@logic error`;
   `fn`, do którego nie dochodzi żaden scenariusz; `if` lub `loop` na wierszu, który nim nie jest (heurystyka słów
   kluczowych); decyzję lub pętlę w opisanej funkcji bez adnotacji — nową gałąź (heurystyka słów i wcięć; blok, który
   tylko przekazuje błąd, `return …err`, `raise`, `throw`, się nie liczy; `@logic ignore` ucisza); z `--model` każdą
   różnicę między logiką zapisaną w modelu a wygenerowaną teraz, np. `nodes[0].line: 32 → 25`. Kończy się kodem 1 przy
   błędzie, z `--strict` także przy ostrzeżeniu. Każdy problem ma postać `plik:wiersz:kolumna: poziom: komunikat
   (podpowiedź)`, a podpowiedź daje składnię rodzaju albo słowo, o które chodziło; `--json` daje to samo dla agentów.
   Z listą plików (`check PLIK …`) albo z `--staged` sprawdza tylko te pliki, każdy osobno (gramatyka, zagnieżdżenie,
   gałęzie): to uruchamia agent po zmianie i hook pre-commit przy commicie.
3. **Pre-commit i CI.** `tenetmap-logic check --root . --staged` w hooku (`scripts/pre-commit-logic.sh` to przykład;
   nic go nie instaluje) i `tenetmap-logic check --root <kod> --model <model> --strict` w CI; test repozytorium
   robi to samo dla sklepu testowego (`TestShopModelStoresTheGeneratedLogic`), więc zmiana kodu bez nowego `gen` nie
   przechodzi.
4. **Serwer generuje ją z GitHuba (TEN-71).** `logic_generate {project_id, task_id | repo + ref, include?, dry_run?}`
   czyta kod repozytoriów GitHub projektu na gałęzi albo commicie, tylko do odczytu (założenie zs-repo-tylko-odczyt):
   pobiera z GitHuba archiwum commitu, trzyma pliki tekstowe w pamięci i nigdy ich nie buduje ani nie uruchamia; token
   projektu tylko do odczytu trafia wyłącznie do API GitHuba, nigdy pod własny adres archiwum. Z `task_id` każde
   repozytorium jest czytane na gałęzi zadania, gdy zadanie ją tam ma (`code_ref`, zob. [agents.pl.md](agents.pl.md)),
   a w pozostałych na głównej gałęzi. Logika jest scalana z modelem projektu w Go (`internal/logicrepo`: każdy
   scenariusz otwierany w kodzie dostaje wygenerowaną logikę, każdy element kodu jego torów wiersze policzone z kodu),
   sprawdzana (`logicgen.Check` i reguły Systemu, `check_only`) i wysyłana jako szkic projektu z zadaniem: kolejne
   generowanie tego samego zadania daje nową wersję tego szkicu. Błędy w adnotacjach albo scalony model łamiący reguły
   nie dają szkicu. Odpowiedź podaje źródła (repozytorium, ref, commit), problemy z plikiem, wierszem, kolumną i
   podpowiedzią oraz różnicę względem projektu: dla każdego scenariusza węzły dodane i usunięte oraz liczbę przesuniętych.
   `logic_check` daje to samo bez szkicu, z całym raportem i wygenerowaną logiką. Każde uruchomienie zostaje w tabeli
   `logic_runs` (tworzonej przy pierwszym użyciu) ze źródłami i `include` (czytane katalogi; następne uruchomienie
   bierze ostatnie). Limity: 300 MB archiwum, 2 GB po rozpakowaniu, 400 000 pozycji, 2 MiB na plik, trzy minuty. To samo
   daje `POST /api/logic` (`action: generate|check`) dla aplikacji, `GET /api/logic/runs?project=ID&task=ID` i w wierszu
   poleceń `tenetmap logic --task ID | --repo R --ref X [--include KATALOGI] [--check] [--dry-run] [--json]`.
   Widok Logika czyta wynik przez `GET /api/projects/ID/units/logic?scenario=S&source=plan|main|task|draft`
   (`&task=ID`, `&draft=ID&version=N`): Logikę scenariusza z tego źródła, Logikę, z którą się ją porównuje (gałąź
   zadania z main, main i szkic z projektem), a dla każdego repozytorium ref, commit i ścieżki plików z adnotacjami. Widok
   nakłada obie na diagram: węzły dodane, usunięte, zmienione i przesunięte na inną linię, każdy z linią na GitHubie
   przy swoim commicie; adres trzyma źródło jako `src=main`, `src=task:ID` albo `src=draft:ID@N`. Panel zadania
   otwiera go przyciskiem „Logika tej gałęzi”, a przegląd szkicu liczy zmienione węzły i prowadzi tam zamiast
   pokazywać JSON.
5. **Adnotowanie starego kodu.** Ta sama konwencja działa wstecz: agent dostaje scenariusz i jego wejście (handler,
   polecenie), idzie po wywołaniach, dopisuje adnotacje, uruchamia `logic_generate`, a właściciel sprawdza diagram obok
   kodu w widoku Logika (każdy węzeł pokazuje swój wiersz). Procedura:
   1. znajdź wejście i oznacz je `@logic fn … start=<scenariusz>`;
   2. idź w dół wywołań; każdej funkcji na ścieżce daj `@logic fn` i węzły potrzebne czytelnikowi (decyzje z pytaniem,
      pętle, wywołania innych klas, błędy z wariantem, końce), nic dla logowania ani zwykłego przekazywania błędów;
   3. uruchamiaj `check --strict`, aż będzie czysto, potem `gen`;
   4. wyślij diagram jako szkic z listą tego, co pominięto (`@logic ignore` z powodem), do recenzji.
   Adnotacje zostają w kodzie: następny czytelnik starego kodu ma wyjaśnienie obok wierszy, a następna zmiana utrzymuje
   je aktualne przez check.

## Skąd zaczyna się logika

Scenariusz zaczyna się od osoby albo innego systemu, nie w środku kodu: na mapie scenariuszy agent wysyła `POST /mcp put_units`,
zanim ruszy jakakolwiek funkcja. `@logic from <element> "tekst"` w funkcji, która przyjmuje żądanie, rysuje ten pierwszy
krok: tor elementu modelu (tu `agent`) i jego wywołanie funkcji, z numerami kroków scenariusza. Logika `model` zaczyna się
teraz agent → srv/http#Server → srv/mcp#callTool (kroki 1–2 i 10–11), a `podjecie` agent → Server → Authenticate → callTool
→ ClaimTask. Tak samo dla właściciela w przeglądarce czy kolejki.

Każdy krok scenariusza ma węzeł w jego logice: check z `--model` ostrzega o krokach, których nie nazywa żaden węzeł. Gdy
kod strony istnieje, ma adnotacje jak kod serwera: w sklepie testowym zamówienie zaczyna się w
`web/src/pages/CheckoutPage.tsx` (`@logic fn CheckoutPage.submit start=zamowienie` z `from klient "Zamawiam i płacę"
s=1`), idzie przez klienta API strony (`createOrder`, `call -> "http:POST /orders"`) do handlera w Go
(`OrderHandler.Create entry="http:POST /orders"`), a błędy API kończą się na stronie jej komunikatem: catch handlera
odpowiada błędem, catch strony go kończy, z komunikatem dodanym przez deklarację `error` obok tekstów strony
(`// @logic error ErrEmptyCart msg="Koszyk jest pusty"`; deklaracje jednego błędu w kilku miejscach się sumują). Gdy kodu
kroku nie ma (kliknięcie klienta w logice pisanej ręcznie, system zewnętrzny), krok jest węzłem act albo call w torze
swojego elementu, bez wiersza.

Scenariusz, który toczy się dalej później z innego wejścia, zaczyna się w kilku funkcjach: `start=ID:2` rysuje drugą
część po pierwszej, w tych samych torach. Tak jest ze szkicem założenia (`szkic`): `Server.mcp start=szkic` z
`from agent "POST /mcp propose_change"` daje szkic agenta (Propose, storeVersion), a `Server.post start=szkic:2`
z `from owner "Zatwierdź; potwierdź zmianę założeń"` decyzję właściciela (Decide); odpytywanie strony pomiędzy nimi nie
jest kodem serwera i zostaje tylko w sekwencji.

## Kilka repozytoriów

Scenariusz często przechodzi przez kilka repozytoriów: backend jednego woła API drugiego, w innym języku, u innego
zespołu. Obie strony spotykają się na **kluczu kontraktu**, nazwie, którą każda może napisać bez oglądania kodu drugiej:
po stronie wołającej `// @logic call "POST /v1/payments" -> "http:POST /v1/payments"`, po stronie wejścia
`# @logic fn create_payment entry="http:POST /v1/payments"`.

- Klucze nazywają kontrakt, nie kod: `http:POST /v1/payments`, `grpc:payments.Create`, `mcp:put_units`, `queue:order-paid`.
- **W każdym repozytorium** gen i check działają osobno. Wywołanie klucza, którego żadne wejście tego repozytorium nie
  przyjmuje, to ostrzeżenie (inne repozytorium albo zerwany kontrakt), a gen wypisuje `entries` i `calls` po kluczach: to
  fragment repozytorium.
- **Razem** (`--root sklep=… --root bramka=…` albo Tenetmap czytający podłączone repozytoria projektu) generator wchodzi
  z wywołania do wejścia jego klucza, w którymkolwiek repozytorium jest: jedna logika od klienta przez sklep do bazy bramki.
  `raise` w bramce wraca przez kontrakt do `catch` sklepu, tak jak błąd HTTP. Klucz, którego nie przyjmuje żadne
  repozytorium, jest wtedy błędem: kontrakt zerwany.
- Każdy tor wskazuje swój element Systemu, więc tory bramki stoją w jej kontenerze, a każdy węzeł ma swój plik i wiersz
  we własnym repozytorium.

Pokazuje to `examples/logic-two-repos` (Go i Python), sprawdza `TestTwoRepositories`.

## Granice dowodu

- `continue`/`break`, powrót pętli i wczesny zwykły `return` z wołanej funkcji nie są modelowane (gałąź, która kontynuuje
  pętlę, łączy się pod decyzją; wczesny return rysuje się jako `end`);
  `fork`/`join` (praca w tle, webhook płatności) jeszcze się nie generuje; oba to nowe rodzaje tej samej postaci.
- `s=` wiąże węzeł z numerami kroków sekwencji, które pisze człowiek; gdy kroki dostaną własne identyfikatory, `s=`
  powinno wskazywać je.
- Heurystyki słów kluczowych w check są dla popularnych języków; projekt może dodać swoje słowa, a parser może je
  zastąpić tam, gdzie istnieje.

## Plan

1. **Etap 0 (ta gałąź):** generator `internal/logicgen` i `cmd/tenetmap-logic gen|check`, kod sklepu testowego z
   adnotacjami (`examples/sklep-testowy/kod`), jego logika wygenerowana do `logic.json` i brana przez `examples/sklep-testowy/model`,
   testy.
2. **Etap 1:** `tenetmap logic gen|check` w CLI, `check` w CI i jako hook pre-commit proponowany przez
   `tenetmap connect`; reguła dla agentów w `AGENTS.md` i proponowane założenie.
3. **Etap 2:** MCP `logic_check` i `logic_generate` (jako szkic); serwer czyta podłączone repozytorium.
4. **Etap 3:** `fork`, `continue`/`break`, identyfikatory kroków zamiast numerów; procedura dla starego kodu jako
   skill/prompt; opcjonalne ostre sprawdzenia przez tree-sitter.
5. **Etap 4:** ślady testów (OpenTelemetry) jako sprawdzenie, że każda gałąź logiki się wykonuje.

Wygenerowana logika złożenia zamówienia ma te same 33 węzły, teksty, gałęzie, warianty i kroki co pisana ręcznie;
różnią się tylko wiersze i teksty kodu, bo kod teraz istnieje i są jego własne.
