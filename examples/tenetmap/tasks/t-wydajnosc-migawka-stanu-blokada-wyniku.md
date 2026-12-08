# Wydajność: migawka stanu liczy blokadę wyniku od nowa dla każdego zadania w toku

`t-wydajnosc-migawka-stanu-blokada-wyniku` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: wydajność, system, przegląd
- Map elements: [unit:f-srv-http-api](../map.md#unit:f-srv-http-api), [unit:f-srv-http-result](../map.md#unit:f-srv-http-result)

## Description

**Cel.** Odczyt stanu aplikacji (`GET /api/state`, co 3–30 s z każdej otwartej karty przeglądarki) nie zwalnia wraz z liczbą zadań w toku i liczbą zmian mapy od ich podjęcia.

**Zakres.** `internal/store/anchors.go` (`boundChanges`, wiersze około 319–398: cofanie zatwierdzonych zmian mapy od punktu odniesienia zadania i drugie przejście do przodu dla elementów przeniesionych), `internal/store/project.go` (`UISnapshot`, które woła `TaskDrift` dla każdego zadania w toku, w przeglądzie albo zablokowanego), testy w `internal/store/lock_test.go`.

**Co widać dziś.** Poprawka `f9758c2` odtwarza dla każdego takiego zadania zbiór założeń z chwili podjęcia. Punkt odniesienia karty, która czeka na przegląd, nie przesuwa się, więc zmian do przejścia przybywa z każdą rewizją. Pomiar recenzenta (`TestP5BCostOfTheSnapshot`, mediana z 7 odczytów): 120 zadań i 200 zmian po podjęciu: 479 ms wobec 71 ms przed poprawką; 40 zadań i 40 zmian: 45 ms wobec 23 ms. Mój pomiar na `b607937`: 467 ms przy 200 zmianach i 51 ms bez zmian po podjęciu. Na dzisiejszych danych (kilkanaście kart w toku, rewizja 18) różnicy nie da się zmierzyć.

**Kierunek.** Do wyboru przy podjęciu: zapamiętać zbiór z punktu odniesienia przy zadaniu (albo wynik `TaskDrift` na rewizję mapy), liczyć stan mapy dla danej rewizji raz na migawkę zamiast raz na zadanie, albo liczyć dryf tylko dla zadań, których dotyczą zmiany zapisane w historii.

**Skąd.** Piąty niezależny przegląd, ustalenie N1 (`‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`); koszt wprowadziła poprawka `t-blad-blokada-wyniku-przeniesienia-i-kotwice`.

## Acceptance criterion

W próbie `TestP5BCostOfTheSnapshot` z `P5_COST_TASKS=120 P5_COST_MOVES=200` (`zz_p5_b_more_test.go` w `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/`) migawka po 200 zmianach trwa najwyżej dwa razy dłużej niż bez zmian po podjęciu (dziś 467 ms wobec 51 ms). Testy blokady w `internal/store/lock_test.go` i próby `TestP5BCriterion…` nadal przechodzą. `go test ./...` przechodzi.

## Log

**2026-12-08 00:22 · Claude · zgodność z kodem** · created the task
