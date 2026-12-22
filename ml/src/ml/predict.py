"""Job predict_dataset: tebak sentimen semua teks satu dataset dengan model hasil training.

Model (trained/<id>/model.joblib, ditulis train_model) dan CSV dibaca dari SeaweedFS; hasilnya JSONL
di result_key. Worker tidak menyentuh Postgres: backend Go mengimpor JSONL itu.
Alur: prompt/complex-problem/LABEL_DARI_MODEL_AKTIF.md.
"""

from __future__ import annotations

import json
import logging
import tempfile
from pathlib import Path
from typing import TYPE_CHECKING

import joblib
import sklearn

from ml.csvrows import CsvError, Row, read_rows
from ml.preprocess import clean_text, get_language

if TYPE_CHECKING:
    from ml.jobs import JobContext

log = logging.getLogger("ml.predict")

BATCH = 200
KEYS = (
    "prediction_id",
    "dataset_bucket",
    "dataset_key",
    "model_bucket",
    "model_key",
    "result_bucket",
    "result_key",
)


class PredictError(Exception):
    """Pesannya aman ditampilkan ke pengguna; detail ada di log ml-worker."""


def _check_payload(p: dict) -> None:
    if not all(isinstance(p.get(k), str) and p[k] for k in KEYS):
        raise PredictError("Payload tidak valid.")
    model = p["model_key"].split("/")
    # joblib = pickle: hanya boleh memuat file yang ditulis train_model sendiri.
    if len(model) != 3 or model[0] != "trained" or model[2] != "model.joblib" or model[1] == "..":
        raise PredictError("Payload tidak valid.")
    if p["result_key"] != f"predictions/{p['prediction_id']}.jsonl":
        raise PredictError("Payload tidak valid.")


def _load_model(ctx: JobContext, p: dict) -> dict:
    try:
        with tempfile.TemporaryDirectory(dir=ctx.settings.hf_tmp_dir) as tmp:
            path = Path(tmp) / "model.joblib"
            ctx.storage.download_file(p["model_bucket"], p["model_key"], path)
            artifact = joblib.load(path)
        # Model sebelum 2026-12-22 belum mencatat versi: dianggap sama dengan image sekarang.
        version = artifact.get("sklearn", sklearn.__version__)
        get_language(artifact["library"])
    except Exception as exc:
        log.exception("load model %s", p["model_key"])
        raise PredictError("Model tidak bisa dimuat. Latih ulang model ini.") from exc
    if version != sklearn.__version__:
        log.error("model %s: sklearn %s, image %s", p["model_key"], version, sklearn.__version__)
        raise PredictError("Model dibuat dengan versi lama. Latih ulang model ini.")
    return artifact


def _read_dataset(ctx: JobContext, p: dict) -> list[Row]:
    try:
        text = ctx.storage.get_object(p["dataset_bucket"], p["dataset_key"]).decode(
            "utf-8-sig", errors="replace"
        )  # sama dengan annotate_dataset dan File.text() di browser
    except Exception as exc:
        log.exception("read dataset %s", p["dataset_key"])
        raise PredictError("Dataset tidak bisa dibaca.") from exc
    try:
        return read_rows(text)
    except CsvError as exc:
        raise PredictError(str(exc)) from exc


def predict_kinds(artifact: dict, texts: list[str]) -> list[str | None]:
    """Label tiap teks. None bila tidak ada satu kata pun yang dikenal model (TF-IDF nol)."""
    lang = get_language(artifact["library"])
    cleaned = [clean_text(t, artifact["preprocess"], lang) for t in texts]
    pipeline = artifact["pipeline"]
    features = pipeline.named_steps["tfidf"].transform(cleaned)
    known = features.getnnz(axis=1) > 0
    kinds = pipeline.named_steps["clf"].predict(features)
    return [str(k) if ok else None for k, ok in zip(kinds, known, strict=True)]


def predict_dataset(ctx: JobContext, payload: dict) -> None:
    _check_payload(payload)
    ctx.progress(0, "")
    artifact = _load_model(ctx, payload)
    rows = _read_dataset(ctx, payload)
    lines: list[str] = []
    for start in range(0, len(rows), BATCH):
        batch = rows[start : start + BATCH]
        for r, kind in zip(batch, predict_kinds(artifact, [r.teks for r in batch]), strict=True):
            line = {
                "row_no": r.row_no,
                "teks": r.teks,
                "daerah": r.daerah,
                "sumber": r.sumber,
                "tanggal": r.tanggal,
                "kind": kind,
            }
            lines.append(json.dumps(line, ensure_ascii=False))
        done = start + len(batch)
        ctx.progress(int(95 * done / len(rows)), f"{done}/{len(rows)}")
    try:
        body = "\n".join(lines).encode("utf-8")
        ctx.storage.put_object(payload["result_bucket"], payload["result_key"], body)
    except Exception as exc:
        log.exception("save result %s", payload["result_key"])
        raise PredictError("Hasil tebakan tidak bisa disimpan.") from exc


def cleanup_predict_dataset(ctx: JobContext, payload: dict) -> None:
    """Hapus hasil job yang dibatalkan (dataset dihapus atau model lain diaktifkan)."""
    pid, bucket = payload.get("prediction_id"), payload.get("result_bucket")
    if isinstance(pid, str) and pid and isinstance(bucket, str) and bucket:
        ctx.storage.delete_prefix(bucket, f"predictions/{pid}.jsonl")
