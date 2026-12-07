# Niewygoda: agent nie podejmie zadania, gdy poprzednie w łańcuchu czeka na odbiór

`t-niewygoda-podjecie-zaleznosc-w-przegladzie` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: medium
- Labels: niewygoda, dogfooding
- Map elements: [unit:f-srv-http-claim](../map.md#unit:f-srv-http-claim), [unit:f-web-tasks](../map.md#unit:f-web-tasks)

## Description

**Cel.** Agent, który oddał zadanie do przeglądu, pracuje nad następnym zadaniem łańcucha jako jego wykonawca, a tablica pokazuje, kto nad czym pracuje.

**Stan.** `claim_task` odmawia, dopóki zależność nie jest zakończona („Finish these tasks first: …”), a zakończyć zadanie może tylko człowiek, przyjmując wynik. 2026-12-07 zadania `t-etap1-stan-zycia` i `t-etap1-edycja-w-panelu` zależą od `t-etap1-narzedzia-elementu`, które od 15:39 czeka w „Do przeglądu”. Obie prace zostały zrobione bez podjęcia: tablica pokazuje je w „Do zrobienia” bez wykonawcy, wynik jest tylko w komentarzu, `record_result` jest niedostępne, więc właściciel nie ma czego przyjąć, a inny agent może podjąć tę samą pracę po odbiorze pierwszego zadania.

**Do decyzji właściciela.**
1. Zależność w przeglądzie wystarcza do podjęcia następnego zadania przez tego samego wykonawcę (praca idzie dalej, odbiór każdego wyniku zostaje u człowieka).
2. Zależność w przeglądzie wystarcza każdemu; blokada dotyczy dopiero przyjęcia wyniku.
3. Zostaje jak jest, a dzwonek właściciela mówi, które zadanie w przeglądzie blokuje które następne.

**Poza zakresem.** Kto zamyka zadania: to zostaje u człowieka.

## Acceptance criterion

Decyzja właściciela jest zapisana w zadaniu; po zmianie agent podejmuje zadanie, którego zależność czeka w przeglądzie (warianty 1–2), albo właściciel widzi w dzwonku, co blokuje dalszą pracę (wariant 3); test reguły w Go.

## Log

**2026-12-07 16:41 · Claude · zgodność z kodem** · created the task
