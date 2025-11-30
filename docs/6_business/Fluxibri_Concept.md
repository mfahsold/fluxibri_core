---
title: "Fluxibri Konzept - Lokale KI-Infrastruktur für verantwortungsvolle Organisationen"
summary: Konzept- und Produktbeschreibung für souveräne, nachhaltige AI-Infrastruktur (Version 1.0)
updated: 2025-11-30
---

# Fluxibri
## Lokale KI-Infrastruktur für verantwortungsvolle Organisationen

**Konzept- und Produktbeschreibung**
**Version 1.0 – November 2025**
**Ein Startup mit Gemeinwohlfokus**

---

## 1. Executive Summary
Fluxibri bietet Dienstleistungen, vorbereitete Installations- und Managementskripte sowie Konfigurationen für lokale KI-Inferenz und IT-Infrastruktur, die für heterogene verteilte Systeme optimiert ist und sich ideal zur Integration bereits vorhandener IT-Infrastruktur eignet.
Von der Planungsphase bis hin zu schlüsselfertigen Systemen bieten wir Lösungen für kleine und mittlere Organisationen, die bereits heute den Schritt hin zu verantwortungsvoller und lokaler KI-Nutzung gehen möchten. Wir empfehlen, die Installationen mit einer batteriegekoppelten Solaranlage zu verbinden, um die KI-Services möglichst CO₂-neutral bereitstellen zu können.
Das Problem: 97% der deutschen Organisationen berichten von hoher DSGVO-Compliance-Belastung, 91% sind von ausländischen Digitaltechnologien abhängig, und 70% der deutschen Daten liegen in US-amerikanischen Clouds. Gleichzeitig möchten 93% der Unternehmen einen deutschen KI-Anbieter – doch praktische Alternativen fehlen.
Unsere Lösung: Fluxibri ermöglicht es IT-Verantwortlichen, mit vorbereiteten Open-Source-Werkzeugen eine vollständige lokale KI-Infrastruktur aufzubauen – datensouverän, kostenplanbar und nachhaltig.

**Empfohlenes Basissetup (3 parallele Sessions, Balkonsolar-tauglich):**
    • Hardware: wahlweise (a) kompakter MSI EdgeXpert GB10 (240 W, leise, 128 GB UM) oder (b) Gebraucht-Duo RTX 3090 + 3060 (~670 W Peak) oder (c) CPU-only Small Stack (Threadripper PRO) für ≤3 Sessions ohne GPU.  
    • Energie: 800 W (DE/AT/FR/BE/LU) bzw. 600 W (CH) Mikrowechselrichter, DC bis 2 kW (landabhängig), Export-Limit aktiviert; optional AC-gekoppelter Speicher (gemeldet).  
    • Recht: vereinfachtes Verfahren (MaStR in DE, CACSI in FR, DSO-Notification in BE, EVU-Meldung in CH); Insel+Umschalter = meldepflichtige Nulleinspeise-Anlage.  
    • Nutzen für Kunden: datensouverän, kalkulierbare Energiekosten (PV + dynamische Tarife), leiser Betrieb, modular erweiterbar, förderfähig je nach Kommune/Land.

2. Problemstellung & Marktbedarf
2.1 Die Cloud-Abhängigkeitsfalle
Deutsche Organisationen stehen vor einem Dilemma: Moderne KI-Dienste versprechen enorme Produktivitätsgewinne, doch ihre Nutzung über Cloud-Anbieter birgt erhebliche Risiken:
    • Datensouveränität: 70% der deutschen Daten liegen in US-amerikanischen Clouds. Der US CLOUD Act ermöglicht US-Behörden Zugriff auf diese Daten – unabhängig vom Serverstandort.
    • Rechtsunsicherheit: 62% der Organisationen glauben, dass KI-Services in der Cloud nicht mit Datenschutzanforderungen vereinbar sind.
    • Kostenunvorhersehbarkeit: 65% der IT-Leiter berichten von unerwarteten Kosten durch nutzungsbasierte KI-Preismodelle.
    • Vendor Lock-in: 60% erwarten, dass die Abhängigkeit von US-Techfirmen in den nächsten fünf Jahren zunehmen wird.
2.2 Besondere Herausforderungen für gemeinwohlorientierte Organisationen
Coworking Spaces, FabLabs, Vereine und gemeinnützige Organisationen tragen eine besondere Last:
    • Nur 20% der deutschen Coworking Spaces sind profitabel – Investitionen in teure Cloud-KI-Dienste sind kaum tragbar.
    • 35% der ländlichen Vereine haben kein Budget für Digitalisierung.
    • 23% der NPOs haben keine dedizierte IT-Ansprechperson.
    • Die DSGVO-Compliance-Belastung trifft kleine Organisationen am härtesten.
2.3 Das Self-Hosting-Dilemma
Der Ausweg – selbst gehostete KI-Infrastruktur – scheitert heute an der Komplexität:
    • Erforderliche Expertise in MLOps, CUDA-Optimierung, Kubernetes, Sicherheit und Modellmanagement
    • Initiale Hardware-Investitionen von 5.000-15.000 € für Basissetups
    • Laufende Wartung, Updates und Sicherheitspatches

3. Vision, Mission & Werte
3.1 Vision
Unsere Vision ist es, Organisationen dabei zu unterstützen, lokal und möglichst CO₂-neutral KI-Services zu nutzen, die bisher nur mit spezieller Hardware oder aus der Cloud möglich gewesen sind.
Fluxibri bietet die Möglichkeit, moderne und direkt nutzbare KI-Dienste in eigener Verantwortung und unter eigener Kontrolle bereitzustellen. Wir glauben, dass digitale Souveränität und Nachhaltigkeit keine Gegensätze sein müssen, sondern sich gegenseitig verstärken können.
3.2 Mission
Wir bieten Organisationen konkrete Werkzeuge und Hilfe sowie eine Community, um KI-Workloads auf heterogener Hardware und existierender oder neuer Infrastruktur mit den wachsenden Anforderungen an KI-Workloads anzupassen, zu erweitern oder aufzubauen.
Konkret bedeutet das: Ein IT-Administrator kann mit Fluxibri innerhalb weniger Tage statt Wochen eine vollständige lokale KI-Infrastruktur aufsetzen – mit Chat-Interface, Bildgenerierung, Automatisierungen und Websuche.
3.3 Unsere Werte
Digitale Souveränität: Daten bleiben dort, wo sie hingehören – unter der Kontrolle der Organisation. Keine Abhängigkeit von US-Cloud-Anbietern, keine versteckten Datenabflüsse.
Nachhaltigkeit: KI-Nutzung muss nicht klimaschädlich sein. Durch energiebewusstes Scheduling und die Empfehlung von Solaranbindung streben wir CO₂-neutrale KI-Dienste an.
Open Source: Wir setzen konsequent auf freie und offene Softwarelösungen. Kein Vendor Lock-in, volle Transparenz, Community-getriebene Weiterentwicklung.
Zugänglichkeit: KI darf kein Privileg großer Budgets sein. Wir machen lokale KI-Infrastruktur für kleine und mittlere Organisationen erreichbar.
Gemeinwohlorientierung: Als Startup mit Gemeinwohlfokus stellen wir gesellschaftlichen Nutzen vor Gewinnmaximierung.

