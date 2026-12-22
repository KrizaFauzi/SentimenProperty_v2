import json
import threading
import uuid

import fakeredis
import pytest
import redis

from ml import jobs, worker
from ml.config import Settings


class FakeStorage:
    def __init__(self, on_put=None):
        self.puts: list[tuple[str, str, bytes]] = []
        self.on_put = on_put

    def put_object(self, bucket: str, key: str, body: bytes) -> None:
        self.puts.append((bucket, key, body))
        if self.on_put:
            self.on_put()


@pytest.fixture
def r():
    return fakeredis.FakeRedis(decode_responses=True)


@pytest.fixture
def settings():
    return Settings(
        redis_url="redis://unused",
        s3_endpoint="http://unused",
        s3_access_key="a",
        s3_secret_key="b",
        job_max_attempts=3,
    )


def enqueue(r, job_type: str | None = "ping", payload: str = "{}") -> str:
    """Meniru queue.Enqueue di backend Go."""
    job_id = str(uuid.uuid4())
    r.hset(
        f"ml:job:{job_id}",
        mapping={
            "type": job_type or "",
            "status": "queued",
            "progress": 0,
            "message": "",
            "attempts": 0,
            "created_at": "2026-12-08T00:00:00Z",
            "updated_at": "2026-12-08T00:00:00Z",
        },
    )
    fields = {"id": job_id, "payload": payload}
    if job_type is not None:
        fields["type"] = job_type
    worker.ensure_group(r)
    r.xadd(worker.STREAM, fields)
    return job_id


def read_one(r, consumer: str = "c1") -> tuple[str, dict[str, str]]:
    [[_, [(msg_id, fields)]]] = r.xreadgroup(worker.GROUP, consumer, {worker.STREAM: ">"}, count=1)
    return msg_id, fields


def status(r, job_id: str) -> dict[str, str]:
    return r.hgetall(f"ml:job:{job_id}")


def pending_count(r) -> int:
    return r.xpending(worker.STREAM, worker.GROUP)["pending"]


def test_ping_job_done(r, settings):
    job_id = enqueue(r)
    storage = FakeStorage()

    worker.process_message(r, storage, settings, *read_one(r))

    st = status(r, job_id)
    assert st["status"] == "done"
    assert st["progress"] == "100"
    assert st["attempts"] == "1"
    assert storage.puts == [("models", f"ping/{job_id}.txt", b"pong")]
    assert pending_count(r) == 0
    assert r.ttl(f"ml:job:{job_id}") > 0


def test_unknown_type_failed(r, settings):
    job_id = enqueue(r, job_type="nope")
    worker.process_message(r, FakeStorage(), settings, *read_one(r))
    st = status(r, job_id)
    assert st["status"] == "failed"
    assert "nope" in st["message"]
    assert pending_count(r) == 0


def test_invalid_payload_failed(r, settings):
    job_id = enqueue(r, payload="{not json")
    worker.process_message(r, FakeStorage(), settings, *read_one(r))
    st = status(r, job_id)
    assert st["status"] == "failed"
    assert st["message"] == "invalid payload"
    assert pending_count(r) == 0


def test_missing_type_failed(r, settings):
    job_id = enqueue(r, job_type=None)
    worker.process_message(r, FakeStorage(), settings, *read_one(r))
    assert status(r, job_id)["status"] == "failed"
    assert pending_count(r) == 0


def test_missing_id_acked(r, settings):
    worker.ensure_group(r)
    r.xadd(worker.STREAM, {"type": "ping", "payload": "{}"})
    worker.process_message(r, FakeStorage(), settings, *read_one(r))
    assert pending_count(r) == 0


def test_max_attempts_failed(r, settings):
    job_id = enqueue(r)
    r.hset(f"ml:job:{job_id}", "attempts", 3)
    storage = FakeStorage()

    worker.process_message(r, storage, settings, *read_one(r))

    st = status(r, job_id)
    assert st["status"] == "failed"
    assert st["message"] == "max attempts exceeded"
    assert storage.puts == []
    assert pending_count(r) == 0


def test_handler_exception_failed(r, settings, monkeypatch):
    def boom(ctx, payload):
        raise RuntimeError("boom")

    monkeypatch.setitem(jobs.HANDLERS, "ping", boom)
    job_id = enqueue(r)

    worker.process_message(r, FakeStorage(), settings, *read_one(r))

    st = status(r, job_id)
    assert st["status"] == "failed"
    assert st["message"] == "boom"
    assert pending_count(r) == 0


def test_stale_pending_reclaimed(r, settings):
    settings.job_claim_idle_seconds = 0
    job_id = enqueue(r)
    read_one(r, consumer="dead")  # diambil worker yang lalu mati, tidak pernah di-ack
    assert pending_count(r) == 1

    stop = threading.Event()
    worker.run(r, FakeStorage(on_put=stop.set), settings, consumer="alive", stop=stop)

    st = status(r, job_id)
    assert st["status"] == "done"
    assert st["attempts"] == "1"
    assert pending_count(r) == 0


def test_payload_is_passed_to_handler(r, settings, monkeypatch):
    seen = {}
    monkeypatch.setitem(jobs.HANDLERS, "ping", lambda ctx, payload: seen.update(payload))
    enqueue(r, payload=json.dumps({"k": "v"}))
    worker.process_message(r, FakeStorage(), settings, *read_one(r))
    assert seen == {"k": "v"}


