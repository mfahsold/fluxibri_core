
Fluxibri
Lokale KI-Infrastruktur für verantwortungsvolle Organisationen
Konzept- und Produktbeschreibung
Version 1.0 – November 2025
Ein Startup mit Gemeinwohlfokus

1. Executive Summary
Fluxibri bietet Dienstleistungen, vorbereitete Installations- und Managementskripte sowie Konfigurationen für lokale KI-Inferenz und IT-Infrastruktur, die für heterogene verteilte Systeme optimiert ist und sich ideal zur Integration bereits vorhandener IT-Infrastruktur eignet.
Von der Planungsphase bis hin zu schlüsselfertigen Systemen bieten wir Lösungen für kleine und mittlere Organisationen, die bereits heute den Schritt hin zu verantwortungsvoller und lokaler KI-Nutzung gehen möchten. Wir empfehlen, die Installationen mit einer batteriegekoppelten Solaranlage zu verbinden, um die KI-Services möglichst CO₂-neutral bereitstellen zu können.
Das Problem: 97% der deutschen Organisationen berichten von hoher DSGVO-Compliance-Belastung, 91% sind von ausländischen Digitaltechnologien abhängig, und 70% der deutschen Daten liegen in US-amerikanischen Clouds. Gleichzeitig möchten 93% der Unternehmen einen deutschen KI-Anbieter – doch praktische Alternativen fehlen.
Unsere Lösung: Fluxibri ermöglicht es IT-Verantwortlichen, mit vorbereiteten Open-Source-Werkzeugen eine vollständige lokale KI-Infrastruktur aufzubauen – datensouverän, kostenplanbar und nachhaltig.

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
Vs. Selbst aufsetzen: Wochen Recherche vs. Tage Deployment; fragmentierte Dokumentation vs. integrierte Lösung; keine Community vs. aktiver Austausch
Vs. Cloud-Dienste: Volle Datenkontrolle; planbare Fixkosten statt variable Nutzungskosten; DSGVO-Compliance ohne Rechtsunsicherheit
Vs. Enterprise-Lösungen: Erschwinglich für kleine Organisationen; keine Mindestlaufzeiten oder Lock-in; Open-Source-basiert

8. Geschäftsmodell
8.1 Erlösströme
    1. Beratung & Implementation: Projektbasierte Honorare für Planung, Setup und Integration (Tagessätze 800-1.400 €)
    2. Support-Verträge: Laufende Unterstützung und Wartung (monatliche Pauschalen)
    3. Schulungen: Workshops für IT-Teams und Endnutzer
    4. Community-Mitgliedschaft: Optionale Premium-Mitgliedschaft mit erweitertem Support (geplant)
8.2 Preisphilosophie
Als gemeinwohlorientiertes Startup streben wir faire, transparente Preise an, die für kleine Organisationen tragbar sind. Wir orientieren uns an branchenüblichen Tagessätzen für IT-Beratung (1.600-2.800 € im Markt), positionieren uns jedoch bewusst am unteren Ende, um unsere Zielgruppe zu erreichen.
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
Zeitraum	Meilenstein	Status
Q4 2025	Prototyp im Coworking Space	In Arbeit
Q1 2026	[Zu definieren]	Geplant
Q2 2026	[Zu definieren]	Geplant
10.3 Mittelverwendung (ca. 50.000 €)
[OFFEN – Detaillierte Budgetplanung erforderlich]
Vorgeschlagene Kategorien:
    • Hardware für Referenzinstallation und Demonstrationssystem
    • Personalkosten (Gründerstipendium / Lebensunterhalt)
    • Marketing und Community-Aufbau
    • Rechtliche Beratung (Gründung, Datenschutz)
    • Messebesuche und Networking

Anhang: Offene Punkte
Die folgenden Punkte sind für die Finalisierung des Konzepts noch zu klären:
    1. Team-Erweiterung: Welche Kompetenzen werden gesucht? Gibt es potenzielle Co-Founder?
    2. Detaillierte Roadmap: Konkrete Meilensteine für Q1-Q2 2026 definieren
    3. Budgetplan: Detaillierte Aufstellung der Mittelverwendung (50.000 €)
    4. Preismodell: Konkrete Preisliste für Beratung, Implementation und Support
    5. Rechtsformwahl: Entscheidung zwischen GmbH, gUG, Verantwortungseigentum etc.
    6. Letters of Intent: Absichtserklärungen von potenziellen Pilotkunden
    7. Wettbewerbsanalyse: Detaillierter Vergleich mit LocalAI, Ollama, kommerziellen Anbietern
— Ende des Dokuments —