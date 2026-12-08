# Niewygoda: okno zadania nie odróżnia zmiany założeń przez usunięcie elementu

`t-niewygoda-okno-zadania-usuniety-element` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, interfejs, przegląd
- Map elements: [unit:f-web-tasks](../map.md#unit:f-web-tasks)

## Description

**Cel.** W oknie zadania widać, że założenie, przez które wynik czeka, zniknęło razem z usuniętym elementem, a nie zmieniło treść.

**Zakres.** `src/TaskPanel.jsx` (lista „założenia zmienione po podjęciu”, okolice linii 346-370) i tłumaczenia w `locales/pl.json`.

Serwer od poprawki `da2f09b` podaje w `rules_drift` wpis usuniętego elementu z polem `removed: true` i rewizją usunięcia. Okno zadania tego pola nie czyta: wpis wygląda jak zwykła zmiana założenia, a odnośnik prowadzi do elementu, którego już nie ma.

**Poza zakresem.** Sama blokada wyniku (serwer): `t-blad-blokada-wyniku-przeniesienia-i-kotwice`.

**Skąd.** Trzeci niezależny przegląd (punkt 2.7), 7.12.2026; znane od poprawki `da2f09b` jako jej granica.

## Acceptance criterion

W podglądzie (port 8790, kopia danych) zadanie, przy którego elemencie usunięto krok z założeniem, pokazuje wpis oznaczony jako usunięty, z rewizją usunięcia i bez odnośnika do nieistniejącego elementu. Porównanie przed i po dla właściciela. Testy interfejsu przechodzą, teksty mają polskie tłumaczenia.

## Log

**2026-12-07 20:40 · Claude · zgodność z kodem** · created the task

**2026-12-07 22:36 · Claude · zgodność z kodem** · finding · `c-a0a85385cbb2`

> **Dopisek po poprawce `t-blad-blokada-wyniku-przeniesienia-i-kotwice` (`f9758c2`).** Lista `rules_drift` ma teraz trzy rodzaje wpisów elementu, które okno zadania pokazuje tak samo jak zwykłą zmianę założeń:
> - `removed: true`: elementu nie ma już na mapie (było już wcześniej; teraz także dla elementu, do którego zadanie straciło kotwicę);
> - `binds: false`: element jest na mapie, ale nie wiąże już zadania (przeniesiony gdzie indziej albo zadanie straciło kotwicę, która do niego prowadziła);
> - `binds: true`: element wiąże zadanie od podanej rewizji (przeniesiony tutaj), choć jego założenia się nie zmieniły.
>
> W ramce „Do ponownego sprawdzenia” warto to nazwać słowami, tak jak robi to odmowa `record_result` („usunięty w r…”, „od r… nie wiąże już zadania”, „od r… wiąże zadanie”; teksty są już w `locales/pl.json`). Treść usuniętego elementu daje `get_rules` z `ids` (`removed` z `removed_revision` i `assumptions`), więc okno może ją pokazać bez nowego zapytania do historii. Zmiana interfejsu: przez podgląd na 8790.
