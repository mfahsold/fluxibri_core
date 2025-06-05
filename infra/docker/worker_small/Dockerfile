# ---------- build stage -------------------------------------------------
FROM python:3.11-slim AS build
WORKDIR /app
RUN apt-get update && \
    apt-get install -y --no-install-recommends build-essential cmake git && \
    rm -rf /var/lib/apt/lists/*
ENV POETRY_VERSION=1.8.3 \
    POETRY_VIRTUALENVS_CREATE=false \
    PIP_DISABLE_PIP_VERSION_CHECK=1
RUN pip install --no-cache-dir poetry==$POETRY_VERSION

COPY pyproject.toml poetry.lock ./
RUN poetry install --only main --no-root --no-interaction
RUN pip install --no-cache-dir grpcio-tools

# Code & Proto nachziehen
COPY ./llm_local ./llm_local
COPY ./scripts ./scripts
COPY ./proto ./proto
RUN poetry run python -m scripts.gen_proto && \
    rm -rf llm_local/*/__pycache__

# ---------- runtime stage ----------------------------------------------
FROM python:3.11-slim
WORKDIR /app
COPY --from=build /app /app
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["poetry", "run"]
CMD ["python", "-m", "llm_local.llm_service.worker_small"]
