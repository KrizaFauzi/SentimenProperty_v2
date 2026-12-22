"""Job annotate_dataset: beri label sentimen ke setiap teks dataset dengan model Hugging Face.

Model (bucket models, prefix annotators/…) dan CSV (bucket datasets) dibaca dari SeaweedFS; hasilnya
ditulis sebagai JSONL ke result_key. Worker tidak menyentuh Postgres: backend Go mengimpor JSONL
itu saat job selesai. Alur: prompt/Feature-BE/hasil_anotasi.md.
"""

from __future__ import annotations

import json
import logging
import tempfile
from pathlib import Path
from typing import TYPE_CHECKING

import torch
from transformers import AutoModelForSequenceClassification, AutoTokenizer

from ml.csvrows import CsvError, Row, read_rows

if TYPE_CHECKING:
    from ml.jobs import JobContext

log = logging.getLogger("ml.annotate")

BATCH = 32
MAX_LENGTH = 512
KEYS = (
    "run_id",
    "dataset_bucket",
    "dataset_key",
    "model_bucket",
    "model_prefix",
    "result_bucket",
    "result_key",
)


class AnnotateError(Exception):
    """Pesannya aman ditampilkan ke pengguna; detail ada di log ml-worker."""


def _check_payload(p: dict) -> None:
    if not all(isinstance(p.get(k), str) and p[k] for k in KEYS):
        raise AnnotateError("Payload tidak valid.")
    prefix, result = p["model_prefix"], p["result_key"]
    parts = prefix.split("/")
    if not prefix.startswith("annotators/") or not prefix.endswith("/") or ".." in parts:
        raise AnnotateError("Payload tidak valid.")
    bad_result = not result.startswith("annotations/") or not result.endswith(".jsonl")
    if bad_result or ".." in result.split("/"):
        raise AnnotateError("Payload tidak valid.")


def _safe_name(name: object) -> str:
    if not isinstance(name, str) or not name or "/" in name or "\\" in name or name.startswith("."):
        raise ValueError(f"nama file tidak valid: {name!r}")
    return name


def _load_model(ctx: JobContext, p: dict, folder: Path):
    try:
        raw = ctx.storage.get_object(p["model_bucket"], p["model_prefix"] + "manifest.json")
        manifest = json.loads(raw)
        for f in manifest["files"]:
            name = _safe_name(f["name"])
            ctx.storage.download_file(p["model_bucket"], p["model_prefix"] + name, folder / name)
        # Hanya safetensors dan tanpa kode dari repo: file pickle (.bin) tidak pernah dimuat.
        tokenizer = AutoTokenizer.from_pretrained(folder, trust_remote_code=False)
        model = AutoModelForSequenceClassification.from_pretrained(
            folder, use_safetensors=True, trust_remote_code=False
        )
        model.eval()
        return tokenizer, model
    except Exception as exc:
        log.exception("load model %s", p["model_prefix"])
        raise AnnotateError("Model tidak bisa dimuat.") from exc


def _read_dataset(ctx: JobContext, p: dict) -> list[Row]:
    try:
        text = ctx.storage.get_object(p["dataset_bucket"], p["dataset_key"]).decode(
            "utf-8-sig", errors="replace"
        )  # sama dengan File.text() di browser: byte rusak → U+FFFD
    except Exception as exc:
        log.exception("read dataset %s", p["dataset_key"])
        raise AnnotateError("Dataset tidak bisa dibaca.") from exc
    try:
        return read_rows(text)
    except CsvError as exc:
        raise AnnotateError(str(exc)) from exc


def _max_length(tokenizer, model) -> int:
    """Batas token: terkecil dari tokenizer, posisi embedding model, dan 512.

    Tokenizer tanpa batas tersimpan melapor angka raksasa; model RoBERTa punya 514 posisi
    (2 offset).
    """
    limits = [MAX_LENGTH]
    candidates = (
        getattr(tokenizer, "model_max_length", None),
        getattr(model.config, "max_position_embeddings", None),
    )
    for value in candidates:
        if isinstance(value, int) and value > 0:
            limits.append(value)
    return min(limits)


def annotate_dataset(ctx: JobContext, payload: dict) -> None:
    _check_payload(payload)
    ctx.progress(0, "memuat model")
    with tempfile.TemporaryDirectory(dir=ctx.settings.hf_tmp_dir) as tmp:
        folder = Path(tmp)
        model_dir = folder / "model"
        model_dir.mkdir()
        tokenizer, model = _load_model(ctx, payload, model_dir)
        rows = _read_dataset(ctx, payload)
        id2label = model.config.id2label
        max_length = _max_length(tokenizer, model)
        ctx.progress(10, f"0/{len(rows)}")

        out = folder / "result.jsonl"
        with out.open("w", encoding="utf-8") as f, torch.inference_mode():
            for start in range(0, len(rows), BATCH):
                batch = rows[start : start + BATCH]
                enc = tokenizer(
                    [r.teks for r in batch],
                    truncation=True,
                    max_length=max_length,
                    padding=True,
                    return_tensors="pt",
                )
                probs = torch.softmax(model(**enc).logits, dim=-1)
                scores, idx = probs.max(dim=-1)
                for r, score, i in zip(batch, scores.tolist(), idx.tolist(), strict=True):
                    line = {
                        "row_no": r.row_no,
                        "teks": r.teks,
                        "daerah": r.daerah,
                        "sumber": r.sumber,
                        "tanggal": r.tanggal,
                        "label": id2label[i],
                        "score": round(float(score), 6),
                    }
                    f.write(json.dumps(line, ensure_ascii=False) + "\n")
                done = start + len(batch)
                ctx.progress(10 + int(85 * done / len(rows)), f"{done}/{len(rows)}")

        ctx.progress(95, "menyimpan")
        try:
            bucket, key = payload["result_bucket"], payload["result_key"]
            ctx.storage.upload_file(bucket, key, out, lambda _n: None)
        except Exception as exc:
            log.exception("upload result %s", payload["result_key"])
            raise AnnotateError("Hasil anotasi tidak bisa disimpan.") from exc
