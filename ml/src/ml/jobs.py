"""Handler job yang dijalankan worker. Tambahkan jenis job baru ke HANDLERS."""

from collections.abc import Callable
from dataclasses import dataclass, field

from ml.annotate import annotate_dataset
from ml.config import Settings
from ml.hfmodel import Downloader, HttpDownloader, download_hf_model
from ml.predict import cleanup_predict_dataset, predict_dataset
from ml.storage import Storage
from ml.train import cleanup_train_model, train_model


class JobCancelled(BaseException):  # noqa: N818
    """Dilempar progress() saat tanda batal job terpasang.

    Sengaja BaseException: handler yang membungkus ctx.progress dengan `except Exception`
    tidak boleh menelan pembatalan dan mengubahnya jadi kegagalan. Hanya worker yang menangkapnya.
    """


@dataclass
class JobContext:
    job_id: str
    storage: Storage
    settings: Settings
    progress: Callable[[int, str], None]
    downloader: Downloader = field(default_factory=HttpDownloader)


def ping(ctx: JobContext, payload: dict) -> None:
    """Job uji: melaporkan progres dan menulis objek kecil ke storage."""
    ctx.progress(25, "mulai")
    ctx.progress(50, "menulis ke storage")
    ctx.storage.put_object(ctx.settings.s3_bucket_models, f"ping/{ctx.job_id}.txt", b"pong")
    ctx.progress(75, "hampir selesai")


HANDLERS: dict[str, Callable[[JobContext, dict], None]] = {
    "ping": ping,
    "download_hf_model": download_hf_model,
    "annotate_dataset": annotate_dataset,
    "train_model": train_model,
    "predict_dataset": predict_dataset,
}


# Pembersih per jenis job, dipanggil worker saat job dibatal (payload; {} bila tak terbaca).
CLEANUPS: dict[str, Callable[[JobContext, dict], None]] = {
    "train_model": cleanup_train_model,
    "predict_dataset": cleanup_predict_dataset,
}
