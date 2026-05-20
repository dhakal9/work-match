"""
Embedding Service — FastAPI server exposing multilingual-e5-large.
Handles text embedding for both seekers and jobs.
Consumed by: jobs-service (query embedding), match-engine, resume-parser.
"""

import asyncio
import logging
import os
import time
from concurrent.futures import ThreadPoolExecutor
from typing import Literal, Optional

import numpy as np
import torch
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from transformers import AutoModel, AutoTokenizer
from qdrant_client import QdrantClient
from qdrant_client.models import (
    Distance, PointStruct, VectorParams, OptimizersConfigDiff
)

logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO").upper(),
                    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s")
logger = logging.getLogger(__name__)

MODEL_NAME   = os.getenv("EMBEDDING_MODEL", "intfloat/multilingual-e5-large")
DEVICE       = os.getenv("EMBEDDING_DEVICE", "cpu")
BATCH_SIZE   = int(os.getenv("EMBEDDING_BATCH_SIZE", "32"))
QDRANT_URL   = os.getenv("QDRANT_URL", "http://localhost:6333")
QDRANT_KEY   = os.getenv("QDRANT_API_KEY", "")
VECTOR_DIM   = 1024   # multilingual-e5-large output dimension

# ── Model loading ─────────────────────────────────────────────────

logger.info(f"Loading model: {MODEL_NAME} on {DEVICE}")
_tokenizer = AutoTokenizer.from_pretrained(MODEL_NAME)
_model = AutoModel.from_pretrained(MODEL_NAME).to(DEVICE)
_model.eval()
logger.info("Model loaded successfully")

_executor = ThreadPoolExecutor(max_workers=2)
_qdrant = QdrantClient(url=QDRANT_URL, api_key=QDRANT_KEY or None)


def _ensure_collections():
    """Create Qdrant collections if they don't exist."""
    for name in ("seekers", "jobs"):
        try:
            _qdrant.get_collection(name)
            logger.info(f"Qdrant collection '{name}' already exists")
        except Exception:
            _qdrant.create_collection(
                collection_name=name,
                vectors_config=VectorParams(size=VECTOR_DIM, distance=Distance.COSINE),
                optimizers_config=OptimizersConfigDiff(
                    indexing_threshold=20000,
                    memmap_threshold=50000,
                ),
            )
            logger.info(f"Qdrant collection '{name}' created")


def _mean_pool(model_output, attention_mask) -> np.ndarray:
    """Mean pooling with attention mask normalization."""
    token_embeddings = model_output.last_hidden_state
    input_mask_expanded = attention_mask.unsqueeze(-1).expand(token_embeddings.size()).float()
    sum_emb = torch.sum(token_embeddings * input_mask_expanded, dim=1)
    sum_mask = torch.clamp(input_mask_expanded.sum(dim=1), min=1e-9)
    embeddings = sum_emb / sum_mask
    embeddings = torch.nn.functional.normalize(embeddings, p=2, dim=1)
    return embeddings.detach().cpu().numpy()


def _embed_texts_sync(texts: list[str], prefix: str = "passage") -> np.ndarray:
    """
    Synchronous embedding — runs in thread pool to avoid blocking the event loop.
    multilingual-e5 requires a task prefix: "query:" or "passage:".
    """
    prefixed = [f"{prefix}: {t}" for t in texts]
    encoded = _tokenizer(
        prefixed,
        padding=True,
        truncation=True,
        max_length=512,
        return_tensors="pt",
    ).to(DEVICE)
    with torch.no_grad():
        output = _model(**encoded)
    return _mean_pool(output, encoded["attention_mask"])


async def _embed_texts(texts: list[str], prefix: str = "passage") -> np.ndarray:
    """Async wrapper that runs model inference in a thread pool."""
    loop = asyncio.get_event_loop()
    return await loop.run_in_executor(_executor, _embed_texts_sync, texts, prefix)


# ── FastAPI application ───────────────────────────────────────────

app = FastAPI(title="Work Match Embedding Service", version="1.0.0")


@app.on_event("startup")
async def startup():
    _ensure_collections()
    logger.info("Embedding service ready")


class EmbedRequest(BaseModel):
    text: str
    type: Literal["query", "passage"] = "passage"


class EmbedResponse(BaseModel):
    embedding: list[float]
    dim: int
    model: str
    latency_ms: float


class UpsertSeekerRequest(BaseModel):
    seeker_id: str
    text: str
    payload: dict


class UpsertJobRequest(BaseModel):
    job_id: str
    text: str
    payload: dict


@app.get("/health")
def health():
    return {"status": "ok", "model": MODEL_NAME, "device": DEVICE}


@app.post("/embed", response_model=EmbedResponse)
async def embed(req: EmbedRequest):
    """Embed a single text string and return the vector."""
    if not req.text.strip():
        raise HTTPException(status_code=400, detail="text must not be empty")

    start = time.time()
    prefix = "query" if req.type == "query" else "passage"
    vectors = await _embed_texts([req.text], prefix=prefix)
    latency = (time.time() - start) * 1000

    return EmbedResponse(
        embedding=vectors[0].tolist(),
        dim=len(vectors[0]),
        model=MODEL_NAME,
        latency_ms=round(latency, 2),
    )


@app.post("/upsert/seeker")
async def upsert_seeker(req: UpsertSeekerRequest):
    """
    Generate and store a seeker embedding in Qdrant.
    Called by the match engine after resume parsing completes.
    """
    if not req.text.strip():
        raise HTTPException(status_code=400, detail="text must not be empty")

    vectors = await _embed_texts([req.text], prefix="passage")
    embedding = vectors[0].tolist()

    _qdrant.upsert(
        collection_name="seekers",
        points=[PointStruct(
            id=req.seeker_id,
            vector=embedding,
            payload=req.payload,
        )]
    )

    logger.info(f"Seeker upserted: {req.seeker_id}")
    return {"upserted": True, "seeker_id": req.seeker_id}


@app.post("/upsert/job")
async def upsert_job(req: UpsertJobRequest):
    """
    Generate and store a job posting embedding in Qdrant.
    Called when a job is created or updated.
    """
    if not req.text.strip():
        raise HTTPException(status_code=400, detail="text must not be empty")

    vectors = await _embed_texts([req.text], prefix="passage")
    embedding = vectors[0].tolist()

    _qdrant.upsert(
        collection_name="jobs",
        points=[PointStruct(
            id=req.job_id,
            vector=embedding,
            payload=req.payload,
        )]
    )

    logger.info(f"Job upserted: {req.job_id}")
    return {"upserted": True, "job_id": req.job_id}


@app.post("/embed/batch")
async def embed_batch(texts: list[str]):
    """
    Embed multiple texts in one batched forward pass.
    Used by background batch re-embedding jobs.
    """
    if not texts:
        return {"embeddings": []}
    if len(texts) > 128:
        raise HTTPException(status_code=400, detail="Max 128 texts per batch")

    vectors = await _embed_texts(texts, prefix="passage")
    return {"embeddings": [v.tolist() for v in vectors], "count": len(texts)}