@pytest.mark.parametrize(
    "exc", [redis.TimeoutError("read timeout"), redis.ConnectionError("reset")]
)
def test_run_survives_transient_redis_errors(r, settings, monkeypatch, exc):
    job_id = enqueue(r)
    real_xreadgroup = r.xreadgroup
    calls = {"n": 0}

    def flaky_xreadgroup(*args, **kwargs):
        calls["n"] += 1
        if calls["n"] == 1:
            raise exc
        return real_xreadgroup(*args, **kwargs)

    monkeypatch.setattr(r, "xreadgroup", flaky_xreadgroup)
    monkeypatch.setattr(worker.time, "sleep", lambda _: None)

    stop = threading.Event()
    worker.run(r, FakeStorage(on_put=stop.set), settings, consumer="w", stop=stop)

    assert status(r, job_id)["status"] == "done"


def test_cancel_before_start(r, settings, monkeypatch):
    called = []
    monkeypatch.setitem(jobs.HANDLERS, "ping", lambda ctx, payload: called.append(1))
    job_id = enqueue(r)
    r.set(worker.cancel_key(job_id), "1")
    storage = FakeStorage()

    worker.process_message(r, storage, settings, *read_one(r))

    assert called == []
    assert storage.puts == []
    assert not r.exists(f"ml:job:{job_id}")
    assert not r.exists(worker.cancel_key(job_id))
    assert pending_count(r) == 0


def test_cancel_during_progress(r, settings, monkeypatch):
    job_id = enqueue(r, "slow", '{"x": 1}')
    cleaned = []

    def slow(ctx, payload):
        ctx.progress(10, "a")
        r.set(worker.cancel_key(job_id), "1")
        ctx.progress(20, "b")
        raise AssertionError("harus berhenti di progress")

    monkeypatch.setitem(jobs.HANDLERS, "slow", slow)
    monkeypatch.setitem(jobs.CLEANUPS, "slow", lambda ctx, payload: cleaned.append(payload))

    worker.process_message(r, FakeStorage(), settings, *read_one(r))

    assert cleaned == [{"x": 1}]
    assert not r.exists(f"ml:job:{job_id}")
    assert not r.exists(worker.cancel_key(job_id))
    assert pending_count(r) == 0


def test_cancel_cleanup_error_still_acks(r, settings, monkeypatch):
    job_id = enqueue(r, "slow")

    def slow(ctx, payload):
        r.set(worker.cancel_key(job_id), "1")
        ctx.progress(20, "b")

    def bad_cleanup(ctx, payload):
        raise RuntimeError("boom")

    monkeypatch.setitem(jobs.HANDLERS, "slow", slow)
    monkeypatch.setitem(jobs.CLEANUPS, "slow", bad_cleanup)

    worker.process_message(r, FakeStorage(), settings, *read_one(r))

    assert not r.exists(f"ml:job:{job_id}")
    assert not r.exists(worker.cancel_key(job_id))
    assert pending_count(r) == 0


def test_cancel_after_handler_returns(r, settings, monkeypatch):
    job_id = enqueue(r, "slow", '{"x": 2}')
    cleaned = []

    def slow(ctx, payload):
        r.set(worker.cancel_key(job_id), "1")  # sesudah progress terakhir

    monkeypatch.setitem(jobs.HANDLERS, "slow", slow)
    monkeypatch.setitem(jobs.CLEANUPS, "slow", lambda ctx, payload: cleaned.append(payload))

    worker.process_message(r, FakeStorage(), settings, *read_one(r))

    assert cleaned == [{"x": 2}]
    assert not r.exists(f"ml:job:{job_id}")
    assert pending_count(r) == 0


def test_cancel_invalid_payload_cleanup_gets_empty(r, settings, monkeypatch):
    job_id = enqueue(r, "slow", "{bad")
    cleaned = []
    r.set(worker.cancel_key(job_id), "1")
    monkeypatch.setitem(jobs.CLEANUPS, "slow", lambda ctx, payload: cleaned.append(payload))

    worker.process_message(r, FakeStorage(), settings, *read_one(r))

    assert cleaned == [{}]
    assert not r.exists(f"ml:job:{job_id}")
    assert pending_count(r) == 0


def test_cancel_flag_set_before_worker_progress_zero(r, settings, monkeypatch):
    job_id = enqueue(r, "slow", '{"x": 3}')
    cleaned = []
    called = []
    monkeypatch.setitem(jobs.HANDLERS, "slow", lambda ctx, payload: called.append(1))
    monkeypatch.setitem(jobs.CLEANUPS, "slow", lambda ctx, payload: cleaned.append(payload))

    class Racy:
        """Tanda batal baru terlihat sesudah pengecekan awal (exists pertama)."""

        def __init__(self, inner):
            self.inner = inner
            self.calls = 0

        def exists(self, *keys):
            self.calls += 1
            if self.calls == 1:
                return 0
            return self.inner.exists(*keys)

        def __getattr__(self, name):
            return getattr(self.inner, name)

    racy = Racy(r)
    msg = read_one(r)
    r.set(worker.cancel_key(job_id), "1")
    worker.process_message(racy, FakeStorage(), settings, *msg)

    assert called == []
    assert cleaned == [{"x": 3}]
    assert not r.exists(f"ml:job:{job_id}")
    assert pending_count(r) == 0


def test_cancel_not_swallowed_by_handler_except_exception(r, settings, monkeypatch):
    job_id = enqueue(r, "slow")
    cleaned = []

    def slow(ctx, payload):
        r.set(worker.cancel_key(job_id), "1")
        try:
            ctx.progress(20, "b")
        except Exception:
            raise RuntimeError("x") from None

    monkeypatch.setitem(jobs.HANDLERS, "slow", slow)
    monkeypatch.setitem(jobs.CLEANUPS, "slow", lambda ctx, payload: cleaned.append(payload))

    worker.process_message(r, FakeStorage(), settings, *read_one(r))

    assert cleaned == [{}]
    assert not r.exists(f"ml:job:{job_id}")
    assert pending_count(r) == 0
