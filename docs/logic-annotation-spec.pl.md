# Język adnotacji @logic

[English](logic-annotation-spec.md) · Polski

To jest opis języka, w którym adnotuje się kod dla widoku Logika mapy scenariuszy. Po co ten język, co generator
z niego robi i jak logika zostaje aktualna, opisuje [logic-from-annotations.pl.md](logic-from-annotations.pl.md).
Parser to `internal/logicgen`; polecenie `tenetmap-logic` (`cmd/tenetmap-logic`) i później serwer używają tego
samego kodu.

## Dlaczego własny język, a nie parser każdego języka programowania

Adnotacja to jedna linia komentarza. Parser czyta tylko komentarze, wcięcia linii i pierwszą linię kodu pod każdą
adnotacją; nigdy nie parsuje Go, TypeScriptu ani Pythona. Dlatego:

- **Jeden parser dla każdego języka.** Język jest obsługiwany, gdy jego znak komentarza jest w tabeli niżej.
  Go, TypeScript, JavaScript i Python są dziś adnotowane w tym repozytorium tym samym parserem.
- **Struktura wynika z wcięć.** Każdy sformatowany język wcina bloki (nawiasy, `end`, wcięcia Pythona wyglądają tak
  samo), więc zagnieżdżenie adnotacji jest zagnieżdżeniem kodu.
- **Szybko na dużym kodzie.** Plik bez bajtów `@logic` odpada, zanim zostanie podzielony na linie; pliki są czytane
  i skanowane równolegle. Pomiary niżej.

To, co dodałby parser języka (dokładny przepływ sterowania, wywołanie, które naprawdę wywołuje), zostaje dla
opcjonalnych, ostrzejszych sprawdzeń tam, gdzie gramatyka istnieje; check pokrywa częste przypadki heurystykami
(`call`, którego linia już nie wywołuje celu, `if` na linii, która nie jest decyzją, decyzja bez adnotacji).

## Gdzie stoi adnotacja

Adnotacja to komentarz, którego tekst zaczyna się od `@logic` i spacji:

| Znak komentarza | Języki |
|---|---|
| `//` | Go, C, C++, C#, Java, JavaScript, TypeScript, Kotlin, Swift, Rust, Scala, Dart, PHP |
| `/* … */` | te same, jako komentarz blokowy zamknięty w tej samej linii |
| ` * ` | linia wewnątrz komentarza blokowego (`/** … */`, JSDoc) |
| `#` | Python, Ruby, shell, Perl, R, YAML, TOML, Elixir |
| `--` | SQL, Lua, Haskell, Ada |
| `<!-- … -->` | HTML, XML, szablony Vue i Svelte, Markdown |
| `;` | Lisp, Clojure, asembler, INI |
| `%` | Erlang, LaTeX, MATLAB |
| `'` | Visual Basic |

Znak komentarza stoi tuż przed `@logic` (spacje pomiędzy są dozwolone). `/*` i `<!--` trzeba zamknąć w tej samej
linii.

**Za co stoi.** Komentarz we własnej linii stoi za następną linią kodu pod nim (puste linie i inne komentarze są
pomijane); komentarz na końcu linii kodu stoi za tą linią. Generator przy każdym uruchomieniu wpisuje numer i tekst
tej linii do węzła; nikt ich nie pisze ręcznie.

**Zagnieżdżenie.** Adnotacja należy do najbliższego kontenera nad nią (`fn`, `if`, `loop`, `tx`, `catch`) o
mniejszym wcięciu i tylko dopóki trwa jego blok: blok kończy się na pierwszej linii kodu wciętej nie głębiej niż
linia kontenera. `else` należy do `if` nad nim o tym samym wcięciu. Tabulator liczy się jak cztery spacje.

## Gramatyka

W EBNF (ISO 14977); `ws` to spacja albo tabulator.

```ebnf
annotation  = opener , { ws } , "@logic" , ws , { ws } , body , [ { ws } , closer ] ;
opener      = "//" | "/*" | "*" | "#" | "--" | "<!--" | ";" | "%" | "'" ;
closer      = "*/" | "-->" ;
body        = ignore | statement ;
ignore      = "ignore" , [ ":" ] , { any character } ;
statement   = kind , { ws , { ws } , item } ;
kind        = "fn" | "from" | "act" | "call" | "if" | "else" | "loop" | "tx"
            | "catch" | "raise" | "end" | "error" ;
item        = text | target | attribute | word ;
text        = '"' , { any character - '"' } , '"' ;
target      = "->" , { ws } , ( name | text ) ;
attribute   = key , "=" , ( text | value ) ;
key         = letter , { letter | digit | "_" | "." } ;
value       = character - ( ws | '"' ) , { character - ws } ;
word        = name ;
name        = character - ( ws | '"' | "=" ) , { character - ( ws | "=" ) } ;
```

Cel będący kluczem kontraktu ze spacjami bierze się w cudzysłów: `-> "http:POST /v1/payments"`. Tekst nie ma
znaków ucieczki: nie zawiera `"`.

