import io
import json

import joblib
import pytest
from test_train import MODEL_BUCKET, STEPS_OFF, TID, MemStorage, make_rows
from test_train import payload as train_payload

from ml.config import Settings
from ml.jobs import CLEANUPS, HANDLERS, JobContext
from ml.predict import PredictError, cleanup_predict_dataset, predict_dataset
from ml.train import train_model

PID = "p1"
CSV = (
    "teks,daerah,sumber,tanggal\n"
    '"banjir rusak, mahal",Kota Surabaya,Maps,2026-01-02\n'
    "bagus nyaman asri,Malang,,2026-01-03\n"
    "zzz qqq,Malang,,2026-01-04\n"
    "tanggal salah,Malang,,kemarin\n"
)


def context(st):
    seen = []
    ctx = JobContext(
        job_id="j", storage=st, settings=Settings(), progress=lambda p, m: seen.append((p, m))
    )
    return ctx, seen


def payload(**over):
    return {
        "prediction_id": PID,
        "dataset_bucket": "datasets",
        "dataset_key": "d1.csv",
        "model_bucket": MODEL_BUCKET,
        "model_key": f"trained/{TID}/model.joblib",
        "result_bucket": "datasets",
        "result_key": f"predictions/{PID}.jsonl",
        **over,
    }


@pytest.fixture
def trained():
    st = MemStorage()
    data = "\n".join(json.dumps(r) for r in make_rows())
    st.files[("datasets", f"trainings/{TID}/data.jsonl")] = data.encode()
    ctx, _ = context(st)
    train_model(ctx, train_payload(steps=STEPS_OFF))
    st.files[("datasets", "d1.csv")] = CSV.encode()
    return st


def result(st):
    body = st.files[("datasets", f"predictions/{PID}.jsonl")].decode()
    return [json.loads(x) for x in body.splitlines()]


def test_predicts_every_readable_row(trained):
    ctx, seen = context(trained)
    predict_dataset(ctx, payload())
    rows = result(trained)
    # Baris bertanggal salah dilewati (aturan read_rows); teks tanpa kata dikenal → tanpa label.
    assert [(r["row_no"], r["kind"]) for r in rows] == [(1, "neg"), (2, "pos"), (3, None)]
    assert rows[0] == {
        "row_no": 1,
        "teks": "banjir rusak, mahal",
        "daerah": "Kota Surabaya",
        "sumber": "Maps",
        "tanggal": "2026-01-02",
        "kind": "neg",
    }
    assert seen[-1] == (95, "3/3")


def edit_artifact(st, **over):
    key = (MODEL_BUCKET, f"trained/{TID}/model.joblib")
    artifact = {**joblib.load(io.BytesIO(st.files[key])), **over}
    buf = io.BytesIO()
    joblib.dump({k: v for k, v in artifact.items() if v is not None}, buf)
    st.files[key] = buf.getvalue()


def test_other_sklearn_version_is_rejected(trained):
    edit_artifact(trained, sklearn="0.0.1")
    ctx, _ = context(trained)
    with pytest.raises(PredictError, match="Latih ulang"):
        predict_dataset(ctx, payload())


def test_model_without_recorded_version_still_works(trained):
    edit_artifact(trained, sklearn=None)
    ctx, _ = context(trained)
    predict_dataset(ctx, payload())
    assert len(result(trained)) == 3


@pytest.mark.parametrize(
    "over",
    [
        {"model_key": "annotators/x/model.joblib"},
        {"model_key": "trained/../model.joblib"},
        {"result_key": "d1.csv"},
        {"dataset_key": ""},
    ],
)
def test_bad_payload(trained, over):
    ctx, _ = context(trained)
    with pytest.raises(PredictError, match="Payload tidak valid"):
        predict_dataset(ctx, payload(**over))


def test_missing_files(trained):
    ctx, _ = context(trained)
    with pytest.raises(PredictError, match="Dataset tidak bisa dibaca"):
        predict_dataset(ctx, payload(dataset_key="hilang.csv"))
    with pytest.raises(PredictError, match="Model tidak bisa dimuat"):
        predict_dataset(ctx, payload(model_key="trained/hilang/model.joblib"))


def test_cleanup_only_removes_own_result(trained):
    ctx, _ = context(trained)
    predict_dataset(ctx, payload())
    cleanup_predict_dataset(ctx, {})
    assert ("datasets", f"predictions/{PID}.jsonl") in trained.files
    cleanup_predict_dataset(ctx, payload())
    assert ("datasets", f"predictions/{PID}.jsonl") not in trained.files
    assert ("datasets", "d1.csv") in trained.files


def test_registered():
    assert HANDLERS["predict_dataset"] is predict_dataset
    assert CLEANUPS["predict_dataset"] is cleanup_predict_dataset
