# Błąd: szkicu nowego projektu nie da się otworzyć ani rozstrzygnąć w aplikacji

`t-blad-szkic-nowego-projektu-bez-widoku` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: high
- Labels: błąd, interfejs, przegląd
- Map elements: [unit:f-web-review](../map.md#unit:f-web-review), [unit:f-web-open](../map.md#unit:f-web-open)

## Description

**Cel.** Właściciel otwiera szkic projektu, którego jeszcze nie ma (agent wysyła go przez `propose_map_change` z `project_name`), widzi, co ten szkic założy, i może go zatwierdzić, odrzucić albo odesłać z uwagami.

**Stan, sprawdzony 7.12.2026 na prywatnej kopii (kod `da2f09b`).** Link `/?proposal=<id>` takiego szkicu, link z `review_url` (`/?project=<nowy>&proposal=<id>`) i pozycja w „Czeka na mnie” prowadzą na stronę Systemu projektu, którego nie ma. Przeglądarka dostaje trzy odpowiedzi 400 (`GET /api/projects/<nowy>/units?draft=<id>` i dwa razy `GET /api/projects/<nowy>/units/drafts`), a strona pokazuje tylko napis „Nie znaleziono mapy <nowy>.” i przycisk „Zamknij podgląd”. Nie ma treści szkicu ani przycisków decyzji. Na 8765 czekają cztery takie szkice: trzy `crease-porownanie-…-grupowanie-r9` i `zgloszenia-ad9915ae`.

Osobny, mniejszy przypadek z tego samego miejsca: adres z nieznanym projektem (`/?project=nothing`) daje dwie odpowiedzi 400 (`/units` i `/units/drafts`), zanim aplikacja otworzy pierwszy projekt.

**Zakres.** `src/app.jsx` (`showDraftInSystem`, `projectToOpen`), `src/SystemPage.jsx` (strona szkicu), w razie potrzeby odczyt szkicu nowego projektu po stronie serwera (`/api/projects/<id>/units?draft=`). Widok ma pokazać nazwę nowego projektu, autora, powód i to, co powstanie (elementy mapy, a gdy szkic niesie System, jego strony), z tym samym paskiem decyzji co przy zwykłym szkicu. Zmiana interfejsu idzie najpierw na podgląd.

**Poza zakresem.** Decyzja o czterech starych szkicach z 8765 (należy do właściciela).

**Skąd.** Drugi niezależny przegląd wyników z 7.12.2026 (punkt 4b raportu `‹katalog roboczy poza repozytorium›/stage1/przeglad/raport-5-wynikow-drugi-przeglad.md`), odtworzone przeze mnie w przeglądarce. Tak było także przed poprawką `27a7f51`; kryterium zadania `t-blad-domyslny-projekt-orders` obejmowało ten przypadek tylko dla szkiców istniejących projektów.

## Acceptance criterion

Na prywatnej kopii link do szkicu nowego projektu i pozycja w „Czeka na mnie” otwierają stronę z treścią szkicu i przyciskami decyzji, bez odpowiedzi 4xx w konsoli. Po zatwierdzeniu projekt istnieje i otwiera się, po odrzuceniu szkic znika z listy czekających. Adres `/?project=nothing` nie daje odpowiedzi 4xx. Test tej ścieżki. Podgląd przed i po.

## Log

**2026-12-07 19:24 · Claude · zgodność z kodem** · created the task
