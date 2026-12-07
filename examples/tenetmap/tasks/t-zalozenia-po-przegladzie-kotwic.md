# Założenia zgodne z kodem po przeglądzie: z-przypiete, z-zmiana-zalozen, z-kod-zgodny

`t-zalozenia-po-przegladzie-kotwic` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: system, przegląd
- Map elements: [unit:f-srv-http-rules](../map.md#unit:f-srv-http-rules)

## Description

**Cel.** Tekst trzech wiążących założeń mówi to samo, co robi kod i co zdecydował właściciel.

**Zakres.** Jeden szkic zmiany założeń do decyzji właściciela:

1. `z-przypiete` („Granice i wyjątki”) mówi, że adres `unit:` „nie jest sprawdzany: zadanie zachowuje adres, nawet gdy model go już nie ma”. Kod od `t-blad-kotwica-unit` odrzuca adres, którego nie ma w Systemie, i nie pozwala usunąć elementu z otwartym zadaniem.
2. `z-zmiana-zalozen` opisuje ponowne sprawdzenie wyniku tylko dla „elementów, do których przypięto zadanie”. Kod obejmuje też elementy nad i pod przypiętym elementem Systemu (usługa, wątek, funkcjonalność, kroki).
3. `z-kod-zgodny` zawiera zdanie „Agent nigdy nie zatwierdza własnego szkicu Systemu”, a `z-czlowiek-zatwierdza` i `z-token` zostawiają wyjątek `approve` w `put_units` na czas przebudowy (decyzja właściciela z 7.12.2026, 14:11 CET).

Szkic przygotować po poprawce `t-blad-blokada-wyniku-nowy-krok`, żeby punkt 2 opisywał ostateczne zachowanie.

**Skąd.** Niezależny przegląd wyników `t-blad-kotwica-unit` i `t-blad-put-units-500` z 7.12.2026.

## Acceptance criterion

W aplikacji jest szkic zmiany tych trzech założeń z krótkim uzasadnieniem, a właściciel go zatwierdził albo odrzucił. Po zatwierdzeniu żadne z trzech zdań nie przeczy kodowi ani decyzji z 14:11 CET.

## Log

**2026-12-07 18:50 · Claude · zgodność z kodem** · created the task