4. Produktbeschreibung
4.1 Technische Grundlagen
Fluxibri bietet vorbereitete Installationsanweisungen, Konfigurationsdateien und Skripte für ein Bare-Metal-Kubernetes-Cluster basierend auf heterogenen Linux Computing Nodes. Hierbei setzen wir konsequent auf Open-Source-Softwarelösungen, die frei und offen integrierbar sind.
Fluxibri Cluster-Umgebung
Die Kerninfrastruktur stellt folgende Basis-Dienste bereit:
    • Kubernetes-Orchestrierung für Container-Workloads
    • Docker Compose für einfache Service-Definitionen
    • Labeled Compute Node Management für heterogene Hardware
    • Zentraler Modellspeicher für effiziente Modellverteilung
    • Energy-aware Scheduling (Eigenentwicklung) für CO₂-optimierte Workload-Verteilung
Integrierte KI-Anwendungen
Die folgenden Anwendungen nutzen die gemeinsame Cluster-Infrastruktur:
    • Open WebUI: GPT-ähnliches Chat-Frontend für Textgenerierung
    • n8n: No-Code/Low-Code-Automatisierungsplattform für KI-gestützte Workflows
    • ComfyUI: Node-basierter Editor für Bild- und Videogenerierung mit Stable Diffusion
    • SearXNG: Datenschutzfreundliche Metasuchmaschine für KI-Websuche
    • MCP Gateway: Standardisierte Schnittstelle zur Einbindung weiterer KI-Tools
4.2 Empfohlene Referenzarchitektur
Für eine produktionsreife Basisinfrastruktur empfehlen wir folgende Mindestausstattung:
Komponente	Empfehlung
Cluster Control Plane	2 redundante Nodes
Cluster Service Nodes	2 redundante Nodes
AI-Workload Nodes	2+ Nodes (GPU-abhängig)
GPU-Ausstattung	Nach Modellgröße & Nutzerzahl
Hinweis: Die notwendige Ausstattung und Rechenpower (CPU und GPU) hängt stark von der geplanten Nutzerzahl und Modellgröße ab. Wir beraten individuell.

4.2.1 Heterogene Hardware-Nutzung: Fluxibris Kernstärke
**Arbeiten mit vorhandener und gemischter Hardware**
Ein zentrales Alleinstellungsmerkmal von Fluxibri ist die Fähigkeit, heterogene und bereits vorhandene Hardware optimal zu nutzen – statt teure, homogene Neuanschaffungen zu erzwingen. Dies unterscheidet uns fundamental von kommerziellen Lösungen, die standardisierte Hardware voraussetzen.

**Warum heterogene Systeme?**
    • **Wirtschaftlich**: Gebrauchte GPUs (z.B. NVIDIA T4, RTX 2070-4090) kosten 70-90% weniger als Neuware. Ein funktionsfähiges Setup ist bereits ab €0 (nur vorhandene Hardware) bis €1.500 (gebraucht) realisierbar.
    • **Nachhaltig**: Wiederverwendung existierender Hardware reduziert E-Waste und den CO₂-Fußabdruck erheblich. Neue GPU-Produktion verursacht 150-300 kg CO₂ pro Gerät.
    • **Resilient**: Verteilte, gemischte Systeme sind robuster gegen Ausfälle und Lieferengpässe bei spezifischer Hardware.
    • **Realitätsnah**: Unsere Zielgruppe (Vereine, Coworking Spaces, kleine Bildungseinrichtungen) verfügt oft über Mischbestände aus Spenden, alten Workstations und Consumer-Gaming-Hardware.

**Konkrete Beispiele aus der Praxis:**

*Setup 1: Makerspace (€0 Budget – nur vorhandene Hardware)*
    • 3x alte Workstations (CPU-only) → Micro-Tier-Inferenz (0.5B-Modelle)
    • 2x gespendete Gaming-PCs (RTX 2070, 3060) → Small-Tier (7B-Modelle)
    • 1x NVIDIA Jetson AGX → Big-Tier (14B-Modelle, effizient)
    • Petals Swarm-Anbindung → Reasoning-Tier (70B-Modelle, verteilt)
    • **Ergebnis**: 50-70 Tokens/Sekunde, 10-20 gleichzeitige Nutzer, €0 Investition

*Setup 2: Kleines Unternehmen (€1.500 Budget – gebraucht)*
    • 2x gebrauchte NVIDIA T4 16GB (€600/Stück auf eBay)
    • 1x gebrauchte RTX 3060 12GB (€300)
    • Cascade-Routing + INT4-Quantisierung
    • **Ergebnis**: 40-60 Tokens/Sekunde, 5-10 Nutzer, vergleichbare UX zu ChatGPT

*Setup 3: Universität (€5.000 Budget – gemischt)*
    • 2x neue AMD Instinct MI210 (€2.000)
    • 3x gebrauchte NVIDIA RTX 4090 (€900/Stück)
    • Energy-aware Scheduler (nachts AMD, tags NVIDIA)
    • **Ergebnis**: 200-300 Tokens/Sekunde, 50-100 Nutzer, Forschungsqualität

**Technische Umsetzung:**
Fluxibri nutzt **Cascade-Routing**, um heterogene GPUs optimal einzusetzen:
    1. Einfache Anfragen → schwache/alte Hardware (Micro-Tier)
    2. Normale Anfragen → Mid-Range-GPUs (Small-Tier)
    3. Komplexe Anfragen → leistungsstarke GPUs (Big-Tier)
    4. Reasoning-Tasks → verteilte Petals-Swarm-Nodes

