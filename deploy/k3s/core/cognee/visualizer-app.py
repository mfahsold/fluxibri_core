"""
Cognee Knowledge Workspace - FastAPI Service

Provides a user-scoped knowledge workspace for Cognee-backed data.
The live semantic graph backend can be lock-sensitive under multi-user Kuzu,
so this service renders a stable inventory graph from Cognee's relational state.
"""

from __future__ import annotations

import json
import logging
import os
import sqlite3
import time
from collections import defaultdict
from datetime import datetime, timezone
from html import escape
from typing import Optional

import httpx
from fastapi import FastAPI, Request
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import HTMLResponse, JSONResponse, RedirectResponse
from pydantic import BaseModel


logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s - %(name)s - %(levelname)s - %(message)s",
)
logger = logging.getLogger("graph-visualizer")


app = FastAPI(
    title="Cognee Knowledge Workspace",
    description="User-scoped knowledge workspace for Cognee datasets",
    version="1.2.0",
)

app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


COGNEE_API_URL = os.getenv("COGNEE_API_URL", "http://cognee-mcp:8000")
COGNEE_RELATIONAL_DB_PATH = os.getenv(
    "COGNEE_RELATIONAL_DB_PATH",
    "/.cognee_data/cognee.db/cognee_db",
)
OPENWEBUI_DB_PATH = os.getenv(
    "OPENWEBUI_DB_PATH",
    "/app/openwebui-data/webui.db",
)
LEGACY_ANONYMOUS_FALLBACK_DATASET = os.getenv(
    "LEGACY_ANONYMOUS_FALLBACK_DATASET",
    "user_anonymous",
).strip()
MAX_RECENT_UPLOADS = int(os.getenv("MAX_RECENT_UPLOADS", "12"))
MAX_GRAPH_ITEMS = int(os.getenv("MAX_GRAPH_ITEMS", "60"))
MAX_RECENT_DATA_ITEMS = int(os.getenv("MAX_RECENT_DATA_ITEMS", "18"))


class GraphRequest(BaseModel):
    """Request model for a user-scoped workspace."""

    user_id: str
    dataset_id: Optional[str] = None
    graph_id: Optional[str] = None


class GraphResponse(BaseModel):
    """Metadata response for the rendered workspace."""

    html_url: str
    graph_id: str
    node_count: int
    edge_count: int


@app.middleware("http")
async def log_requests(request: Request, call_next):
    start_time = time.time()
    response = await call_next(request)
    duration = time.time() - start_time
    logger.info(
        "Method: %s Path: %s Status: %s Duration: %.4fs",
        request.method,
        request.url.path,
        response.status_code,
        duration,
    )
    return response


@app.on_event("startup")
async def startup_event():
    logger.info("Cognee Knowledge Workspace starting up...")
    logger.info("COGNEE_API_URL: %s", COGNEE_API_URL)
    logger.info("COGNEE_RELATIONAL_DB_PATH: %s", COGNEE_RELATIONAL_DB_PATH)
    logger.info("OPENWEBUI_DB_PATH: %s", OPENWEBUI_DB_PATH)
    os.makedirs(os.getenv("USER_ROOT_DIRECTORY", "/.cognee_data/users"), exist_ok=True)


def _connect_sqlite(path: str) -> sqlite3.Connection:
    connection = sqlite3.connect(path)
    connection.row_factory = sqlite3.Row
    return connection


def _normalize_uuid_text(value: str | None) -> str:
    return str(value or "").replace("-", "").strip().lower()


def _looks_like_uuid(value: str | None) -> bool:
    normalized = _normalize_uuid_text(value)
    return len(normalized) == 32 and all(char in "0123456789abcdef" for char in normalized)


