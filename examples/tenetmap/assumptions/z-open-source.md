---
id: z-open-source
title: "Samodzielny projekt open source"
status: accepted
level: project
element: zg-produkt
place: "Założenia projektu"
---

# Samodzielny projekt open source

Licencja MIT. Brakujące funkcje i kolejność prac opisuje plan rozwoju.

## Co obowiązuje
- Tenetmap jest samodzielnym projektem open source na licencji MIT (plik `LICENSE`, pole `license` w `package.json`). Kod jest publiczny w repozytorium `github.com/arkadiusz-bach/tenetmap` (nazwa modułu Go).
- To, czego brakuje, i kolejność prac opisuje plan rozwoju (`docs/roadmap.md`, polska wersja `docs/roadmap.pl.md`), a bieżące decyzje — `docs/decisions.md`. Plan aktualizuje się po zakończeniu etapu albo zmianie decyzji.
- Kolejność etapów według planu: A (praca widoczna na mapie) — gotowe; C (panel, `tenetmap connect`, MCP) — podłączenie i protokół gotowe, zostały panel na dużej mapie i próba z Codex; E (wydanie 0.1.0) — licencja, język, migracje, CI i bezpieczeństwo gotowe, zostały wydania, dokumentacja dla nowych osób i demo; B (jeden model założeń i decyzji) — może wejść do 0.2; D (kod i GitHub) — najpierw pull requesty przy zadaniach, reszta po decyzji właściciela.
- Zasady prowadzenia prac z planu: każdy etap kończy się testami i przejściem listy odbioru w przeglądarce; zmiana schematu danych wchodzi z migracją i testem na kopii starszej bazy; Tenetmap nie zmienia repozytoriów projektów bez zgody właściciela.
- Kod pisze po angielsku, polskie tłumaczenie jest w `locales/pl.json`; dokumentacja jest po angielsku z polską wersją obok.

## Dlaczego
Tenetmap ma być otwartym narzędziem ogólnego zastosowania, które nowa osoba uruchamia i podłącza do swojego repozytorium bez pomocy autora. Licencja MIT i publiczny plan pozwalają innym korzystać z kodu, zgłaszać braki i wiedzieć, co jest planowane.

## Skutki dla kodu i agentów
- Nowe zależności muszą mieć licencję zgodną z MIT; informacje o licencjach bibliotek frontendu są w `web/app.js.LEGAL.txt`.
- Do repozytorium i obrazu nie mogą trafić tokeny, prywatne mapy ani dane z `.local/` (lista odbioru etapu E).
- Wersje 0.x działają lokalnie dla jednej osoby; interfejsu bez logowania nie wolno wystawiać w sieci (`docs/security.md`).

## Granice i wyjątki
- Brakuje jeszcze wydań (obraz w GitHub Container Registry, semver, `CHANGELOG.md`), `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md` i szablonów zgłoszeń.
- Plan wymienia pakiet `pipx` dla narzędzi CLI i mówi, że serwer korzysta tylko z biblioteki standardowej Pythona — to opis sprzed przejścia serwera na Go (2026-12-05); dziś CLI to programy Go instalowane przez `install.sh`, a serwer ma zależności Go, m.in. `modernc.org/sqlite`. Zgodność ich licencji z MIT (do weryfikacji).

## W kodzie
- `LICENSE:1` — tekst licencji MIT
- `package.json:4` — `"license": "MIT"`
- `go.mod:1` — moduł `github.com/arkadiusz-bach/tenetmap`
- `.github/workflows/ci.yml` — CI w GitHub Actions