Zusätzlich ermöglichen **Quantisierung** (INT4/INT8) und **Energy-aware Scheduling**, selbst ältere Hardware produktiv zu nutzen:
    • INT4-Quantisierung reduziert VRAM-Bedarf um 75% bei nur 10-15% Qualitätsverlust
    • Energy-aware Scheduler priorisiert energieeffiziente Hardware bei knapper Solarkapazität

**Detaillierte technische Dokumentation:**
Siehe [Heterogeneous Hardware Guide](../5_development/HETEROGENEOUS_HARDWARE_GUIDE.md) für Benchmark-Daten, VRAM-Berechnungen und Optimierungsstrategien.

4.2.2 Hardware-Snapshot (Stand 30.11.2025)
    • CPU-only Small Stack: Threadripper PRO 7995WX liefert ~31 tok/s (Qwen3-8B Q8_0, llama.cpp) bei 120–200 W; geeignet für 1–3 parallele Sessions ohne GPU. Quelle: OpenBenchmarking.  
    • Gebraucht-GPU Duo: RTX 3090 + RTX 3060 (12 GB) ≈ 15–100 tok/s bei ~670 W Peak; Material ~€2.7–3.2k. Vorteil: günstige Ersatzteile, bekannte Treiberpfade.  
    • Kompakte Appliance: MSI EdgeXpert GB10 (Grace-Blackwell, 128 GB Unified Memory, 240 W) – 4 TB Modell ~ $4,019.99 (CDW), 1 TB Basismodell $2,999 (ExcaliberPC). Ein 2er-Stack bleibt <500 W und erhöht Concurrency für Text + SDXL.  
    • Auswahlregel: ≤3 Sessions und Budget <€3k → CPU oder Gebraucht-GPU; mehr Concurrency oder leiser Betrieb → GB10 einplanen. PV 2.5 kW deckt alle Varianten tagsüber, Diffusion bevorzugt bei Solar-Fenstern aktivieren.

4.3 Rechtlicher Rahmen Balkonsolar & Speicher (DE, AT, CH, FR, NL, BE, LU | Stand 30.11.2025)

Land | Max. AC‑Leistung | Registrierung/Meldung | Besonderheiten
---|---|---|---
Deutschland | 800 VA, Module ≤2 kW | MaStR-Pflicht; NB-Meldung entfällt ≤800 VA | Schuko erlaubt (RCD); Speicher separat im MaStR
Österreich | 800 W Engpass | Meldung an DSO ≥14 Tage vor Inbetriebnahme | TOR Typ A; Freischaltstelle
Schweiz | 600 W | Meldung an EVU nötig | Einheitliche 600 W-Grenze, politische Prüfung läuft
Frankreich | 800 W, Module ≤2 kW | CACSI bei Enedis auch ohne Einspeisung | Linky oft Pflicht; Null‑Injection empfohlen
Belgien | 800 VA (17.04.2025) | DSO-Notification; Synergrid C10/11/C10/26 | Plug‑&‑Play erlaubt; 800 W Meterlimit in Diskussion
Niederlande | ~600 Wp/Steckdose | Meldung beim Lieferanten; salderen aktiv | Eigener Stromkreis (NEN 1010) empfohlen
Luxemburg | 800 W akzeptiert | Anmeldung empfohlen | Keine bundeseinheitliche Regel, DSO dulden Plug‑in

Pragmatische Leitplanken für Angebote
    • <600 W universell akzeptiert (CH), <800 W in DE/AT/FR/BE/LU; NL pro Steckdose ~600 Wp.  
    • Speicher: in DE immer MaStR + Netzbetreiber melden (kein vereinfachtes Verfahren).  
    • Zähler: DE Ferraris temporär toleriert, Austausch empfohlen; FR erfordert Linky bei CACSI; NL/BE je nach DSO Vorgaben, CH je nach EVU.  
    • Montage/WEG/Miete: DE privilegiert (Solarpaket 1); in FR/BE/NL/LU nach Miet-/WEG‑Zustimmung fragen.  
    • Anti‑Injection/Null‑Einspeisung: FR verlangt faktisch, BE/NL oft empfohlen, CH/AT/DE je nach DSO‑Hinweis.  
    • Versicherung: In BE/FR/NL ausdrücklich prüfen; in DE/AT/CH meist stillschweigend eingeschlossen, aber Nachweis der Normkonformität sinnvoll.

4.3.1 Praxisleitfaden
    • Für „größtmögliche, genehmigungsfreie“ Setups verweisen wir auf den neuen Leitfaden [Permit-Free PV Playbook](../2_how-to/guides/PV_Permit_Free_Playbook.md). Dort stehen Ländertabellen, Schrittfolgen und Export-Limit-Hinweise.  
    • Operative Umsetzung (Bootstrap, Models, Export-Limit-Checks) siehe [Deployment Playbook](../2_how-to/guides/Deployment_Playbook.md).  
    • Standard-Angebot: 800 W (600 W CH) Mikrowechselrichter, DC bis zum jeweiligen Limit, Export-Limit aktiviert, Registrierungen enthalten.  
    • Speicher nur AC-gekoppelt im vereinfachten Verfahren; Hybrid-Wechselrichter >800 W gelten nicht mehr als plug-in.  
    • Insel + Netzbezug (Umschalter): „Echte Insel“ nur ohne feste Verbindung. Mit Umschalter/Transfer gelten Meldepflichten wie Nulleinspeiser (DE: MaStR, FR: CACSI, BE: DSO). Empfehlung: als Nulleinspeisung mit Export-Limit anmelden.
4.3 Energy-aware Scheduling (Eigenentwicklung)
Unser einziger proprietärer Baustein ist das Energy-aware Scheduling – ein intelligentes System zur energieoptimierten Workload-Verteilung:
    • Priorisierung von Workloads bei hoher Solarstrom-Verfügbarkeit
    • Automatische Verlagerung nicht-zeitkritischer Aufgaben in Zeiten günstiger Energiebilanz
    • Integration mit Batterie-Management-Systemen
    • Reporting zur CO₂-Bilanz der KI-Nutzung

