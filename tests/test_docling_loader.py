from fluxibri.context_builder.docling_loader import DoclingLoader


def test_markdown_table_preserved():
    text = "Intro\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\nEnd"
    chunks = DoclingLoader().split_into_chunks(text)
    assert chunks == [
        "Intro",
        "| A | B |\n|---|---|\n| 1 | 2 |",
        "End",
    ]


def test_csv_table_preserved():
    csv_text = "Month,Revenue,Expenses\nJan,10,5\nFeb,20,7"
    chunks = DoclingLoader().split_into_chunks(csv_text)
    assert chunks == [csv_text]


def test_single_pipe_not_table():
    text = "Intro\nThis | is not | table\nEnd"
    chunks = DoclingLoader().split_into_chunks(text)
    assert chunks == ["Intro\nThis | is not | table\nEnd"]


def test_csv_misaligned_columns():
    text = "H1,H2\nA1,A2\nB1,B2,B3\nEnd"
    chunks = DoclingLoader().split_into_chunks(text)
    assert chunks == [
        "H1,H2\nA1,A2",
        "B1,B2,B3",
        "End",
    ]
