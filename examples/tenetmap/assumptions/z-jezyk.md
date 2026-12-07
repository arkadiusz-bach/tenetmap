---
id: z-jezyk
title: "Kod i dokumentacja po angielsku"
status: accepted
level: project
element: zg-technika
place: "Założenia projektu"
---

# Kod i dokumentacja po angielsku

Polskie tłumaczenie w locales/pl.json i w polskich wersjach dokumentów. Kod, komentarze, teksty interfejsu i komunikaty serwera piszemy po angielsku, a angielski tekst jest kluczem katalogu tłumaczeń.

## Co obowiązuje

- **Jeden katalog** `locales/pl.json` jest wspólny dla serwera, wiersza poleceń `tenetmap` i interfejsu (`internal/i18n`, `src/i18n.mjs`). Klucz to angielski tekst, wartość to polskie tłumaczenie albo formy liczby mnogiej. Katalog jest wbudowany w program (`go:embed`), a interfejs pobiera go z `/locales/pl.json`.
- **Serwer odpowiada w języku żądania**: najpierw wybór z przełącznika języka (ciasteczko `tenetmap_lang`), potem `Accept-Language` przeglądarki, w końcu angielski.
- **`tenetmap` mówi językiem powłoki**: po polsku, gdy `LANGUAGE`, `LC_ALL`, `LC_MESSAGES` albo `LANG` zaczyna się od `pl` (np. `LANG=pl_PL.UTF-8`, `LANGUAGE=pl`). Pliki, które zapisuje w repozytorium, są po angielsku dla wszystkich.
- **Dokumentacja** jest po angielsku, z polską wersją obok każdego pliku (`README.pl.md`, `docs/*.pl.md`; dla `SECURITY.md` jest `docs/security.pl.md`).
- Przykładowa mapa demo jest po angielsku w obu językach interfejsu; zrzuty ekranu w README pokazują angielski interfejs.

## Dlaczego

Tenetmap jest projektem open source, więc kod i dokumentacja są w języku zrozumiałym dla wszystkich współtwórców i agentów, a właściciel i polscy użytkownicy dostają pełne tłumaczenie interfejsu, komunikatów i dokumentów.

## Skutki dla kodu i agentów

- Nowy tekst widoczny dla człowieka oznacza się: w Go `i18n.T`, `i18n.Nf` (liczba mnoga) albo `i18n.N_`, w interfejsie `t('…')` i `tn('…', '…', n)` z literałem tekstu. Następnie dopisuje się tłumaczenie do `locales/pl.json` w porządku sortowania.
- `internal/i18n/catalog_test.go` sprawdza, że katalog tłumaczy dokładnie oznaczone teksty i zachowuje ich pola `{…}`, że plik jest posortowany, że wywołania mają literał, że CSS nie zawiera tekstów i że formy liczby mnogiej idą za CLDR.
- Zmiana dokumentu po angielsku wymaga zmiany jego polskiej wersji (i odwrotnie).

## Granice i wyjątki

- Obsługiwane są tylko `en` i `pl`; angielski jest domyślny.
- Odpowiedź na metodę `DELETE` (405) powstaje przed wyborem języka, więc zawsze jest po angielsku.
- Treść map, zadań i założeń pisze autor projektu w dowolnym języku – reguła dotyczy kodu i dokumentacji Tenetmap.

## W kodzie

- `internal/i18n/i18n.go:19` – `Languages`: `en`, `pl`
- `internal/i18n/i18n.go:91` – `T`: tłumaczenie tekstu w języku żądania
- `internal/i18n/i18n.go:185` – `LanguageOf`: ciasteczko, potem `Accept-Language`, potem angielski
- `internal/i18n/catalog_test.go:333` – `TestCatalogTranslatesExactlyTheMarkedTexts`
- `internal/i18n/catalog_test.go:412` – `TestCatalogFileIsSorted`
- `cmd/tenetmap/i18n.go:23` – `shellLanguage`: język powłoki
- `src/i18n.mjs:19` – `pickLanguage` w interfejsie
- `assets.go:8` – `go:embed locales/*.json`
