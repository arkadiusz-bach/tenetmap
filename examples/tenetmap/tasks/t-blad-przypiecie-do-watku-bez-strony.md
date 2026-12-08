# Błąd: przypięcie do wątku, wymiany albo punktu styku otwiera „Tego elementu nie ma w modelu”

`t-blad-przypiecie-do-watku-bez-strony` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: błąd, interfejs, przegląd
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki), [unit:f-web-tasks](../map.md#unit:f-web-tasks)

## Description

**Cel.** Każdy adres elementu Systemu, do którego można przypiąć zadanie albo pytanie, otwiera stronę, na której ten element widać, z zaznaczonym elementem i jego panelem.

**Stan, sprawdzony 7.12.2026 w przeglądarce na prywatnej kopii (kod `da2f09b`).** Strony mają tylko usługa (`u-`), funkcjonalność (`f-`), krok (`k-`) i scenariusz (`w-`). Adres wątku (`#t-srv-http`), wymiany (`#x-agent-hdr`) i punktu styku (`#s-claim`) pokazuje „Tego elementu nie ma w modelu”, chociaż element jest w modelu. Kliknięcie przypięcia „Żądania HTTP” (`unit:t-srv-http`) w oknie zadania prowadzi właśnie tam. Na 8765 do tego wątku przypiętych jest sześć zadań, w tym `t-etap1b-budzet-kontekstu`. Adres procesu (`#p-srv-main`) po cichu otwiera przegląd usług.

**Zakres.** `src/system.mjs` (`routeOf`, `describe`: element zna już stronę, która go pokazuje, w polu `open`), `src/SystemPage.jsx` (wybór strony), `src/app.jsx` (`showUnit`). Adres bez własnej strony otwiera stronę z pola `open` i zaznacza element: wątek i proces na stronie usługi, wymianę na „Usługach i wymianach”, punkt styku na stronie swojej funkcjonalności albo wątku. Napis „Tego elementu nie ma w modelu” zostaje tylko dla adresu, którego naprawdę nie ma. Zmiana interfejsu idzie najpierw na podgląd.

**Skąd.** Drugi niezależny przegląd wyników z 7.12.2026 (punkt 5.4 raportu `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`), odtworzone przeze mnie skryptem `pinclick.py` i `pin.py`.

## Acceptance criterion

Na prywatnej kopii adresy `#t-srv-http`, `#x-agent-hdr`, `#s-<punkt styku>` i `#p-srv-main` otwierają stronę, na której element jest zaznaczony i ma otwarty panel. Kliknięcie przypięcia do wątku w oknie zadania prowadzi w to samo miejsce. Adres spoza modelu nadal pokazuje „Tego elementu nie ma w modelu”. Test funkcji, która wybiera stronę. Podgląd przed i po.

## Log

**2026-12-07 19:24 · Claude · zgodność z kodem** · created the task
