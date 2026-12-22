import json
import uuid
from pathlib import Path

import fakeredis
import pytest

from ml import jobs, worker
from ml.config import Settings
from ml.jobs import JobContext
from ml.train import ALGORITHMS, TrainError, cleanup_train_model, split, train_model

TID = "t1"
DATA_BUCKET = "datasets"
MODEL_BUCKET = "models"
STEPS_OFF = {"caseFolding": True, "cleanSymbols": True, "stopwords": False, "lemmatize": False}
WORDS = {"neg": "banjir rusak mahal", "neu": "lokasi luas kamar", "pos": "bagus nyaman asri"}


class MemStorage:
    def __init__(self, on_put=None):
        self.files: dict[tuple[str, str], bytes] = {}
        self.order: list[str] = []
        self.deleted: list[tuple[str, str]] = []
        self.on_put = on_put

    def get_object(self, bucket, key):
        return self.files[(bucket, key)]

    def download_file(self, bucket, key, path):
        Path(path).write_bytes(self.files[(bucket, key)])

    def put_object(self, bucket, key, body):
        self.files[(bucket, key)] = body
        self.order.append(key)
        if self.on_put and key.endswith("result.json"):
            self.on_put()

    def upload_file(self, bucket, key, path, on_bytes):
        self.files[(bucket, key)] = Path(path).read_bytes()
        self.order.append(key)

    def delete_prefix(self, bucket, prefix):
        self.deleted.append((bucket, prefix))
        for k in [k for k in self.files if k[0] == bucket and k[1].startswith(prefix)]:
            del self.files[k]


def enqueue(r, job_type, payload):
    job_id = str(uuid.uuid4())
    r.hset(f"ml:job:{job_id}", mapping={"type": job_type, "status": "queued", "attempts": 0})
    worker.ensure_group(r)
    r.xadd(worker.STREAM, {"id": job_id, "type": job_type, "payload": payload})
    return job_id


def read_one(r):
    [[_, [(msg_id, fields)]]] = r.xreadgroup(worker.GROUP, "c1", {worker.STREAM: ">"}, count=1)
    return msg_id, fields


def make_rows(n_per=20, text=None):
    rows = []
    for i in range(n_per):
        for kind in ("neg", "neu", "pos"):
            teks = text or f"{WORDS[kind]} unit{i % 5} rumah"
            rows.append({"row_no": len(rows) + 1, "teks": teks, "kind": kind})
    return rows


def payload(algorithm="svm", steps=None, **over):
    p = {
        "training_id": TID,
        "data_bucket": DATA_BUCKET,
        "data_key": f"trainings/{TID}/data.jsonl",
        "model_bucket": MODEL_BUCKET,
        "model_prefix": f"trained/{TID}/",
        "algorithm": algorithm,
        "library": "sastrawi",
        "preprocess": steps or STEPS_OFF,
    }
    p.update(over)
    return p


def put_data(storage, rows):
    body = "\n".join(json.dumps(r) for r in rows).encode()
    storage.files[(DATA_BUCKET, f"trainings/{TID}/data.jsonl")] = body


def make_ctx(storage, tmp_path, calls=None):
    tmp = tmp_path / "tmp"
    tmp.mkdir(exist_ok=True)
    settings = Settings(
        redis_url="redis://unused",
        s3_endpoint="http://unused",
        s3_access_key="a",
        s3_secret_key="b",
        hf_tmp_dir=str(tmp),
    )

    def progress(pct, msg):
        if calls is not None:
            calls.append((pct, msg))

    return JobContext(job_id="j", storage=storage, settings=settings, progress=progress)


def test_algorithm_ids():
    assert sorted(ALGORITHMS) == ["knn", "logreg", "nb", "rf", "svm"]


@pytest.mark.parametrize("algo", ["svm", "nb", "logreg", "rf", "knn"])
def test_each_algorithm_confusion(algo, tmp_path):
    st = MemStorage()
    put_data(st, make_rows())
    train_model(make_ctx(st, tmp_path), payload(algo))
    result = json.loads(st.files[(MODEL_BUCKET, f"trained/{TID}/result.json")])
    assert set(result) == {"train", "test", "confusion"}
    assert result["train"] == 48 and result["test"] == 12
    conf = result["confusion"]
    assert len(conf) == 3 and all(len(r) == 3 for r in conf)
    assert sum(map(sum, conf)) == 12
    assert st.order.index(f"trained/{TID}/model.joblib") < st.order.index(
        f"trained/{TID}/result.json"
    )
    assert st.order[-1] == f"trained/{TID}/result.json"