5. Servicebeschreibung
5.1 Leistungsportfolio
Beratung & Planung: Analyse bestehender IT-Infrastruktur, Bedarfsermittlung, Hardware-Empfehlungen, Wirtschaftlichkeitsberechnung, Förderberatung
Implementation: Unterstützung bei der Installation und Konfiguration des Fluxibri-Clusters, Einrichtung aller KI-Dienste, Integration in bestehende Systeme
Schulung: Einführung für IT-Administratoren und Endnutzer, Best-Practice-Workshops, Dokumentation
Support & Wartung: Laufende Unterstützung, Update-Management, Troubleshooting, Community-Zugang
5.2 Delivery-Modelle
Modell	Beschreibung	Zielgruppe
Self-Service	Dokumentation, Skripte und Community-Support	Erfahrene IT-Teams
Assisted Setup	Beratung + Remote-Unterstützung	IT-Teams mit Grundkenntnissen
Schlüsselfertig	Vollständige Implementation vor Ort	Organisationen ohne IT-Ressourcen

6. Zielgruppe & Idealkunden
6.1 Primäre Zielgruppe
Unsere idealen Kunden sind gemeinwohlorientierte Organisationen, die:
    • Mit lokaler KI-Inferenz experimentieren und ein KI-Lab aufbauen möchten
    • KI-Services verantwortungsvoll und datensouverän betreiben wollen
    • Wert auf Kostenplanbarkeit und Unabhängigkeit von Cloud-Anbietern legen
    • Nachhaltigkeit als Teil ihrer Organisationswerte verstehen
6.2 Konkrete Kundenprofile
Coworking Spaces: Verein oder genossenschaftlich betriebene Spaces, die ihren Mitgliedern KI-Dienste als Zusatzleistung anbieten möchten.
FabLabs & Makerspaces: Kommunale oder stiftungsbasierte Werkstätten, die KI-gestützte Fertigung und Design-Tools integrieren wollen.
Bildungseinrichtungen: Volkshochschulen, Akademien und Weiterbildungsträger mit KI-Schulungsangeboten.
NGOs & Vereine: Organisationen mit sensiblen Daten (Sozialberatung, Gesundheit), die Cloud-Dienste meiden müssen.
6.3 Kundenbedürfnisse
Aus ersten Kundengesprächen wissen wir:
    • Kostenplanbarkeit ist das wichtigste Kriterium – keine bösen Überraschungen durch nutzungsbasierte Abrechnungen
    • Vergleichbare Qualität zu Cloud-Tools wird erwartet – die Nutzer sollen keinen Qualitätsverlust spüren
    • Längere Wartezeiten auf Antworten werden akzeptiert, wenn dafür Datensouveränität und Kostenkontrolle gewährleistet sind
7. Alleinstellungsmerkmale
Warum Fluxibri und nicht selbst mit Ollama/LocalAI aufsetzen?
Fluxibri bietet bereits alle notwendigen Tools, um effizient eine verteilte KI-Inferenz- und Diffusions-Workflow-Infrastruktur im lokalen Netzwerk anzubieten. Ein IT-Administrator kann somit zügig diesen Service bereitstellen – ohne wochenlange Recherche und Trial-and-Error.

**Unsere drei Kernalleinstellungsmerkmale:**

1. **Heterogene Hardware als Feature, nicht als Problem**
   Während kommerzielle Lösungen teure, homogene Neuanschaffungen (z.B. "mindestens 3x A100") voraussetzen, ermöglicht Fluxibri die produktive Nutzung vorhandener und gemischter Hardware:
   • Alte Workstations, gespendete Gaming-PCs, ausrangierte Server-GPUs
   • Mix aus NVIDIA, AMD, Intel, ARM (Jetson), sogar NPUs (Axera)
   • Gebrauchte GPUs aus zweiter Hand (70-90% günstiger)
   • Cascade-Routing nutzt jedes Gerät optimal für seine Leistungsklasse
   **Vorteil**: Einstieg bereits ab €0 (nur vorhandene Hardware) statt €10.000-25.000 Neuinvestition

2. **Nachhaltigkeit durch Energiebewusstsein**
   Energy-aware Scheduling optimiert Workloads für erneuerbare Energien:
   • Batch-Jobs laufen automatisch bei hoher Solarproduktion
   • Priorisierung energieeffizienter GPUs bei knapper Batterie
   • CO₂-Reporting für transparente Klimabilanz
   **Vorteil**: 15-50% Emissionsreduktion (wissenschaftlich validiert, Microsoft/UBS-Studien)

3. **Vollständige Integration statt Einzeltools**
   Ein zusammenhängendes System mit Chat (Open WebUI), Automatisierung (n8n), Bildgenerierung (ComfyUI) und Websuche (SearXNG) – alles vorkonfiguriert und getestet.
   **Vorteil**: Tage statt Wochen Deployment, keine Kompatibilitätsprobleme

**Vergleich mit Alternativen:**

Vs. Selbst aufsetzen (Ollama/LocalAI): Wochen Recherche vs. Tage Deployment; fragmentierte Dokumentation vs. integrierte Lösung; keine Community vs. aktiver Austausch; **keine Heterogenitäts-Unterstützung**

Vs. Cloud-Dienste (OpenAI, Anthropic): Volle Datenkontrolle; planbare Fixkosten statt variable Nutzungskosten; DSGVO-Compliance ohne Rechtsunsicherheit; **keine Vendor-Lock-in-Gefahr**

Vs. Enterprise-Lösungen (NVIDIA AI Enterprise): Erschwinglich für kleine Organisationen; keine Mindestlaufzeiten oder Lock-in; Open-Source-basiert; **funktioniert mit gebrauchter Hardware**

7.1 Detaillierte Wettbewerbsanalyse

**Kategorie 1: DIY Self-Hosting-Lösungen**

