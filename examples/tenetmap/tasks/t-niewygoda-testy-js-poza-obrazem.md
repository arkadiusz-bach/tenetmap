# Niewygoda: test JS przechodzi w repozytorium, a zatrzymuje budowanie obrazu

`t-niewygoda-testy-js-poza-obrazem` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, dogfooding
- Map elements: [unit:u-ci](../map.md#unit:u-ci)

## Description

**Cel.** Kto dodaje test JS, dowiaduje się przy zwykłych testach, że budowanie obrazu nie zobaczy pliku, który ten test czyta.

**Stan.** Etap `frontend` w `Dockerfile` uruchamia `node --test` na wybranych plikach: `src/`, `locales/`, `web/`, `tests/*.test.mjs` i trzy wymienione z nazwy tabele z `internal/store/testdata/`; `.dockerignore` przepuszcza tylko je. 2026-12-07 test `tests/systemStates.test.mjs` czytał tabele wspólne z testami Go: w repozytorium przechodził, a obraz przestał się budować, dopóki 5999ba0 nie dopisał plików w obu miejscach. CI buduje obraz, więc błąd wychodzi dopiero po wypchnięciu, a lokalnie przy wdrożeniu.

**Do rozważenia.** Test (Go albo JS), który zbiera pliki spoza `tests/` czytane przez testy JS i sprawdza, że `Dockerfile` je kopiuje, a `.dockerignore` przepuszcza; albo kopiowanie całego `internal/store/testdata/*.json` do etapu `frontend`.

## Acceptance criterion

Test JS czytający plik, którego budowanie obrazu nie kopiuje, kończy się czytelnym błędem w `go test ./...` albo w `node --test`, zanim ktokolwiek zbuduje obraz.

## Log

**2026-12-07 16:41 · Claude · zgodność z kodem** · created the task
