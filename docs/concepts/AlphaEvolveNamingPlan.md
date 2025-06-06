# Alpha Evolve Naming Plan

Dieses Memo skizziert, wie wir die von Google vorgestellten Alpha-Evolve-Ideen für unser Namens-Workshop-Sideproject adaptieren können.

1. **Evolutionsprinzip**
   - Ausgehend von vorhandenen Namensideen werden kleine Mutationen erzeugt.
   - Das Konzept erinnert an die Evolution von Programmen bei "AlphaEvolve" – nur dass wir statt Algorithmen kurze Namen optimieren.

2. **Heuristische Bewertung**
   - Unser einfacher `AlphaEvolveNamePlanner` protokolliert jede Mutation über den `AlphaEvolveLearner`.
   - Spätere Runden können so Namensvorschläge priorisieren, die in früheren Sitzungen positives Feedback erhielten.

3. **gRPC-basierte Worker**
   - Längerfristig können mehrere kleine Worker diese Mutationen kommentieren und bewerten, sodass ein kooperativer Suchprozess entsteht.

Dieses Dokument dient als Basis für weitere Experimente. Die aktuelle Implementierung ist nur ein Stub, lässt sich aber leicht mit dem Workshop-Feature verknüpfen.

## Self-Reflective Retrieval

Setze `CTX_SELF_REFLECT=true` in deiner `.env`, um den neuen
`SelfReflectiveRetriever` zu aktivieren. Der Retriever bewertet die
gefundenen Textausschnitte heuristisch und führt bei niedrigem
Durchschnittsscore einen zweiten Suchdurchlauf aus. Die Scores werden in
`logs/alpha_evolve.log` abgelegt und können später analysiert werden.

Dieser Experiment entspricht **Roadmap-Item CTX-17** und folgt Ideen wie
*Corrective RAG* bzw. *Self-RAG* aus der aktuellen Forschung. Durch eine
einfache Bewertungs- und Feedback-Schleife verbessert sich die
Kontextqualität messbar, ohne dass zusätzliche externe Quellen benötigt
werden.
