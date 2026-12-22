import hashlib
import json
from pathlib import Path

import httpx
import pytest
import torch
from safetensors import safe_open
from safetensors.torch import load_file

from ml import jobs
from ml.config import Settings
from ml.hfmodel import convert_bin_to_safetensors, download_hf_model


class FakeDownloader:
    """Menulis isi tetap per nama file dan melapor byte dalam dua potong."""

    def __init__(self, contents: dict[str, bytes], fail_on: str | None = None, error=None):
        self.contents = contents
        self.fail_on = fail_on
        self.error = error or httpx.ConnectError("connect to http://10.0.0.5:443 failed")
        self.urls: list[str] = []

    def fetch(self, url: str, dest: Path, on_bytes) -> None:
        self.urls.append(url)
        name = url.rsplit("/", 1)[-1]
        if name == self.fail_on:
            raise self.error
        data = self.contents[name]
        dest.write_bytes(data)
        half = len(data) // 2
        on_bytes(half)
        on_bytes(len(data) - half)


class FakeStorage:
    def __init__(self):
        self.uploads: list[tuple[str, str, bytes]] = []

    def put_object(self, bucket: str, key: str, body: bytes) -> None:
        self.uploads.append((bucket, key, body))

    def upload_file(self, bucket: str, key: str, path: Path, on_bytes) -> None:
        data = Path(path).read_bytes()
        self.uploads.append((bucket, key, data))
        on_bytes(len(data))


@pytest.fixture
def settings(tmp_path):
    return Settings(
        redis_url="redis://unused",
        s3_endpoint="http://unused",
        s3_access_key="a",
        s3_secret_key="b",
        hf_endpoint="https://hub.test",
        hf_tmp_dir=str(tmp_path),
    )


def make_ctx(settings, downloader, storage=None):
    calls: list[tuple[int, str]] = []
    ctx = jobs.JobContext(
        job_id="j1",
        storage=storage or FakeStorage(),
        settings=settings,
        progress=lambda pct, msg: calls.append((pct, msg)),
        downloader=downloader,
    )
    return ctx, calls


def payload(files: dict[str, bytes], weights_format="safetensors") -> dict:
    return {
        "model_id": "m1",
        "repo": "a/b",
        "revision": "abc",
        "files": [{"name": n, "size": len(d)} for n, d in files.items()],
        "weights_format": weights_format,
        "bucket": "models",
        "prefix": "annotators/a/b/abc/",
    }


SAFE_FILES = {
    "config.json": b'{"id2label":{"0":"pos","1":"neg"}}',
    "model.safetensors": b"x" * 1000,
    "tokenizer.json": b"{}" * 50,
}


def bin_bytes(state: dict, path: Path) -> bytes:
    torch.save(state, path)
    return path.read_bytes()


def test_download_safetensors_uploads_and_manifest_last(settings):
    dl = FakeDownloader(SAFE_FILES)
    ctx, _ = make_ctx(settings, dl)
    download_hf_model(ctx, payload(SAFE_FILES))

    assert dl.urls == [f"https://hub.test/a/b/resolve/abc/{n}" for n in SAFE_FILES]
    keys = [k for _, k, _ in ctx.storage.uploads]
    assert keys[-1] == "annotators/a/b/abc/manifest.json"
    assert sorted(keys[:-1]) == sorted(f"annotators/a/b/abc/{n}" for n in SAFE_FILES)
    assert all(b == "models" for b, _, _ in ctx.storage.uploads)

    manifest = json.loads(ctx.storage.uploads[-1][2])
    assert manifest["repo"] == "a/b"
    assert manifest["revision"] == "abc"
    assert manifest["source_format"] == "safetensors"
    assert {f["name"]: (f["size"], f["sha256"]) for f in manifest["files"]} == {
        n: (len(d), hashlib.sha256(d).hexdigest()) for n, d in SAFE_FILES.items()
    }


def test_progress_phases(settings):
    ctx, calls = make_ctx(settings, FakeDownloader(SAFE_FILES))
    download_hf_model(ctx, payload(SAFE_FILES))

    pcts = [p for p, _ in calls]
    assert pcts == sorted(pcts)
    assert all(0 <= p <= 100 for p in pcts)
    assert all(p <= 85 for p, m in calls if m == "mengunduh")
    assert all(p >= 90 for p, m in calls if m == "menyimpan")
    assert {m for _, m in calls} == {"mengunduh", "menyimpan"}


