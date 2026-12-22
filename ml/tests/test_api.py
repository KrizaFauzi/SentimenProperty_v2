from fastapi.testclient import TestClient

from ml.api import app


def test_health_ok():
    resp = TestClient(app).get("/health")
    assert resp.status_code == 200
    assert resp.json() == {"status": "ok"}


ALL_STEPS = {"caseFolding": True, "cleanSymbols": True, "stopwords": True, "lemmatize": True}


def _post(**body):
    payload = {"library": "sastrawi", "preprocess": ALL_STEPS, "texts": ["Rumah bagus"], **body}
    return TestClient(app).post("/preprocess", json=payload)


def test_preprocess_ok():
    resp = _post(texts=["Yang rumah!!", "@admin banjir"])
    assert resp.status_code == 200
    items = resp.json()["items"]
    assert items == [
        [{"original": "Yang", "result": None}, {"original": "rumah!!", "result": "rumah"}],
        [{"original": "@admin", "result": None}, {"original": "banjir", "result": "banjir"}],
    ]


def test_preprocess_unknown_library_422():
    assert _post(library="x").status_code == 422


def test_preprocess_bad_steps_422():
    assert _post(preprocess={"caseFolding": True}).status_code == 422


def test_preprocess_too_many_texts_422():
    assert _post(texts=["a"] * 21).status_code == 422


def test_library_loaded_at_startup(monkeypatch):
    from ml import api, preprocess

    calls = []

    class Fake:
        stopwords = frozenset()

        def stem(self, word):
            return word

    def factory():
        calls.append(1)
        return Fake()

    monkeypatch.setitem(preprocess.LIBRARIES, "sastrawi", factory)
    monkeypatch.setattr(preprocess, "_loaded", {})
    monkeypatch.setattr(api, "LIBRARIES", preprocess.LIBRARIES)
    with TestClient(app) as client:
        assert calls == [1]
        assert client.get("/health").status_code == 200