| Anbieter | Stärken | Schwächen | Fluxibri-Vorteil |
|----------|---------|-----------|------------------|
| **Ollama** | • Sehr einfache Installation (1 Kommando)<br>• Gute Modell-Library<br>• Aktive Community | • Nur Single-Node (keine Verteilung)<br>• Keine GUI (nur CLI/API)<br>• Keine heterogene Hardware-Unterstützung<br>• Keine Energie-Optimierung | ✅ Fluxibri: Multi-Node-Cluster, vollständige UI-Suite (Open WebUI, n8n, ComfyUI), heterogene GPUs, Energy-aware Scheduling |
| **LocalAI** | • OpenAI-API-kompatibel<br>• Unterstützt viele Backends<br>• Docker-freundlich | • Fragmentierte Dokumentation<br>• Keine Production-Ready-Setups<br>• Keine Workflow-Automatisierung<br>• Keine Hardware-Heterogenität | ✅ Fluxibri: Integrierte Workflows (n8n), Production-Ready Kubernetes, Cascade-Routing für gemischte Hardware |
| **KubeAI** (standalone) | • Kubernetes-native<br>• Autoscaling<br>• Multi-Model-Support | • Nur Backend (keine Frontends)<br>• Keine End-to-End-Lösung<br>• Keine Energie-Optimierung<br>• Steile Lernkurve | ✅ Fluxibri: Vollständige Integration (UI + Backend + Automation), Energy-aware Scheduler, Assisted-Setup-Service reduziert Lernkurve |

**Fazit vs. DIY**: Fluxibri bietet die **komplette Lösung** statt Einzelbausteinen – mit professionellem Support und Heterogenitäts-Unterstützung.

---

**Kategorie 2: Cloud-Anbieter**

| Anbieter | Stärken | Schwächen | Fluxibri-Vorteil |
|----------|---------|-----------|------------------|
| **OpenAI (ChatGPT)** | • Beste Modellqualität<br>• Null Setup<br>• Skaliert automatisch | • US-Cloud (CLOUD Act)<br>• Pay-per-Token (unvorhersehbar)<br>• Vendor Lock-in<br>• Keine Datensouveränität | ✅ Fluxibri: 100% DSGVO-konform, planbare Fixkosten, volle Datenkontrolle |
| **Anthropic (Claude)** | • Exzellente Modelle<br>• Gute API | • Nur USA (CLOUD Act)<br>• Sehr teuer ($15/Mio Tokens)<br>• Keine EU-Instanz | ✅ Fluxibri: Lokale Inferenz in EU, 80-90% günstiger bei intensiver Nutzung |
| **Microsoft Azure OpenAI** | • Enterprise-Support<br>• EU-Regionen verfügbar | • US-Mutterkonzern (CLOUD Act-Risiko)<br>• Komplex zu konfigurieren<br>• Hohe Kosten<br>• Vendor Lock-in | ✅ Fluxibri: Keine US-Abhängigkeit, Open Source, keine Lock-in-Gefahr |
| **Aleph Alpha** | • Deutscher Anbieter<br>• DSGVO-konform | • Sehr teuer (€€€)<br>• Limitierte Modellauswahl<br>• Nur Cloud | ✅ Fluxibri: 50-70% günstiger, mehr Modelle, On-Premise möglich |

**Fazit vs. Cloud**: Fluxibri bietet **Souveränität + Kostenkontrolle** ohne Qualitätsverlust durch moderne Open-Source-Modelle (Qwen, Llama).

---

**Kategorie 3: Enterprise On-Premise-Lösungen**

| Anbieter | Stärken | Schwächen | Fluxibri-Vorteil |
|----------|---------|-----------|------------------|
| **NVIDIA AI Enterprise** | • Top Performance<br>• Enterprise-Support<br>• Optimiert für NVIDIA-GPUs | • Sehr teuer ($4.500+/GPU/Jahr Lizenz)<br>• Nur NVIDIA-Hardware<br>• Komplex zu deployen<br>• Keine Heterogenität | ✅ Fluxibri: €0 Lizenzen (Open Source), multi-vendor GPUs, gebrauchte Hardware OK |
| **Red Hat OpenShift AI** | • Enterprise Kubernetes<br>• Support-Verträge | • Sehr teuer (~$50k/Jahr+)<br>• Overkill für kleine Orgs<br>• Keine UI-Suite enthalten | ✅ Fluxibri: 90% günstiger, speziell für KMU/NGOs, vollständige UI-Integration |
| **HPE Ezmeral** | • Hybrid Cloud<br>• ML-Pipelines | • Extrem teuer (€100k+)<br>• Nur für große Enterprises<br>• Keine Energie-Optimierung | ✅ Fluxibri: 95% günstiger, ideal für kleine Orgs, Energy-aware Scheduling |

**Fazit vs. Enterprise**: Fluxibri bietet **80-95% Kostenersparnis** bei vergleichbarer Funktionalität für kleine/mittlere Organisationen.

---

**Kategorie 4: Kommerzielle Self-Hosted-Lösungen**

| Anbieter | Stärken | Schwächen | Fluxibri-Vorteil |
|----------|---------|-----------|------------------|
| **Jan.ai** | • Schöne Desktop-App<br>• Einfach für Einzelnutzer | • Keine Multi-User<br>• Keine Server-Deployment<br>• Keine Heterogenität | ✅ Fluxibri: Multi-User, Production-Ready, Cluster-Support |
| **LM Studio** | • Gute UX<br>• Model-Management | • Desktop-only<br>• Keine Verteilung<br>• Proprietär | ✅ Fluxibri: Server-basiert, Open Source, Multi-Node |
| **Hugging Face Inference Endpoints** (Self-Hosted) | • Gute Modell-Integration<br>• Managed Service verfügbar | • Teuer bei Self-Hosting<br>• Keine End-to-End-UI<br>• Komplex | ✅ Fluxibri: Günstiger, vollständige UI-Suite, einfacher Setup |

**Fazit vs. Kommerzielle Self-Hosted**: Fluxibri ist **Production-Ready** und **Multi-User** – nicht nur für Einzelnutzer-Desktop-Apps.

---

**Zusammenfassung: Wettbewerbsmatrix**

| Kriterium | Ollama/LocalAI | Cloud (OpenAI) | Enterprise (NVIDIA) | **Fluxibri** |
|-----------|----------------|----------------|---------------------|--------------|
| **Datensouveränität** | ✅ Ja | ❌ Nein (US) | ✅ Ja | ✅ **Ja** |
| **Kosten (klein)** | ✅ Günstig | ⚠️ Variabel | ❌ Sehr teuer | ✅ **€0-€10k** |
| **Heterogene Hardware** | ❌ Nein | N/A | ❌ Nein | ✅ **Ja (Kernfeature)** |
| **Energie-Optimierung** | ❌ Nein | N/A | ❌ Nein | ✅ **Ja (Eigenentwicklung)** |
| **End-to-End-UI** | ❌ Nein | ✅ Ja | ⚠️ Teilweise | ✅ **Ja (Open WebUI, n8n, ComfyUI)** |
| **Production-Ready** | ⚠️ Teilweise | ✅ Ja | ✅ Ja | ✅ **Ja** |
| **Support verfügbar** | ❌ Nein | ✅ Ja | ✅ Ja | ✅ **Ja (Assisted/Turnkey)** |
| **Open Source** | ✅ Ja | ❌ Nein | ❌ Nein | ✅ **Ja (Apache 2.0)** |