def test_convert_bin_roundtrip(tmp_path):
    w = torch.arange(6.0).reshape(2, 3)
    torch.save({"w": w}, tmp_path / "pytorch_model.bin")
    out = tmp_path / "model.safetensors"
    convert_bin_to_safetensors([tmp_path / "pytorch_model.bin"], out)

    assert torch.equal(load_file(out)["w"], w)
    with safe_open(out, framework="pt") as f:
        assert f.metadata() == {"format": "pt"}


def test_convert_bin_shared_tensors(tmp_path):
    shared = torch.ones(4, 2)
    torch.save({"emb.weight": shared, "head.weight": shared}, tmp_path / "pytorch_model.bin")
    out = tmp_path / "model.safetensors"
    convert_bin_to_safetensors([tmp_path / "pytorch_model.bin"], out)

    got = load_file(out)
    assert set(got) == {"emb.weight", "head.weight"}
    assert torch.equal(got["head.weight"], shared)


def test_convert_bin_shards(tmp_path):
    torch.save({"a": torch.zeros(2)}, tmp_path / "pytorch_model-00001-of-00002.bin")
    torch.save({"b": torch.ones(3)}, tmp_path / "pytorch_model-00002-of-00002.bin")
    out = tmp_path / "model.safetensors"
    convert_bin_to_safetensors(
        [
            tmp_path / "pytorch_model-00001-of-00002.bin",
            tmp_path / "pytorch_model-00002-of-00002.bin",
        ],
        out,
    )
    assert set(load_file(out)) == {"a", "b"}


def test_download_bin_converts(settings, tmp_path_factory):
    src = tmp_path_factory.mktemp("src")
    files = {
        "config.json": b"{}",
        "pytorch_model.bin": bin_bytes({"w": torch.ones(2, 2)}, src / "p.bin"),
        "vocab.txt": b"a\nb\n",
    }
    ctx, calls = make_ctx(settings, FakeDownloader(files))
    download_hf_model(ctx, payload(files, "bin"))

    names = [k.rsplit("/", 1)[-1] for _, k, _ in ctx.storage.uploads]
    assert "pytorch_model.bin" not in names
    assert names[-1] == "manifest.json"
    assert sorted(names[:-1]) == ["config.json", "model.safetensors", "vocab.txt"]
    manifest = json.loads(ctx.storage.uploads[-1][2])
    assert manifest["source_format"] == "bin"
    assert "mengonversi" in {m for _, m in calls}


def test_download_failure_cleans_tmp(settings, tmp_path):
    ctx, _ = make_ctx(settings, FakeDownloader(SAFE_FILES, fail_on="model.safetensors"))
    with pytest.raises(Exception) as exc:
        download_hf_model(ctx, payload(SAFE_FILES))

    # Pesan tampil di kartu: tanpa alamat/host internal.
    assert str(exc.value) == "Koneksi ke Hugging Face terputus."
    assert list(tmp_path.iterdir()) == []
    assert not any(k.endswith("manifest.json") for _, k, _ in ctx.storage.uploads)


def test_download_http_error_message(settings):
    req = httpx.Request("GET", "https://cdn.test/x")
    err = httpx.HTTPStatusError("404", request=req, response=httpx.Response(404, request=req))
    ctx, _ = make_ctx(settings, FakeDownloader(SAFE_FILES, fail_on="tokenizer.json", error=err))
    with pytest.raises(Exception) as exc:
        download_hf_model(ctx, payload(SAFE_FILES))
    assert str(exc.value) == "Hugging Face menolak file tokenizer.json (HTTP 404)."


def test_rejects_unsafe_payload(settings):
    bad = payload(SAFE_FILES)
    bad["files"][0]["name"] = "../config.json"
    ctx, _ = make_ctx(settings, FakeDownloader(SAFE_FILES))
    with pytest.raises(ValueError):
        download_hf_model(ctx, bad)
    assert ctx.storage.uploads == []


def test_handler_registered():
    assert jobs.HANDLERS["download_hf_model"] is download_hf_model
