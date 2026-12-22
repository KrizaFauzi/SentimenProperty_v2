import pytest

from ml.preprocess import LIBRARIES, STEPS, clean_text, get_language, parse_steps, tokens


def steps(**on: bool) -> dict[str, bool]:
    return {s: on.get(s, False) for s in STEPS}


ALL = steps(caseFolding=True, cleanSymbols=True, stopwords=True, lemmatize=True)


@pytest.fixture(scope="module")
def lang():
    return get_language("sastrawi")


def test_case_folding(lang):
    got = tokens("Rumah BAGUS", steps(caseFolding=True), lang)
    assert got == [("Rumah", "rumah"), ("BAGUS", "bagus")]


def test_clean_symbols(lang):
    got = tokens("@admin https://x.id Banjir!! #promo", steps(cleanSymbols=True), lang)
    assert got == [
        ("@admin", None),
        ("https://x.id", None),
        ("Banjir!!", "Banjir"),
        ("#promo", None),
    ]
    assert tokens("!!!", steps(cleanSymbols=True), lang) == [("!!!", None)]


def test_stopwords_keep_negation(lang):
    got = tokens("yang tidak belum dan", steps(stopwords=True), lang)
    assert got == [("yang", None), ("tidak", "tidak"), ("belum", "belum"), ("dan", None)]
    assert tokens("Yang", steps(stopwords=True), lang) == [("Yang", None)]


def test_lemmatize_sastrawi(lang):
    got = tokens("Aksesnya kebanjiran perumahan", ALL, lang)
    assert [r for _, r in got] == ["akses", "banjir", "rumah"]


def test_order_all_off_identity(lang):
    got = tokens("Yang @a Rumah!!", steps(), lang)
    assert all(original == result for original, result in got)


def test_clean_text_joins(lang):
    assert clean_text("Yang rumah!!", ALL, lang) == "rumah"


def test_parse_steps_rejects():
    ok = {s: True for s in STEPS}
    assert parse_steps(ok) == ok
    with pytest.raises(ValueError):
        parse_steps({"caseFolding": True})
    with pytest.raises(ValueError):
        parse_steps({**ok, "extra": True})
    with pytest.raises(ValueError):
        parse_steps({**ok, "stopwords": "yes"})
    with pytest.raises(ValueError):
        parse_steps(None)


def test_libraries_ids():
    assert sorted(LIBRARIES) == ["sastrawi"]
    with pytest.raises(ValueError):
        get_language("x")


def test_get_language_cached(monkeypatch):
    import threading
    import time

    from ml import preprocess

    calls = []

    class Fake:
        stopwords = frozenset()

        def stem(self, word):
            return word

    def factory():
        calls.append(1)
        time.sleep(0.05)
        return Fake()

    monkeypatch.setitem(preprocess.LIBRARIES, "sastrawi", factory)
    monkeypatch.setattr(preprocess, "_loaded", {})
    got = []
    threads = [
        threading.Thread(target=lambda: got.append(get_language("sastrawi"))) for _ in range(8)
    ]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    assert len(calls) == 1
    assert len({id(x) for x in got}) == 1
    assert get_language("sastrawi") is got[0]
