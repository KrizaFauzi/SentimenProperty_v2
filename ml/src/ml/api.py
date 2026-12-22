"""API HTTP internal untuk permintaan cepat dari backend Go."""

from contextlib import asynccontextmanager

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from ml.preprocess import LIBRARIES, get_language, parse_steps, tokens

MAX_PREVIEW_TEXTS = 20


@asynccontextmanager
async def lifespan(_: FastAPI):
    # Kamus pustaka berat: muat sekali saat start agar pratinjau pertama tidak melewati timeout Go.
    for library in LIBRARIES:
        get_language(library)
    yield


app = FastAPI(title="sentimen-properti ml-api", lifespan=lifespan)


class PreprocessBody(BaseModel):
    library: str
    preprocess: dict
    texts: list[str]


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok"}


@app.post("/preprocess")
def preprocess(body: PreprocessBody) -> dict[str, list[list[dict[str, str | None]]]]:
    if len(body.texts) > MAX_PREVIEW_TEXTS:
        raise HTTPException(422, f"maksimal {MAX_PREVIEW_TEXTS} teks")
    try:
        steps = parse_steps(body.preprocess)
        lang = get_language(body.library)
    except ValueError as exc:
        raise HTTPException(422, str(exc)) from exc
    return {
        "items": [
            [{"original": o, "result": r} for o, r in tokens(text, steps, lang)]
            for text in body.texts
        ]
    }