**Fluxibris Nische**: Wir sind die **einzige Lösung**, die alle Kriterien erfüllt:
- Datensouveränität + niedrige Kosten
- Heterogene/gebrauchte Hardware-Unterstützung
- Energy-aware Scheduling
- Production-Ready mit Professional Support
- 100% Open Source

8. Geschäftsmodell
8.1 Erlösströme
    1. Beratung & Implementation: Projektbasierte Honorare für Planung, Setup und Integration (Tagessätze 800-1.400 €)
    2. Support-Verträge: Laufende Unterstützung und Wartung (monatliche Pauschalen)
    3. Schulungen: Workshops für IT-Teams und Endnutzer
    4. Community-Mitgliedschaft: Optionale Premium-Mitgliedschaft mit erweitertem Support (geplant)
8.2 Preisphilosophie & Konkretes Preismodell
Als gemeinwohlorientiertes Startup streben wir faire, transparente Preise an, die für kleine Organisationen tragbar sind. Wir orientieren uns an branchenüblichen Tagessätzen für IT-Beratung (1.600-2.800 € im Markt), positionieren uns jedoch bewusst am unteren Ende, um unsere Zielgruppe zu erreichen.

**Konkrete Preisliste (Stand Q4 2025):**

**Delivery-Modelle:**
| Modell | Beschreibung | Preis | Zielgruppe |
|--------|--------------|-------|------------|
| **Self-Service** | Vollständige Dokumentation, Skripte, Community-Support (GitHub Discussions, Discord) | **€0 (Open Source)** | IT-Teams mit Kubernetes-Erfahrung |
| **Assisted Setup** | Remote-Beratung + Pair-Programming während Deployment (7-14 Tage, verteilt über 2-3 Wochen) | **€5.600 – €9.800** | IT-Teams mit Grundkenntnissen, die Guidance benötigen |
| **Turnkey** | Vollständige Planung, Hardware-Beschaffung, Installation vor Ort, Schulung | **€15.000 – €50.000+** | Organisationen ohne eigene IT-Ressourcen |

**Zusatzleistungen:**
| Leistung | Preis | Details |
|----------|-------|---------|
| **Ad-hoc Consulting** | €150/Stunde (min. 2h) | Für Troubleshooting nach Self-Service-Deployment |
| **Retainer Support** | €1.200/Monat | 4 Stunden monatliche Unterstützung (overflow support) |
| **Training Sessions** | €1.000/Session | 2 Stunden Gruppen-Schulung (z.B. Admin-Training, End-User-Workshop) |
| **Annual Health Check** | €2.400/Jahr | 1-Tag Cluster-Audit + Optimierungsempfehlungen |

**Tagessätze (für projektbasierte Arbeit):**
- Junior Consultant: €800/Tag (8h)
- Senior Consultant: €1.400/Tag (8h)
- Durchschnitt: €1.100/Tag

**Beispielkalkulation "Assisted Setup" (typisches Projekt):**
- 10 Tage Beratung (Mix Junior/Senior) à €1.100 = €11.000
- Inklusive: Architektur-Design, Remote-Deployment-Support, 2-4 Integrationen, Dokumentation, 2 Wochen Async-Q&A
- **Kundenpreis: €7.800** (reduziert für Gemeinwohlorganisationen)

**Preisreduktion für Gemeinwohl:**
- Gemeinnützige Organisationen (gGmbH, e.V.): 10% Rabatt
- Open-Source-Beiträge an Fluxibri: 10-20% Rabatt
- Bildungseinrichtungen: Individuelle Angebote

Alle Preise zzgl. MwSt. (falls anwendbar).
8.3 Geplante Rechtsform
Wir prüfen aktuell Strukturen des Verantwortungseigentums (Purpose-Modell), um die Gemeinwohlorientierung langfristig zu verankern. Mögliche Optionen sind eine GmbH mit Anteilsbindung an eine Stiftung oder die geplante GmbH mit gebundenem Vermögen (GmbH-gebV).
9. Team
9.1 Gründer
[Name des Gründers] – Gründer & technische Leitung
    • 7 Jahre Erfahrung als IT-Consultant
    • Low-Code-Software-Developer mit Kubernetes-Expertise
    • 5 Jahre Erfahrung mit KI-assistierter Softwareentwicklung (seit Kite in VS Code)
9.2 Gesuchte Verstärkung
[OFFEN – Zu ergänzen]
    • Welche Kompetenzen werden für das nächste Wachstumsstadium gesucht?
    • Gibt es potenzielle Co-Founder oder Berater?
10. Roadmap & Meilensteine
10.1 Aktueller Status
Alpha-Phase: Aufbau einer ersten Prototypeninstallation in einem Coworking Space.
10.2 Geplante Meilensteine
**Detaillierte Roadmap 2025-2026:**

| Zeitraum | Meilenstein | Erfolgskriterium | Status |
|----------|-------------|------------------|--------|
| **Q4 2025** | **Alpha-Prototyp im Coworking Space** | • Funktionierende 3-Node-Installation<br>• Open WebUI + n8n produktiv<br>• 10+ aktive Nutzer | ✅ In Arbeit |
| **Q1 2026** | **Beta-Release + erste Pilotkunden** | • GitHub-Repo öffentlich (Apache 2.0)<br>• Vollständige Self-Service-Dokumentation<br>• 2 zahlende Assisted-Setup-Kunden<br>• 50+ GitHub Stars | 🎯 Geplant |
| **Q2 2026** | **Community-Aufbau + Skalierung** | • 500+ GitHub Stars<br>• 5+ Produktions-Deployments<br>• Discord-Community (100+ Mitglieder)<br>• Vortrag auf re:publica | 🎯 Geplant |
| **Q3 2026** | **Produktreife + Partnerships** | • 10+ zahlende Kunden<br>• Partnership mit FabLab-Netzwerk<br>• Erste Förderantrag-Bewilligung | 🚀 Vision |

