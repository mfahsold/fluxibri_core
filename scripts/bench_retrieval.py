import argparse
import csv
import json
from pathlib import Path
import time

from fluxibri.retriever import builder


def _load_dataset(pact_file: Path) -> list[tuple[str, list[str]]]:
    """Return queries with expected answers from a pact file."""
    data = json.loads(pact_file.read_text())
    queries: list[tuple[str, list[str]]] = []
    for inter in data.get("interactions", []):
        req = inter.get("request", {})
        content = req.get("content", {})
        prompt = content.get("prompt")
        if not prompt:
            continue
        resp = inter.get("response", {}).get("content", {})
        answers: list[str] = []
        if isinstance(resp, list):
            answers = [r.get("output_text", "") for r in resp]
        elif isinstance(resp, dict):
            ans = resp.get("output_text") or resp.get("msg")
            if isinstance(ans, str):
                answers = [ans]
        if answers:
            queries.append((prompt, answers))
    return queries


def _bench_queries(queries: list[tuple[str, list[str]]], k: int) -> list[dict]:
    retriever = builder.get_retriever()
    results: list[dict] = []
    for q, expected in queries:
        t0 = time.perf_counter()
        docs = retriever.search(q, top_k=k)
        dt = (time.perf_counter() - t0) * 1000
        texts = [
            getattr(r, "text", getattr(getattr(r, "node", None), "text", str(r)))
            for r in docs
        ]
        found = sum(1 for ans in expected if any(ans in t for t in texts))
        recall = found / len(expected) if expected else 0.0
        results.append({"query": q, "latency_ms": dt, "recall@k": recall})
    return results


def _save_csv(data: list[dict], path: Path) -> None:
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(fh, fieldnames=["query", "latency_ms", "recall@k"])
        writer.writeheader()
        writer.writerows(data)


def _save_md(data: list[dict], path: Path) -> None:
    with path.open("w", encoding="utf-8") as fh:
        fh.write("| Query | Latency [ms] | Recall@k |\n")
        fh.write("|-------|-------------:|---------:|\n")
        for row in data:
            fh.write(f"| {row['query']} | {row['latency_ms']:.2f} | {row['recall@k']:.2f} |\n")


def main() -> None:
    parser = argparse.ArgumentParser(description="Benchmark retrieval performance")
    parser.add_argument("--k", type=int, default=4, help="number of docs per query")
    parser.add_argument("--format", choices=["csv", "md"], default="md")
    parser.add_argument("--dataset", default="tests/pacts/llmservice.json")
    parser.add_argument("--output", default=None, help="output file path")
    args = parser.parse_args()

    queries = _load_dataset(Path(args.dataset))
    results = _bench_queries(queries, args.k)

    reports_dir = Path("reports")
    reports_dir.mkdir(exist_ok=True)
    out = Path(args.output) if args.output else reports_dir / f"retrieval_bench.{args.format}"

    if args.format == "csv":
        _save_csv(results, out)
    else:
        _save_md(results, out)
    print(f"Wrote results to {out}")


if __name__ == "__main__":
    main()
