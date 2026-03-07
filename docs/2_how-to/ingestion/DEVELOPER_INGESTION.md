# Developer Guide: Direct Ingestion CLI & API

Fluxibri provides a dedicated CLI and API for developers to bypass the UI and trigger document processing pipelines directly. This is useful for bulk-uploads, testing, or integrating Fluxibri knowledge into other systems.

## 🛠️ Fluxibri Ingest CLI

The CLI tool is located at `scripts/fluxibri-ingest.py`.

### Installation
Ensure you have the required dependencies:
```bash
pip install requests
chmod +x scripts/fluxibri-ingest.py
```

### Usage

#### 1. List Active Jobs
See what documents are currently being processed by Docling or Cognee:
```bash
python3 scripts/fluxibri-ingest.py list
```

#### 2. Local Ingestion (Planned Stage)
The CLI can trigger ingestion by simulating the upload event usually handled by the WebUI.
```bash
python3 scripts/fluxibri-ingest.py upload path/to/document.pdf
```

---

## 🔌 Ingestion API (SOTA 2026)

The `ingest-status-api` service provides a lightweight HTTP interface.

### Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `http://localhost:8090/api/ingest/status` | Returns a JSON map of all active jobs and their progress/step logs. |
| `POST` | `http://localhost:8090/api/ingest/cancel` | Cancel a specific job (requires `job_id`). |

---

## 🧠 SOTA 2026 Best Practices
- **Parallelism**: The pipeline supports multiple concurrent uploads, but Docling is resource-heavy (12GB RAM per intensive OCR task). Bulk-uploading 10+ large PDFs simultaneously is not recommended on low-memory nodes.
- **Monitoring**: Use `docker compose logs -f ingest-watcher` for the most detailed debugging of the extraction chain.
