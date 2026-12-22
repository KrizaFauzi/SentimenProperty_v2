"""Preprocessing teks: satu implementasi untuk pratinjau (ml-api) dan training (worker)."""

import re
import threading
from collections.abc import Callable
from functools import lru_cache
from typing import Protocol

STEPS = ("caseFolding", "cleanSymbols", "stopwords", "lemmatize")
NEGATIONS = frozenset({"tidak", "bukan", "belum", "tak", "jangan", "enggak", "nggak", "gak"})
_DROP_PREFIXES = ("http://", "https://", "www.", "@", "#")
_NON_ALNUM = re.compile(r"[\W_]+")


class Language(Protocol):
    stopwords: frozenset[str]

    def stem(self, word: str) -> str: ...


class _Sastrawi:
    def __init__(self) -> None:
        from Sastrawi.Stemmer.StemmerFactory import StemmerFactory
        from Sastrawi.StopWordRemover.StopWordRemoverFactory import StopWordRemoverFactory

        words = StopWordRemoverFactory().get_stop_words()
        self.stopwords = frozenset(w.lower() for w in words) - NEGATIONS
        self._stemmer = StemmerFactory().create_stemmer()
        self._lock = threading.Lock()  # stemmer Sastrawi tidak dijamin aman antar-thread
        self.stem = lru_cache(maxsize=50_000)(self._stem)

    def _stem(self, word: str) -> str:
        with self._lock:
            return self._stemmer.stem(word)


LIBRARIES: dict[str, Callable[[], Language]] = {"sastrawi": _Sastrawi}
_loaded: dict[str, Language] = {}
_load_lock = threading.Lock()


def get_language(library: str) -> Language:
    if library not in LIBRARIES:
        raise ValueError(f"pustaka tidak dikenal: {library}")
    lang = _loaded.get(library)
    if lang is None:
        with _load_lock:
            lang = _loaded.get(library)
            if lang is None:
                lang = _loaded[library] = LIBRARIES[library]()
    return lang


def parse_steps(raw: object) -> dict[str, bool]:
    if not isinstance(raw, dict) or set(raw) != set(STEPS):
        raise ValueError("preprocess harus memuat tepat: " + ", ".join(STEPS))
    if not all(isinstance(v, bool) for v in raw.values()):
        raise ValueError("nilai preprocess harus boolean")
    return {s: raw[s] for s in STEPS}


def _process(word: str, steps: dict[str, bool], lang: Language) -> str | None:
    if steps["caseFolding"]:
        word = word.lower()
    if steps["cleanSymbols"]:
        if word.lower().startswith(_DROP_PREFIXES):
            return None
        word = _NON_ALNUM.sub("", word)
        if not word:
            return None
    if steps["stopwords"] and word.lower() in lang.stopwords:
        return None
    if steps["lemmatize"]:
        word = lang.stem(word)
    return word or None


def tokens(text: str, steps: dict[str, bool], lang: Language) -> list[tuple[str, str | None]]:
    return [(word, _process(word, steps, lang)) for word in text.split()]


def clean_text(text: str, steps: dict[str, bool], lang: Language) -> str:
    return " ".join(r for _, r in tokens(text, steps, lang) if r is not None)
