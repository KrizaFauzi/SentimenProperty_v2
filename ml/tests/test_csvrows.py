import pytest

from ml.csvrows import CsvError, Row, parse_csv, read_rows


def test_parse_csv_matches_browser():
    # Kasus yang sama dengan frontend/src/lib/features/models/models.test.ts (parseCsv).
    assert parse_csv('\ufeffteks,label\r\n"a, ""b""",positif\n"baris\nbaru",netral\n\n') == [
        ["teks", "label"],
        ['a, "b"', "positif"],
        ["baris\nbaru", "netral"],
    ]


def test_parse_csv_lone_cr_and_last_line_without_newline():
    assert parse_csv("a,b\rc,d") == [["a", "b"], ["c", "d"]]


def test_read_rows_skips_like_checkcsv():
    text = (
        " Teks ,Daerah,tanggal\n"
        "bagus, Kota Surabaya ,2025-01-02\n"
        ",X,2025-01-02\n"
        "jelek,Y,02-01-2025\n"
        "\n"
        " ok ,,2025-03-04\n"
    )
    assert read_rows(text) == [
        Row(row_no=1, teks="bagus", daerah="Kota Surabaya", sumber="", tanggal="2025-01-02"),
        Row(row_no=4, teks="ok", daerah="", sumber="", tanggal="2025-03-04"),
    ]


def test_read_rows_without_date_column_keeps_rows():
    assert [r.row_no for r in read_rows("teks\na\nb\n")] == [1, 2]


def test_read_rows_short_row_missing_cells():
    assert read_rows("daerah,teks,sumber\nX\nY,isi\n") == [
        Row(row_no=2, teks="isi", daerah="Y", sumber="", tanggal="")
    ]


def test_read_rows_requires_teks():
    with pytest.raises(CsvError, match="Kolom teks tidak ada."):
        read_rows("isi\na\n")


def test_read_rows_empty_file():
    with pytest.raises(CsvError, match="Kolom teks tidak ada."):
        read_rows("")
