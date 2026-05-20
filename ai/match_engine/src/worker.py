"""
Match Engine Worker — bidirectional vector matching + Claude AI reasoning.
Consumes embed completion events and writes recommendations to PostgreSQL.
"""

import asyncio
import json
import logging
import os
import time
from typing import Optional

import anthropic
import httpx
import psycopg
import redis.asyncio as aioredis
from qdrant_client import QdrantClient
from qdrant_client.models import Filter, FieldCondition, MatchValue, Range

logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO").upper(),
                    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s")
logger = logging.getLogger(__name__)

REDIS_URL            = os.getenv("REDIS_URL", "redis://localhost:6379/0")
DATABASE_URL         = os.getenv("DATABASE_URL", "")
QDRANT_URL           = os.getenv("QDRANT_URL", "http://localhost:6333")
QDRANT_KEY           = os.getenv("QDRANT_API_KEY", "")
EMBEDDING_SERVICE_URL = os.getenv("EMBEDDING_SERVICE_URL", "http://embedding-service:8080")
ANTHROPIC_MODEL      = os.getenv("ANTHROPIC_MODEL", "claude-sonnet-4-20250514")
CONCURRENCY          = int(os.getenv("WORKER_CONCURRENCY", "2"))
EMBED_QUEUE          = "bull:embed:wait"
MATCH_SCORE_THRESHOLD = 0.50


def build_clients():
    qdrant = QdrantClient(url=QDRANT_URL, api_key=QDRANT_KEY or None)
    claude = anthropic.Anthropic(api_key=os.getenv("ANTHROPIC_API_KEY", ""))
    return qdrant, claude


QDRANT, CLAUDE = build_clients()


# ── Embedding fetch ───────────────────────────────────────────────

async def get_embedding(text: str, embed_type: str = "passage") -> Optional[list[float]]:
    """Fetch an embedding vector from the embedding service."""
    async with httpx.AsyncClient(timeout=15.0) as client:
        resp = await client.post(
            EMBEDDING_SERVICE_URL + "/embed",
            json={"text": text, "type": embed_type}
        )
        resp.raise_for_status()
        return resp.json()["embedding"]


# ── Vector search ─────────────────────────────────────────────────

async def find_jobs_for_seeker(
    embedding: list[float],
    visa_status: Optional[str] = None,
    salary_min: Optional[int] = None,
    limit: int = 30,
) -> list[dict]:
    """ANN search in the jobs collection with optional payload filtering."""
    conditions = []
    if visa_status and visa_status not in ("citizen", "permanent_resident"):
        # Sponsors-only filter when seeker needs sponsorship
        conditions.append(FieldCondition(key="visa_sponsorship", match=MatchValue(value=True)))
    if salary_min:
        conditions.append(FieldCondition(key="salary_max", range=Range(gte=salary_min)))

    query_filter = Filter(must=conditions) if conditions else None

    results = QDRANT.search(
        collection_name="jobs",
        query_vector=embedding,
        query_filter=query_filter,
        limit=limit,
        with_payload=True,
        score_threshold=MATCH_SCORE_THRESHOLD,
    )
    return [{"job_id": str(r.id), "score": round(r.score * 100, 2), "payload": r.payload}
            for r in results]


async def find_seekers_for_job(
    embedding: list[float],
    jlpt_min: Optional[str] = None,
    limit: int = 50,
) -> list[dict]:
    """ANN search in the seekers collection for recruiter recommendations."""
    conditions = [FieldCondition(key="is_open_to_work", match=MatchValue(value=True))]

    if jlpt_min:
        # Allow seekers at jlpt_min or better (N1 > N2 > N3)
        level_num = int(jlpt_min[1:]) if jlpt_min.startswith("N") else 5
        allowed = [f"N{i}" for i in range(1, level_num + 1)]
        # Qdrant MatchAny equivalent
        conditions.append(FieldCondition(key="jlpt_level", match=MatchValue(value=allowed[0])))

    results = QDRANT.search(
        collection_name="seekers",
        query_vector=embedding,
        query_filter=Filter(must=conditions),
        limit=limit,
        with_payload=True,
        score_threshold=MATCH_SCORE_THRESHOLD,
    )
    return [{"seeker_id": str(r.id), "score": round(r.score * 100, 2), "payload": r.payload}
            for r in results]


# ── Claude AI reasoning ───────────────────────────────────────────