def test_split_deterministic():
    rows = make_rows()
    a = [r["row_no"] for r in split(rows)[1]]
    b = [r["row_no"] for r in split(list(reversed(rows)))[1]]
    assert a == b
    test = split(rows)[1]
    for kind in ("neg", "neu", "pos"):
        assert sum(r["kind"] == kind for r in test) == 4


def test_progress_steps(tmp_path):
    st = MemStorage()
    put_data(st, make_rows())
    calls: list[tuple[int, str]] = []
    train_model(make_ctx(st, tmp_path, calls), payload())
    msgs = [m for _, m in calls]
    assert msgs[0] == "preprocess:0/60"
    assert "preprocess:60/60" in msgs
    tail = msgs[msgs.index("preprocess:60/60") + 1 :]
    assert tail == ["features", "fit", "evaluate", "save"]
    assert dict((m, p) for p, m in calls)["features"] == 40
    pcts = [p for p, _ in calls]
    assert pcts == sorted(pcts) and pcts[-1] == 95


def test_bad_payload(tmp_path):
    st = MemStorage()
    for bad in (
        payload(data_key="trainings/x/data.jsonl"),
        payload("bert"),
        payload(library="nltk"),
        payload(model_prefix="trained/other/"),
        payload(training_id=""),
        payload(preprocess="x"),
    ):
        with pytest.raises(TrainError, match="^Payload tidak valid.$"):
            train_model(make_ctx(st, tmp_path), bad)


def test_data_missing(tmp_path):
    with pytest.raises(TrainError, match="^Data latih tidak bisa dibaca.$"):
        train_model(make_ctx(MemStorage(), tmp_path), payload())


def test_bad_rows(tmp_path):
    st = MemStorage()
    rows = make_rows()
    rows[0]["kind"] = "xxx"
    put_data(st, rows)
    with pytest.raises(TrainError, match="^Data latih tidak bisa dibaca.$"):
        train_model(make_ctx(st, tmp_path), payload())


def test_all_empty_after_preprocess(tmp_path):
    st = MemStorage()
    put_data(st, make_rows(text="yang dan di"))
    steps = {"caseFolding": True, "cleanSymbols": True, "stopwords": True, "lemmatize": False}
    with pytest.raises(TrainError, match="^Teks kosong setelah preprocessing.$"):
        train_model(make_ctx(st, tmp_path), payload(steps=steps))


def test_no_terms_after_min_df(tmp_path):
    st = MemStorage()
    rows = make_rows()
    for i, r in enumerate(rows):
        r["teks"] = f"kata{i}x"
    put_data(st, rows)
    with pytest.raises(TrainError, match="^Teks kosong setelah preprocessing.$"):
        train_model(make_ctx(st, tmp_path), payload())


def test_cleanup_deletes_prefixes(tmp_path):
    st = MemStorage()
    cleanup_train_model(make_ctx(st, tmp_path), payload())
    assert (DATA_BUCKET, f"trainings/{TID}/") in st.deleted
    assert (MODEL_BUCKET, f"trained/{TID}/") in st.deleted


def test_cleanup_empty_payload(tmp_path):
    st = MemStorage()
    cleanup_train_model(make_ctx(st, tmp_path), {})
    assert st.deleted == []


def test_registered():
    assert jobs.HANDLERS["train_model"] is train_model
    assert jobs.CLEANUPS["train_model"] is cleanup_train_model


def test_cancel_after_save_removes_artifacts(tmp_path):
    r = fakeredis.FakeRedis(decode_responses=True)
    settings = make_ctx(MemStorage(), tmp_path).settings
    job_id = enqueue(r, "train_model", json.dumps(payload()))
    st = MemStorage(on_put=lambda: r.set(worker.cancel_key(job_id), "1"))
    put_data(st, make_rows())
    worker.process_message(r, st, settings, *read_one(r))
    assert not [k for k in st.files if k[1].startswith(f"trained/{TID}/")]
    assert (MODEL_BUCKET, f"trained/{TID}/") in st.deleted
    assert r.hgetall(f"ml:job:{job_id}") == {}
    assert r.xpending(worker.STREAM, worker.GROUP)["pending"] == 0
