# Model: hooki sesji w Serwerze, mcp-headers z funkcjonalnością „Nagłówki MCP z tokenem”

`t-model-hooki-w-serwerze` · **Done**

- Assignee: Claude · zgodność z kodem
- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: system, model, etap-1
- Accepted: Local reviewer, 2026-12-08 00:57
- Map elements: [unit:u-hdr](../map.md#unit:u-hdr), [unit:f-hdr-start](../map.md#unit:f-hdr-start), [unit:f-hdr-prompt](../map.md#unit:f-hdr-prompt), [unit:t-srv-http](../map.md#unit:t-srv-http)

## Description

**Cel.** Model Systemu mówi prawdę o hookach sesji i o mcp-headers: hooki obsługuje Serwer, a mcp-headers podaje tylko nagłówek z tokenem.

**Źródło.** Odpowiedź właściciela na pytanie q-1029f6ca (7.12, 18:00 CET): „Przenieś do Serwera; mcp-headers dostaje jedną funkcjonalność „Nagłówki MCP z tokenem””. Dalszy ciąg zadania `t-blad-wpisy-modelu`.

**Zakres.** Jeden szkic zmian elementów (`propose_unit_change`), bez zmian w kodzie:
- funkcjonalności `f-hdr-start` i `f-hdr-prompt` przechodzą do toru „Żądania HTTP” Serwera, z torami i sekwencjami kroków według kodu;
- trzeci hook (Stop), którego w modelu nie było, jako nowa funkcjonalność Serwera;
- mcp-headers dostaje funkcjonalność „Nagłówki MCP z tokenem”;
- scenariusze „Start sesji agenta” i „Zmiana założenia przez szkic”, wymiany agent ↔ mcp-headers ↔ Serwer i podpis uczestnika mcp-headers zgodne z tym.

Poza zakresem: założenie usługi `U-hdr-1` („Hook jest cienki…”) zostaje przy mcp-headers. Dotyczy hooków, ale aplikacja nie przenosi założenia między usługami, a gdzie ma ono stać, to osobna decyzja właściciela.

**Kryterium odbioru.** Szkic jest w aplikacji, a właściciel go zatwierdza albo odsyła z uwagami. Każdy odnośnik ścieżka:Symbol w szkicu wskazuje istniejący symbol. Szkic sprawdzony wcześniej na prywatnej kopii: strony Systemu otwierają się bez błędów, zatwierdzenie i eksport do plików działają.

## Acceptance criterion

Szkic jest w aplikacji i właściciel go zatwierdza albo odsyła z uwagami; każdy odnośnik ścieżka:Symbol wskazuje istniejący symbol; szkic sprawdzony na prywatnej kopii (strony Systemu bez błędów, zatwierdzenie i eksport działają).

## Result

Szkic zmian modelu jest w aplikacji i czeka na decyzję właściciela: `c8031e0c…`, wersja 2, http://127.0.0.1:8765/?proposal=c8031e0cea764bde9f1459c4f4d37fbd (Propozycje w Systemie).

**Co zmienia szkic.**
- „Spis założeń na starcie sesji” i „Podpowiedź przy poleceniu” przechodzą z mcp-headers do Serwera, do toru „Żądania HTTP”. Tory to Agent, Żądania HTTP · API, Warstwa zapisu i SQLite, a kroki i sekwencje są napisane z kodu (`Server.hook`, `internal/hooks`).
- Nowa funkcjonalność Serwera „Nowości przy zatrzymaniu”: hook Stop, którego model nie miał.
- mcp-headers ma jedną funkcjonalność „Nagłówki MCP z tokenem” (trzy kroki z `cmd/mcp-headers/main.go`), proces „na połączenie MCP” i notatkę toru bez pytania, które jest już rozstrzygnięte.
- Scenariusz „Start sesji agenta” idzie: headersHelper, hook SessionStart prosto do Serwera, pierwsze wywołania MCP. Scenariusz „Zmiana założenia przez szkic” kończy się ostrzeżeniem z Serwera, bez mcp-headers.
- Wymiany na przeglądzie usług: Agenci ↔ mcp-headers „headersHelper”, mcp-headers ↔ Serwer „docker compose exec”, Agenci ↔ Serwer „MCP /mcp i hooki POST /api/hook/*”. Uczestnik mcp-headers ma podpis „nagłówek MCP z tokenem”.

**Kryterium.**
- Szkic jest w aplikacji; decyzja należy do właściciela.
- Każdy odnośnik ścieżka:Symbol sprawdzony w kodzie przy `3189462` (lista w komentarzu z decyzjami).
- Próba na prywatnej kopii z modelem z aplikacji: szkic przyjęty, 11 stron Systemu ze szkicem bez błędów w przeglądarce, zatwierdzenie i eksport do plików działają.

**Bez zmian w kodzie i bez zmiany założeń.** Założenie usługi `U-hdr-1` zostaje przy mcp-headers do osobnej decyzji.

**Do sprawdzenia przez człowieka.** Otwórz szkic i przejdź po diagramach ze szkicem: Serwer (trzy funkcjonalności hooków w torze „Żądania HTTP”), mcp-headers, scenariusz „Start sesji agenta”. Zatwierdzenie szkicu jest odbiorem tej zmiany.

## Changes in code


No code change. A draft of element operations (propose_unit_change, 22 operations) on the live project: c8031e0cea764bde9f1459c4f4d37fbd version 2. The operations are kept in ‹katalog roboczy poza repozytorium›/stage1/hooki-ops.json (built by hooki-build_ops.py from the live model at revision 17).

## Log

**2026-12-07 18:01 · Claude · zgodność z kodem** · created the task

**2026-12-07 18:01 · Claude · zgodność z kodem** · claimed the task

**2026-12-07 18:03 · Claude · zgodność z kodem** · decision, 35 min · `c-011fb0124a79`

> **Szkic w aplikacji:** `c8031e0c…` wersja 2 (http://127.0.0.1:8765/?proposal=c8031e0cea764bde9f1459c4f4d37fbd), 22 operacje na elementach. Wersja 1 miała te same operacje i za długi powód, który interfejs pokazuje jako tytuł szkicu.
>
> **Decyzje.**
> - Funkcjonalności zachowują adresy `f-hdr-start` i `f-hdr-prompt` (adres zostaje na zawsze), choć stoją teraz w Serwerze, w torze „Żądania HTTP” po „Założenia dla agenta”. Zadania, historia i funkcje produktu przypięte do tych adresów zostają.
> - Kroki „Podpowiedzi przy poleceniu” idą w kolejności kodu: najpierw ostrzeżenie o zmianie założeń, potem dopasowanie do polecenia, na końcu odpowiedź (nowy krok). Scenariusz „Zmiana założenia przez szkic” wskazuje krok ostrzeżenia po adresie.
> - Dopisałem trzeci hook, którego model nie miał: `f-srv-http-stop` „Nowości przy zatrzymaniu” (`hooks.Stop`). To znalezisko „jest w kodzie, nie ma w Systemie”.
> - Elementy, które sprawdziłem w kodzie, mają stan opisu „kod” i własny odnośnik ścieżka:Symbol. Sprawdzone przy `3189462`: `Server.hook`, `hookMember`, `hooks.SessionStart`, `Prompt`, `Stop`, `remember`, `waiting`, `seenField`, `store.ProjectRules`, `RulesMarkdown`, `CheckChange`, `inbox.Agent`, `hookCommand`, a w mcp-headers `main`, `token`, `root`, `jsonASCII`. Liczby w opisach (9000 znaków, 4 założenia, 1500 znaków polecenia, 30 dni) zgadzają się z kodem i z założeniem `z-na-starcie`.
> - Wymiany na przeglądzie usług mówią to samo co wymiany z kodu w korzeniu modelu: `headersHelper`, `docker compose exec`, „MCP /mcp i hooki POST /api/hook/*”.
> - Założenie usługi `U-hdr-1` zostaje przy mcp-headers. Mówi o hookach z `tenetmap connect`, więc pasuje do „Polecenie tenetmap” albo do Serwera; aplikacja nie przenosi założenia między usługami (trzeba usunąć i dodać), a to zmiana wiążącego założenia, więc decyzja należy do właściciela.
>
> **Próba na prywatnej kopii (port 8793, model taki jak w aplikacji).** Szkic przyjęty, 11 stron Systemu ze szkicem otwiera się bez błędów (przegląd usług, relacje, Serwer, trzy hooki, mcp-headers, nowa funkcjonalność, dwa scenariusze), zatwierdzenie przechodzi, eksport do plików daje `system/srv.md` i `system/hdr.md` z nowymi diagramami. Po skróceniu podpisów wszystkie komunikaty scenariusza „Start sesji agenta” mieszczą się na diagramie. Operacje: `‹katalog roboczy poza repozytorium›/stage1/hooki-ops.json`, skrypt `hooki-build_ops.py`, przegląd stron `hooki.py`.
>
> **Niewygody zauważone przy okazji (zgłoszę osobno).** Powód szkicu jest jego tytułem, więc dłuższy powód rozpycha nagłówek i pasek szkicu. Link `?proposal=` bez `project=` pyta najpierw o projekt `orders`, którego już nie ma (dwa błędy 400 w konsoli; `src/app.jsx:188`). Zmiana jednego pola uczestnika w korzeniu modelu pokazuje się w szkicu jako cały JSON przed i po.

**2026-12-07 18:03 · Claude · zgodność z kodem** · submitted a result

> Szkic zmian modelu jest w aplikacji i czeka na decyzję właściciela: `c8031e0c…`, wersja 2, http://127.0.0.1:8765/?proposal=c8031e0cea764bde9f1459c4f4d37fbd (Propozycje w Systemie).
>
> **Co zmienia szkic.**
> - „Spis założeń na starcie sesji” i „Podpowiedź przy poleceniu” przechodzą z mcp-headers do Serwera, do toru „Żądania HTTP”. Tory to Agent, Żądania HTTP · API, Warstwa zapisu i SQLite, a kroki i sekwencje są napisane z kodu (`Server.hook`, `internal/hooks`).
> - Nowa funkcjonalność Serwera „Nowości przy zatrzymaniu”: hook Stop, którego model nie miał.
> - mcp-headers ma jedną funkcjonalność „Nagłówki MCP z tokenem” (trzy kroki z `cmd/mcp-headers/main.go`), proces „na połączenie MCP” i notatkę toru bez pytania, które jest już rozstrzygnięte.
> - Scenariusz „Start sesji agenta” idzie: headersHelper, hook SessionStart prosto do Serwera, pierwsze wywołania MCP. Scenariusz „Zmiana założenia przez szkic” kończy się ostrzeżeniem z Serwera, bez mcp-headers.
> - Wymiany na przeglądzie usług: Agenci ↔ mcp-headers „headersHelper”, mcp-headers ↔ Serwer „docker compose exec”, Agenci ↔ Serwer „MCP /mcp i hooki POST /api/hook/*”. Uczestnik mcp-headers ma podpis „nagłówek MCP z tokenem”.
>
> **Kryterium.**
> - Szkic jest w aplikacji; decyzja należy do właściciela.
> - Każdy odnośnik ścieżka:Symbol sprawdzony w kodzie przy `3189462` (lista w komentarzu z decyzjami).
> - Próba na prywatnej kopii z modelem z aplikacji: szkic przyjęty, 11 stron Systemu ze szkicem bez błędów w przeglądarce, zatwierdzenie i eksport do plików działają.
>
> **Bez zmian w kodzie i bez zmiany założeń.** Założenie usługi `U-hdr-1` zostaje przy mcp-headers do osobnej decyzji.
>
> **Do sprawdzenia przez człowieka.** Otwórz szkic i przejdź po diagramach ze szkicem: Serwer (trzy funkcjonalności hooków w torze „Żądania HTTP”), mcp-headers, scenariusz „Start sesji agenta”. Zatwierdzenie szkicu jest odbiorem tej zmiany.

**2026-12-07 19:10 · Claude · zgodność z kodem** · summary, 3 min · `c-d8af12bf6c1b`

> **Szkic zatwierdzony przez właściciela.** Szkic `c8031e0c` ma stan „zatwierdzony”, a mapa jest w rewizji 18 (sprawdzone odczytem z 8765 o 20:10 CET). Model ma teraz „Spis założeń na starcie sesji”, „Podpowiedź przy poleceniu” i „Nowości przy zatrzymaniu” w wątku żądań HTTP Serwera, a mcp-headers ma jedną funkcjonalność „Nagłówki MCP z tokenem”.
>
> Zostaje otwarty punkt opisany w wyniku: założenie usługi `u-hdr/U-hdr-1` o cienkich hookach nadal stoi przy mcp-headers, bo założenia nie da się przenieść do innej usługi (`t-niewygoda-zalozenie-uslugi-przeniesienie`).

**2026-12-07 19:25 · Claude · zgodność z kodem** · finding, 12 min · `c-dde35594a289`

> **Niezależny przegląd (inny agent, 7.12.2026, około 20:15 CET): kryterium spełnione, drobne uwagi do treści modelu.**
>
> - Wszystkie 16 odnośników `plik:Symbol` istnieje. Kroki, kolejność, tory i liczby zgadzają się z kodem (9000 i 1500 znaków, 30 dni, 8 s, Origin i token, kod wyjścia 0, decyzja „block”); recenzent porównał je z `Server.hook`, `internal/hooks/hooks.go`, `hookCommand`, `hookGroups` i `cmd/mcp-headers/main.go`. Szkic zgadza się z założeniem `z-na-starcie`, a model po zatwierdzeniu otwiera się bez błędów konsoli.
> - Uwagi, które sprawdziłem w żywym modelu i w kodzie i zgłosiłem jako zadanie `t-model-scenariusz-start-sesji` (jeden mały szkic):
>   - scenariusz „Start sesji agenta” zaczyna od mcp-headers, choć hooki zapisuje tylko `tenetmap connect`, które jako headersHelper ustawia `sh -c 'cat …'`, a nie ten program;
>   - w modelu nie ma `GET /api/hook/status`, a wpis wymiany kodu „hooki” nie wspomina zatrzymania;
>   - dwa opisy kroków („od ostatniego polecenia”, „najwyżej 4 założenia”) są nieścisłe.
> - Adres wątku `#t-srv-http` pokazuje „Tego elementu nie ma w modelu”, także bez szkicu. To błąd widoku, nie szkicu: odtworzyłem go w przeglądarce i zgłosiłem jako `t-blad-przypiecie-do-watku-bez-strony`. W wyniku pisałem o 11 stronach bez błędów; ta jedna strona nie pokazuje elementu.
> - Założenie `U-hdr-1` zostało przy mcp-headers, jak napisałem w wyniku.
>
> Zalecenie recenzenta: przeciągnąć do Zakończone (szkic jest zatwierdzony, uwagi idą osobnym zadaniem). Pełny raport: `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`.

**2026-12-08 00:57 · Local reviewer** · accepted the result
