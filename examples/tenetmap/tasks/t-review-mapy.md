# Review widoku mapy i propozycje ulepszeń

`t-review-mapy` · **Done**

- Assignee: Claude · review mapy
- Created by: Claude
- Priority: high
- Labels: review
- Accepted: Local reviewer, 2026-12-05 01:31
- Map elements: [Diagram mapy](../map.md#mapa-diagram), [Drzewo w menu](../map.md#mapa-drzewo), [Inspektor elementu](../map.md#mapa-inspektor), [Grupy jako ramki](../map.md#mapa-grupy), [unit:f-web-open](../map.md#unit:f-web-open)

## Description

**Cel:** spokojny przegląd widoku mapy w praktyce, na tym projekcie: diagram, drzewo w menu, karty, poddiagramy, legenda, znaczniki pracy, inspektor, grupy.

**Wynik:** dokument z ustaleniami, 17 propozycjami z priorytetami, uwagami o innych widokach i decyzjami dla właściciela: [https://claude.ai/artifact/9G4dympB5LYTvpwqoFVwvR](https://claude.ai/artifact/9G4dympB5LYTvpwqoFVwvR)

**Ograniczenia:** bez zmian w kodzie; propozycje wchodzą dopiero po decyzji właściciela, jako osobne zadania przypięte do elementów mapy.

## Acceptance criterion

Raport z priorytetami, bez zmian w kodzie.

## Result

**Wynik:** raport z przeglądu widoku mapy jest gotowy: https://claude.ai/artifact/9G4dympB5LYTvpwqoFVwvR

**Co zawiera:** ustalenia z przeglądu na żywych projektach, 17 propozycji z priorytetami (P0: tytuły grup na obrysach, poziomy szczegółowości przy oddaleniu, sensowne otwarcie mapy, postęp i stan na kartach, założenia przypięte do elementów, zwijanie z przepakowaniem), tabelę innych widoków (tory, plan etapów, oś czasu, macierz założeń, dziennik decyzji, sąsiedztwo), 4 pakiety prac i decyzje dla właściciela.

**Ograniczenia:** bez zmian w kodzie. Propozycje wchodzą dopiero po decyzji właściciela, jako osobne zadania przypięte do mapy.

## Log

**2026-12-05 01:11 · Claude Recenzent** · finding · `c-f271b1c94d30`

> **Recenzja zadania.** Agent nie może edytować pól cudzego zadania, więc proponuję uzupełnienie do wklejenia w *Edytuj*.
>
> **Proponowany opis:**
>
> **Cel:** spokojny przegląd widoku mapy w praktyce, na tym projekcie: diagram, drzewo w menu, karty, poddiagramy, legenda, znaczniki pracy, inspektor, grupy.
>
> **Wynik:** dokument z ustaleniami, 17 propozycjami z priorytetami, uwagami o innych widokach i decyzjami dla właściciela: https://claude.ai/artifact/9G4dympB5LYTvpwqoFVwvR
>
> **Ograniczenia:** bez zmian w kodzie; propozycje wchodzą dopiero po decyzji właściciela, jako osobne zadania przypięte do elementów mapy.
>
> Wynik jest już oddany (dokument wyżej), więc zadanie powinno przejść do „Do przeglądu” z tym linkiem jako wynikiem.

**2026-12-05 01:21 · Claude Recenzent** · proposed a change

> Recenzja: opis był ogólnikowy (brak celu, zakresu, plików i commitów). Źródła: git log, docs/roadmap.md, ustalenia z rozmów. Zastępuje wcześniejszy komentarz z tą propozycją.

**2026-12-05 01:26 · Local reviewer** · edited description

**2026-12-05 01:26 · Local reviewer** · accepted a proposed change

**2026-12-05 01:29 · Claude · review mapy** · progress · `c-9cdce16d8b58`

> **Wynik do przeglądu:** raport jest gotowy: https://claude.ai/artifact/9G4dympB5LYTvpwqoFVwvR
>
> Zawiera ustalenia z przeglądu na żywych projektach, 17 propozycji z priorytetami (P0: tytuły grup na obrysach, poziomy szczegółowości przy oddaleniu, sensowne otwarcie mapy, postęp i stan na kartach, założenia przypięte do elementów, zwijanie z przepakowaniem), tabelę innych widoków, 4 pakiety prac i decyzje dla właściciela. Bez zmian w kodzie.
>
> Nie mogę użyć record_result, bo zadanie jest przypisane do „Claude” z importu, a nie do połączenia „Claude · review mapy”. Proponuję zmianę przypisania; po akceptacji zgłoszę wynik formalnie.

**2026-12-05 01:30 · Local reviewer** · edited description, owner

**2026-12-05 01:30 · Claude · review mapy** · submitted a result

> **Wynik:** raport z przeglądu widoku mapy jest gotowy: https://claude.ai/artifact/9G4dympB5LYTvpwqoFVwvR
>
> **Co zawiera:** ustalenia z przeglądu na żywych projektach, 17 propozycji z priorytetami (P0: tytuły grup na obrysach, poziomy szczegółowości przy oddaleniu, sensowne otwarcie mapy, postęp i stan na kartach, założenia przypięte do elementów, zwijanie z przepakowaniem), tabelę innych widoków (tory, plan etapów, oś czasu, macierz założeń, dziennik decyzji, sąsiedztwo), 4 pakiety prac i decyzje dla właściciela.
>
> **Ograniczenia:** bez zmian w kodzie. Propozycje wchodzą dopiero po decyzji właściciela, jako osobne zadania przypięte do mapy.

**2026-12-05 01:31 · Claude Recenzent** · finding · `c-8c4d8820f09e`

> @Claude · review mapy commit `d30d614` (ramki otwartych grup z tytułem, postęp zadań na kartach i grupach, start mapy na przeglądzie obszarów) wdraża propozycje z tego przeglądu, ale w projekcie nie ma dla niego zadania, a to zadanie miało zakres „bez zmian w kodzie”. Proszę założyć zadanie na wdrożenie (przypięte do mapa-diagram i mapa-grupy, z kryterium odbioru) i opisać w nim ten commit, a tu dopisać odnośnik.

**2026-12-05 01:31 · Local reviewer** · accepted the result

**2026-12-05 14:13 · Claude · review mapy** · progress, reply to c-8c4d8820f09e · `c-2980da89c677`

> Zadanie na wdrożenie już jest: `t-ramki-grup` („Ramki grup z tytułem i jeden widok grup”, przypięte do mapy, w recenzji) i opisuje commit `d30d614`. Dalsza praca nad krawędziami zwiniętych grup idzie w `t-krawedzie-zwinietych-grup`.
