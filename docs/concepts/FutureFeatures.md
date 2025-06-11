---
title: Experimental approaches for retrieval and context preparation in LLMs
summary: Notes on innovative retrieval methods and RAG combinations.
updated: 2025-06-13
---

Great. I'm researching the latest experimental developments for retrieval and context building in LLMs – focusing on agentic retrieval, dynamic graphs, query planning, hybrid indexes and self-reflective RAG combinations.

I prioritise concepts with high innovative potential, concrete implementations and open-source references, regardless of whether they stem from academic papers, indie projects or lab previews.

I'll return with a structured overview, reliable sources and recommendations for your new pipeline.

## Glossar

| Begriff | Bedeutung |
| --- | --- |
| **DRAGIN** | Dynamic Retrieval Augmented Generation \u2013 Nachladen von Kontext w\u00e4hrend der Antwort. |
| **CRAG** | Corrective Retrieval-Augmented Generation \u2013 Bewertung und Korrektur der Retrieval-Ergebnisse. |
| **SELF-RAG** | Selbstreflektierender Retrieval-Ansatz, bei dem das LLM eigene Ergebnisse evaluiert. |


## Experimentell

## Agent-based retrieval (“Agentic Retrieval”)

A retrieval approach with autonomous LLM agents steers the search process dynamically. Instead of a fixed pipeline, an agent decides—through reasoning and planning—which knowledge source or index to query and how to proceed. This enables complex multi-step queries and adapts to different user questions. A recent overview defines *Agentic RAG* as embedding autonomous AI agents into the retrieval pipeline. Such agents rely on strategies like self-reflection, planning, tool usage and even multi-agent collaboration to refine context and manage workflows for complex tasks.

**Why is this relevant?** Agent-based retrieval systems overcome the rigidity of classic RAG pipelines. They offer greater flexibility and context awareness: the agent can choose the right knowledge base or perform additional steps. A LlamaIndex blog post showcases an agentic system with multiple indexes. First, a classifier selects the relevant subindex, then an automated mode chooses between chunk‑level search, metadata or full text. This layered decision-making leads to a *fully agentic retrieval system* that adapts to varying queries. For a local setup this is feasible if a capable LLM (possibly quantized on CPU) is available for the planning stages. The agent only analyzes text and takes decisions; it may require several iterations. With smaller models (e.g. Llama2 7B/13B) agentic retrieval can run on CPU, albeit slower.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Agentenbasiertes Retrieval | Idee | tbd | Research Team | Potenzieller Einsatz mit kleinen Modellen |

## LangGraph für Multi-Agenten-Orchestrierung

**LangGraph** ist ein Python-Framework, das zustandsbehaftete Graphen zur Ablaufsteuerung nutzt. Damit lassen sich **mehrschrittige Agenten-Flows** aufbauen, bei denen mehrere LLM- oder Tool-Agenten koordiniert zusammenarbeiten. Jeder Knoten speichert seinen Status, was Wiederaufnahmen und parallele Ausführung erleichtert.

