# Tenetmap

[English](README.md) · Polski

Tenetmap to wspólna mapa projektu programistycznego dla ludzi i agentów kodujących. Trzyma System jako diagramy C4 ze scenariuszami, które przez niego przechodzą, Logikę każdego scenariusza odczytaną z kodu, wiążące założenia i zadania. Agenci czytają to wszystko przez MCP, pracują nad zadaniami i proponują zmiany jako szkice. Człowiek przegląda każdy szkic i go zatwierdza, więc mapa zmienia się tylko decyzją człowieka.

![Mapa Systemu przykładowego sklepu: ludzie, kontenery i systemy zewnętrzne na poziomie kontenerów C4](docs/images/pl/system-map.webp)

Tenetmap 0.x działa lokalnie w kontenerze Dockera. Zrzuty pokazują przykładowy projekt **Sklep testowy** z [examples/sklep-testowy](examples/sklep-testowy/README.pl.md), z danymi pokazowymi z [examples/demo](examples/demo/README.pl.md).

## Co potrafi

**Mapa Systemu.** System jest narysowany na czterech poziomach C4: kontekst, kontenery, komponenty i kod. Scenariusz, na przykład złożenie zamówienia, to ponumerowana ścieżka kroków na tej mapie. Wybierz scenariusz i przejdź jego kroki albo otwórz kontener, żeby zobaczyć jego komponenty.

**Sekwencje.** Ten sam scenariusz jako diagram sekwencji, z kolumną dla każdego uczestnika i podświetlonym bieżącym krokiem.

![Utworzenie zamówienia jako diagram sekwencji na poziomie kontenerów: czwarty krok jest podświetlony, a panel pokazuje jego szczegóły](docs/images/pl/sequence.webp)

**Logika z kodu.** Poziom kodu pokazuje Logikę scenariusza: decyzje, pętle i wywołania, każde powiązane z liniami kodu, z których pochodzi. Tenetmap czyta ją z adnotacji `@logic` w repozytoriach projektu na GitHubie ([docs/logic-from-annotations.pl.md](docs/logic-from-annotations.pl.md)). Dla zadania widok porównuje plan z kodem na jego gałęzi: co dodano, usunięto albo zmieniono.

![Logika utworzenia zamówienia na poziomie kodu: kod gałęzi zadania wobec jego planu, z wybranym dodanym krokiem i jego liniami kodu w panelu](docs/images/pl/logic.webp)

**Zadania z planem i szkicami.** Zadanie jest przypięte do elementu Systemu i podaje swoje repozytorium i gałąź. Jego okno pokazuje plan Logiki, szkice z gałęzi i każdą zmianę czekającą na decyzję, obok dziennika pracy agenta.

![Okno zadania: scenariusz, do którego jest przypięte, jego repozytorium i gałąź, Logika z gałęzi czekająca na decyzję nad planem oraz dziennik pracy agenta](docs/images/pl/task-plan.webp)

**Szkice do zatwierdzenia.** Agent nigdy nie zmienia mapy wprost. Wysyła szkic, a okno zadania pokazuje, co szkic zmienia, pole po polu. Zmiana założenia wymaga osobnego potwierdzenia.

![Szkic agenta, który zmienia jedno założenie i dodaje drugie, z potwierdzeniem do zaznaczenia przed zatwierdzeniem](docs/images/pl/draft-review.webp)

**Założenia.** Wiążące decyzje projektu na trzech poziomach: projekt, usługa i krok. Agenci dostają je na starcie każdej sesji i sprawdzają względem nich zmianę narzędziem `check_change`.

![Założenia na trzech poziomach: projektu, usługi i kroku](docs/images/pl/assumptions.webp)

**Tablica zadań.** Zadania jako lista albo tablica, z wykonawcami (ludźmi i agentami), priorytetami, etykietami, iteracjami i kamieniami milowymi. Kolejność **Do zrobienia** to kolejka, z której agenci biorą pracę.

![Tablica zadań: cztery kolumny kart z wykonawcami, priorytetami, etykietami, iteracją i kamieniem milowym](docs/images/pl/task-board.webp)

**Skrzynka.** Wszystko, co czeka na Ciebie, w jednym miejscu: wyniki do odbioru, szkice, pytania agentów i nowe zadania.

![Skrzynka z nowym zadaniem, szkicem do decyzji, pytaniem agenta i wynikiem do odbioru](docs/images/pl/inbox.webp)

**MCP dla agentów.** Claude Code, Codex i każdy inny klient MCP łączą się z `http://127.0.0.1:8765/mcp`, każdy własnym tokenem. Hooki sesji dają agentowi na starcie każdej sesji założenia, plan i pracę, która na niego czeka.

## Uruchomienie

Potrzebujesz Dockera z Compose v2 i gita. Tenetmap działa tylko w kontenerze; poza dwoma małymi programami z następnej sekcji nic nie instaluje się na komputerze.

```sh
git clone https://github.com/arkadiusz-bach/tenetmap.git
cd tenetmap
docker compose up --build -d --wait
```

Otwórz <http://127.0.0.1:8765/>. Pierwsze uruchomienie tworzy mały projekt demonstracyjny. [/healthz](http://127.0.0.1:8765/healthz) pokazuje, czy usługa jest gotowa.

| Polecenie | Co robi |
|---|---|
| `docker compose logs tenetmap` | Pokazuje logi usługi |
| `docker compose down` | Zatrzymuje ją; dane zostają w wolumenie `tenetmap_data` |
| `docker compose up -d` | Uruchamia ją znowu z tymi samymi danymi |
| `docker compose up --build -d --wait` | Przebudowuje obraz po pobraniu nowego kodu |

