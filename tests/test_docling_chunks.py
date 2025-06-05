from fluxibri.context_builder.docling_loader import DoclingLoader


def test_markdown_table_chunking():
    text = "Intro\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\nEnd"
    chunks = DoclingLoader().split_into_chunks(text)
    assert chunks == ["Intro", "| A | B |\n|---|---|\n| 1 | 2 |", "End"]


def test_csv_chunking():
    csv_text = "Month,Revenue,Expenses\nJan,10,5\nFeb,20,7"
    chunks = DoclingLoader().split_into_chunks(csv_text)
    assert chunks == [csv_text]

