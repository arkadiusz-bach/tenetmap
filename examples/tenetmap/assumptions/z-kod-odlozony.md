---
id: z-kod-odlozony
title: "Powiązania kodu i PR są odłożone"
status: superseded
level: project
element: zg-produkt
place: "Założenia projektu"
superseded_by: z-kod-zgodny
---

# Powiązania kodu i PR są odłożone

Superseded by [System i kod są zgodne w obie strony](z-kod-zgodny.md).

Analiza wpływu zmian w kodzie i powiązania kodu z mapą były odłożone do decyzji właściciela (etap D). Od 7 grudnia 2026 zastępuje to założenie „System i kod są zgodne w obie strony” (`z-kod-zgodny`).

## Co obowiązywało
Do 2026-12-07 etap D planu („Kod i GitHub”) był odłożony, a jego termin wybierał właściciel. Odłożone były: powiązania kodu z mapą w pliku `.tenetmap/bindings.yml`, analiza lokalna `tenetmap impact --base main` z narzędziem MCP `get_change_impact` i filtrem **Wpływ tej zmiany**, kontrola w CI komentarzem w pull requeście, adaptery innych platform (GitLab, Jira, Azure DevOps) oraz GitHub App z webhookami. Agent nie mógł dodać `bindings.yml`, `tenetmap impact` ani `get_change_impact` bez decyzji właściciela. Pull requesty przy zadaniach działały już wtedy (tylko odczyt, od schematu 5), a widok **System** opisywał kod bez powiązania z diffem.

## Co to zastąpiło i dlaczego
Zastąpiło je założenie „System i kod są zgodne w obie strony” (`z-kod-zgodny`, 2026-12-07). Właściciel chce, żeby wszystko w kodzie było odwzorowane w Systemie i na odwrót. Kotwice kodu żyją teraz w Systemie jako ścieżka i symbol zamiast w pliku `.tenetmap/bindings.yml`, a skaner, kolejki i wpływ zmian powstają według planu etapów zgodności. Kontrola w CI, adaptery i GitHub App są nadal odłożone, teraz w nowym założeniu.

## Rationale

Zastąpione przez z-kod-zgodny: właściciel wybrał pełną zgodność kodu i Systemu w obie strony (plan z 7 grudnia 2026).