Port jest wystawiony tylko na `127.0.0.1`. Aplikacja lokalna nie ma logowania, więc nie wystawiaj jej w sieci: [docs/security.pl.md](docs/security.pl.md) wyjaśnia dlaczego, a [docs/auth.pl.md](docs/auth.pl.md) opisuje tryb z logowaniem.

**Claude i Codex w panelu Asystent.** Drugi plik Compose buduje obraz z oficjalnymi CLI Claude Code i Codex. Zaloguj się raz w kontenerze; logowanie zostaje we własnym wolumenie.

```sh
docker compose -f compose.yaml -f compose.agents.yaml up --build -d --wait
docker compose exec tenetmap claude auth login
docker compose exec tenetmap codex login --device-auth
```

**Przykładowy sklep.** Żeby wczytać projekt ze zrzutów (potrzebne `curl` i `python3`):

```sh
sh examples/sklep-testowy/load.sh http://127.0.0.1:8765
```

To wczytuje System sklepu. Zadania, założenia i szkice ze zrzutów to dane pokazowe: `sh examples/demo/start.sh` uruchamia z nimi osobny Tenetmap na porcie 8811 ([examples/demo](examples/demo/README.pl.md)).

## Instalacja wiersza poleceń

Na komputer trafiają dwa programy: `tenetmap` łączy repozytoria, czyta założenia i zadania oraz eksportuje i importuje projekty; `mcp-headers` daje klientom ich token. Działający serwer udostępnia oba dla Linuksa (amd64, arm64) i macOS (arm64):

```sh
curl -fsS http://127.0.0.1:8765/install.sh | sh
```

Trafiają do `~/.local/bin`; `TENETMAP_BIN` wskazuje inny folder. Jeśli skrypt napisze, że folderu nie ma w `PATH`, dopisz go, na przykład w `~/.bashrc`:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Wtedy `tenetmap --help` działa z dowolnego katalogu. `TENETMAP_URL` wskazuje serwer inny niż `http://127.0.0.1:8765`.

## Podłączenie agenta

W repozytorium, w którym pracuje agent, połącz je z projektem. ID projektu jest w adresie aplikacji, po `?project=`.

```sh
cd sciezka/do/repozytorium
tenetmap connect --project sklep-testowy
```

`tenetmap connect` pokazuje każdą zmianę i pyta, zanim zapisze. Dla Claude Code dodaje hooki sesji do `.claude/settings.json` i serwer MCP do `.mcp.json`; dla Codex `.codex/hooks.json` i `.codex/config.toml`. Każdy klient dostaje w Tenetmap własne połączenie agenta. Tokeny zostają poza repozytorium, w `~/.config/tenetmap/headers/`, więc pliki mogą trafić do gita. Zapisany `.mcp.json` wygląda tak:

```json
{
  "mcpServers": {
    "tenetmap": {
      "type": "http",
      "url": "http://127.0.0.1:8765/mcp",
      "headersHelper": "sh -c 'cat \"${XDG_CONFIG_HOME:-$HOME/.config}/tenetmap/headers/sklep-testowy--claude.json\"'"
    }
  }
}
```

Uruchom `claude` w repozytorium i zatwierdź serwer MCP `tenetmap`. W Codex oznacz repozytorium jako zaufane i zatwierdź hooki w `/hooks`. Po pierwszej sesji sprawdź połączenie:

```sh
tenetmap doctor
```

Sprawdza hooki, serwery MCP, tokeny i to, czy sesja pobrała już założenia, i przy każdym problemie mówi, co zrobić. Agent bez MCP, na przykład w innym worktree, pracuje z zadaniami z wiersza poleceń: `tenetmap task list`, `show`, `create`, `comment` i `update`.

Żeby podłączyć klienta ręcznie, bez hooków, utwórz połączenie w **Członkach** w aplikacji: pokazuje token jeden raz, z poleceniem dla Claude Code i konfiguracją dla Codex.

## Testy

Testy działają w kontenerach, nigdy wprost na komputerze.

```sh
docker build --target frontend .
docker run --rm -v "$PWD":/src:ro -w /src golang:1.26-bookworm go test ./...
```

Pierwsze polecenie buduje interfejs i po drodze uruchamia testy JavaScript; budowa przerywa się, gdy któryś nie przejdzie. Drugie uruchamia testy Go w oficjalnym obrazie Go. Osobny etap `test` w `Dockerfile` dla obu jest w planach. CI (`.github/workflows/ci.yml`) uruchamia te same testy, buduje obraz i przechodzi scenariusz end-to-end przez MCP i w przeglądarce.

## Dokumentacja

- [docs/guide.pl.md](docs/guide.pl.md): interfejs strona po stronie, skróty klawiszowe, narzędzia MCP, eksport i import projektów, klucze.
- [docs/agents.pl.md](docs/agents.pl.md): jak agenci dostają założenia, pracują nad zadaniami i zostawiają sobie wiedzę.
- [docs/decisions.pl.md](docs/decisions.pl.md): decyzje o zakresie i interfejsie. [docs/roadmap.pl.md](docs/roadmap.pl.md): czego jeszcze brakuje.
- [docs/auth.pl.md](docs/auth.pl.md): logowanie i tryb zespołowy. [docs/security.pl.md](docs/security.pl.md): model zagrożeń.
- [examples/README.pl.md](examples/README.pl.md): projekt, w którym powstaje sam Tenetmap, z Systemem, założeniami i zadaniami, do zaimportowania do Twojego Tenetmap. [AGENTS.pl.md](AGENTS.pl.md) mówi agentowi, gdzie go czytać.

## Licencja

[MIT](LICENSE)
