"""Export live Fluxibri facts as a private Knowledge Compiler OKF bundle."""

import hashlib
import json
import os
import re
import shutil
from collections import Counter
from pathlib import Path

from harness.memory_compiler import contains_credentials, valid_source_ref
from memory_facts import fact_trust


_INDEX_LABEL_ESCAPES = str.maketrans({
    char: f"&#{ord(char)};" for char in "\\`*_[]<>&~"
})


def _yaml_string(text):
    # JSON double-quoted strings are YAML 1.2 scalars. Escape the extra
    # Unicode controls and line separators that YAML treats specially.
    return re.sub(r"[\x7f-\x9f\u2028\u2029\ufffe\uffff]",
                  lambda match: f"\\u{ord(match[0]):04x}",
                  json.dumps(text, ensure_ascii=False))


def _source_descriptor(evidence):
    if not isinstance(evidence, dict):
        return None
    kind, ref = evidence.get("kind"), evidence.get("ref")
    if not valid_source_ref(kind, ref):
        return None
    # OKF permits scope descriptors for sources that cannot be followed
    # from the bundle. This is a local reference, not a copied source.
    return f"Fluxibri {kind} {ref}"


def _render_fact(fact, title):
    metadata = (f'type: "Fact"\ntitle: {_yaml_string(title)}\n'
                f'fluxibri_trust: {_yaml_string(fact_trust(fact))}\n')
    source = _source_descriptor(fact.get("evidence"))
    if source:
        metadata += f"sources:\n  - resource: {_yaml_string(source)}\n"

    # Fact text can contain arbitrary Markdown. A literal block keeps that
    # text readable without treating its links or markup as bundle content.
    text = fact["text"]
    longest = max((len(run[0]) for run in re.finditer(r"~{3,}", text)), default=2)
    fence = "~" * (longest + 1)
    return f"---\n{metadata}---\n\n{fence}text\n{text}\n{fence}\n"


def _write_private(path, content):
    fd = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(content)


def _validate_facts(facts):
    for fact in facts:
        text, evidence = fact.get("text"), fact.get("evidence")
        if not isinstance(text, str) or not text.strip():
            raise ValueError("A live fact has no text to export.")
        ref = evidence.get("ref") if isinstance(evidence, dict) else None
        if contains_credentials(text) or (isinstance(ref, str) and contains_credentials(ref)):
            raise ValueError("A live fact or its source reference contains a credential marker.")


def export_okf(memory, destination) -> int:
    """Export a live fact snapshot to a new directory and return its size."""
    destination = Path(destination).expanduser()
    destination = destination.parent.resolve(strict=True) / destination.name
    if destination.is_relative_to(Path(memory.root).resolve()):
        raise ValueError("Export the bundle outside the memory directory.")

    # Observations are not exported as confirmed facts. They remain in memory.
    facts = [fact for fact in memory.facts() if fact_trust(fact) != "unverified"]
    _validate_facts(facts)
    destination.mkdir(mode=0o700)
    try:
        wiki = destination / "wiki"
        wiki.mkdir(mode=0o700)
        links = []
        occurrences = Counter()
        for fact in facts:
            text = fact["text"]
            title = " ".join(text.split())[:100]
            key = hashlib.sha256(text.encode("utf-8")).hexdigest()[:20]
            occurrences[key] += 1
            suffix = "" if occurrences[key] == 1 else f"-{occurrences[key]}"
            filename = f"fact-{key}{suffix}.md"
            _write_private(wiki / filename, _render_fact(fact, title))
            links.append((title.translate(_INDEX_LABEL_ESCAPES), filename))

        for directory in (wiki, destination):
            prefix = "" if directory == wiki else "wiki/"
            listing = "".join(f"- [{label}]({prefix}{name})\n" for label, name in links)
            metadata = ('---\nokf_version: "0.3"\ntitle: "Fluxibri memory"\n---\n\n'
                        if directory == destination else "")
            _write_private(directory / "index.md", metadata + "# Facts\n\n" + (
                listing or "This notebook has no live facts.\n"))
    except BaseException:
        shutil.rmtree(destination, ignore_errors=True)
        raise
    return len(facts)
