"""Job train_model: latih klasifikasi scikit-learn dari hasil anotasi, simpan model + konfusi.

Go menulis trainings/<id>/data.jsonl ({row_no, teks, kind}) ke bucket datasets; worker menulis
trained/<id>/model.joblib lalu result.json (paling akhir) ke bucket models. Worker tidak menyentuh
Postgres. Alur: prompt/Feature-BE/TRAINING.md.
"""

from __future__ import annotations

import json
import logging
import tempfile
from collections.abc import Callable
from pathlib import Path
from typing import TYPE_CHECKING

import joblib
import sklearn
from sklearn.ensemble import RandomForestClassifier
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import confusion_matrix
from sklearn.model_selection import train_test_split
from sklearn.naive_bayes import MultinomialNB
from sklearn.neighbors import KNeighborsClassifier
from sklearn.pipeline import Pipeline
from sklearn.svm import LinearSVC

from ml.preprocess import LIBRARIES, clean_text, get_language, parse_steps

if TYPE_CHECKING:
    from ml.jobs import JobContext

log = logging.getLogger("ml.train")

CLASSES = ("neg", "neu", "pos")
KEYS = (
    "training_id",
    "data_bucket",
    "data_key",
    "model_bucket",
    "model_prefix",
    "algorithm",
    "library",
)
PROGRESS_EVERY = 200

ALGORITHMS: dict[str, Callable[[], object]] = {
    "svm": lambda: LinearSVC(C=1.0, class_weight="balanced"),
    "nb": lambda: MultinomialNB(alpha=1.0),
    "logreg": lambda: LogisticRegression(max_iter=1000, class_weight="balanced"),
    "rf": lambda: RandomForestClassifier(
        n_estimators=300, class_weight="balanced", random_state=42, n_jobs=-1
    ),
    "knn": lambda: KNeighborsClassifier(n_neighbors=5, metric="cosine"),
}


class TrainError(Exception):
    """Pesannya aman ditampilkan ke pengguna; detail ada di log ml-worker."""


def make_vectorizer() -> TfidfVectorizer:
    return TfidfVectorizer(ngram_range=(1, 2), min_df=2, max_features=50000, sublinear_tf=True)


def _check_payload(p: dict) -> dict[str, bool]:
    if not all(isinstance(p.get(k), str) and p[k] for k in KEYS):
        raise TrainError("Payload tidak valid.")
    tid = p["training_id"]
    if p["data_key"] != f"trainings/{tid}/data.jsonl" or p["model_prefix"] != f"trained/{tid}/":
        raise TrainError("Payload tidak valid.")
    if p["algorithm"] not in ALGORITHMS or p["library"] not in LIBRARIES:
        raise TrainError("Payload tidak valid.")
    try:
        return parse_steps(p.get("preprocess"))
    except ValueError as exc:
        raise TrainError("Payload tidak valid.") from exc


def _read_rows(ctx: JobContext, p: dict) -> list[dict]:
    try:
        raw = ctx.storage.get_object(p["data_bucket"], p["data_key"]).decode("utf-8")
        rows = [json.loads(line) for line in raw.splitlines() if line.strip()]
        for r in rows:
            if not (
                isinstance(r["row_no"], int) and isinstance(r["teks"], str) and r["kind"] in CLASSES
            ):
                raise ValueError("baris tidak valid")
    except Exception as exc:
        log.exception("read data %s", p["data_key"])
        raise TrainError("Data latih tidak bisa dibaca.") from exc
    if not rows:
        raise TrainError("Data latih tidak bisa dibaca.")
    return rows


def split(rows: list[dict]) -> tuple[list[dict], list[dict]]:
    ordered = sorted(rows, key=lambda r: r["row_no"])
    train, test = train_test_split(
        ordered, test_size=0.2, stratify=[r["kind"] for r in ordered], random_state=42
    )
    return train, test


def train_model(ctx: JobContext, payload: dict) -> None:
    steps = _check_payload(payload)
    rows = _read_rows(ctx, payload)
    total = len(rows)
    ctx.progress(0, f"preprocess:0/{total}")
    try:
        train, test = split(rows)
    except ValueError as exc:
        log.exception("split")
        raise TrainError("Data latih tidak bisa dibaca.") from exc

    lang = get_language(payload["library"])
    done = 0

    def clean(part: list[dict]) -> list[str]:
        nonlocal done
        out = []
        for r in part:
            out.append(clean_text(r["teks"], steps, lang))
            done += 1
            if done % PROGRESS_EVERY == 0 or done == total:
                ctx.progress(int(40 * done / total), f"preprocess:{done}/{total}")
        return out

    x_train, x_test = clean(train), clean(test)
    y_train = [r["kind"] for r in train]
    y_test = [r["kind"] for r in test]

    ctx.progress(40, "features")
    vec = make_vectorizer()
    try:
        features = vec.fit_transform(x_train)
    except ValueError as exc:
        # "empty vocabulary" atau "no terms remain" (min_df): keduanya = teks tak berguna
        raise TrainError("Teks kosong setelah preprocessing.") from exc

    ctx.progress(55, "fit")
    clf = ALGORITHMS[payload["algorithm"]]()
    clf.fit(features, y_train)
    pipeline = Pipeline([("tfidf", vec), ("clf", clf)])

    ctx.progress(85, "evaluate")
    y_pred = pipeline.predict(x_test)
    confusion = confusion_matrix(y_test, y_pred, labels=list(CLASSES)).tolist()
    result = {"train": len(train), "test": len(test), "confusion": confusion}

    ctx.progress(95, "save")
    prefix, bucket = payload["model_prefix"], payload["model_bucket"]
    artifact = {
        "pipeline": pipeline,
        "algorithm": payload["algorithm"],
        "library": payload["library"],
        "preprocess": steps,
        "classes": list(CLASSES),
        # Diperiksa predict_dataset: file joblib hanya aman dibaca versi scikit-learn yang sama.
        "sklearn": sklearn.__version__,
    }
    try:
        with tempfile.TemporaryDirectory(dir=ctx.settings.hf_tmp_dir) as tmp:
            path = Path(tmp) / "model.joblib"
            joblib.dump(artifact, path)
            ctx.storage.upload_file(bucket, prefix + "model.joblib", path, lambda _n: None)
        ctx.storage.put_object(bucket, prefix + "result.json", json.dumps(result).encode())
    except Exception as exc:
        log.exception("save model %s", prefix)
        raise TrainError("Model tidak bisa disimpan.") from exc


def cleanup_train_model(ctx: JobContext, payload: dict) -> None:
    """Hapus data latih dan artefak model; payload tak lengkap ({}) tidak melakukan apa-apa."""
    tid = payload.get("training_id")
    data_bucket, model_bucket = payload.get("data_bucket"), payload.get("model_bucket")
    if not (isinstance(tid, str) and tid and isinstance(data_bucket, str) and data_bucket):
        return
    if not (isinstance(model_bucket, str) and model_bucket):
        return
    ctx.storage.delete_prefix(data_bucket, f"trainings/{tid}/")
    ctx.storage.delete_prefix(model_bucket, f"trained/{tid}/")