**Konkrete Meilensteine Q1 2026 (Januar-März):**

**Januar 2026:**
- ✅ Open-Source-Release (GitHub)
  - Alle Docs finalisiert (Self-Service, Assisted-Setup, Turnkey)
  - Heterogeneous Hardware Guide publiziert
  - CI/CD-Pipeline (automated tests)
- 🎯 Website-Launch (fluxibri.com)
  - Landing Page mit Use Cases
  - Pricing-Calculator
  - Kontaktformular
- 🎯 Erster Pilot-Kunde (Assisted Setup)
  - FabLab oder Makerspace
  - Testimonial + Case Study

**Februar 2026:**
- 🎯 Community-Aufbau
  - Discord-Server eröffnen
  - Erste Tutorial-Videos (YouTube)
  - Blog-Post: "€0 Budget AI Stack"
- 🎯 Event-Präsenz
  - Lightning Talk bei FOSDEM (Brussels)
  - Booth bei Bits & Bäume
- 🎯 Zweiter Pilot-Kunde
  - NPO oder Bildungseinrichtung
  - Fokus: DSGVO-Compliance

**März 2026:**
- 🎯 Produktverbesserungen aus Feedback
  - Automatisierte Installation (1-Click-Script)
  - GPU-Detection verbessert
  - Monitoring-Dashboards
- 🎯 Förderantrag
  - Prototype Fund Runde 16
  - EXIST-Gründerstipendium
- 🎯 Partnership-Gespräche
  - Deutsche FabLab-Netzwerke
  - VHS-Verbände
  - Coworking-Dachverbände

**Konkrete Meilensteine Q2 2026 (April-Juni):**

**April 2026:**
- 🎯 re:publica 2026
  - Talk: "Souveräne KI für €0"
  - Networking mit NGOs, Stiftungen
  - 50+ Leads generieren
- 🎯 Feature: Energy-aware Scheduler v2.0
  - Multi-Site-Support (verteilte Standorte)
  - Batterie-Integration (BYD, Tesla Powerwall)
  - CO₂-Reporting-Dashboard

**Mai 2026:**
- 🎯 Erste Umsätze
  - 3-5 Assisted-Setup-Projekte abgeschlossen
  - 2 Schulungen durchgeführt
  - €20.000-30.000 Umsatz
- 🎯 Team-Erweiterung
  - Erste studentische Hilfskraft (20h/Woche)
  - Fokus: Community-Support + Docs

**Juni 2026:**
- 🎯 Version 1.0 Release
  - Produktionsreife bestätigt (10+ Deployments)
  - Security-Audit durchgeführt
  - Performance-Benchmarks publiziert
- 🎯 Erste Partnerships
  - MoU mit FabLab-Netzwerk
  - Kooperation mit VHS-Verband
  - Hardware-Sponsor (gebrauchte GPUs)
10.3 Mittelverwendung (ca. 50.000 €)
**Detaillierte Budgetplanung für initiale Förderung:**

| Kategorie | Betrag | Verwendungszweck | Details |
|-----------|--------|------------------|---------|
| **1. Personalkosten** | **€30.000** | Gründerstipendium (6 Monate) | €5.000/Monat Lebensunterhalt + Sozialversicherung |
| **2. Hardware & Infrastruktur** | **€8.000** | Referenzinstallation + Demo-System | • €3.000: Gebrauchte GPUs (2x T4, 1x RTX 4090)<br>• €2.500: Server-Hardware (3x Nodes)<br>• €1.500: Networking (Switch, Kabel, UPS)<br>• €1.000: Solar-Testaufbau (600W Balkonkraftwerk) |
| **3. Software & Tools** | **€2.000** | Entwicklungsumgebung + SaaS | • €800: GitHub Enterprise (CI/CD, privates Repo)<br>• €600: Cloud-Test-Accounts (AWS, Azure für Kompatibilitätstests)<br>• €600: Design-Tools (Figma, Canva Pro für Marketing) |
| **4. Marketing & Community** | **€4.000** | Sichtbarkeit + Nutzerbasis aufbauen | • €1.500: Website-Entwicklung (Domain, Hosting, Design)<br>• €1.000: Content-Erstellung (Tutorials, Videos)<br>• €800: Social Media Ads (LinkedIn, Mastodon)<br>• €700: Swag (Sticker, T-Shirts für Events) |
| **5. Rechtliche Beratung** | **€3.000** | Gründung + Compliance | • €1.500: Rechtsformwahl (Anwalt für Purpose-Modell)<br>• €1.000: Datenschutzberatung (DSGVO-Audit)<br>• €500: Vertragsvorlagen (Consulting, Support) |
| **6. Events & Networking** | **€2.000** | Kunden + Partner gewinnen | • €800: Teilnahme re:publica (Gemeinwohl-Track)<br>• €600: Bits & Bäume Konferenz<br>• €600: CCC Congress (Booth, Talks) |
| **7. Pilotkunden-Incentives** | **€1.000** | 2-3 Referenzprojekte | Vergünstigte Assisted-Setup-Projekte (€500 Rabatt pro Kunde gegen Testimonial + Case Study) |
| **Reserve / Unvorhergesehenes** | **€500** | Puffer | |
| **GESAMT** | **€50.500** | | |

**Annahmen:**
- 6 Monate bis Break-Even (erste zahlende Assisted-Setup-Kunden)
- Gründer arbeitet Vollzeit ohne Gehalt aus eigenen Rücklagen (nur Stipendium)
- Hardware wird nach Projektende wiederverkauft oder in Pilotkunden-Projekten genutzt

**Erwartete Erlöse nach 6 Monaten:**
- 2-3 Assisted-Setup-Projekte à €7.800 = €15.600 - €23.400
- 1-2 Schulungen à €1.000 = €1.000 - €2.000
- **Gesamt: €16.600 - €25.400** → Break-Even erreicht

Anhang: Offene Punkte & Bearbeitungsstatus

**✅ Bearbeitet (Stand 2025-11-29):**
    2. ✅ **Detaillierte Roadmap**: Konkrete Meilensteine für Q1-Q2 2026 definiert (siehe Abschnitt 10.2)
    3. ✅ **Budgetplan**: Detaillierte Aufstellung der Mittelverwendung (€50.500) erstellt (siehe Abschnitt 10.3)
    4. ✅ **Preismodell**: Konkrete Preisliste für alle Delivery-Modelle und Zusatzleistungen (siehe Abschnitt 8.2)
    7. ✅ **Wettbewerbsanalyse**: Detaillierter Vergleich mit DIY, Cloud, Enterprise und kommerziellen Anbietern (siehe Abschnitt 7.1)

