# Model Systemu Tenetmap

[English](README.md) · Polski

`units.json` opisuje Tenetmap według jego kodu w formie sklepu testowego (`examples/sklep-testowy`): C4 od kontekstu
(właściciel, agenci, git, GitHub, programy claude i codex) przez kontenery systemu `tenetmap` (serwer, aplikacja w
przeglądarce, SQLite, polecenie `tenetmap`, `mcp-headers`, biblioteki wspólne, budowa i CI) do komponentów i tabel,
oraz 17 scenariuszy jako sekwencje kroków z gałęziami błędów i ramkami. Trzy z nich, `szkic`, `model` i `podjecie`,
mają też logikę w kodzie, na poziomie kodu.

Pisze go `build_units.py`. Z `old-units.json`, dawnego modelu według usług, bierze nazwy i założenia (`as`) dwunastu
usług, których id zostają, bo przypięte są do nich zadania i założenia, oraz pola dawnych widoków pięciu scenariuszy,
które zachowują id. Numerów linii nikt nie wpisuje: każda linia jest odszukiwana w źródle po kawałku jej tekstu, więc
poziom kodu i logika podają zawsze prawdziwe linie, a kawałek, którego już nie ma, zatrzymuje skrypt.

Model pomija `functions`, `sync`, `exchanges`, `participants`, `features` i `procs` usług: `put_units` zostawia
pominięte części takie, jakie są w mapie, więc dawne widoki działają do przełączenia.

## Odtworzenie

```sh
python3 examples/system-models/tenetmap/build_units.py
```

Wypisuje liczby i zapisuje `units.json` oraz `repin.json` (dawny adres → nowy, dla `../repin.py`).

## Sprawdzenie

Nigdy nie wysyłaj modelu bez `check_only`. Sprawdzenie nie wymaga tokenu i niczego nie zapisuje:

```sh
python3 -c 'import json; print(json.dumps({"units": json.load(open("examples/system-models/tenetmap/units.json")), "check_only": True}))' \
  | curl -s -H 'Origin: http://127.0.0.1:8792' -H 'Content-Type: application/json' \
      -X PUT http://127.0.0.1:8792/api/projects/tenetmap/units --data-binary @-
```

Odpowiedź musi mieć `"ok": true` bez błędów i ostrzeżeń; `kept` wymienia części, które zostają z mapy.

## Dawne adresy i ich następcy

Funkcja i jej kroki przechodzą do scenariusza, który ją zastępuje; proces albo wątek do scenariusza swojej jedynej
pracy, a gdy ma ich więcej, do swojej usługi. Usługi (`u-*`) zachowują adresy.

| Dawny adres | Nowy adres |
|---|---|
| `f-srv-main-start`, `k-srv-main-start-1` … `k-srv-main-start-5` | `w-start-serwera` |
| `f-srv-stop`, `k-srv-stop-1` … `k-srv-stop-2` | `w-start-serwera` |
| `f-srv-http-api`, `k-srv-http-api-1` … `k-srv-http-api-4` | `w-otwarcie` |
| `f-srv-http-claim`, `k-srv-http-claim-1` … `k-srv-http-claim-4` | `w-podjecie` |
| `f-srv-http-result`, `k-srv-http-result-1` … `k-srv-http-result-6` | `w-wynik` |
| `f-srv-http-draft`, `k-srv-http-draft-1` … `k-srv-http-draft-5` | `w-szkic` |
| `f-srv-http-rules`, `k-srv-http-rules-1` … `k-srv-http-rules-3` | `w-zalozenia` |
| `f-srv-http-wiki`, `k-srv-http-wiki-1` … `k-srv-http-wiki-3` | `w-wiki` |
| `f-srv-gh-sync`, `k-srv-gh-sync-1` … `k-srv-gh-sync-4` | `w-github` |
| `f-srv-asst-run`, `k-srv-asst-run-1` … `k-srv-asst-run-6` | `w-asystent` |
| `f-srv-login-codex`, `k-srv-login-codex-1` … `k-srv-login-codex-4` | `w-logowanie-codex` |
| `f-web-open`, `k-web-open-1` … `k-web-open-4` | `w-otwarcie` |
| `f-web-review`, `k-web-review-1` … `k-web-review-3` | `w-szkic` |
| `f-web-tasks`, `k-web-tasks-1` … `k-web-tasks-3` | `w-zadanie` |
| `f-web-wiki`, `k-web-wiki-1` … `k-web-wiki-3` | `w-wiki` |
| `f-web-asst`, `k-web-asst-1` … `k-web-asst-3` | `w-asystent` |
| `f-cli-scan`, `k-cli-scan-1` … `k-cli-scan-4` | `w-skan` |
| `f-cli-export`, `k-cli-export-1` … `k-cli-export-3` | `w-eksport` |
| `f-cli-connect`, `k-cli-connect-1` … `k-cli-connect-3` | `w-polaczenie` |
| `f-hdr-start`, `k-hdr-start-1` … `k-hdr-start-3` | `w-sesja` |
| `f-hdr-prompt`, `k-hdr-prompt-1` … `k-hdr-prompt-4` | `w-podpowiedz` |
| `f-srv-http-stop`, `k-srv-http-stop-1` … `k-srv-http-stop-3` | `w-podpowiedz` |
| `f-hdr-naglowki`, `k-hdr-naglowki-1` … `k-hdr-naglowki-3` | `w-sesja` |
| `p-srv-serve` | `u-srv` |
| `t-srv-stop` | `w-start-serwera` |
| `t-srv-main` | `w-start-serwera` |
| `t-srv-gh` | `w-github` |
| `t-srv-http` | `u-srv` |
| `t-srv-asst` | `w-asystent` |
| `t-srv-login` | `w-logowanie-codex` |
| `p-web-tab` | `u-web` |
| `t-web-ui` | `u-web` |
| `p-hdr-hookp` | `u-hdr` |
| `t-hdr-hook` | `w-sesja` |
| `p-cli-clip` | `u-cli` |
| `t-cli-cli` | `u-cli` |
| `w-sesja` | `w-sesja` (bez zmian) |
| `w-zadanie` | `w-zadanie` (bez zmian) |
| `w-szkic` | `w-szkic` (bez zmian) |
| `w-skan` | `w-skan` (bez zmian) |
| `w-asystent` | `w-asystent` (bez zmian) |