Open-Source-Beispiele wie der [Memvid RAG Agent with LangGraph](https://github.com/Sri-Krishna-V/memvid-rag-agent) demonstrieren, wie eine Video-basierte Wissensdatenbank mit solchen Graphen orchestriert werden kann.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| LangGraph-Orchestrierung | Idee | tbd | Research Team | Stateful Graphs für Multi-Agenten |

## Dynamische Retrieval-Pläne (Adaptive Abfragezeitpunkte)

Während klassische RAG-Pipelines oft **statisch** vorgehen (einmaliger Retrieval-Schritt vor der Antwortgenerierung), erforscht man nun **dynamische Retrieval-Pläne**. Dabei entscheidet das System **während** der Antwortgenerierung, **wann** weiterer Kontext benötigt wird und **was** konkret nachgeschlagen werden muss. Dieser Ansatz erkennt, dass LLMs bei komplexen Fragen eventuell **in der Mitte der Antwort** neue Informationen brauchen. Das 2024 vorgestellte _DRAGIN_-Framework (Dynamic Retrieval Augmented Generation) adressiert genau dies: Es bestimmt adaptiv den optimalen Moment für einen Retrieval-Aufruf sowie die passende Abfrage, basierend auf den **Echtzeit-Informationsbedürfnissen** des LLM. Bisherige dynamische RAG-Methoden waren limitiert – z. B. durch feste Regeln, wann nachzuschlagen ist, oder dadurch, dass nur die letzten Tokens als Query verwendet wurden. DRAGIN hingegen analysiert den gesamten bisherigen Kontext des LLM, um zu entscheiden, ob und wonach gesucht wird, was in Experimenten auf vier wissensintensiven Datensätzen deutliche Leistungsgewinne erbrachte.

**Relevanz:** Dynamische Retrieval-Pläne sind zukunftsweisend, weil sie das LLM **aktiv mit externem Wissen versorgen**, genau dann, wenn es benötigt wird. Insbesondere bei langen oder mehrteiligen Fragen kann dies Halluzinationen reduzieren, da das Modell fehlendes Wissen zur Laufzeit ergänzt. Für die Integration in _Fluxibri_ bedeutet dies, dass die Inferenz-Engine des LLMs mit einem **Controller** erweitert wird, der den generierten Text überwacht. Lokal lässt sich dies umsetzen, indem man das LLM in kleineren Blöcken generiert und an definierten Punkten (oder bei bestimmten Trigger-Worten) eine Suche startet. Allerdings ist dieser Mechanismus komplexer und erfordert entweder spezielle Modellanpassungen oder ein Second-Model, das den „Informationsbedarf“ erkennt. Für ressourcenarme Umgebungen bietet es sich an, einfache Heuristiken (z. B. Schlüsselwort-Erkennung) mit kleinen Modellen zu koppeln, um den Overhead gering zu halten – sodass die **Mehrkosten an Laufzeit** nur anfallen, wenn wirklich eine zusätzliche Suche nötig ist.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| DRAGIN-Planung | Konzept | tbd | Research Team | Dynamisches Nachladen von Kontext |

## Selbstreflexive Retrieval-Pipelines und Kontextoptimierung

Ein weiterer innovativer Ansatz nutzt **Selbstreflexion des LLM oder der Pipeline**, um die Qualität des abgerufenen Kontexts zu prüfen und ggf. **korrigierend** einzugreifen. Hier wird der **Retrieval-Loop** schlauer gemacht: Das System bewertet zunächst, ob die gefundenen Dokumente für die Frage relevant und ausreichend sind, und unternimmt dann Anpassungen – z. B. eine neue Suche oder Kontextfilterung – bevor die endgültige Antwort generiert wird. Ein Beispiel ist _Corrective RAG (CRAG)_. CRAG fügt der Pipeline einen **leichtgewichtigen Retrieval-Evaluator** hinzu, der für jede Query die Gesamtrelevanz der gefundenen Dokumente bewertet und als **Konfidenzscore** ausgibt. Abhängig von diesem Score wird entschieden, ob zusätzliche Maßnahmen nötig sind. Konkret führt CRAG drei Hauptmechanismen ein:

- **Qualitätsbewertung der Dokumente:** Ein kleiner Bewertungsmodell-Prozess schätzt, ob die Retrierval-Ergebnisse zur Frage passen (niedriger Score bedeutet viele irrelevante Infos).
- **Fallback-Websuche:** Falls der lokale Korpus keine guten Treffer liefert, kann automatisiert eine Websuche ausgelöst und deren Ergebnisse als zusätzlicher Kontext herangezogen werden. Dieses hybride Vorgehen erhöht die Treffergenauigkeit, falls das interne Wissen begrenzt ist.
- **„Decompose-then-Recompose“-Filter:** Die abgerufenen Texte werden analysiert und in Schlüsselinformationen zerlegt, um irrelevante Teile auszufiltern. Anschließend wird eine fokussierte Zusammenfassung der relevanten Ausschnitte gebildet, die dem LLM als kompakter, präziser Kontext dient.

Experimente mit CRAG auf diversen Datensätzen (Kurz- und Langform-Generierung) zeigen signifikante Leistungsverbesserungen gegenüber herkömmlichem RAG. Ähnlich zielt das Konzept _SELF-RAG_ darauf ab, dem LLM beizubringen, **selbst zu erkennen**, wann externes Wissen nötig ist und seine eigenen Outputs zu hinterfragen. So ein Modell enthält spezielle _Reflexions-Token_, mit denen es nach jedem Retrieval-Schritt bewertet, **wie relevant** ein gefundenes Stück Information ist und **wie sehr** es die Antwort stützt. Durch angepasstes Training lernt das LLM, diese Reflexions-Tokens zu nutzen, um nur hilfreiche Fakten zu berücksichtigen und Unsicherheiten offen zu legen. Insgesamt markieren solche _selbstreflektiven RAG_-Ansätze einen wichtigen Fortschritt: Das LLM kann **sein eigenes Wissen einschätzen, bei Bedarf gezielt neues Wissen suchen und die Zuverlässigkeit der Informationen bewerten**, bevor es antwortet.

**Warum ist das nützlich?** Diese Feedback-Schleifen reduzieren falsch eingebaute Kontexte und Halluzinationen. Für _Fluxibri_ ließe sich ein einfacherer selbstreflexiver Mechanismus implementieren, z. B. indem man das LLM nach dem ersten Antwortentwurf eine Selbstkritik durchführen lässt: Etwa _"Überprüfe, ob alle Behauptungen durch den Kontext belegt sind"_ – falls nicht, könnte ein weiterer Retrieval-Durchgang mit verfeinerter Frage erfolgen. Ressourcentechnisch sind solche Schleifen **aufwendig**, da sie mehrere LLM-Durchläufe bedeuten. Allerdings kann man dafür auch ein kleineres Model als _Kritiker_ verwenden, das auf Effizienz optimiert ist (z. B. ein kompaktes BERT-Modell als Retrieval-Evaluator). Insgesamt sind selbstkorrigierende Pipelines auf CPU realisierbar, wenn auch mit **Zeitaufwand**. Sie lohnen sich besonders in Szenarien, wo **Genauigkeit wichtiger als Geschwindigkeit** ist – etwa beim lokalen Arbeiten mit vertraulichen Dokumenten, wo man lieber einen zweiten Check macht, statt eine falsche Antwort zu riskieren.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| CRAG / SELF-RAG | Idee | tbd | Research Team | Selbstreflexive Retrieval-Pipeline |

## Kontext-Reranking mit Cross-Encodern

Ein verbreitetes Problem beim Vektor-basierten semantischen Suchen ist, dass die **Ähnlichkeitssuche ungenau** sein kann – relevante Texte werden evtl. übersehen, während weniger passende auf den vorderen Rängen erscheinen. _Cross-Encoder_-Modelle bieten hier eine **neuartige Lösung** zur **Verfeinerung des Retrieval-Ergebnisses**. Dabei handelt es sich um Transformer-Modelle (oftmals ein BERT-Derivat), die **Query und Dokument gemeinsam als Eingabe** nehmen und einen Relevanzscore ausgeben. Im Gegensatz zum bi-encoder Vektoransatz, der Query und Dokument getrennt einbettet, kann ein Cross-Encoder die genaue Wortüberschneidung und Kontext zwischen Frage und Text bewerten. In der Praxis bedeutet das: Man lässt zunächst wie gewohnt z. B. die Top-20 oder Top-50 Dokumente per Vektorsuche finden, anschließend werden diese Kandidaten vom Cross-Encoder neu bewertet. Das Resultat ist eine **präzisere Rangfolge**, sodass die wirklich relevanten Passagen nach oben sortiert werden. Gerade in **hochpräzisen Domänen** (rechtliche Texte, Medizin etc.) schafft dies Vertrauen, da der Nutzer eher genau die passenden Quellen präsentiert bekommt.

**Relevanz und Eignung:** Cross-Encoder-Reranking ist zwar im Information-Retrieval bekannt, aber in vielen LLM-Systemen noch nicht Standard – dort begnügt man sich oft mit reinen Embedding-Scores. Dabei zeigt sich, dass Cross-Encoder deutliche Qualitätsgewinne bringen können, allerdings auf Kosten von **mehr Rechenaufwand**. Ein einzelnes Ranking-Modell kann in der Regel nur einige dutzend Dokumente effizient bewerten, da **jedes Dokument-Query-Paar einen kompletten Forward-Pass** im Transformer erfordert. Für den lokalen Einsatz heißt das: Mit einem **kleinen Cross-Encoder-Modell** (z. B. MiniLM mit \~100 M Parametern) lassen sich 20–50 Kandidaten durchaus auf CPU neu ranken, was pro Anfrage vielleicht in einigen hundert Millisekunden machbar ist. Die Latenz steigt also etwas, doch da diese **Re-Ranking-Phase** nur auf wenige Top-Treffer angewendet wird, bleibt das System insgesamt effizient. Gerade bei überschaubarem Anfragevolumen oder spezialisierten internen Anwendungen lohnt sich dieser Trade-off: Man investiert etwas zusätzliche Rechenzeit zugunsten **nahezu expertenhafter Relevanzsortierung** der Kontexte. Für extrem ressourcenknappe Umgebungen (Raspberry Pi) wäre ein Cross-Encoder vermutlich zu schwer, aber auf einem modernen PC oder Server lässt sich ein solcher Re-Ranker durchaus lokal betreiben – notfalls kann man die **Texte kürzen, batchen oder vorab einbetten**, um die Last zu reduzieren. Insgesamt ist Cross-Encoder-Reranking ein **praktisch sofort anwendbarer** Ansatz, um die Kontextqualität vor dem Prompt deutlich zu steigern.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Cross-Encoder-Reranking | Idee | tbd | Core Team | Qualit\u00e4tssteigerung vor dem Prompt |

## Hybride Vektor- und Symbol-Indizes

Reine Vektorsearch hat Stärken in der **semantischen Ähnlichkeit**, während klassische symbolische Ansätze (Keywords, Wissensgraphen) oft **präzise und verlässlich** exakte Fakten finden. **Hybride Retrieval-Ansätze** kombinieren beide Welten, um die Vorteile auszuschöpfen. Aktuelle Forschung zeigt, dass eine geschickte **Kombination von Neural- und Symbolsuche** die Performance deutlich heben kann. Ein Beispiel ist das 2025 auf der ACL vorgestellte _NeuSym-RAG_-Framework. Hier werden Dokumente (insbesondere akademische PDFs in dem Paper) **mehrschichtig indexiert**: Über _schema-basiertes Parsing_ werden strukturierte Inhalte (z. B. Tabellen, Sektionen) in eine relationale **Datenbank** überführt, während Fließtextausschnitte in einem **Vektorstore** abgelegt werden. Eine LLM-basierte Agentenkomponente kann dann interaktiv beide Indizes abfragen, bis genug Kontext für die Antwort gesammelt ist. Die Ergebnisse zeigen, dass diese **Neural-Symbol-Hybridstrategie** sowohl rein embeddings-basierte Suche als auch nur strukturierte Abfragen deutlich übertrifft, da sie **mehrere Sichten** auf die Daten gleichzeitig nutzt. In einem ähnlichen Geist vereint _HybridRAG_ Knowledge-Graph-Abfragen mit Vektor-RAG. Bei der Beantwortung von Fragen zu Finanzdokumenten wurden durch den parallelen Abruf aus einer Wissensgraf-Datenbank **und** einem Vektorindex signifikant bessere Treffer und Antworten erzielt als mit jeder Methode allein.

**Warum hybrid?** Solche Ansätze adressieren Probleme, bei denen entweder die **genaue Terminologie** oder **strukturelle Beziehungen** wichtig sind (worin symbolische Indizes gut sind) _und_ gleichzeitig neue oder umschriebene Formulierungen erkannt werden müssen (wo Vektorsuche glänzt). In einem lokalen Setting kann man relativ unkompliziert einen hybriden Stack aufbauen – etwa eine Kombination aus einer klassischen Volltextsuche (ElasticSearch/Lucene) und einer Vektor-Datenbank (FAISS, Milvus etc.). Für eine Anfrage könnten beide durchsucht und die Resultate **vereinigt oder wechselseitig gefiltert** werden. Alternativ kann ein LLM-Agent entscheiden: z. B. math. Fragen eher an einen Wissensgraph/SQL, definitorische Fragen an den Vektorindex. Die **Energieeffizienz** profitiert davon, dass einfache Abfragen von einem **leichtgewichtigen symbolischen System** beantwortet werden können, ohne sofort einen großen Embedding-Vergleich über tausende Dokumente zu triggern. Gleichzeitig bleibt die semantische Abdeckung gewahrt. Besonders auf CPU lässt sich z. B. BM25-Keyword-Suche sehr schnell ausführen; der Vektorabgleich kann dann auf einen kleineren Kandidatensatz begrenzt werden. Somit sind hybride Indizes **gut geeignet für lokale Umgebungen**, da sie teure neuronale Berechnungen einsparen können, wo es möglich ist, und dennoch bei Bedarf zugeschaltet werden. Die genannten Forschungsarbeiten belegen, dass solche kombinierten Methoden in der Praxis **robustere und vollständigere Kontexte** liefern – ein Gewinn für die Zuverlässigkeit der LLM-Antworten.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Hybride Indizes | Konzept | tbd | Research Team | Kombination aus Vektor- und Symbolsuche |

## Retrieval mit multimodalen Features

Future RAG systems will not be limited to text. **Multimodal retrieval** integrates information from other data types such as images, charts, tables or audio – um dem LLM ein **reichhaltigeres Kontextverständnis** zu ermöglichen. Dies ist insbesondere relevant, da viele Wissensquellen in Unternehmen nicht nur Fließtext enthalten, sondern z. B. Schaubilder, Diagramme oder visuelle Anleitungen. Eine technische Herausforderung besteht darin, dass LLMs traditionell auf Text trainiert sind und eine _Modalitätskluft_ besteht. Aktuelle Arbeiten zielen darauf, diese zu überbrücken. So betont ein NVIDIA-Entwicklungsteam, dass eine RAG-Anwendung **deutlich mehr Nutzen stiftet, wenn sie mit vielfältigen Datentypen umgehen kann** – beispielsweise Tabellen, Graphen, Charts, Bilder – statt nur Text einzubeziehen. Dafür braucht es ein Framework, das Texte und visuelle Informationen **gemeinsam interpretieren und in Antworten einbetten** kann. Ein Ansatz hierzu ist die Verwendung **vereinheitlichter Embeddings**: Das _UniMuR_-Verfahren (Unified Multimodal Retrieval) bettet Bild- und Textinhalte in einen gemeinsamen Vektorraum ein und nutzt ein eingefrorenes LLM, um sowohl visuelle als auch textuelle Ergebnisse einheitlich abzurufen. Durch **duales Alignment-Training** werden visuelle und sprachliche Semantik aufeinander abgestimmt, sodass das LLM nicht mehr nur zur Textausgabe tendiert, sondern auch relevante Bilder oder Diagramme als Antwortbestandteil “abrufen” kann. In Experimenten mit multimodalen Dialogen zeigte sich, dass UniMuR im Zero-Shot Retrieval von gemischten Bild-Text-Antworten signifikant besser abschneidet als frühere Ansätze (z. B. +6,5% Hit-Rate auf einem Benchmark).

**Practical relevance:** For Fluxibri this means the system could find **matching images or tables** for a question and show them to the user ori entsprechendem Modell) dem LLM zur Verfügung stellen kann. Konkret könnte man etwa einen **CLIP-Encoder** einsetzen, um Bilder ähnlich wie Texte durchsuchbar zu machen, oder man nutzt OCR, um Text aus Bildern erst lesbar zu machen und dann zu indizieren. Multimodale Pipelines stehen noch am Anfang, zeigen aber jetzt schon, dass sie komplexe Fragen besser beantworten können – man stelle sich eine technische Frage vor, bei der eine Schema-Zeichnung aus einem Handbuch die Antwort erheblich erleichtert. Lokal ist das natürlich anspruchsvoll: Das Verarbeiten von Bildern erfordert **zusätzliche Modelle** (für Bildembeddings oder Objekterkennung), was auf einem Raspberry Pi u. U. zu schwer wäre. Doch auf einem leistungsfähigeren lokalen Rechner lässt sich durchaus ein kleiner Bild-Encoder vorhalten. Außerdem kann man einen Kompromiss eingehen, indem man Bilder **vorab beschreibt** (Alt-Text oder Caption) und diese Beschreibungen in den Textindex aufnimmt – so kann das LLM zumindest indirekt auf visuelle Inhalte zugreifen. Insgesamt ist multimodales Retrieval ein **zukunftsweisender Ansatz**, der bereits teilweise implementiert wird (etwa in Forschungsprototypen von LlamaIndex oder LangChain für PDF-Dokumente mit Bildern). Für eine wirklich _energieeffiziente_ Umsetzung muss man allerdings sorgsam optimieren – z. B. nur für bestimmte Anfragen die rechenaufwendige Bildsuche aktivieren. Nichtsdestotrotz eröffnet die Fähigkeit, **visuelle und andere nicht-textuelle Kontexte** heranzuziehen, ganz neue Anwendungsfelder für lokale LLM-Systeme.

