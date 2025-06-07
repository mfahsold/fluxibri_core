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