**⏳ In Bearbeitung / Noch offen:**
    1. ⏳ **Team-Erweiterung**: Welche Kompetenzen werden gesucht? Gibt es potenzielle Co-Founder?
       → **Nächster Schritt**: Kompetenz-Matrix erstellen (Tech Lead, Marketing, Community Manager)

    5. ⏳ **Rechtsformwahl**: Entscheidung zwischen GmbH, gUG, Verantwortungseigentum etc.
       → **Nächster Schritt**: Beratungsgespräch mit Purpose Economy Lawyers (Berlin)
       → **Tendenz**: GmbH mit gebundenem Vermögen (GmbH-gebV) sobald verfügbar, bis dahin klassische GmbH mit Gesellschaftervereinbarung

    6. ⏳ **Letters of Intent**: Absichtserklärungen von potenziellen Pilotkunden
       → **Nächster Schritt**: 3-5 Interessenten aus bestehenden Kontakten ansprechen (Coworking Spaces, FabLabs)
       → **Ziel Q1 2026**: 2 unterschriebene LoIs für Assisted-Setup-Projekte

**Neue strategische Fragen (zur Produktschärfung):**

Für die Vorbereitung von Förderanträgen (Prototype Fund, EXIST) und Partnerschaften (FabLab-Netzwerke, VHS-Verbände, Hardware-Sponsoren) stellen sich folgende kritische Fragen:

**1. Technische Differenzierung & IP-Strategie**
   - **Frage**: Sollten wir Energy-aware Scheduler als Open Source veröffentlichen oder als proprietäre Komponente behalten?
   - **Hintergrund**: Aktuell ist der Energy-aware Scheduler unser einziges proprietäres Asset. Open-Source würde Community-Beiträge fördern, aber Differenzierung verringern.
   - **Implikation für Förderung**: Prototype Fund bevorzugt 100% Open Source, kommerzielle Investoren bevorzugen IP-Schutz.
   - **Entscheidungsbedarf**: Q1 2026 vor GitHub-Release

**2. Zielgruppen-Priorisierung & Go-to-Market**
   - **Frage**: Welche Zielgruppe sollten wir in den ersten 6 Monaten priorisieren – Coworking Spaces, FabLabs oder Bildungseinrichtungen?
   - **Hintergrund**: Alle drei haben unterschiedliche Anforderungen:
     - Coworking: Kommerzielle Nutzung, Budget €5k-15k, schnelle ROI-Erwartung
     - FabLabs: Gemeinnützig, Budget €0-5k, Tech-affin, gute Testimonials
     - Bildung: DSGVO-kritisch, Budget €10k-30k, lange Entscheidungszyklen
   - **Implikation für Förderung**: FabLabs passen besser zu Gemeinwohl-Narrative, Bildung zu EXIST-Förderung
   - **Entscheidungsbedarf**: Q4 2025 (vor Website-Launch)

**3. Skalierungsstrategie: Community vs. Consulting**
   - **Frage**: Sollen wir auf Skalierung über Community (Open Source) oder Consulting-Umsätze fokussieren?
   - **Hintergrund**:
     - Community-Fokus: GitHub Stars, Discord-Mitglieder, Self-Service-Nutzer → niedrige Umsätze, hohe Reichweite
     - Consulting-Fokus: Assisted-Setup/Turnkey-Projekte → hohe Umsätze (€7k-50k), begrenzte Skalierbarkeit
   - **Implikation für Förderung**: EXIST fördert Skalierbarkeit, Prototype Fund fördert Open-Source-Impact
   - **Trade-off**: Reinvestition von Consulting-Erlösen in Community-Aufbau?
   - **Entscheidungsbedarf**: Q1 2026 (nach ersten Umsätzen)

**4. Hardware-Partnerships: Circular Economy vs. Neue Hardware**
   - **Frage**: Sollten wir Partnerschaften mit Gebraucht-GPU-Händlern (eBay, AfB) oder Neuware-Herstellern (NVIDIA, AMD) anstreben?
   - **Hintergrund**:
     - Gebraucht-GPUs: Passt zu Nachhaltigkeits-Narrative, niedrigere Einstiegshürden für Kunden, aber keine Hersteller-Support
     - Neuware-Partnerships: NVIDIA/AMD Sponsoring möglich, aber widerspricht "Work With What You Have"-Philosophie
   - **Implikation für Förderung**: Circular-Economy-Partner (AfB, Refurbed) stärken Nachhaltigkeits-Storytelling für Green-Tech-Förderungen
   - **Entscheidungsbedarf**: Q2 2026 (vor größeren Turnkey-Projekten)

**5. Internationalisierung: DACH-first oder EU-weit?**
   - **Frage**: Sollten wir uns initial auf DACH (Deutschland, Österreich, Schweiz) fokussieren oder direkt EU-weit positionieren?
   - **Hintergrund**:
     - DACH-Fokus: Einheitliche Sprache, ähnliche DSGVO-Interpretation, bestehende Kontakte, €800-1.400 Tagessätze akzeptiert
     - EU-weit: Größerer Markt, aber Übersetzungsaufwand, kulturelle Unterschiede, eventuell niedrigere Zahlungsbereitschaft in Süd-/Osteuropa
   - **Implikation für Förderung**: EU-Horizon-Förderungen erfordern pan-europäische Partnerschaften, nationale Förderungen (EXIST) bevorzugen lokalen Impact
   - **Trade-off**: Dokumentation mehrsprachig (Aufwand) vs. größerer adressierbarer Markt
   - **Entscheidungsbedarf**: Q1 2026 (Website-Launch mit DE/EN?)

---

**Zusammenfassung der nächsten Schritte:**
1. ✅ **Sofort (Q4 2025)**: Zielgruppen-Priorisierung entscheiden (Frage 2)
2. 🎯 **Q1 2026**: Energy-aware Scheduler Open-Source-Entscheidung (Frage 1), Internationalisierung (Frage 5)
3. 🎯 **Q2 2026**: Skalierungsstrategie schärfen (Frage 3), Hardware-Partnerships anbahnen (Frage 4)

— Ende des Dokuments —
