"""
Resume parser worker — consumes jobs from Redis BullMQ queue.
Each job: { document_id, r2_key, user_id, locale }
"""

import asyncio
import json
import logging
import os
import time
from typing import Optional

import boto3
import httpx
import psycopg
import redis.asyncio as aioredis

from .ocr import extract_text, clean_text
from .nlp import parse_profile

logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO").upper(),
                    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s")
logger = logging.getLogger(__name__)

# ── Configuration ─────────────────────────────────────────────────
REDIS_URL            = os.getenv("REDIS_URL", "redis://localhost:6379/0")
DATABASE_URL         = os.getenv("DATABASE_URL", "")
S3_ENDPOINT          = os.getenv("S3_ENDPOINT", "")
S3_ACCESS_KEY        = os.getenv("S3_ACCESS_KEY", "minioadmin")
S3_SECRET_KEY        = os.getenv("S3_SECRET_KEY", "minioadmin")
S3_BUCKET            = os.getenv("S3_BUCKET", "work-match-documents")
S3_USE_PATH_STYLE    = os.getenv("S3_USE_PATH_STYLE", "true").lower() == "true"
EMBEDDING_SERVICE_URL = os.getenv("EMBEDDING_SERVICE_URL", "http://embedding-service:8080")
QUEUE_KEY            = "bull:resume-parse:wait"
CONCURRENCY          = int(os.getenv("WORKER_CONCURRENCY", "4"))


def build_s3_client():
    kwargs = dict(
        aws_access_key_id=S3_ACCESS_KEY,
        aws_secret_access_key=S3_SECRET_KEY,
        region_name=os.getenv("S3_REGION", "ap-northeast-1"),
    )
    if S3_ENDPOINT:
        kwargs["endpoint_url"] = S3_ENDPOINT
    return boto3.client("s3", **kwargs)


S3 = build_s3_client()


async def download_from_s3(r2_key: str) -> bytes:
    """Download a file from S3/MinIO and return its bytes."""
    loop = asyncio.get_event_loop()
    response = await loop.run_in_executor(
        None, lambda: S3.get_object(Bucket=S3_BUCKET, Key=r2_key)
    )
    return response["Body"].read()


async def save_parsed_data(doc_id: str, parsed: dict) -> None:
    """Persist parsed profile data to PostgreSQL."""
    async with await psycopg.AsyncConnection.connect(DATABASE_URL) as conn:
        await conn.execute(
            "UPDATE documents SET parse_status='done', parsed_data=$1::jsonb WHERE id=$2::uuid",
            (json.dumps(parsed), doc_id)
        )
        # If seeker profile exists, update taxonomy codes and skills
        skills = parsed.get("skills", [])
        lang_scores = parsed.get("language_scores", {})
        if skills or lang_scores:
            await conn.execute("""
                UPDATE seeker_profiles
                SET language_scores = $1::jsonb,
                    updated_at = NOW()
                WHERE user_id = (SELECT user_id FROM documents WHERE id = $2::uuid)
            """, (json.dumps(lang_scores), doc_id))
        await conn.commit()


async def mark_failed(doc_id: str, error: str) -> None:
    """Mark a document parse job as failed."""
    async with await psycopg.AsyncConnection.connect(DATABASE_URL) as conn:
        await conn.execute(
            "UPDATE documents SET parse_status='failed', parse_error=$1 WHERE id=$2::uuid",
            (error[:500], doc_id)
        )
        await conn.commit()


async def enqueue_embedding(doc_id: str, user_id: str, parsed: dict) -> None:
    """Push an embedding job to the embed queue."""
    job = {"entity_id": user_id, "entity_type": "seeker",
           "doc_id": doc_id, "skills": parsed.get("skills", [])}
    async with aioredis.from_url(REDIS_URL) as rdb:
        await rdb.rpush("bull:embed:wait", json.dumps(job))


async def push_progress(doc_id: str, pct: int, message: str) -> None:
    """Publish parse progress to Redis pub/sub for WebSocket clients."""
    event = {"doc_id": doc_id, "percent": pct, "message": message}
    async with aioredis.from_url(REDIS_URL) as rdb:
        await rdb.publish(f"parse:progress:{doc_id}", json.dumps(event))


async def process_job(raw: str) -> None:
    """Process a single resume parse job end-to-end."""
    try:
        job = json.loads(raw)
    except json.JSONDecodeError as e:
        logger.error(f"Invalid job JSON: {e}, raw={raw[:200]}")
        return

    doc_id  = job.get("document_id", "")
    r2_key  = job.get("r2_key", "")
    user_id = job.get("user_id", "")
    locale  = job.get("locale", "ja")

    logger.info(f"Processing resume parse job: doc_id={doc_id}")
    start = time.time()

    try:
        await push_progress(doc_id, 5,  "Downloading document")
        file_bytes = await download_from_s3(r2_key)

        await push_progress(doc_id, 20, "Extracting text via OCR")
        raw_text = await extract_text(file_bytes, r2_key)
        raw_text = clean_text(raw_text)

        if len(raw_text) < 10:
            raise ValueError("Extracted text is too short — document may be corrupt or empty")

        await push_progress(doc_id, 50, "Parsing profile fields")
        parsed = await parse_profile(raw_text, locale=locale)
        parsed["raw_text_preview"] = raw_text[:500]

        await push_progress(doc_id, 80, "Saving results")
        await save_parsed_data(doc_id, parsed)

        await push_progress(doc_id, 90, "Queuing embedding")
        await enqueue_embedding(doc_id, user_id, parsed)

        await push_progress(doc_id, 100, "Complete")

        elapsed = time.time() - start
        logger.info(f"Resume parse complete in {elapsed:.1f}s: doc_id={doc_id}, skills={parsed.get('skills', [])}")

    except Exception as e:
        logger.exception(f"Resume parse failed: doc_id={doc_id}, error={e}")
        await mark_failed(doc_id, str(e))


async def run_worker() -> None:
    """Main worker loop — blocks on Redis BLPOP and processes jobs."""
    logger.info(f"Resume parser worker started (concurrency={CONCURRENCY})")

    async with aioredis.from_url(REDIS_URL) as rdb:
        semaphore = asyncio.Semaphore(CONCURRENCY)

        while True:
            try:
                result = await rdb.blpop(QUEUE_KEY, timeout=2)
                if result is None:
                    continue

                _, raw = result
                raw_str = raw.decode("utf-8") if isinstance(raw, bytes) else raw

                async def handle(r: str) -> None:
                    async with semaphore:
                        await process_job(r)

                asyncio.create_task(handle(raw_str))

            except Exception as e:
                logger.error(f"Worker loop error: {e}")
                await asyncio.sleep(1)


def main() -> None:
    asyncio.run(run_worker())


if __name__ == "__main__":
    main()