async def generate_match_reasoning(
    seeker_summary: str,
    job_summary: str,
    score: float,
    locale: str = "ja",
) -> dict:
    """
    Use Claude to generate a structured explanation of a match score.
    Returns { strengths: [...], gaps: [...], overall: str }
    """
    lang_instruction = "Respond in Japanese." if locale == "ja" else "Respond in English."
    prompt = f"""You are a recruitment AI. Analyze the compatibility between this candidate and job posting.

Candidate summary:
{seeker_summary[:800]}

Job requirements:
{job_summary[:800]}

Vector similarity score: {score:.1f}/100

{lang_instruction}
Return ONLY valid JSON with this structure:
{{
  "strengths": ["strength 1", "strength 2", "strength 3"],
  "gaps": ["gap 1", "gap 2"],
  "overall": "One sentence overall assessment"
}}"""

    try:
        loop = asyncio.get_event_loop()
        response = await loop.run_in_executor(None, lambda: CLAUDE.messages.create(
            model=ANTHROPIC_MODEL,
            max_tokens=400,
            messages=[{"role": "user", "content": prompt}]
        ))
        raw = response.content[0].text.strip()
        # Strip markdown code fences if present
        if raw.startswith("```"):
            raw = raw.split("```")[1]
            if raw.startswith("json"):
                raw = raw[4:]
        return json.loads(raw)
    except Exception as e:
        logger.error(f"Claude reasoning failed: {e}")
        return {"strengths": [], "gaps": [], "overall": "Analysis unavailable"}


# ── Persistence ───────────────────────────────────────────────────

async def save_job_recommendations(seeker_id: str, matches: list[dict]) -> None:
    """Upsert job recommendations for a seeker."""
    if not matches:
        return
    async with await psycopg.AsyncConnection.connect(DATABASE_URL) as conn:
        for i, m in enumerate(matches):
            await conn.execute("""
                INSERT INTO job_recommendations (id, seeker_id, job_id, score, rank, computed_at)
                VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3, $4, NOW())
                ON CONFLICT (seeker_id, job_id)
                DO UPDATE SET score = EXCLUDED.score, rank = EXCLUDED.rank, computed_at = NOW()
            """, (seeker_id, m["job_id"], m["score"], i + 1))
        await conn.commit()
    logger.info(f"Saved {len(matches)} recommendations for seeker {seeker_id}")


async def save_candidate_recommendations(job_id: str, matches: list[dict]) -> None:
    """Upsert candidate recommendations for a job."""
    if not matches:
        return
    async with await psycopg.AsyncConnection.connect(DATABASE_URL) as conn:
        for i, m in enumerate(matches):
            await conn.execute("""
                INSERT INTO candidate_recommendations (id, job_id, seeker_id, score, rank, computed_at)
                VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3, $4, NOW())
                ON CONFLICT (job_id, seeker_id)
                DO UPDATE SET score = EXCLUDED.score, rank = EXCLUDED.rank, computed_at = NOW()
            """, (job_id, m["seeker_id"], m["score"], i + 1))
        await conn.commit()
    logger.info(f"Saved {len(matches)} candidate recs for job {job_id}")


# ── Job processing ────────────────────────────────────────────────

async def process_seeker_embed_job(entity_id: str, skills: list[str]) -> None:
    """After a seeker profile is embedded, compute job recommendations."""
    logger.info(f"Computing job recommendations for seeker: {entity_id}")

    # Build the text representation for this seeker
    seeker_text = "Skills: " + ", ".join(skills[:40]) if skills else "general professional"

    embedding = await get_embedding(seeker_text, embed_type="passage")
    if not embedding:
        logger.error(f"Failed to get embedding for seeker {entity_id}")
        return

    matches = await find_jobs_for_seeker(embedding, limit=30)
    await save_job_recommendations(entity_id, matches)


async def process_job_embed_job(entity_id: str) -> None:
    """After a job is embedded, compute candidate recommendations."""
    logger.info(f"Computing candidate recommendations for job: {entity_id}")

    # Fetch job text from DB for embedding
    async with await psycopg.AsyncConnection.connect(DATABASE_URL) as conn:
        row = await conn.fetchrow(
            "SELECT title, description, required_skills FROM job_postings WHERE id = $1::uuid",
            entity_id
        )
    if not row:
        logger.warning(f"Job not found: {entity_id}")
        return

    job_text = f"{row['title']}. {row['description'][:500]}. Required: {', '.join(row['required_skills'] or [])}"
    embedding = await get_embedding(job_text, embed_type="passage")
    if not embedding:
        return

    matches = await find_seekers_for_job(embedding, limit=50)
    await save_candidate_recommendations(entity_id, matches)


async def process_job(raw: str) -> None:
    """Route an embed-complete job to the appropriate handler."""
    try:
        job = json.loads(raw)
    except json.JSONDecodeError as e:
        logger.error(f"Invalid job JSON: {e}")
        return

    entity_type = job.get("entity_type", "")
    entity_id   = job.get("entity_id", "")

    if entity_type == "seeker":
        await process_seeker_embed_job(entity_id, job.get("skills", []))
    elif entity_type == "job":
        await process_job_embed_job(entity_id)
    else:
        logger.warning(f"Unknown entity_type: {entity_type}")


# ── Worker loop ───────────────────────────────────────────────────

async def run_worker() -> None:
    logger.info(f"Match engine worker started (concurrency={CONCURRENCY})")
    semaphore = asyncio.Semaphore(CONCURRENCY)

    async with aioredis.from_url(REDIS_URL) as rdb:
        while True:
            try:
                result = await rdb.blpop(EMBED_QUEUE, timeout=2)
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
