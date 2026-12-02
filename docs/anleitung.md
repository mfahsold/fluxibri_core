# Fluxibri — die einfache Anleitung

Dies ist die Anleitung für alle, die Fluxibri benutzen wollen, ohne sich in
Technik einlesen zu müssen. Alles hier ist in normaler Sprache; die
technische Dokumentation steht in [install.md](install.md) und
[operations.md](operations.md).

## Was ist das?

Fluxibri ist ein Haushalts-Assistent, der nur dann rechnet, wenn die Sonne
auf der eigenen Solaranlage genug Strom übrig lässt. Du stellst eine Frage —
das Haus entscheidet selbst, ob es jetzt antwortet oder dir sagt, wann es
wieder kann. Der Strom der Anlage gehört zuerst dem Haushalt; die
künstliche Intelligenz bekommt nur den Überschuss. Deswegen: Wenn Fluxibri
einmal „nein“ sagt, hat es einen Grund, und du bekommst den zu hören.

## Installation (zwei Befehle)

Du brauchst einen Mac mit Apple Silicon und einmalig die
[Apple-Kommandozeilenwerkzeuge](https://developer.apple.com/xcode/resources/)
(`xcode-select --install` — fragt nach, wenn es fehlt). Dann:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
bash install.sh
```

`install.sh` richtet alles ein und startet alles neu bei jeder Anmeldung:

| Dienst | Was er macht |
|---|---|
| Modellserver | die Sprachmodelle des Hauses (lädt **nichts** herunter, ohne es zu sagen) |
| Probelauf-Anlage | eine simulierte Sonne, solange dein Wechselrichter nicht angebunden ist |
| Strom-Tor | der Wächter zwischen deinen Fragen und den Modellen |
| Seh-Kanal (Vision) | erkennt Bilder — nur angelegt, wenn das Seh-Modell schon eingerichtet ist, sonst ist dieser Dienst einfach nicht da |

Beim ersten Start fehlen die Modellpakete (einmalig ca. 4–11 GB). Das
Script fragt dich dann in normaler Sprache, ob es sie jetzt laden soll
— `J` genügt, `n` lässt es lieber dein Ding sein und schreibt dir den
Befehl hin.

**Wenn du glaubst, dass etwas verrutscht ist: das Script nochmal
laufen lassen (`bash install.sh`).** Alles ist von Grund auf wiederholbar —
es richtet nichts zweimal an, überschreibt nie deine Haus-Einstellungen
und endet mit dem Arzt, der seinen Befund sagt.

## Fragen stellen

Am einfachsten über das **Sonnensymbol in der Menüleiste**: klicken, Frage
eintippen, Enter. Dasselbe Fenster zeigt, ob die Sonne gerade eine Antwort
erlaubt, und der Knopf **Prüfen** ruft den Arzt.

Im Terminal geht es von jedem Ordner aus:

```bash
fluxibri "Was ist der Plan für heute?"
fluxibri status      # Sonne, Überschuss, Entscheidung
fluxibri doctor      # wenn etwas nicht geht
```

Wird `fluxibri` direkt nach der Installation nicht gefunden, das Terminal
einmal schließen und neu öffnen. Wer den langen Weg mag, kann weiterhin im
Projektordner `python3 harness/ask.py "…"` verwenden.

Wenn genug Sonne da ist, kommt die Antwort. Wenn nicht, kommt **ein
ehrlicher Satz**, zum Beispiel:

> ☀️ Zu wenig Sonnenstrom gerade — frage in 15 Minuten wieder. Das Tor leiht
> keinen Netzstrom.

Kein Fehler, keine Warteschleife: „Nicht jetzt, sondern dann“ ist die
Zusage dieses Systems.

## Mit dem Haus sprechen

Der Assistent heißt **Günther**. Zum Loslegen (ein Terminal auf dem Mac):

```bash
fluxibri talk
```

Das ist derselbe Aufruf wie früher:

```bash
cd ~/Projects/fluxibri_core/guenther && GATE_URL=http://127.0.0.1:8091 ./talk.sh
```

Dann ins Mikrofon sprechen (*du* redest zuerst; eine Pause von ~1 s beendet
deinen Beitrag). Was Günther kann:

*   **Hören und antworten** — das Ohr sitzt auf dem Pi (deutsche Spracherkennung),
    der Kopf rechnet auf dem Jetson, der Mund ist ein kleines deutsches
    Sprachmodell auf dem Pi. Er antwortet schon, während der Rest noch gedacht wird.
*   **Sich Dinge merken** — „Merk dir: Die Tomaten sind rot." landet im
    gemeinsamen Gedächtnis des Hauses (derselbe Speicher wie `make ask`).
*   **Notizen schreiben und lesen** — „Schreib in die Notiz Einkauf: Milch, Brot."
*   **Das Web befragen** — „Such im Web, wer Kanzler ist." (Öffentliche
    Suchergebnisse, kein Abo, kein Wolldienst.)
*   **Ehrliche Energiewerte** — „Wie viel Überschuss haben wir?" liest er am
    Tor ab, statt zu raten. Solange die Sonne nicht reicht, verabschiedet er
    sich mit einem gesprochenen Satz statt still zu sterben.

Zuhören statt Sprechen-testen geht ohne Mikrofon: `python3
scripts/voice_probe.py --seconds 20` (im core-Repo) stellt eine Frage als
Tondatei und speichert die Antwort als WAV zum `afplay`.

> **Entwicklungs-Modus:** Zurzeit läuft das Tor mit eingebildeter Sonne
> (`POWERGATE_MODE=off`) — damit testen wir alles, ohne auf Wetter zu warten.
> Echtes Verhalten: dieselben Befehle mit `POWERGATE_MODE=on`; dann gilt
> wieder „nur wenn die Sonne es zahlt".

## Wissenwerte zum täglichen Betrieb

- **Nicht `make up` nebenher starten**, wenn die Dienste installiert sind:
  die kommen bei jeder Anmeldung von selbst hoch. `make up` ist das
  Werkzeug fürs Ausprobieren ohne Installation — zweimal gleichzeitig
  geht nur eins an den Port.
- **Die Probelauf-Anlage lebt einen echten Tag**: tagsüber
  Sonnenüberschuss (Fragen werden beantwortet), nachts dunkel (ehrliche
  Verweigerung). Wenn die echte Anlage angebunden ist, zeigt das Tor die
  echten Werte.
- **Logbücher** landen in `~/Library/Logs/` (`bonsai-serve.log`,
  `powergate.log`, `plant-sim.log`) — für den Fall, dass der Arzt Fragen
  offenlässt.

## Aufgaben für später

Dinge, die nicht sofort fertig sein müssen (Zusammenfassungen, Backups
prüfen), legtst du als Datei in den Ordner `tasks/`:

```bash
cp tasks/examples/digest.json.example tasks/001.json
```

Der Aufgaben-Bote läuft los, sobald die Sonne es erlaubt — auch mitten in
der Nacht schadet es nicht, er wartet dann einfach. Fertige Aufgaben
markiert er mit `.done`/`.failed` und legt sie zurück in denselben Ordner.

Mit dem neuen Befehl geht das ohne Dateibasteln:

```bash
fluxibri task "Fasse meine Notizen zusammen"
```

## Den Wechselrichter anbinden (wenn er da ist)

Eine einzige Zeile in einer einzigen Datei:

```bash
nano ~/.fluxibri/powergate.env        # oder jeder beliebige Editor
```

Dort `ENERGY_ENDPOINT=...` auf die Adresse deiner Anlage zeigen lassen.
Welches Format das ist und wie du es prüfst:
[ein Kapitel weiter unten](power-signals.md). Danach den Probelauf
abbestellen:

```bash
python3 scripts/setup.py --uninstall-gate   # Probelauf-Anlage weg
python3 scripts/setup.py --install-gate     # Tor neu starten (liest deine echte Anlage)
```

## Wenn etwas nicht geht

```bash
python3 scripts/doctor.py
```

Der Arzt fragt alle Beteiligten der Reihe nach und sagt am Ende, was zu tun
ist. Die drei häufigsten Fälle:

| Was du siehst | Was es bedeutet |
|---|---|
| „zu wenig Sonnenstrom“ | Nacht oder Wolke — später nochmal fragen, das ist das Konzept |
| „Tages-Budget aufgebraucht“ | die Hintergrund-Aufgaben haben ihr Tageslimit; morgen weiter |
| Antwort dauert beim ersten Mal lange | die Modelle laden gerade (bis zu einer Minute); danach ist es schnell |

Alles Weitere — Editor-Anbindung, Raspberry Pi, Jetson, die Omarchy-Hosts,
Datenschutz — steht in der technischen Dokumentation:
[install.md](install.md) zuerst.
