# Model: scenariusz „Start sesji agenta” łączy mcp-headers z hookami z `tenetmap connect`; nieścisłości opisu hooków

`t-model-scenariusz-start-sesji` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: model, system, przegląd
- Map elements: [unit:w-sesja](../map.md#unit:w-sesja), [unit:u-hdr](../map.md#unit:u-hdr), [unit:f-hdr-start](../map.md#unit:f-hdr-start), [unit:f-hdr-prompt](../map.md#unit:f-hdr-prompt)

## Description

**Cel.** Model Systemu mówi o starcie sesji agenta i o hookach to samo co kod.

**Stan (mapa w rewizji 18, po zatwierdzeniu szkicu `c8031e0c`).**
1. Scenariusz „Start sesji agenta” (`w-sesja`) zaczyna się od wywołania mcp-headers jako headersHelper, a potem pokazuje hook startu sesji. Hooki zapisuje tylko `tenetmap connect`, a ono jako headersHelper ustawia `sh -c 'cat …/headers/<projekt>--<klient>.json'` (`cmd/tenetmap/connect.go`, `helperCommand`), nie program mcp-headers. mcp-headers służy ręcznej konfiguracji z README. Scenariusz łączy więc dwie konfiguracje, które razem nie występują. Sprawdzone w żywym modelu i w kodzie.
2. W modelu nie ma `GET /api/hook/status` (`hooks.Sessions`, czyta je `tenetmap doctor`), a wpis wymiany kodu „hooki” mówi tylko o starcie sesji i poleceniu, bez zatrzymania (Stop). Sprawdzone w kodzie (`internal/server/server.go`, `internal/hooks/hooks.go`).
3. Dwa opisy kroków do sprawdzenia z kodem: „od ostatniego polecenia” (czas ostatniego kontaktu przesuwa każdy hook, także start i Stop: `remember`) oraz „najwyżej 4 założenia” (recenzent: identyfikatory cytowane w poleceniu dochodzą ponad limit, `internal/store/check.go`). Punktu o limicie sam jeszcze nie sprawdziłem.

**Zakres.** Jeden mały szkic przez `propose_unit_change`: scenariusz `w-sesja` bez mcp-headers albo z właściwym uczestnikiem, wpis wymiany kodu „hooki” z zatrzymaniem i stanem sesji, poprawione opisy kroków, w razie potrzeby krok albo funkcjonalność dla `GET /api/hook/status`. Każda zmiana po sprawdzeniu z kodem; szkic najpierw na prywatnej kopii.

**Poza zakresem.** Założenie `U-hdr-1`, które zostało przy mcp-headers (`t-niewygoda-zalozenie-uslugi-przeniesienie`).

**Skąd.** Drugi niezależny przegląd wyników z 7.12.2026 (punkt 5 raportu `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`).

## Acceptance criterion

Szkic jest w aplikacji i właściciel go zatwierdza albo odsyła z uwagami. Scenariusz „Start sesji agenta” pokazuje tylko to, co dzieje się po `tenetmap connect`. Każdy odnośnik ścieżka:Symbol wskazuje istniejący symbol. Szkic sprawdzony na prywatnej kopii (strony Systemu bez błędów).

## Log

**2026-12-07 19:24 · Claude · zgodność z kodem** · created the task
