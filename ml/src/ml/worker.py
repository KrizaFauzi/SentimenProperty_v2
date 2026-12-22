"""Worker antrean job (Redis Streams).

Kontrak (harus sama dengan backend/internal/queue/queue.go):
- stream "ml:jobs", consumer group "ml-workers"
- field pesan: id, type, payload (string JSON)
- status di hash "ml:job:{id}": type, status, progress, message, attempts, created_at, updated_at
- tanda batal: key string "ml:job:{id}:cancel" bernilai "1" (TTL sama dengan status); dicek sebelum
  attempts dan di setiap progress; ada -> cleanup per jenis job, hapus hash + tanda, XACK
"""

import json
import logging
import signal
import socket
import threading
import time
from datetime import UTC, datetime

import redis

from ml import jobs
from ml.config import Settings, get_settings
from ml.storage import S3Storage, Storage

STREAM = "ml:jobs"
GROUP = "ml-workers"
READ_BLOCK_MS = 5000
CLAIM_COUNT = 10

log = logging.getLogger("ml.worker")


def _status_key(job_id: str) -> str:
    return f"ml:job:{job_id}"


def cancel_key(job_id: str) -> str:
    return f"ml:job:{job_id}:cancel"


def _now() -> str:
    return datetime.now(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")


def _update(r: redis.Redis, settings: Settings, job_id: str, **fields) -> None:
    key = _status_key(job_id)
    pipe = r.pipeline()
    pipe.hset(key, mapping={**fields, "updated_at": _now()})
    pipe.expire(key, settings.job_status_ttl_seconds)
    pipe.execute()


def ensure_group(r: redis.Redis) -> None:
    try:
        r.xgroup_create(STREAM, GROUP, id="0", mkstream=True)
    except redis.ResponseError as exc:
        if "BUSYGROUP" not in str(exc):
            raise


def process_message(
    r: redis.Redis, storage: Storage, settings: Settings, msg_id: str, fields: dict[str, str]
) -> None:
    job_id = fields.get("id")
    if not job_id:
        log.warning("pesan %s tanpa id, dibuang", msg_id)
        r.xack(STREAM, GROUP, msg_id)
        return

    job_type = fields.get("type", "")

    def fail(message: str) -> None:
        _update(r, settings, job_id, status="failed", message=message)
        r.xack(STREAM, GROUP, msg_id)

    def cancel(payload: dict) -> None:
        cleanup = jobs.CLEANUPS.get(job_type)
        if cleanup is not None:
            ctx = jobs.JobContext(
                job_id=job_id, storage=storage, settings=settings, progress=lambda *_: None
            )
            try:
                cleanup(ctx, payload)
            except Exception:
                log.exception("cleanup job %s gagal", job_id)
        r.delete(_status_key(job_id), cancel_key(job_id))
        r.xack(STREAM, GROUP, msg_id)

    if r.exists(cancel_key(job_id)):
        try:
            cancel_payload = json.loads(fields.get("payload", "{}"))
        except json.JSONDecodeError:
            cancel_payload = {}
        cancel(cancel_payload)
        return

    attempts = r.hincrby(_status_key(job_id), "attempts", 1)
    if attempts > settings.job_max_attempts:
        fail("max attempts exceeded")
        return

    handler = jobs.HANDLERS.get(job_type)
    if handler is None:
        fail(f"unknown job type: {job_type}")
        return

    try:
        payload = json.loads(fields.get("payload", "{}"))
    except json.JSONDecodeError:
        fail("invalid payload")
        return

    def progress(pct: int, message: str) -> None:
        if r.exists(cancel_key(job_id)):
            raise jobs.JobCancelled
        _update(r, settings, job_id, status="running", progress=pct, message=message)

    ctx = jobs.JobContext(job_id=job_id, storage=storage, settings=settings, progress=progress)
    try:
        progress(0, "")
        handler(ctx, payload)
    except jobs.JobCancelled:
        cancel(payload)
        return
    except Exception as exc:
        log.exception("job %s gagal", job_id)
        fail(str(exc))
        return

    if r.exists(cancel_key(job_id)):  # batal berbalapan dengan selesai
        cancel(payload)
        return

    _update(r, settings, job_id, status="done", progress=100, message="")
    r.xack(STREAM, GROUP, msg_id)


def run(
    r: redis.Redis, storage: Storage, settings: Settings, consumer: str, stop: threading.Event
) -> None:
    ensure_group(r)
    log.info("worker %s siap", consumer)
    while not stop.is_set():
        try:
            # Ambil alih pesan milik worker yang mati (pending terlalu lama).
            _, claimed, *_ = r.xautoclaim(
                STREAM,
                GROUP,
                consumer,
                min_idle_time=settings.job_claim_idle_seconds * 1000,
                start_id="0-0",
                count=CLAIM_COUNT,
            )
            for msg_id, fields in claimed:
                if fields:  # pesan yang sudah dihapus dari stream muncul tanpa field
                    process_message(r, storage, settings, msg_id, fields)
            if stop.is_set():
                break

            resp = r.xreadgroup(GROUP, consumer, {STREAM: ">"}, count=1, block=READ_BLOCK_MS)
            for _, messages in resp or []:
                for msg_id, fields in messages:
                    process_message(r, storage, settings, msg_id, fields)
        except (redis.ConnectionError, redis.TimeoutError):
            # Gangguan sementara: jangan biarkan worker mati, coba lagi.
            log.exception("koneksi redis bermasalah, mencoba lagi")
            time.sleep(1)


def main() -> None:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
    settings = get_settings()
    r = redis.Redis.from_url(
        settings.redis_url,
        decode_responses=True,
        # Lebih lama dari blok XREADGROUP agar koneksi macet terdeteksi, bukan menggantung.
        socket_timeout=READ_BLOCK_MS / 1000 + 10,
        health_check_interval=30,
    )
    stop = threading.Event()
    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, lambda *_: stop.set())
    run(r, S3Storage(settings), settings, consumer=socket.gethostname(), stop=stop)


if __name__ == "__main__":
    main()
