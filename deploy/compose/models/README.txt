This directory is intentionally kept in the repository so the Compose quickstart
can mount ./deploy/compose/models when MODEL_CACHE is not set. Populate it with
symlinks or downloads of the GGUF checkpoints you want docker compose to expose
inside the containers.

If you prefer a shared cache, set MODEL_CACHE in .env (or your shell) to point to
another directory; the Compose file will bind that path instead of this folder.
