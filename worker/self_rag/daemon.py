#!/usr/bin/env python
# worker/self_rag/daemon.py
"""
Self-RAG Daemon v0.1
Generiert periodisch neue Q&A-Paare aus bestehenden Wissens-Chunks und erweitert den Index.
"""
import logging, logging.config, os, signal, sys, time, random
from pathlib import Path

import yaml, psutil
from orchestrator.settings import CFG
from worker.self_rag.generator import generate_qa_pairs  # Q&A-Paar Generator
from worker.self_rag.qa_writer import append_to_index    # Index-Append Funktion

# ── Logging konfigurieren ───────────────────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.srag")  # Neuer Logger für Self-RAG Daemon

# ── Laufzeit-Parameter ──────────────────────────────
BATCH_SIZE = 200  # wie viele Chunks pro Iteration verarbeitet werden
SLEEP_BASE = 60   # Basis-Schlafzeit zwischen Iterationen (Sekunden)
CPU_QUOTA = 5.0   # max. CPU-Auslastung (%) für Daemon (Durchschnitt)

# ── Graceful Shutdown Handler ───────────────────────
def _stop(signum, frame):
    LOG.info("Beende Self-RAG Daemon (Signal %s empfangen)", signum)
    sys.exit(0)

signal.signal(signal.SIGTERM, _stop)

# ── Hauptschleife ───────────────────────────────────
def main():
    LOG.info("Self-RAG Daemon gestartet (batch_size=%d)", BATCH_SIZE)
    # Initial kurze Pause, damit System hochfahren kann
    time.sleep(10)
    while True:
        try:
            # Zufällig BATCH_SIZE viele Chunk-IDs auswählen
            total_chunks = append_to_index.get_index_size()  # Annahme: Funktion zum Abfragen der Index-Größe
            if total_chunks == 0:
                LOG.warning("Index noch leer, überspringe Self-RAG Iteration.")
                time.sleep(SLEEP_BASE)
                continue
            sample_ids = random.sample(range(total_chunks), min(BATCH_SIZE, total_chunks))
            LOG.info("Generiere Q&A für %d zufällige Chunks ...", len(sample_ids))
            # Q&A-Paare generieren
            qa_pairs = generate_qa_pairs(sample_ids)
            # Ergebnisse anhängen (Index + Persistenz)
            if qa_pairs:
                append_to_index(qa_pairs)
                LOG.info("Neue Q&A-Paare (%d) erfolgreich angehängt.", len(qa_pairs))
            else:
                LOG.info("Keine neuen Q&A-Paare generiert (Generator lieferte leere Liste).")
        except Exception as e:
            LOG.error("Fehler in Self-RAG Loop: %s", e, exc_info=True)
        # Adaptive Pause basierend auf CPU-Last
        cpu_load = psutil.Process().cpu_percent(interval=1.0)
        sleep_time = SLEEP_BASE
        if cpu_load > CPU_QUOTA:
            # Bei hoher Last Sleep verdoppeln, sonst Basis
            sleep_time = SLEEP_BASE * 2
        LOG.debug("CPU-Load=%.1f%% -> Pause %ds", cpu_load, sleep_time)
        time.sleep(sleep_time)

if __name__ == "__main__":
    main()
