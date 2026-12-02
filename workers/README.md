# Worker

Ersetzbare Modell- und Relay-Dienste. Hier liegen die schweren Abhängigkeiten;
das Powergate bleibt davon frei und spricht mit jedem Worker über eine offene
Schnittstelle.

| Pfad | Dienst |
|---|---|
| `apple-text/` | MLX-Textserver für Apple Silicon (`:8090`), lokaler Ask-Client und die Paketliste |
| `apple-vision/` | MLX-Vision-Server (`:8081`) |
| `asm-relay/` | Optionaler Relay für den kleinen Assembly-Worker |

Die Kanalwahl, Token-Grenzen und Leistungsannahmen stehen nicht in den
Workern, sondern in der Powergate-Policy. Gemessene Host-/Modellwerte und die
Bedienung stehen in [docs/models.md](../docs/models.md) und
[docs/install.md](../docs/install.md). Gewichte liegen unter `models/` und
bleiben außerhalb von Git.