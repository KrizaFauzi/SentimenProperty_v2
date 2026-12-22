"""Job download_hf_model: unduh model Hugging Face ke SeaweedFS dalam format safetensors.

Payload dari backend Go (backend/internal/httpapi/hf_models.go, downloadPayload):
model_id, repo, revision, files [{name, size}], weights_format ("safetensors" | "bin"), bucket,
prefix.

Hasil di bucket: <prefix><file> untuk config, bobot (selalu safetensors), dan tokenizer, lalu
<prefix>manifest.json PALING AKHIR sebagai tanda unduhan lengkap. Go membaca manifest itu untuk
menandai model "ready". Pesan exception tampil di kartu, jadi harus aman (tanpa alamat internal).
"""

from __future__ import annotations

import hashlib
import json
import logging
import tempfile
import time
from collections.abc import Callable
from pathlib import Path
from typing import TYPE_CHECKING, Protocol

import httpx
import torch
from safetensors.torch import save_file

if TYPE_CHECKING:
    from ml.jobs import JobContext

log = logging.getLogger("ml.hfmodel")

CHUNK = 1 << 20
# Pembagian progres: unduh 0–85, konversi 85–90, simpan 90–100.
DOWNLOAD_END, CONVERT_END = 85, 90
REPORT_EVERY_S = 1.0


class DownloadError(Exception):
    """Galat dengan pesan yang aman ditampilkan ke pengguna."""


class Downloader(Protocol):
    def fetch(self, url: str, dest: Path, on_bytes: Callable[[int], None]) -> None: ...


class HttpDownloader:
    """Unduh streaming; ikut redirect ke CDN Hugging Face."""

    def __init__(self, timeout: float = 30.0) -> None:
        self.timeout = timeout

    def fetch(self, url: str, dest: Path, on_bytes: Callable[[int], None]) -> None:
        with (
            httpx.stream("GET", url, follow_redirects=True, timeout=self.timeout) as res,
            dest.open("wb") as out,
        ):
            res.raise_for_status()
            for chunk in res.iter_bytes(CHUNK):
                out.write(chunk)
                on_bytes(len(chunk))


class _Progress:
    """Melapor progres paling sering sekali per detik, kecuali awal fase."""

    def __init__(self, report: Callable[[int, str], None], clock=time.monotonic) -> None:
        self._report, self._clock = report, clock
        self._pct, self._msg, self._at = -1, "", 0.0

    def phase(self, pct: int, msg: str) -> None:
        self._msg = msg
        self._send(max(pct, self._pct))

    def update(self, pct: int) -> None:
        if pct > self._pct and self._clock() - self._at >= REPORT_EVERY_S:
            self._send(pct)

    def _send(self, pct: int) -> None:
        self._pct, self._at = pct, self._clock()
        self._report(pct, self._msg)


def _safe_name(name: str) -> str:
    if not name or "/" in name or "\\" in name or name.startswith("."):
        raise ValueError(f"nama file tidak valid: {name!r}")
    return name


def convert_bin_to_safetensors(bins: list[Path], out: Path) -> None:
    """Gabung shard pytorch_model*.bin menjadi satu model.safetensors.

    weights_only=True: hanya tensor yang dimuat, pickle tidak boleh menjalankan kode. Tensor disalin
    agar bobot yang berbagi memori (tied embeddings) bisa disimpan safetensors.
    """
    state: dict[str, torch.Tensor] = {}
    for path in bins:
        loaded = torch.load(path, map_location="cpu", weights_only=True)
        for key, value in loaded.items():
            if isinstance(value, torch.Tensor):
                state[key] = value.detach().contiguous().clone()
    if not state:
        raise ValueError("tidak ada tensor di file .bin")
    save_file(state, str(out), metadata={"format": "pt"})


def _sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(CHUNK), b""):
            h.update(chunk)
    return h.hexdigest()


def download_hf_model(ctx: JobContext, payload: dict) -> None:
    repo, revision = payload["repo"], payload["revision"]
    bucket, prefix = payload["bucket"], payload["prefix"]
    if not prefix.startswith("annotators/") or not prefix.endswith("/") or ".." in prefix:
        raise ValueError(f"prefix tidak valid: {prefix!r}")
    files = [(_safe_name(f["name"]), int(f["size"])) for f in payload["files"]]
    source_format = payload["weights_format"]
    progress = _Progress(ctx.progress)

    with tempfile.TemporaryDirectory(prefix="hf-", dir=ctx.settings.hf_tmp_dir) as tmp:
        folder = Path(tmp)

        # 1. Unduh.
        total = max(sum(size for _, size in files), 1)
        done = 0

        def downloaded(n: int) -> None:
            nonlocal done
            done += n
            progress.update(min(DOWNLOAD_END, DOWNLOAD_END * done // total))

        progress.phase(0, "mengunduh")
        for name, _ in files:
            url = f"{ctx.settings.hf_endpoint}/{repo}/resolve/{revision}/{name}"
            try:
                ctx.downloader.fetch(url, folder / name, downloaded)
            except httpx.HTTPStatusError as exc:
                code = exc.response.status_code
                raise DownloadError(f"Hugging Face menolak file {name} (HTTP {code}).") from exc
            except httpx.HTTPError as exc:
                raise DownloadError("Koneksi ke Hugging Face terputus.") from exc

        # 2. Konversi .bin → safetensors.
        upload = [name for name, _ in files]
        if source_format == "bin":
            progress.phase(DOWNLOAD_END, "mengonversi")
            bins = [n for n in upload if n.endswith(".bin")]
            try:
                convert_bin_to_safetensors([folder / n for n in bins], folder / "model.safetensors")
            except Exception as exc:
                log.exception("konversi %s gagal", repo)
                raise DownloadError("Bobot model tidak bisa dikonversi ke safetensors.") from exc
            skip = set(bins) | {"pytorch_model.bin.index.json"}
            upload = [n for n in upload if n not in skip] + ["model.safetensors"]

        # 3. Unggah, manifest paling akhir.
        entries = [
            {"name": n, "size": (folder / n).stat().st_size, "sha256": _sha256(folder / n)}
            for n in upload
        ]
        total_up = max(sum(e["size"] for e in entries), 1)
        sent = 0

        def uploaded(n: int) -> None:
            nonlocal sent
            sent += n
            progress.update(CONVERT_END + (100 - CONVERT_END) * sent // total_up)

        progress.phase(CONVERT_END, "menyimpan")
        manifest = folder / "manifest.json"
        manifest.write_text(
            json.dumps(
                {
                    "repo": repo,
                    "revision": revision,
                    "source_format": source_format,
                    "files": entries,
                }
            )
        )
        try:
            for name in [*upload, "manifest.json"]:
                ctx.storage.upload_file(bucket, prefix + name, folder / name, uploaded)
        except Exception as exc:
            log.exception("unggah %s gagal", repo)
            raise DownloadError("Penyimpanan model tidak bisa ditulis.") from exc
