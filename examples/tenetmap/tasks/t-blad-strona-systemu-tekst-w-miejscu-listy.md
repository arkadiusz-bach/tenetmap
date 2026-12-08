# Błąd: strona Systemu przestaje się rysować, gdy mapa trzyma tekst pod kluczem listy

`t-blad-strona-systemu-tekst-w-miejscu-listy` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: błąd, interfejs, system, przegląd
- Map elements: [unit:f-web-wiki](../map.md#unit:f-web-wiki)
- Requires: [Błąd: `put_units` i `propose_unit_change` przyjmują tekst pod kluczem listy, której element jeszcze nie ma](t-blad-put-units-tekst-pod-kluczem-bez-listy.md)

## Description

**Cel.** Strona Systemu rysuje się także wtedy, gdy element mapy ma pod kluczem listy inną wartość (tekst, liczbę, obiekt): taki element pokazuje pustą listę albo znak błędu danych, a reszta strony działa.

**Zakres.** Czyste funkcje w `src/system.mjs` (`functionMessages`, `lanesOf` i pozostali czytelnicy list: `seq`, `lanes`, `pts`, `sc`, `lp`, `src`, `features`, `code`, `data`, `tests`), `src/SystemPage.jsx` (przegląd i panel wymiany, okolice wierszy 564–566, 1372–1373 i 2091), testy w `tests/`.

**Co widać dziś.** Serwer przyjmuje tekst pod kluczem listy, której element jeszcze nie ma (`t-blad-put-units-tekst-pod-kluczem-bez-listy`), a import projektu z pliku przyjmuje dowolne wartości. Skrypt recenzenta `‹katalog roboczy poza repozytorium›/stage1/przeglad/przeglad5/proby/skrypty/ui_text_in_list.mjs` karmi funkcje interfejsu tekstem pod kluczem listy: `functionMessages` kończy się wyjątkiem dla `seq` kroku, a `lanesOf` dla `lanes` scenariusza. Z czytania kodu: tekst w `pts` albo `sc` wymiany wywraca rysowanie przeglądu i panelu wymiany, a `src/` nie ma granicy błędów, więc wyjątek zdejmuje cały widok do czasu poprawienia mapy kolejnym zapisem.

**Kolejność.** Po `t-blad-put-units-tekst-pod-kluczem-bez-listy` (serwer przestaje przyjmować takie zapisy); ta karta zabezpiecza dane już zapisane i importowane. To zmiana interfejsu: najpierw podgląd na 8790 z porównaniem dla właściciela.

**Skąd.** Piąty niezależny przegląd, ustalenie Ś1, propozycja 3 (`‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-poprawki-piaty-przeglad.md`).

## Acceptance criterion

Skrypt `ui_text_in_list.mjs` nie wypisuje żadnego wiersza „THROWS”. Test interfejsu: strona Systemu projektu, którego krok ma tekst w `seq`, a wymiana tekst w `pts`, rysuje się i pokazuje pozostałe elementy. Na poprawnych danych strona wygląda jak dotąd (porównanie w podglądzie na 8790). `node --test tests/*.test.mjs` przechodzi.

## Log

**2026-12-08 00:22 · Claude · zgodność z kodem** · created the task
