import json
from pathlib import Path

import pytest
from transformers import BertConfig, BertForSequenceClassification, BertTokenizer

from ml import jobs
from ml.annotate import AnnotateError, annotate_dataset
from ml.config import Settings
from ml.jobs import JobContext

PREFIX = "annotators/o/m/rev/"
VOCAB = ["[PAD]", "[UNK]", "[CLS]", "[SEP]", "[MASK]", "rumah", "bagus", "banjir"]


class DirStorage:
    """Storage palsu: objek model dibaca dari folder lokal, objek lain dari `files`."""

    def __init__(self, model_dir: Path):
        self.model_dir = model_dir
        self.files: dict[tuple[str, str], bytes] = {}
        self.uploads: dict[tuple[str, str], bytes] = {}

    def _read(self, bucket: str, key: str) -> bytes:
        if bucket == "models" and key.startswith(PREFIX):
            return (self.model_dir / key[len(PREFIX) :]).read_bytes()
        return self.files[(bucket, key)]

    def get_object(self, bucket: str, key: str) -> bytes:
        return self._read(bucket, key)

    def download_file(self, bucket: str, key: str, path: Path) -> None:
        Path(path).write_bytes(self._read(bucket, key))

    def put_object(self, bucket: str, key: str, body: bytes) -> None:
        self.uploads[(bucket, key)] = body

    def upload_file(self, bucket: str, key: str, path: Path, on_bytes) -> None:
        data = Path(path).read_bytes()
        self.uploads[(bucket, key)] = data
        on_bytes(len(data))


@pytest.fixture
def tiny_model(tmp_path):
    d = tmp_path / "model"
    d.mkdir()
    id2label = {0: "POSITIVE", 1: "NEUTRAL", 2: "NEGATIVE"}
    config = BertConfig(
        vocab_size=len(VOCAB),
        hidden_size=16,
        num_hidden_layers=1,
        num_attention_heads=2,
        intermediate_size=32,
        max_position_embeddings=64,
        num_labels=3,
        id2label=id2label,
        label2id={v: k for k, v in id2label.items()},
    )
    BertForSequenceClassification(config).save_pretrained(d, safe_serialization=True)
    vocab = tmp_path / "vocab.txt"
    vocab.write_text("\n".join(VOCAB) + "\n")
    BertTokenizer(vocab_file=str(vocab)).save_pretrained(d)
    files = [{"name": p.name, "size": p.stat().st_size} for p in sorted(d.iterdir())]
    (d / "manifest.json").write_text(json.dumps({"files": files}))
    return d


@pytest.fixture
def ctx(tmp_path, tiny_model):
    calls: list[tuple[int, str]] = []
    tmp = tmp_path / "tmp"
    tmp.mkdir()
    settings = Settings(
        redis_url="redis://unused",
        s3_endpoint="http://unused",
        s3_access_key="a",
        s3_secret_key="b",
        hf_tmp_dir=str(tmp),
    )
    c = JobContext(
        job_id="j1",
        storage=DirStorage(tiny_model),
        settings=settings,
        progress=lambda p, m: calls.append((p, m)),
    )
    c.calls = calls
    return c


def payload(**over) -> dict:
    return {
        "run_id": "r1",
        "dataset_bucket": "datasets",
        "dataset_key": "d1.csv",
        "model_bucket": "models",
        "model_prefix": PREFIX,
        "result_bucket": "datasets",
        "result_key": "annotations/r1.jsonl",
    } | over