## Rodzaje

| Rodzaj | Słowo | Tekst | Cel | Atrybuty | Węzeł |
|---|---|---|---|---|---|
| `fn` | nazwa, wymagana (`Klasa.metoda` albo `funkcja`); może po niej stać `partial` | – | – | `start`, `entry`, `lane`, `el`, `partial` | otwiera funkcję, tor to część przed kropką |
| `from` | element modelu, wymagany | wymagany | – | `s`, `s.ID`, `only` | skąd przychodzi żądanie: tor tej osoby lub systemu i jego wywołanie |
| `act` | – | wymagany | – | `s`, `s.ID`, `only` | akcja |
| `call` | – | wymagany | wymagany | `into`, `s`, `s.ID`, `only` | wywołanie; logika celu idzie dalej w jego torze |
| `if` | – | wymagany (pytanie) | – | `then`, `else`, `v`, `ev`, `s`, `s.ID`, `only` | decyzja; zagnieżdżone adnotacje to gałąź `then` |
| `else` | – | – | – | – | druga gałąź `if` nad nim o tym samym wcięciu |
| `loop` | – | wymagany (warunek) | – | `s`, `s.ID`, `only` | pętla nad zagnieżdżonymi adnotacjami |
| `tx` | – | wymagany | – | `s`, `s.ID`, `only` | transakcja albo inny obszar |
| `catch` | – | – | – | `only` | obsługa błędów ostatniego `call` nad nim |
| `raise` | błąd, wymagany | opcjonalny | – | `up`, `s`, `s.ID`, `only` | funkcja wychodzi z błędem; działają `catch` wywołujących |
| `end` | `ok` albo `err`, opcjonalne (domyślnie `ok`) | opcjonalny | – | `s`, `s.ID`, `only` | koniec aktywności |
| `error` | błąd, wymagany | – | – | dowolne: `status`, `code`, `msg`, … | wartości, które błąd daje tekstom obsługi (`{status}`) |
| `ignore` | – | wolny tekst po `:` | – | – | linia celowo nie należy do logiki |

Atrybuty:

| Atrybut | Wartość | Znaczenie |
|---|---|---|
| `s=4,5` | liczby od 1, po przecinku | kroki sekwencji scenariusza, do których należy węzeł |
| `s.ID=2,11` | jak `s` | kroki tylko w scenariuszu `ID`, gdy funkcja obsługuje kilka |
| `only=ID,…` | id scenariuszy | adnotacja należy tylko do tych scenariuszy |
| `start=ID[:N],…` | id scenariuszy, numer części od 1 | funkcja zaczyna scenariusz (jego część `N`) |
| `entry=KLUCZ,…` | klucze kontraktów | klucze, po których inny kod (inne repozytorium) wywołuje tę funkcję |
| `into=NAZWA` | funkcja albo `none` | wywołanie wchodzi w tę funkcję (przez nierysowaną otoczkę) albo nie wchodzi |
| `then=`, `else=` | słowo | strażnicy gałęzi (domyślnie `tak`, `nie`) |
| `v=`, `ev=` | tekst | wariant błędu scenariusza, którym jest gałąź `then` (`else`) |
| `up=21,22` | liczby | kroki obsługi, przez które przechodzi `raise`, po kolei |
| `lane=`, `el=` | nazwa, element | tor funkcji, jej element Systemu, gdy model go nie znajduje |
| `partial` | `true` (albo samo słowo) | tylko część gałęzi funkcji należy do scenariuszy: bez ostrzeżeń o reszcie |

### Przykłady

```go
// @logic fn OrderService.Create start=zamowienie
func (s *OrderService) Create(ctx context.Context, user UserID, in NewOrderIn) (Order, error) {
	// @logic call "Wczytaj koszyk" -> Repository.LoadCart s=6
	items, err := s.repo.LoadCart(ctx, user)
	if err != nil { // @logic catch
		// @logic end err "{status} {code}"
		return Order{}, err
	}
	// @logic if "koszyk pusty?" v="Pusty koszyk"
	if len(items) == 0 {
		// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22
		return Order{}, ErrEmptyCart
	}
```

```python
# @logic error InvalidAmount status=422 code=invalid_amount
# @logic fn create_payment entry="http:POST /v1/payments"
def create_payment(request, db):
    # @logic if "kwota dodatnia?" then=nie else=tak v="Odmowa"
    if payment["amount"] <= 0:
        # @logic raise InvalidAmount "422 invalid_amount" s=6 up=7
        return {"error": "invalid_amount"}, 422
```

```html
<!-- @logic act "Formularz zamówienia" s=1 -->
<form @submit="submit">
```

## Walidacja

Ten sam kod sprawdza adnotacje wszędzie, gdzie są czytane. Każdy problem ma postać

```text
PLIK:WIERSZ:KOLUMNA: error|warning: KOMUNIKAT (PODPOWIEDŹ)
```

z kolumną błędnego słowa (w znakach) i podpowiedzią: składnią rodzaju albo słowem, o które prawdopodobnie chodziło.
Na przykład:

