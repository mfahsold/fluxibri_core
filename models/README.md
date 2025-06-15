# Model Downloads

Fluxibri ships no pretrained weights. Clone or mount models obtained from Hugging Face inside this folder.

The download helpers require the `huggingface-hub` package. Install it via
`pip install huggingface-hub` or run `poetry install --extras big-model` to

include all optional dependencies. `download_models_env.py` also reads `.env`
when the `python-dotenv` package is present, which gets installed alongside the
optional dependencies.


Download weights via the helper script (run from the repository root). The
destination defaults to `models/<repo>` if omitted. The script first tries to
read `HF_TOKEN` (or `HUGGINGFACE_TOKEN`) from the environment and logs in with
it. If no token is set, it automatically opens the interactive prompt from
`huggingface_hub.login()`. The `<repo>` argument accepts either a
`namespace/model` identifier or a full Hugging Face URL:


```bash
poetry run python scripts/download_models.py <repo> [target_dir]
```

To download models declared in `.env` run the companion script without
arguments. It resolves `SMALL_MODEL_REPO` and `BIG_MODEL_REPO` from
your environment or `.env` file and stores them under the configured paths
(or inside `MODEL_CACHE` by default). Export the variables manually if you use
a different configuration file:


```bash
poetry run python scripts/download_models_env.py
```


Alternatively, source `.env` before running the script:


```bash
set -a; source .env; set +a
poetry run python scripts/download_models_env.py
```


`download_models_env.py` uses `PHI3_PATH` and `MISTRAL_PATH` (or the
corresponding `*_MODEL_PATH` variables) to determine where each repository
should be stored. These variables must point to **directories**. If you set
`SMALL_MODEL_PATH` or `BIG_MODEL_PATH` to a `.gguf` file, the helper places the
downloaded files in the same folder and prints a hint with the final model path.


Ensure the chosen directories exist and are writable. Running the helper with
`sudo` may use a different Python environment and miss required packages.


Example:

```bash
poetry run python scripts/download_models.py mistralai/Mistral-7B-Instruct-v0.2 models/mistral
```

## Phi-3 Mini (4-bit)
- Repository: [microsoft/Phi-3-mini-4k-instruct-gguf](https://huggingface.co/microsoft/Phi-3-mini-4k-instruct-gguf)

## Mistral 7B Instruct v0.2 (4-bit)
- Repository: [mistralai/Mistral-7B-Instruct-v0.2](https://huggingface.co/mistralai/Mistral-7B-Instruct-v0.2)

All models retain their original licenses and usage restrictions. Consult the linked model cards and agree to the terms before deploying them.
