# Praca nad Tenetmap z agentem

[English](AGENTS.md) · Polski

Tenetmap planuje się i buduje w Tenetmap: projekt `tenetmap` zawiera jego System (usługi, funkcje i kroki powiązane z kodem), obowiązujące założenia i zadania. Przeczytaj je, zanim zmienisz kod.

## Gdzie jest kontekst

1. **Twoje Tenetmap, przez MCP.** Raz wczytaj przykład (`examples/README.pl.md`), potem `tenetmap connect --project tenetmap` w tym repozytorium. Używaj `get_rules` dla obowiązujących założeń, `get_units` z `outline: true`, `list_units` i `get_unit` dla Systemu, `list_work` i `get_task` dla zadań oraz `check_change` przed zmianą. Zmiany projektu proponuj jako szkice (`propose_unit_change` dla elementów Systemu); zatwierdza je człowiek.
2. **Bez Tenetmap, pliki.** `examples/tenetmap/` to kopia tylko do odczytu: najpierw `assumptions.md` (stan *accepted* wiąże pracę), potem `tasks.md` i plik zadania, a dla Systemu `system.md` z `system/` (diagramy usług, wymian i funkcji), `map.md` albo `project.json`. Pierwsza linia jej `README.md` podaje rewizję; kopia może być starsza niż kod.

## Zasady repozytorium

- Zadanie ma cel, zakres i kryterium odbioru; postęp, decyzje i wyniki (commity, testy) zapisuj w komentarzach zadania.
- Gdy obraz pokaże coś lepiej niż tekst (błąd w interfejsie, wygląd zmiany, wynik widoku), dołącz zrzut ekranu: `add_attachment` w MCP zwraca Markdown do wstawienia w `comment_task` albo w wynik, a ludzie wklejają zrzut Ctrl+V. Zrzut, który pokazuje problem nowego zadania, należy do jego opisu: dołącz go zaraz po założeniu zadania i zaproponuj opis z nim, póki zadanie czeka na właściciela, bo późniejsza zmiana opisu wymaga zatwierdzenia właściciela. Zrzuty z postępu i wyników dodawaj w komentarzach, kiedy tylko pomagają; nic ich nie blokuje. Zrzut mówi więcej niż sto linii opisu.
- Założenia zmieniają się tylko przez szkic zatwierdzony przez człowieka. Nie edytuj ręcznie `examples/tenetmap/`; odświeżaj go skryptem `examples/update-tenetmap.sh`.
- Go: `go test ./...`. Frontend: `node --test tests/*.test.mjs` i build esbuild (zob. `Dockerfile`). Teksty interfejsu są w kodzie po angielsku, a po polsku w `locales/pl.json`, posortowane według klucza.
- Dokumentacja jest po angielsku, z wersją polską obok (`*.pl.md`).
- Zmiana interfejsu trafia najpierw do podglądu: `sh scripts/podglad.sh <gałąź>` uruchamia ją na http://127.0.0.1:8790 ze świeżą kopią danych, a `sh scripts/podglad_porownanie.sh CONFIG.json` robi stronę porównania z działającą aplikacją (http://127.0.0.1:8791). Na 8765 wdraża się ją dopiero po akceptacji właściciela. Zmiany bez widocznego efektu (backend, testy) nie potrzebują podglądu. Każda inna kopia aplikacji na tym samym komputerze działa z `TENETMAP_GITHUB=off` albo z atrapą GitHuba (`TENETMAP_GITHUB_API`), tak jak podgląd: GitHub daje jednemu adresowi 60 zapytań na godzinę, a kopia, która go czyta, zostawia aplikację na 8765 bez pull requestów.

[docs/agents.pl.md](docs/agents.pl.md) wyjaśnia, jak agenci dostają założenia z projektu, a [docs/decisions.pl.md](docs/decisions.pl.md) decyzje o zakresie i interfejsie.
