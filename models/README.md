# Available Models

Fluxibri runs quantised GGUF models. Disk sizes and RAM usage vary with the quantisation scheme. See [Model Overview](../docs/technical/guides/Model_Overview.md) for more details. Typical requirements:

| Model | Disk Size | RAM at Runtime |
|-------|-----------|----------------|
| Phi-3 Mini 4K Instruct (Q4) | ~2.4 GB | ~4–5 GB |
| Gemma-3n E2B (Q4) | ~2.0 GB | ~4 GB |
| Mistral‑7B Instruct v0.2 (Q4_K_M) | ~4.4 GB | ~8 GB |
| MiniLM-L6-v2 (embedding model) | ~90 MB | ~500 MB |

See [Model_Download.md](../docs/technical/guides/Model_Download.md) or the [Quickstart guide](../docs/technical/guides/Quickstart.md) for automated download steps.

RAM usage may increase slightly when a high context length or multiple threads are used.

See [../docs/technical/guides/Model_Download.md](../docs/technical/guides/Model_Download.md) for instructions on fetching these weights. For the full startup sequence, follow [../docs/technical/guides/Quickstart.md](../docs/technical/guides/Quickstart.md).
\nA minimal test model (models/minimal.gguf.b64) allows the LLamaService tests to run without large files.