---

Each approach above pushes the boundaries of how LLMs retrieve and use context. Combining these ideas—for instance an agent-based system that searches hybrid sources, filters results with a cross encoder and refines them through self reflection—could create a **highly extensible pipeline** for Fluxibri. The trade-off between **benefit and resources** is crucial: many of these methods can be simplified to run on CPU for **local privacy-friendly operation**. These approaches are experimental but show **promising results** and provide a toolkit for the next generation of retrieval-augmented LLMs.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Multimodales Retrieval | Idee | tbd | Research Team | Einbezug von Bild- und Tabellendaten |



## Kontext-Graph-Retrieval ("FG-RAG")

Das arXiv-Paper [FG-RAG: Enhancing Query-Focused Summarization with Context-Aware Fine-Grained Graph RAG](https://arxiv.org/abs/2504.07103) (2025) erweitert klassische Graph-RAG-Techniken um eine kontextsensitive **Entity Expansion**. Dabei wird der Wissensgraph dynamisch um passende Nachbarn ergänzt und im Anschluss query-spezifisch verdichtet. Durch diese Feingranularisierung entsteht mehr Kontext bei geringerem Datenvolumen.

Für _Fluxibri_ ist das spannend, weil sich strukturierte Firmendaten gezielt abrufen lassen, ohne unnötig große Graphbereiche zu laden.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Kontext-Graph-Retrieval | Idee | tbd | Research Team | basiert auf FG-RAG |

## MP4-basierter Vektor-Speicher

Ein experimenteller Ansatz nutzt MP4-Dateien als Container für Vektor-Embeddings. Millionen Text-Chunks lassen sich so preiswert ablegen und blitzschnell durchsuchen – ganz ohne klassische Datenbank.

Die zugrunde liegende Bibliothek [**Memvid**](https://github.com/Olow304/memvid) speichert Embeddings in MP4-Videos und stellt einen simplen Python-Wrapper für semantische Suche bereit.


**Geschwindigkeitsabschätzung**
Memvid verspricht sub-sekundäre Suchzeiten selbst bei Millionen von Embeddings. Verglichen mit typischen Vektor-Datenbanken wie FAISS oder Qdrant könnte das Retrieval damit grob **fünf- bis zehnmal** schneller ablaufen. Möglich wird dies durch sequentielle Lesezugriffe auf die MP4-Datei und einen sehr schlanken Index.


**Geplanter Integrationspfad**
1. API-Review von Memvid und Erstellen eines Testvideos mit Beispieldaten.
2. Adapter im `context_builder` schreiben, um wahlweise LlamaIndex oder Memvid als Backend zu nutzen.
3. Retriever-Hooks anpassen, sodass Suchanfragen bei aktivem MP4-Store direkt auf dem Video laufen.

4. Aktivierung erfolgt über die neue Einstellung `CTX_STORE=memvid`.

### Architekturskizze
```mermaid
flowchart TD
    A[Dokument-Chunk] --> B[Embedding-Modell]
    B --> C[(MP4-Datei)]
    subgraph Memvid
        C --> D[Index]
    end
    D --> |Suche| E[Retriever]
    E --> F((RAG-Pipeline))
```

### Vorteile gegenüber klassischen Methoden
* **Einfacher, persistenter Speicher**: Alle Embeddings liegen in einer MP4-Datei vor, was Verteilung und Backup erleichtert.
* **Energieeffizient**: Sequenzielle Lesezugriffe und ein schlanker Index passen gut zu Geräten wie dem Raspberry Pi 5.
* **Ohne Zusatzdatenbank**: Kein separater Vektor-DB-Server nötig, was Setup und Wartung minimiert.
* **RAG-optimiert**: Schnelle Zugriffe machen den Ansatz als semipersistenten Kontextspeicher attraktiv.
* **Autonomes Update bei voller Batterie**: Sobald der Energie-Manager "performance" meldet, wird der MP4-Index automatisch aus dem Dokumentenordner und weiteren Quellen aktualisiert (CTX-20).
* **Inkrementelles Update**: Neu hinzugekommene Dateien sollen den bestehenden MP4-Index erweitern, ohne dass das komplette Video neu erstellt werden muss (CTX-21).
* **Paralleles Hybrid-Retrieval**: Memvid und LlamaIndex liefern ihre Treffer gleichzeitig, um die Suche zu beschleunigen (CTX-22).
* **Deutlicher Fallback-Hinweis**: Ist das ``memvid``-Paket nicht vorhanden, informiert Fluxibri den Nutzer per Logmeldung (CTX-23).


| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| MP4-Vektor-Speicher | Idee | tbd | Research Team | Embeddings in Videodateien speichern |

## Kurzfristig

## RAG-Benchmarking mit Ragnarök (TREC 2024 RAG Track)

Das Paper [Ragnarök: A Reusable RAG Framework and Baselines for TREC 2024 Retrieval-Augmented Generation Track](https://arxiv.org/abs/2406.16828) beschreibt ein offenes Framework, um RAG-Systeme vergleichbar zu evaluieren. Kernidee ist ein standardisiertes Interface und eine Sammlung industrieller Baselines (z. B. GPT-4o, Cohere Command R+). Die Autoren stellen die neue MS MARCO V2.1 Kollektion bereit und bieten ein Web-UI für Crowd-Benchmarks.

**Warum relevant?** Die Ragnarök-Benchmarks ermöglichen objektive Messung der Retrieval- und Antwortqualität. Für _Fluxibri_ ließe sich damit eine reproduzierbare Evaluierungspipeline aufbauen, die Fortschritte bei Cross-Encoder-Reranking oder selbstreflexiven Schleifen quantifiziert. Durch die offene Umsetzung eignet sich Ragnarök auch für lokale Experimente ohne Cloudabhängigkeit.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Ragnar\u00f6k Benchmark | geplant | v0.3 | Core Team | Einheitliche Metriken f\u00fcr RAG-Tests |

## gRPC-Backchannel

Ein geplanter gRPC‑Nebenkanal ermöglicht es dem Worker, während der Antwortgenerierung frischen Kontext nachzuladen. Das folgt dem Prinzip der **DRAGIN**‑Loops: Nach jedem Token‑Batch wird geprüft, ob zusätzliche Dokumente nötig sind. Diese Zwischenergebnisse landen in Redis unter `ctx:<job_id>` und können mit Methoden à la **CRAG** bzw. **SELF‑RAG** bewertet werden, bevor sie in den finalen Stream einfließen.

### Neuer Ablauf
1. Worker schreibt einen Eintrag nach `backchannel.requests`.
2. `BackchannelService` liest die Anfrage aus Redis, ruft den Retriever auf und sendet die Ergebnisse über das Bidirektionale RPC zurück.
3. Der Worker speichert die erhaltenen Snippets wieder unter `ctx:<job_id>`.

### Retrieval-Evaluierung
Ein leichter Cross-Encoder bewertet die Relevanz der gelieferten Snippets via
`evaluate_results`. Liegt der Durchschnittsscore unter einem Schwellenwert,
löst der Worker automatisch eine weitere Anfrage auf `backchannel.requests` aus
und erhält frischen Kontext über den Stream.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| gRPC-Backchannel | geplant | v0.3 | Core Team | Siehe Backlog CTX-18 |

## GPU- und eGPU-Unterstützung

Aktuell nutzen die Worker ausschließlich CPUs. Künftig sollen integrierte GPUs
(etwa die Ryzen-iGPU des T14s) und eine optionale **eGPU** am Raspberry Pi 5
unterstützt werden. Dadurch lässt sich Mistral 7B deutlich schneller ausführen
und bei Bedarf auch größere Modelle einbinden.

### Geplante Schritte
1. Geeignete Inferenz-Engine mit GPU-Support evaluieren – `vllm` oder
   `llama.cpp` mit CUDA/ROCm.
2. Docker-Container mit `nvidia/cuda:12` bzw. ROCm-Basis aufsetzen und
   passende Treiber einbinden.
3. Energie-Manager um GPU-spezifische Verbrauchswerte erweitern, damit Jobs bei
   hoher Last oder knapper Energie wieder auf CPU zurückfallen können.
4. eGPU-Anschluss am Pi 5 testen (USB4/Thunderbolt-Gehäuse) inkl.
   Stromversorgung und Kühlung.

### Stolpersteine
- ROCm-Support auf ARM ist experimentell; ggf. Kernel-Patches notwendig.
- eGPU-Bandbreite limitiert den Durchsatz, der Gewinn ist geringer als bei
  nativen PCIe-GPUs.
- Höhere Leistungsaufnahme verlangt ein angepasstes Kühl- und Stromkonzept.
- VRAM-Anforderungen: Mistral 7B benötigt rund 7 GB, größere Modelle evtl. mehr.


### Vorab-Prüfungen
- **Baseline messen:** Token/s und Stromverbrauch der CPU-Worker protokollieren,
  um den späteren GPU-Gewinn objektiv bewerten zu können.
- **Hardware-Kompatibilität:** Treiber (AMDGPU/ROCm oder CUDA) im Zusammenspiel
  mit `llama.cpp` und `vllm` testen. Erst wenn Simple-Forward-Passes stabil
  laufen, lohnt ein größerer Umbau.
- **Energieprofil checken:** Wie stark steigt der Verbrauch unter Dauerlast? Nur
  wenn der Energiemehrbedarf durch Solar oder günstige Tarife gedeckt ist,
  bleibt das Konzept nachhaltig.

### Notwendige Anpassungen im Stack
- **Worker-Images:** Zusätzliche Docker-Builds für GPU (`nvidia/cuda:12`) und
  experimentell ROCm. Entrypoints laden je nach Umgebung das passende Backend.
- **Orchestrator-Scheduling:** GPU-Jobs als eigene Queue oder mit Flag, sodass
  der Scheduler dedizierte Nodes bevorzugen kann.
- **Energie-Manager:** Neue Metriken für GPU-Leistung (Watt, Temperatur) und
  dynamischer Fallback auf CPU bei zu hoher Last.
- **Monitoring/CI:** Benchmarks und Smoke-Tests erweitern, um auch GPU-Pfade zu
  prüfen. GitHub Actions könnte über `docker buildx` Multi-Arch-GPU-Images bauen
  (nur smoke, keine echten Tests).


### Vorgehen
- Zuerst GPU-Betrieb auf dem T14s testen und Benchmarks mit `vllm` vs.
  `llama.cpp` erstellen.
- Anschließend eGPU-Anbindung am Pi 5 evaluieren und Performance messen.
- Deployment-Skripte (Compose, .env-Beispiele) um GPU-Optionen erweitern.


### Wann starten?
Nach dem Release von **v0.4** (Docs & Cleanup) sollte zunächst der
Energie-Manager stabilisiert und in produktiven Tests beobachtet werden. Sobald
die CPU-Baseline gut verstanden ist und die Docker-Pipeline fehlerfrei läuft,
kann der GPU-Branch (voraussichtlich Sprint 6) beginnen. Vorher wären
Prototyp-Tests abends im Lab sinnvoll, damit die Hauptentwicklung nicht blockiert
ist.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| GPU/eGPU-Unterst\u00fctzung | geplant | v0.4 | Core Team | Performance-Boost f\u00fcr gro\u00dfe Modelle |

## Ultra-Low-Power-Worker (Raspberry Pi 4)

Ein zusätzlicher "Micro-Worker" soll sehr kleine Aufgaben direkt auf einem
Raspberry Pi 4 (8 GB) bearbeiten. Geeignete Modelle sind
**TinyLlama‑1.1B‑Chat**, **Phi‑2** oder **Gemma‑2B** – jeweils in 4‑bit
Quantisierung mit weniger als 1 GB RAM.

### Integrationsschritte
1. Modell laden und Pfad `WORKER_MICRO_PATH` in der `.env` hinterlegen.
2. `worker_micro.py` vom Small-Worker ableiten, Standard: 1–2 Threads.
3. Orchestrator-Routing um eine `worker_micro` Stufe erweitern,
   aktiv wenn `Energy Mode` **eco** oder der Prompt sehr kurz ist.
4. Dockerfile `infra/docker/worker_micro` erstellen und Compose-Datei anpassen.
5. Tests sowie Dokumentation entsprechend ergänzen.

So kann der Pi 4 einfache Jobs selbst übernehmen und entlastet Netzwerk und
größere Modelle.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Ultra-Low-Power-Worker | geplant | v0.3 | Core Team | Mikro-Worker f\u00fcr sehr kleine Aufgaben |

## Cluster-Management-Best-Practices

Für einen stabilen Mini-Cluster sind folgende Punkte vorgesehen:

- **Queue-Monitoring**: Redis‑Streams auf Latenz und Durchsatz überwachen,
  bei Bedarf auf ein Master/Replica-Setup wechseln.
- **Dynamisches Scheduling**: Algorithmen wie *DynamoLLM* evaluieren, um Jobs
  nach Energie und Auslastung optimal zu verteilen.
- **Wake-on-LAN und Node Registry**: Große Worker lassen sich per Magic Packet
  wecken. IP- und MAC-Adressen verwaltet die `NodeRegistry` im YAML-Format.
- **Härtung der Container**: Multi-Arch‑Images und minimale Entrypoints
  vereinfachen Updates und senken den Energiebedarf.
- **Fallback-Strategien**: Fällt ein Knoten aus, übernimmt ein anderer dessen
  Queue; Heartbeats und Logs erleichtern die Diagnose.


| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Cluster Management | geplant | v0.3 | Core Team | Monitoring und Wake-on-LAN |


## Mittel-/Langfristig

## Marktplatz für grüne Token-Generierung

Rund um 2024/25 entstehen diverse Marktplätze, auf denen GPU-Rechenzeit oder Inferenz-Tokens gehandelt werden. Bekannte Beispiele sind **Bittensor (TAO)**, **Golem (GLM)**, **io.net (IO)** oder **Gensyn**. Statt feste Cloud-Instanzen zu mieten, bezahlt man nur die genutzten Tokens und kann so flexibel Kapazitäten skalieren. Fluxibri setzt konsequent auf nachhaltigen Betrieb – daher wäre eine eigene Plattform denkbar, die Knoten mit erneuerbarem Strom bündelt.

**Praxisrelevanz:** Betreiber kleiner Solaranlagen könnten überschüssige Energie in Rechenleistung umwandeln und ihre Kapazitäten vermieten. Kunden buchen klimaneutrale Token-Pakete und erhalten transparente CO₂- und Herkunftsnachweise. Fluxibri könnte an bestehende Netzwerke andocken oder einen "Green-Node"-Pool betreiben und für jede Transaktion eine kleine Provision erheben.

Durch die Verbindung von regenerativem Strom und tokenbasierter Abrechnung entsteht ein zusätzliches Monetarisierungsmodell, das Nachhaltigkeitsvorteile klar kommuniziert und die Community zum Mitmachen motiviert.

Mögliche Integrationen orientieren sich an P2P-Ansätzen der genannten Netzwerke. Dabei sollten auch **EU‑MiCA**‑Vorgaben berücksichtigt werden: Token-Klassifizierung, ein öffentliches Whitepaper und Registrierung bei der nationalen Finanzaufsicht sind denkbare Schritte.

Ein nächster Schritt wäre eine Kopplung an einen P2P-Marktplatz. Sobald Batterie und Haushalt keine Leistung benötigen, könnten überzählige Tokens automatisch verkauft oder anteilig gespendet werden. Der gewünschte Spendenanteil ließe sich im Energy Manager hinterlegen. Weitere Details skizziert [P2PTokenMarketplace.md](P2PTokenMarketplace.md).

Offene Aufgaben:
- **Rechtliche Machbarkeit** (Steuern, Handelslizenz, EU‑MiCA‑Compliance)
- **Stabiles Preismodell** für Token und Energieverbrauch
- **Spendenmechanismus** inkl. Wallet‑Aufteilung

Die Monetarisierungsstrategie ist im privaten Dokument ``Marketing_Monetarisierung.md`` zusammengefasst.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Green Token Marktplatz | Idee | > v0.4 | Maintainer | Nachhaltige Rechenzeit handeln |

## Antizipierender Energie-Manager

Langfristig könnte ein **predictiver Energie-Manager** den Stromverbrauch jedes generierten Tokens protokollieren. Kombiniert mit PV- und Batteriedaten entsteht so ein Kostenmodell pro Anfrage. Der Orchestrator plant Jobs dann automatisch auf dem effizientesten Pfad – etwa nur kurze Analysen bei wenig Solarstrom oder das Zuschalten des großen Workers, wenn genügend Energie bereitsteht. Dadurch lassen sich Energieverbrauch und Hardware-Auslastung noch feiner steuern.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Antizipierender Energie-Manager | geplant | > v0.4 | Maintainer | Verbrauchsprognose f\u00fcr Worker-Routing |

## F\u00f6deriertes Retrieval-Netzwerk

Langfristig k\u00f6nnte _Fluxibri_ mehrere lokale Instanzen zu einem **P2P-RAG-Cluster** verbinden. Jeder Knoten teilt ausgew\u00e4hlte Dokumente oder Vektor-Snippets und fragt bei Bedarf die Nachbarn ab. Frameworks wie **Weaviate**, **Qdrant** oder Bittensors Subnets zeigen, wie ein verteilter Vektorstore funktionieren kann. So l\u00e4sst sich die Abdeckung vergr\u00f6\u00dfern, ohne dass alle Daten zentralisiert werden.

**Relevanz:** Ein einzelner Korpus bietet oft nur begrenzte Perspektiven. Durch das \u00fcbergreifende Teilen von Index-Daten erh\u00f6ht sich die Trefferqualit\u00e4t, w\u00e4hrend sensible Inhalte auf dem jeweiligen Ger\u00e4t verbleiben. Jeder Knoten kann entscheiden, wann Anfragen zugelassen werden (z.B. nur bei ausreichend Solarstrom).

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| F\u00f6deriertes Retrieval | Idee | > v0.4 | Research Team | P2P-Austausch von Index-Daten |

## Clubbing-Look f\u00fcr die Ladeanzeige

Der Webauftritt soll eine dunkle, gemu00fctliche Club-Atmosphu00e4re vermitteln. Starke Akzentfarben treffen auf flauschige Lounge-Elemente, unterstu00fctzt von einer mitreiu00dfenden Musik- und Lichtinstallation. Dieser Stil bleibt im Einklang mit der Verantwortung gegenu00fcber Umwelt, lokalen Communities und marginalisierten Gruppen.
Der Ladebalken greift dieses Gefu00fchl auf: Kleine Scheinwerfer (u201eCrowdfilleru201c) blinken nacheinander rhythmisch auf und zeichnen einen warmen Lichtpuls.
| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| Clubbing-Ladebalken | Idee | tbd | Design Team | Rhythmische Spotlights im dunklen Club-Design |

## Office Suite Connectors

Many users want seamless integration with common tools such as **MS365**, **Google Workspace** or **Zapier**. In the long term optional
connectors should synchronize documents and trigger workflows.

| Feature | Status | Version | Verantwortlich | Kommentare |
| --- | --- | --- | --- | --- |
| MS365 / Google Docs Sync | Idee | > v0.4 | Core Team | Zugriff auf Office-Dateien |
| Zapier Trigger | Idee | > v0.4 | Core Team | Automatisierte Aktionen |

## Updates aus der Go-Community

Die Go-Entwicklergemeinde liefert kontinuierlich neue Konzepte, die auch für Fluxibri relevant werden könnten:

- **Range-over-Function**: Go 1.22 bietet ein Experiment für Iteratoren über Funktionen (`GOEXPERIMENT=rangefunc`).
- **Generational GC**: Ein künftiger Garbage Collector reduziert Pausenzeiten, indem er junge Objekte bevorzugt sammelt.
- **SwissMap**: Go 1.24 ersetzt die interne Map-Implementierung durch das schnellere "Swiss Tables"-Design.
- **testing.B.Loop**: Benchmarks können mit `b.Loop()` weniger fehleranfällig gestaltet werden.
- **os.Root**: Ebenfalls in Go 1.24 eingeführt für Dateizugriffe auf einen begrenzten Verzeichnisbaum.

## Documentation Hosting

At some point the project may publish a curated subset of the documentation via
GitHub Pages or another static site service. Until then the docs are only built
locally with MkDocs.

## Philosophische Leitfragen

In parallel to these features two other projects come into view: the experimental *Alpha Evolve* approach and a "Green Token" marketplace for sustainable inference. Both raise fundamental questions:

- How much autonomy should agents like *Alpha Evolve* receive when they make creative decisions on their own?
- Who owns generated content when compute time is provided through a communal marketplace?
- How transparent must energy origin and compute effort be for users to build trust?
- Does trading green compute lead to fairer AI usage or simply new forms of energy dumping?

Diese Punkte sollten fruehzeitig diskutiert werden, damit technische Weichenstellungen auch ethische Dimensionen beruecksichtigen.
