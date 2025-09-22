---
title: Fluxibri Open Source Financial Plan
summary: 18-month runway plan for the energy-aware Fluxibri cooperative.
updated: 2025-10-02
---

# Fluxibri Open Source Financial Plan
*Ein wandernder Kolibri tastet die Luftströme, bevor er hoch aufsteigt.*

Fluxibri startet als offene Genossenschaft, die Hardware-nahen KI-Betrieb mit lokaler Energie koppelt. Dieses Dokument bündelt Annahmen, Einnahmequellen und Kostenrahmen für die ersten 18 Monate, abgestimmt auf ein MVP mit Fluxi Kiosk und Energy-Manager. Der Plan ergänzt `Investor_Financial_Plan.md` um eine Gemeinschafts-perspektive und dient als Arbeitsgrundlage für Förderanträge und Mitgliedergespräche.

Takeaway: Wir benötigen klare Leitplanken, damit Community-Beiträge, Fördermittel und Produktumsätze synchron laufen, während die Plattform weiter frei entwickelt wird.

## Revenue Streams & Assumptions
*Ein summender Kolibri zählt jede Blüte entlang des Flugpfads.*

- **Mitgliedsbeiträge:** 120 zahlende Genoss:innen im Monat 1 zu je EUR 25, Wachstumsziel 240 Mitglieder bis Monat 18 (lineares Wachstum).
- **Service-Abos:** 80 produktive Nodes zu je EUR 49/Monat ab Monat 4 (nach Beta). Marketing-Conversion zielt auf 180 Nodes bis Monat 18.
- **Fluxi Kiosk Bundles:** Hardware+Support-Pakete zu EUR 1,200 mit 40% Bruttomarge. Ziel: 10 Installationen im ersten Jahr, 25 weitere im Folgehalbjahr.
- **Fördermittel & Sponsoring:** Einmalige EUR 60,000 aus Energie- oder Innovationsprogrammen bis Monat 6; zusätzlich EUR 20,000 Sachleistungen (Panels, Sensoren) durch Partner-Deals.
- **Community Contributions:** Geschätzte EUR 1,000/Monat in Sachleistungen (Design, Doku, Events), keine Cash-Wirkung aber als Gegenwert für Aufwand.

| Month | Members | Member Revenue (EUR) | Nodes | Node Revenue (EUR) | Kiosk Units | Kiosk Revenue (EUR) | Cumulative Revenue (EUR) |
|-------|---------|----------------------|-------|--------------------|-------------|---------------------|---------------------------|
| 1     | 120     | 3,000                | 0     | 0                  | 0           | 0                   | 3,000                     |
| 6     | 160     | 4,000                | 40    | 1,960              | 4           | 4,800               | 49,560                    |
| 12    | 200     | 5,000                | 110   | 5,390              | 10          | 12,000              | 132,830                   |
| 18    | 240     | 6,000                | 180   | 8,820              | 35          | 42,000              | 296,930                   |

Takeaway: Wiederkehrende Umsätze aus Mitgliedern und Nodes tragen früh zum Cashflow bei, während Kiosk-Pakete punktuelle Peaks liefern.

## Expense Runway
*Ein vorsichtiger Kolibri verteilt die Körner gleichmäßig auf alle Nester.*

- **Team:** Vier Kernkräfte (2 Go-Entwickler:innen, 1 Energiemodell-Engineer, 1 Community & Ops) à EUR 5,000 brutto/Monat plus 25% Lohnnebenkosten.
- **Infra & Energie:** EUR 1,800/Monat für Hosting, Test-Hardware, Versicherung, sowie EUR 400/Monat für Sensorflotten und Wartung.
- **Marketing & Events:** EUR 1,200/Monat für Messen, Demo-Reisen und Content-Produktion; zwei größere Community-Events à EUR 4,000.
- **Recht & Verwaltung:** EUR 2,500 Setup-Kosten (Genossenschaft, Markenrecherche) plus EUR 500/Monat für Steuerberatung, Verträge, Notar.
- **F&E-Töpfe:** EUR 20,000 für Pilotinstallationen (Solarspeicher, Smart-Meter, Kiosk-Hardware), vorfinanziert bis die Fördermittel eintreffen.

| Category                  | Monthly (EUR) | 18-Month Total (EUR) |
|--------------------------|---------------|----------------------|
| Salaries + Payroll Tax   | 25,000        | 450,000              |
| Infra & Energy           | 2,200         | 39,600               |
| Marketing & Community    | 1,200         | 21,600               |
| Legal & Administration   | 500           | 9,000                |
| Pilot Hardware (capex)   | —             | 20,000               |
| Contingency (10%)        | 2,890         | 52,020               |
| **Total**                | **31,790**    | **592,220**          |

Takeaway: Die Kernkosten liegen bei rund EUR 32k pro Monat; ohne Fördermittel reicht ein Startkapital von EUR 350k nur für 12 Monate.

## Cash Flow Timeline
*Ein Kolibri legt Zwischenspeicher an, falls ein Sturm den Garten streift.*

- **Startkapital:** EUR 320,000 (50% Fördermittel, 30% Mitgliedseinlagen, 20% Impact-Invest). Bankkonto und Liquiditätsreserve getrennt führen.
- **Break-even-Projektions:** Monat 20 bei 280 Nodes und 320 Mitgliedern; Ziel ist, spätestens ab Monat 24 einen Puffer von zwei Monatsausgaben auf dem Konto zu halten.
- **Sensitivity Checks:** Worst Case (Fördermittel verzögert, Node-Wachstum bei 40% des Plans) verkürzt die Runway auf 9 Monate. Gegenmaßnahmen: zusätzliche Förderanträge, Servicepreise auf EUR 55, zeitweise Hiring-Freeze.
- **Reporting:** Quartalsweise Abgleiche mit `quarterly_template.csv` plus Anhang in `Financial_Review_Template.md`. Budgetabweichungen >10% lösen Vorstandsbeschluss aus.

Takeaway: Strikte Liquiditätsüberwachung und Szenario-Planung verhindern, dass Energie-Investitionen den Cashflow erdrücken.

## Metrics & Responsibilities
*Ein Kolibri teilt den Nektar gerecht zwischen allen Nestern.*

- **Runway in Monaten:** Ziel ≥ 12, Alarm bei < 8.
- **Tokens per Joule (Pilot Nodes):** Ziel 30% besser als Cloud-Benchmarks; Monitoring in Honey Badger Dashboards.
- **Kiosk NPS:** Ziel ≥ 45, monatliche Stichprobe bei Pilotkunden.
- **Member Activation:** 70% aktive Beiträge (Commits, Doku, Events) pro Quartal, dokumentiert in `docs/general/backlog.md` und `docs/general/archive/backlog_archive.md`.
- **Governance:** Vorstand verantwortet Budget, Mitglieder ratifizieren größere Ausgaben > EUR 15,000. Arbeitsgruppen (Energy Ops, Kiosk, Docs) liefern monatliche Berichte.

Takeaway: Transparente Kennzahlen und klare Zuständigkeiten schaffen Vertrauen – innerhalb der Community wie gegenüber Förderern.
