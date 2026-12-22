"""Membaca CSV dataset persis seperti pemeriksaan browser.

`parse_csv` adalah port langsung `parseCsv` dan `read_rows` mengikuti aturan `checkCsv`
(frontend/src/lib/features/models/models.ts). Keduanya harus tetap sama: jumlah baris yang
dianotasi = `datasets.rows` yang dihitung browser saat unggah.
"""

import re
from dataclasses import dataclass

_ISO_DATE = re.compile(r"^\d{4}-\d{2}-\d{2}$")


class CsvError(Exception):
    """Pesannya aman ditampilkan ke pengguna."""


@dataclass(frozen=True)
class Row:
    # Urutan baris data (1 = baris pertama di bawah header) setelah baris kosong dibuang.
    row_no: int
    teks: str
    daerah: str
    sumber: str
    tanggal: str


def parse_csv(text: str) -> list[list[str]]:
    rows: list[list[str]] = []
    row: list[str] = []
    field: list[str] = []
    quoted = False
    src = text[1:] if text.startswith("\ufeff") else text  # buang BOM Excel
    i, n = 0, len(src)
    while i < n:
        ch = src[i]
        if quoted:
            if ch == '"':
                if i + 1 < n and src[i + 1] == '"':
                    field.append('"')
                    i += 1
                else:
                    quoted = False
            else:
                field.append(ch)
        elif ch == '"':
            quoted = True
        elif ch == ",":
            row.append("".join(field))
            field = []
        elif ch in "\n\r":
            if ch == "\r" and i + 1 < n and src[i + 1] == "\n":
                i += 1
            row.append("".join(field))
            rows.append(row)
            row, field = [], []
        else:
            field.append(ch)
        i += 1
    if field or row:
        row.append("".join(field))
        rows.append(row)
    # Baris kosong (mis. baris baru di akhir file) diabaikan.
    return [r for r in rows if any(c.strip() for c in r)]


def read_rows(text: str) -> list[Row]:
    """Baris data yang lolos aturan checkCsv. CsvError bila kolom teks tidak ada."""
    parsed = parse_csv(text)
    if not parsed:
        raise CsvError("Kolom teks tidak ada.")
    cols = [h.strip().lower() for h in parsed[0]]
    if "teks" not in cols:
        raise CsvError("Kolom teks tidak ada.")

    def index(name: str) -> int:
        return cols.index(name) if name in cols else -1

    i_text, i_region = index("teks"), index("daerah")
    i_source, i_date = index("sumber"), index("tanggal")

    def cell(r: list[str], i: int) -> str:
        return r[i].strip() if 0 <= i < len(r) else ""

    out: list[Row] = []
    for no, r in enumerate(parsed[1:], start=1):
        teks = cell(r, i_text)
        tanggal = cell(r, i_date)
        if not teks or (i_date >= 0 and not _ISO_DATE.match(tanggal)):
            continue
        out.append(Row(no, teks, cell(r, i_region), cell(r, i_source), tanggal))
    return out
