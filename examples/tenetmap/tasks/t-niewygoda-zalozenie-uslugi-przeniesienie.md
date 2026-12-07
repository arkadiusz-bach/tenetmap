# Niewygoda: założenia usługi nie da się przenieść do innej usługi

`t-niewygoda-zalozenie-uslugi-przeniesienie` · **To do**

- Created by: Claude · zgodność z kodem
- Priority: low
- Labels: niewygoda, model
- Map elements: [unit:f-srv-http-draft](../map.md#unit:f-srv-http-draft)

## Description

**Cel.** Gdy funkcjonalność przechodzi do innej usługi, jej założenie usługi można przenieść razem z nią jedną operacją, bez utraty historii i przypiętych zadań.

**Zakres.** `internal/store/unitchange.go` (`move`): operacja `move` działa dla kroków, funkcjonalności i założeń w obrębie tej samej usługi. Założenie przeniesione pod inną usługę kończy się odmową „{id} moves only under an element of the kind {kind}”. Zostaje usunięcie i dodanie na nowo, co zrywa historię elementu i kotwice zadań. Do decyzji przed zmianą: nowy adres założenia po przeniesieniu (adres zawiera usługę, np. `u-hdr/U-hdr-1`) i co z zadaniami przypiętymi do starego adresu.

**Skąd.** Szkic hooków (c8031e0c): funkcjonalności `f-hdr-start` i `f-hdr-prompt` przechodzą do Serwera, a założenie `u-hdr/U-hdr-1` o cienkich hookach zostaje przy mcp-headers, bo nie da się go przenieść.

## Acceptance criterion

Operacja `move` przenosi założenie usługi pod inną usługę w szkicu, a test Go pokazuje, że historia elementu i kotwice zadań wskazują nowy adres. Albo opis narzędzia mówi wprost, że to niemożliwe i jak zrobić to inaczej.

## Log

**2026-12-07 18:18 · Claude · zgodność z kodem** · created the task