```text
api/orders/service.go:4:5: error: orphaned annotation: no @logic fn above it (open the function first, above its declaration: @logic fn Class.method)
api/orders/service.go:10:12: error: unknown kind "cal" (did you mean "call"? call "text" -> Class.method|"contract:key" [into=NAME|none] [s=N,…] [only=ID,…])
api/orders/service.go:12:30: error: act takes no attribute step (did you mean s=? act "text" [s=N,…] [only=ID,…])
```

**Gramatyka jednej adnotacji (błędy):** `@logic` sklejone z następnym słowem, brak rodzaju, nieznany rodzaj,
niezamknięty cudzysłów, komentarz blokowy niezamknięty w swojej linii, słowo, tekst lub cel, których rodzaj nie
przyjmuje, drugi tekst lub cel, brak wymaganej nazwy, tekstu lub celu, nieznany atrybut, atrybut podany dwa razy
lub bez wartości, kroki niebędące liczbami od 1, część `start`, która nie jest liczbą, dwukropek po rodzaju innym niż
`ignore`. Nieznany rodzaj, niezamknięty cudzysłów i sklejone `@logic` pomijają adnotację; pozostałe błędy ją
zostawiają, żeby jeden błąd nie osierocał adnotacji pod nią.

**Zagnieżdżenie (błędy i ostrzeżenia):** adnotacja poza każdym `fn` (osierocona), `fn` zagnieżdżone w innej
adnotacji, `else` bez `if` na swoim wcięciu, `catch` bez `call` nad nim, adnotacja bez linii kodu pod nią (błędy);
`if`, `loop` lub `tx` z pustym blokiem (ostrzeżenie: adnotacje, które miały do niego należeć, są wcięte nie głębiej
niż jego linia).

**Kod (potrzebny cały):** funkcja adnotowana dwa razy, klucz entry zajęty dwa razy, `call`, którego linia już nie
wywołuje celu (błędy); funkcja, do której nie dochodzi żaden scenariusz, wywołanie klucza kontraktu, którego nie
przyjmuje żadne entry, `raise` błędu bez deklaracji `error`, `if` lub `loop` na linii, która nim nie jest, decyzja
lub pętla w adnotowanej funkcji bez adnotacji (ostrzeżenia).

**Wobec modelu (z `--model`):** zapisana logika różna od wygenerowanej, krok scenariusza bez węzła, element kodu
modelu, którego nie deklaruje żadna linia.

### Gdzie działa

| Gdzie | Polecenie | Co |
|---|---|---|
| Agent po zmianie | `tenetmap-logic check --root . PLIK …` | podane pliki, każdy osobno: gramatyka, zagnieżdżenie, gałęzie |
| Hook pre-commit | `tenetmap-logic check --root . --staged` | pliki commita w wersji z indeksu; `scripts/pre-commit-logic.sh` to przykład, nic go nie instaluje |
| CI albo przed wysłaniem modelu | `tenetmap-logic check --root . --model units.json --strict` | wszystko, cały kod |
| Agenci i programy | każde z powyższych z `--json` | `{files, scenarios, errors, warnings, problems: [{file, line, col, level, message, hint}]}` |
| Serwer (TEN-71) | `logicgen.Validate(files)`, `logicgen.Check(files, model, read)` | ten sam raport dla kodu czytanego z repozytorium |

`check` kończy się kodem 1 przy błędzie, z `--strict` także przy ostrzeżeniu, i kodem 2, gdy nie może przeczytać
wejścia.

## Wydajność

`tenetmap-logic` na syntetycznym repozytorium (pliki Go, TypeScript i Python po 250 linii z `synth.py`; 16 CPU,
pliki w pamięci podręcznej systemu; mediana z pięciu uruchomień, szczyt pamięci):

| Repozytorium | Przed | Po |
|---|---|---|
| 486 000 linii, 1% plików z adnotacjami (`check`) | 0,03 s, 8 MB | 0,02 s, 9 MB |
| 537 000 linii, każdy plik z adnotacjami (`check`) | 0,13 s, 48 MB | 0,05 s, 46 MB |
| 4,9 mln linii, 1% z adnotacjami (`check`) | 0,30 s, 9 MB | 0,13 s, 16 MB |
| 5,4 mln linii, każdy plik z adnotacjami (`check`) | 1,41 s, 356 MB | 0,53 s, 406 MB |

Co przyspieszyło: pliki czyta pula wątków i odrzuca przed dzieleniem te bez `@logic`; katalogi spoza `--include`
i katalogi zależności (`.git`, `node_modules`, `vendor`, `dist`, `build`, `__pycache__`, `.venv`, `.hg`, `.svn`) nie
są w ogóle odwiedzane; każdy plik jest dzielony i skanowany raz dla generowania i sprawdzania razem (wcześniej dwa
razy), a pliki są skanowane równolegle. Pamięci podręcznej wyników po hashu pliku nie dodałem: całe repozytorium
pięciu milionów linii zajmuje pół sekundy, mniej niż odczyt takiej pamięci.
