from fluxibri.context_builder.docling_loader import DoclingLoader

import pytest


@pytest.mark.parametrize(
    "text,expected",
    [
        (
            "Intro\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\nEnd",
            ["Intro", "| A | B |\n|---|---|\n| 1 | 2 |", "End"],
        ),
        (
            "Month,Revenue,Expenses\nJan,10,5\nFeb,20,7",
            ["Month,Revenue,Expenses\nJan,10,5\nFeb,20,7"],
        ),
        (
            "Intro\nThis | is not | table\nEnd",
            ["Intro\nThis | is not | table\nEnd"],
        ),
        (
            "H1,H2\nA1,A2\nB1,B2,B3\nEnd",
            ["H1,H2\nA1,A2", "B1,B2,B3", "End"],
        ),
    ],
)
def test_docling_split_into_chunks(text: str, expected: list[str]):
    chunks = DoclingLoader().split_into_chunks(text)
    assert chunks == expected


def test_docling_chunk_size_limit():
    text = "a" * 1200
    chunks = DoclingLoader().split_into_chunks(text, max_chars=500)
    assert all(len(c) <= 500 for c in chunks)
    assert "".join(chunks) == text


def test_docling_table_not_split_by_size():
    rows = [f"| {i} | {i} |" for i in range(50)]
    table = "| H1 | H2 |\n|---|---|\n" + "\n".join(rows)
    chunks = DoclingLoader().split_into_chunks(table, max_chars=50)
    assert chunks == [table]