def _format_timestamp(value) -> str:
    if value is None:
        return "n/a"
    if isinstance(value, (int, float)):
        return datetime.fromtimestamp(value, tz=timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
    text = str(value).strip()
    if not text:
        return "n/a"
    try:
        parsed = datetime.fromisoformat(text.replace("Z", "+00:00"))
        if parsed.tzinfo is None:
            parsed = parsed.replace(tzinfo=timezone.utc)
        return parsed.astimezone(timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
    except Exception:
        return text


def _display_item_label(item: dict) -> str:
    location = str(item.get("original_data_location") or "").strip()
    if location.startswith("file://"):
        location = location[7:]
    basename = location.rsplit("/", 1)[-1] if "/" in location else location
    label = basename or str(item.get("name") or item.get("id") or "data-item")
    return label[:88]


def _load_openwebui_user_context(user_id: str) -> dict:
    context = {
        "single_user_mode": False,
        "recent_uploads": [],
        "dataset_hints": [],
        "resolved_user_id": user_id,
    }
    if not OPENWEBUI_DB_PATH or not os.path.exists(OPENWEBUI_DB_PATH):
        return context

    try:
        with _connect_sqlite(OPENWEBUI_DB_PATH) as connection:
            user_rows = connection.execute(
                "SELECT id FROM user ORDER BY created_at ASC, id ASC"
            ).fetchall()
            sole_user_id = str(user_rows[0]["id"]) if len(user_rows) == 1 and user_rows[0]["id"] else None
            effective_user_id = sole_user_id if user_id == "anonymous" and sole_user_id else user_id
            context["resolved_user_id"] = effective_user_id
            context["single_user_mode"] = bool(sole_user_id and effective_user_id == sole_user_id)

            uploads = connection.execute(
                """
                SELECT id, filename, path, created_at
                FROM file
                WHERE user_id = ?
                ORDER BY created_at DESC
                LIMIT ?
                """,
                (effective_user_id, MAX_RECENT_UPLOADS),
            ).fetchall()
            context["recent_uploads"] = [dict(row) for row in uploads]
            context["dataset_hints"] = [f"user_{row['id']}" for row in uploads if row["id"]]
    except Exception as error:
        logger.warning("Open WebUI context lookup failed for %s: %s", user_id, error)

    return context


def _load_dataset_summaries() -> list[dict]:
    if not os.path.exists(COGNEE_RELATIONAL_DB_PATH):
        raise FileNotFoundError(f"Cognee relational DB not found at {COGNEE_RELATIONAL_DB_PATH}")

    with _connect_sqlite(COGNEE_RELATIONAL_DB_PATH) as connection:
        rows = connection.execute(
            """
            SELECT
                d.id,
                d.name,
                d.owner_id,
                COALESCE(db.graph_database_name, '') AS graph_database_name,
                COALESCE(db.vector_database_name, '') AS vector_database_name,
                COUNT(dd.data_id) AS data_count,
                MAX(data.created_at) AS last_ingested_at
            FROM datasets d
            LEFT JOIN dataset_database db ON db.dataset_id = d.id
            LEFT JOIN dataset_data dd ON dd.dataset_id = d.id
            LEFT JOIN data ON data.id = dd.data_id
            GROUP BY d.id, d.name, d.owner_id, db.graph_database_name, db.vector_database_name
            ORDER BY data_count DESC, d.name ASC
            """
        ).fetchall()
        return [dict(row) for row in rows]


def _load_dataset_items(dataset_ids: list[str]) -> dict[str, list[dict]]:
    items_by_dataset = defaultdict(list)
    if not dataset_ids:
        return items_by_dataset

    placeholders = ",".join("?" for _ in dataset_ids)
    with _connect_sqlite(COGNEE_RELATIONAL_DB_PATH) as connection:
        rows = connection.execute(
            f"""
            SELECT
                dd.dataset_id,
                data.id,
                data.name,
                data.original_data_location,
                data.created_at,
                data.token_count
            FROM dataset_data dd
            JOIN data ON data.id = dd.data_id
            WHERE dd.dataset_id IN ({placeholders})
            ORDER BY data.created_at DESC
            """,
            dataset_ids,
        ).fetchall()

    for row in rows:
        items_by_dataset[row["dataset_id"]].append(dict(row))

    return items_by_dataset


def _matches_selector(dataset: dict, selector: str) -> bool:
    selector_text = str(selector or "").strip()
    if not selector_text:
        return False
    if dataset.get("name") == selector_text:
        return True
    if _looks_like_uuid(selector_text):
        return _normalize_uuid_text(dataset.get("id")) == _normalize_uuid_text(selector_text)
    return False


def _select_workspace(request: GraphRequest) -> dict:
    user_context = _load_openwebui_user_context(request.user_id)
    resolved_user_id = str(user_context.get("resolved_user_id") or request.user_id)

    primary_selectors = []
    fallback_selectors = []
    if request.dataset_id:
        primary_selectors.append(request.dataset_id)
    else:
        primary_selectors.append(f"user_{resolved_user_id}")
        if resolved_user_id != request.user_id:
            fallback_selectors.append(f"user_{request.user_id}")
        if request.user_id == "anonymous":
            fallback_selectors.append("user_anonymous")
        elif user_context["single_user_mode"] and LEGACY_ANONYMOUS_FALLBACK_DATASET:
            fallback_selectors.append(LEGACY_ANONYMOUS_FALLBACK_DATASET)
        fallback_selectors.extend(user_context["dataset_hints"])

    deduped_selectors = []
    for selector in [*primary_selectors, *fallback_selectors]:
        if selector and selector not in deduped_selectors:
            deduped_selectors.append(selector)

    summaries = _load_dataset_summaries()

    def _resolve_matches(selectors: list[str]) -> list[dict]:
        matched = [
            dataset
            for dataset in summaries
            if any(_matches_selector(dataset, selector) for selector in selectors)
        ]
        non_empty = [dataset for dataset in matched if int(dataset.get("data_count") or 0) > 0]
        return non_empty or matched

    matched = _resolve_matches(primary_selectors)
    if not matched and fallback_selectors:
        matched = _resolve_matches(fallback_selectors)

    dataset_ids = [str(dataset["id"]) for dataset in matched]
    items_by_dataset = _load_dataset_items(dataset_ids)

    if request.dataset_id:
        context_note = f"Requested dataset selector '{request.dataset_id}'."
    elif matched and matched[0]["name"] == f"user_{resolved_user_id}":
        if request.user_id == "anonymous" and resolved_user_id != request.user_id:
            context_note = "Resolved the single-user Cognee workspace from the legacy anonymous route."
        else:
            context_note = "Resolved the personal Cognee dataset for the current Open WebUI user."
    elif matched:
        context_note = "Using legacy dataset hints to surface previously ingested knowledge."
    else:
        context_note = "No matching Cognee dataset is currently visible for this user."

    return {
        "datasets": matched,
        "items_by_dataset": items_by_dataset,
        "recent_uploads": user_context["recent_uploads"],
        "context_note": context_note,
        "selectors": deduped_selectors,
        "resolved_user_id": resolved_user_id,
    }


def _build_inventory_graph(datasets: list[dict], items_by_dataset: dict[str, list[dict]]) -> tuple[list[dict], list[dict]]:
    nodes = []
    links = []
    emitted_items = 0

    for dataset in datasets:
        dataset_id = str(dataset["id"])
        dataset_name = str(dataset.get("name") or dataset_id)
        data_count = int(dataset.get("data_count") or 0)
        nodes.append(
            {
                "id": f"dataset:{dataset_id}",
                "label": dataset_name,
                "group": "dataset",
                "size": max(22, min(46, 22 + data_count)),
                "detail": f"{data_count} data items",
            }
        )

        for item in items_by_dataset.get(dataset_id, [])[:MAX_GRAPH_ITEMS]:
            emitted_items += 1
            item_id = str(item["id"])
            item_label = _display_item_label(item)
            token_count = int(item.get("token_count") or 0)
            nodes.append(
                {
                    "id": f"data:{item_id}",
                    "label": item_label,
                    "group": "data",
                    "size": max(10, min(22, 10 + min(token_count // 256, 12))),
                    "detail": f"{token_count} tokens" if token_count else "data item",
                }
            )
            links.append(
                {
                    "source": f"dataset:{dataset_id}",
                    "target": f"data:{item_id}",
                    "label": "contains",
                }
            )

    logger.info(
        "Rendered inventory graph with %s datasets, %s item nodes, %s edges",
        len(datasets),
        emitted_items,
        len(links),
    )
    return nodes, links


def _render_workspace_html(request: GraphRequest, workspace: dict) -> str:
    datasets = workspace["datasets"]
    items_by_dataset = workspace["items_by_dataset"]
    recent_uploads = workspace["recent_uploads"]
    context_note = workspace["context_note"]
    selectors = workspace["selectors"]
    nodes, links = _build_inventory_graph(datasets, items_by_dataset)

    total_data_items = sum(int(dataset.get("data_count") or 0) for dataset in datasets)
    dataset_cards = []
    for dataset in datasets:
        dataset_id = str(dataset["id"])
        data_count = int(dataset.get("data_count") or 0)
        recent_items = items_by_dataset.get(dataset_id, [])[:MAX_RECENT_DATA_ITEMS]
        recent_html = "".join(
            f"<li><span>{escape(_display_item_label(item))}</span><small>{escape(_format_timestamp(item.get('created_at')))}</small></li>"
            for item in recent_items
        ) or "<li><span>No materialized data items yet.</span><small>pending</small></li>"
        dataset_cards.append(
            f"""
            <article class="dataset-card">
                <header>
                    <div>
                        <h3>{escape(str(dataset.get("name") or dataset_id))}</h3>
                        <p>Dataset ID {escape(dataset_id)}</p>
                    </div>
                    <span class="dataset-pill">{data_count} items</span>
                </header>
                <p class="dataset-meta">
                    Last ingest: {escape(_format_timestamp(dataset.get("last_ingested_at")))}
                </p>
                <ul class="dataset-list">{recent_html}</ul>
            </article>
            """
        )

    upload_cards = "".join(
        f"<li><span>{escape(str(upload.get('filename') or upload.get('id') or 'upload'))}</span><small>{escape(_format_timestamp(upload.get('created_at')))}</small></li>"
        for upload in recent_uploads
    ) or "<li><span>No recent Open WebUI uploads found.</span><small>n/a</small></li>"

    empty_state = ""
    if not datasets:
        attempted = ", ".join(escape(selector) for selector in selectors) or "none"
        empty_state = f"""
        <section class="empty-state">
            <h2>No user dataset matched</h2>
            <p>The workspace could not resolve a visible Cognee dataset for <strong>{escape(request.user_id)}</strong>.</p>
            <p>Attempted selectors: <code>{attempted}</code></p>
            <p>New ingests will attach to the real Open WebUI user dataset once the watcher owner lookup is in place.</p>
        </section>
        """

    payload_nodes = json.dumps(nodes)
    payload_links = json.dumps(links)

    return f"""<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Cognee Knowledge Workspace</title>
  <script src="https://d3js.org/d3.v7.min.js"></script>
  <style>
    :root {{
      --bg: #0d1117;
      --surface: #111827;
      --surface-2: #172033;
      --line: rgba(148, 163, 184, 0.22);
      --text: #e5eefc;
      --muted: #94a3b8;
      --accent: #38bdf8;
      --accent-2: #f59e0b;
      --dataset: #f97316;
      --data: #38bdf8;
      --ok: #22c55e;
    }}
    * {{ box-sizing: border-box; }}
    html, body {{ margin: 0; min-height: 100%; background: radial-gradient(circle at top, #172033 0%, var(--bg) 48%); color: var(--text); font-family: Inter, system-ui, sans-serif; }}
    body {{ padding: 24px; }}
    .shell {{ max-width: 1480px; margin: 0 auto; display: grid; gap: 18px; }}
    .hero {{ display: grid; gap: 12px; padding: 20px 24px; border: 1px solid var(--line); border-radius: 24px; background: linear-gradient(135deg, rgba(17,24,39,0.98), rgba(23,32,51,0.92)); box-shadow: 0 18px 50px rgba(0,0,0,0.28); }}
    .hero h1 {{ margin: 0; font-size: clamp(28px, 4vw, 42px); }}
    .hero p {{ margin: 0; color: var(--muted); max-width: 960px; line-height: 1.5; }}
    .hero-grid {{ display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 12px; }}
    .metric {{ padding: 14px 16px; border: 1px solid var(--line); border-radius: 18px; background: rgba(15,23,42,0.72); }}
    .metric strong {{ display: block; font-size: 24px; margin-top: 6px; }}
    .layout {{ display: grid; grid-template-columns: minmax(0, 2.2fr) minmax(320px, 1fr); gap: 18px; align-items: start; }}
    .panel {{ border: 1px solid var(--line); border-radius: 24px; background: rgba(10,15,25,0.86); overflow: hidden; }}
    .panel-head {{ padding: 18px 20px; border-bottom: 1px solid var(--line); display: flex; justify-content: space-between; gap: 12px; align-items: center; }}
    .panel-head h2 {{ margin: 0; font-size: 18px; }}
    .panel-head p {{ margin: 4px 0 0; color: var(--muted); font-size: 14px; }}
    .canvas-wrap {{ position: relative; min-height: 720px; }}
    #graph {{ width: 100%; height: 720px; }}
    .legend {{ position: absolute; right: 16px; bottom: 16px; display: flex; gap: 10px; flex-wrap: wrap; padding: 10px 12px; border: 1px solid var(--line); border-radius: 14px; background: rgba(17,24,39,0.86); color: var(--muted); font-size: 12px; }}
    .legend span::before {{ content: ""; display: inline-block; width: 10px; height: 10px; border-radius: 999px; margin-right: 6px; }}
    .legend .dataset::before {{ background: var(--dataset); }}
    .legend .data::before {{ background: var(--data); }}
    .sidebar {{ display: grid; gap: 18px; }}
    .card-block {{ padding: 18px; }}
    .dataset-card {{ padding: 16px; border: 1px solid var(--line); border-radius: 18px; background: var(--surface); display: grid; gap: 10px; }}
    .dataset-card + .dataset-card {{ margin-top: 12px; }}
    .dataset-card header {{ display: flex; justify-content: space-between; gap: 12px; align-items: start; }}
    .dataset-card h3 {{ margin: 0; font-size: 16px; }}
    .dataset-card p {{ margin: 4px 0 0; color: var(--muted); font-size: 13px; }}
    .dataset-pill {{ display: inline-flex; align-items: center; justify-content: center; min-width: 72px; padding: 6px 10px; border-radius: 999px; background: rgba(56,189,248,0.15); color: var(--accent); font-size: 12px; font-weight: 700; }}
    .dataset-meta {{ color: var(--muted); font-size: 13px; }}
    .dataset-list, .upload-list {{ list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }}
    .dataset-list li, .upload-list li {{ display: flex; justify-content: space-between; gap: 12px; align-items: baseline; font-size: 13px; color: var(--text); }}
    .dataset-list small, .upload-list small {{ color: var(--muted); }}
    .empty-state {{ padding: 24px; border-top: 1px solid var(--line); color: var(--muted); }}
    .empty-state h2 {{ color: var(--text); margin-top: 0; }}
    code {{ padding: 2px 6px; border-radius: 8px; background: rgba(15,23,42,0.9); border: 1px solid var(--line); color: var(--accent); }}
    .node-label {{ fill: #e5eefc; font-size: 11px; pointer-events: none; }}
    .node-detail {{ fill: #94a3b8; font-size: 10px; pointer-events: none; }}
    .link-line {{ stroke: rgba(148,163,184,0.26); stroke-width: 1.1; }}
    @media (max-width: 1100px) {{
      body {{ padding: 16px; }}
      .layout {{ grid-template-columns: 1fr; }}
      .canvas-wrap, #graph {{ min-height: 520px; height: 520px; }}
    }}
  </style>
</head>
<body>
  <div class="shell">
    <section class="hero">
      <div>
        <h1>Cognee Knowledge Workspace</h1>
        <p>{escape(context_note)} This view is built from Cognee's persisted dataset inventory, so it stays useful even when the live semantic graph backend is busy.</p>
      </div>
      <div class="hero-grid">
        <div class="metric"><span>User Scope</span><strong>{escape(request.user_id)}</strong></div>
        <div class="metric"><span>Resolved Datasets</span><strong>{len(datasets)}</strong></div>
        <div class="metric"><span>Data Items</span><strong>{total_data_items}</strong></div>
        <div class="metric"><span>Recent Uploads</span><strong>{len(recent_uploads)}</strong></div>
      </div>
    </section>

    <section class="layout">
      <div class="panel">
        <div class="panel-head">
          <div>
            <h2>Inventory Graph</h2>
            <p>Datasets and materialized Cognee data items for the current user context.</p>
          </div>
        </div>
        <div class="canvas-wrap">
          <svg id="graph" viewBox="0 0 1100 720" preserveAspectRatio="xMidYMid meet"></svg>
          <div class="legend">
            <span class="dataset">dataset node</span>
            <span class="data">data item node</span>
          </div>
        </div>
        {empty_state}
      </div>

      <aside class="sidebar">
        <div class="panel">
          <div class="panel-head">
            <div>
              <h2>Datasets</h2>
              <p>User-visible Cognee datasets resolved for this workspace request.</p>
            </div>
          </div>
          <div class="card-block">
            {''.join(dataset_cards) or '<p class="dataset-meta">No dataset summaries available.</p>'}
          </div>
        </div>
        <div class="panel">
          <div class="panel-head">
            <div>
              <h2>Recent Open WebUI Uploads</h2>
              <p>Helps correlate legacy file-based dataset names with the real user scope.</p>
            </div>
          </div>
          <div class="card-block">
            <ul class="upload-list">{upload_cards}</ul>
          </div>
        </div>
      </aside>
    </section>
  </div>

  <script>
    const nodes = {payload_nodes};
    const links = {payload_links};
    const svg = d3.select("#graph");
    const width = 1100;
    const height = 720;

    if (nodes.length > 0) {{
      const simulation = d3.forceSimulation(nodes)
        .force("link", d3.forceLink(links).id((d) => d.id).distance((d) => d.source.group === "dataset" ? 110 : 72))
        .force("charge", d3.forceManyBody().strength((d) => d.group === "dataset" ? -860 : -260))
        .force("center", d3.forceCenter(width / 2, height / 2))
        .force("collision", d3.forceCollide().radius((d) => d.size + 10));

      const link = svg.append("g")
        .attr("stroke-linecap", "round")
        .selectAll("line")
        .data(links)
        .join("line")
        .attr("class", "link-line");

      const node = svg.append("g")
        .selectAll("g")
        .data(nodes)
        .join("g")
        .call(
          d3.drag()
            .on("start", (event, d) => {{
              if (!event.active) simulation.alphaTarget(0.22).restart();
              d.fx = d.x;
              d.fy = d.y;
            }})
            .on("drag", (event, d) => {{
              d.fx = event.x;
              d.fy = event.y;
            }})
            .on("end", (event, d) => {{
              if (!event.active) simulation.alphaTarget(0);
              d.fx = null;
              d.fy = null;
            }})
        );

      node.append("circle")
        .attr("r", (d) => d.size)
        .attr("fill", (d) => d.group === "dataset" ? "var(--dataset)" : "var(--data)")
        .attr("fill-opacity", (d) => d.group === "dataset" ? 0.88 : 0.72)
        .attr("stroke", "#0f172a")
        .attr("stroke-width", 2);

      node.append("text")
        .attr("class", "node-label")
        .attr("text-anchor", "middle")
        .attr("dy", (d) => d.group === "dataset" ? -d.size - 10 : d.size + 16)
        .text((d) => d.label.length > 34 ? `${{d.label.slice(0, 31)}}...` : d.label);

      node.append("text")
        .attr("class", "node-detail")
        .attr("text-anchor", "middle")
        .attr("dy", (d) => d.group === "dataset" ? d.size + 18 : d.size + 28)
        .text((d) => d.detail || "");

      node.append("title").text((d) => `${{d.label}} | ${{d.detail || "node"}}`);

      simulation.on("tick", () => {{
        link
          .attr("x1", (d) => d.source.x)
          .attr("y1", (d) => d.source.y)
          .attr("x2", (d) => d.target.x)
          .attr("y2", (d) => d.target.y);

        node.attr("transform", (d) => `translate(${{d.x}},${{d.y}})`);
      }});
    }}
  </script>
</body>
</html>"""


@app.get("/")
async def root_redirect():
    context = _load_openwebui_user_context("anonymous")
    resolved_user_id = str(context.get("resolved_user_id") or "anonymous")
    return RedirectResponse(url=f"/graphs/{resolved_user_id}")


@app.get("/health")
async def health_check():
    cognee_healthy = False
    try:
        async with httpx.AsyncClient() as client:
            response = await client.get(f"{COGNEE_API_URL}/health", timeout=5.0)
            cognee_healthy = response.status_code == 200
    except Exception as error:
        logger.error("Cognee health check failed: %s", error)

    return {
        "status": "healthy" if cognee_healthy else "degraded",
        "cognee_backend": "reachable" if cognee_healthy else "unreachable",
        "service": "cognee-graph-visualizer",
        "relational_db": COGNEE_RELATIONAL_DB_PATH,
        "openwebui_db": OPENWEBUI_DB_PATH,
    }


@app.post("/visualize", response_class=HTMLResponse)
async def visualize_graph(request: GraphRequest):
    try:
        workspace = _select_workspace(request)
        return HTMLResponse(content=_render_workspace_html(request, workspace))
    except FileNotFoundError as error:
        logger.error("Workspace render failed: %s", error)
        return HTMLResponse(
            content=f"<html><body><h1>Workspace unavailable</h1><p>{escape(str(error))}</p></body></html>",
            status_code=500,
        )
    except Exception as error:
        logger.error("Workspace render failed: %s", error, exc_info=True)
        return HTMLResponse(
            content=f"<html><body><h1>Workspace failed</h1><p>{escape(str(error))}</p></body></html>",
            status_code=500,
        )


@app.get("/graphs/{user_id}", response_class=HTMLResponse)
async def get_user_graph(user_id: str, dataset_id: Optional[str] = None):
    return await visualize_graph(GraphRequest(user_id=user_id, dataset_id=dataset_id))


@app.get("/api/graphs/{user_id}", response_model=GraphResponse)
async def get_user_graph_metadata(user_id: str, dataset_id: Optional[str] = None):
    request = GraphRequest(user_id=user_id, dataset_id=dataset_id)
    workspace = _select_workspace(request)
    nodes, links = _build_inventory_graph(workspace["datasets"], workspace["items_by_dataset"])
    graph_id = ",".join(str(dataset["id"]) for dataset in workspace["datasets"]) or "unresolved"
    resolved_user_id = str(workspace.get("resolved_user_id") or user_id)
    return GraphResponse(
        html_url=f"/graphs/{resolved_user_id}{'?dataset_id=' + dataset_id if dataset_id else ''}",
        graph_id=graph_id,
        node_count=len(nodes),
        edge_count=len(links),
    )


@app.api_route("/{path_name:path}", methods=["GET", "POST", "PUT", "DELETE"])
async def catch_all(request: Request, path_name: str):
    logger.warning("CATCH-ALL: Unmatched request to path: %s", path_name)
    return JSONResponse(
        status_code=404,
        content={
            "detail": "Path not found in Cognee Knowledge Workspace",
            "path": path_name,
            "suggestion": "Check available routes at /docs",
        },
    )


if __name__ == "__main__":
    import uvicorn

    uvicorn.run(app, host="0.0.0.0", port=8001)