def test_annotate_writes_jsonl(ctx):
    csv = (
        "teks,daerah,sumber,tanggal\n"
        "rumah bagus,Kota Surabaya,Google Maps,2025-01-02\n"
        ",x,y,2025-01-02\n"
        "banjir,,,2025-02-03\n"
    )
    ctx.storage.files[("datasets", "d1.csv")] = ("\ufeff" + csv).encode()
    annotate_dataset(ctx, payload())
    body = ctx.storage.uploads[("datasets", "annotations/r1.jsonl")].decode()
    lines = [json.loads(line) for line in body.splitlines()]
    assert [line["row_no"] for line in lines] == [1, 3]
    assert lines[0] | {"label": None, "score": None} == {
        "row_no": 1,
        "teks": "rumah bagus",
        "daerah": "Kota Surabaya",
        "sumber": "Google Maps",
        "tanggal": "2025-01-02",
        "label": None,
        "score": None,
    }
    assert all(line["label"] in {"POSITIVE", "NEUTRAL", "NEGATIVE"} for line in lines)
    assert all(0 <= line["score"] <= 1 for line in lines)
    assert ctx.calls[0] == (0, "memuat model")
    assert (95, "menyimpan") in ctx.calls
    assert any(m == "2/2" for _, m in ctx.calls)
    # File sementara dibersihkan.
    assert list(Path(ctx.settings.hf_tmp_dir).iterdir()) == []


def test_annotate_long_text_is_truncated(ctx):
    ctx.storage.files[("datasets", "d1.csv")] = ("teks\n" + "rumah " * 500 + "\n").encode()
    annotate_dataset(ctx, payload())
    assert ctx.storage.uploads[("datasets", "annotations/r1.jsonl")]


@pytest.mark.parametrize(
    "over",
    [
        {"model_prefix": "annotators/../x/"},
        {"model_prefix": "other/o/m/rev/"},
        {"result_key": "d1.csv"},
        {"dataset_key": ""},
    ],
)
def test_annotate_rejects_bad_payload(ctx, over):
    with pytest.raises(AnnotateError, match="Payload tidak valid."):
        annotate_dataset(ctx, payload(**over))


def test_annotate_missing_text_column(ctx):
    ctx.storage.files[("datasets", "d1.csv")] = b"isi\na\n"
    with pytest.raises(AnnotateError, match="Kolom teks tidak ada."):
        annotate_dataset(ctx, payload())


def test_annotate_missing_dataset(ctx):
    with pytest.raises(AnnotateError, match="Dataset tidak bisa dibaca."):
        annotate_dataset(ctx, payload())


def test_annotate_broken_model_is_safe_error(ctx, tiny_model):
    ctx.storage.files[("datasets", "d1.csv")] = b"teks\nrumah\n"
    (tiny_model / "config.json").write_text("{")
    with pytest.raises(AnnotateError, match="Model tidak bisa dimuat."):
        annotate_dataset(ctx, payload())


def test_annotate_non_utf8_csv_like_browser(ctx):
    """Browser membaca dengan File.text() (byte rusak → U+FFFD, tidak gagal); worker harus sama."""
    ctx.storage.files[("datasets", "d1.csv")] = b"teks\nrumah \x92bagus\x92\nbanjir\n"
    annotate_dataset(ctx, payload())
    lines = ctx.storage.uploads[("datasets", "annotations/r1.jsonl")].decode().splitlines()
    rows = [json.loads(line) for line in lines]
    assert [r["teks"] for r in rows] == ["rumah \ufffdbagus\ufffd", "banjir"]


def test_annotate_refuses_pickle_weights(ctx, tiny_model):
    """Bobot .bin (pickle) tidak pernah dimuat, walau tercantum di manifest: hanya safetensors."""
    import torch
    from safetensors.torch import load_file

    ctx.storage.files[("datasets", "d1.csv")] = b"teks\nrumah\n"
    weights = tiny_model / "model.safetensors"
    torch.save(load_file(weights), tiny_model / "pytorch_model.bin")
    weights.unlink()
    files = [{"name": p.name, "size": p.stat().st_size} for p in sorted(tiny_model.iterdir())]
    (tiny_model / "manifest.json").write_text(json.dumps({"files": files}))
    with pytest.raises(AnnotateError, match="Model tidak bisa dimuat."):
        annotate_dataset(ctx, payload())


def test_handler_registered():
    assert jobs.HANDLERS["annotate_dataset"] is annotate_dataset
