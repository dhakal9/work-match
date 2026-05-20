"""
NLP parsing module — extracts structured fields from raw resume text.
Uses spaCy Japanese and English models.
"""

import re
import logging
from typing import Optional

import spacy

logger = logging.getLogger(__name__)

# ── Model loading (expensive — done once at import time) ──────────
try:
    NLP_JA = spacy.load("ja_core_news_lg")
    logger.info("Loaded ja_core_news_lg")
except OSError:
    logger.warning("ja_core_news_lg not found — falling back to small model")
    try:
        NLP_JA = spacy.load("ja_core_news_sm")
    except OSError:
        NLP_JA = None

try:
    NLP_EN = spacy.load("en_core_web_sm")
    logger.info("Loaded en_core_web_sm")
except OSError:
    NLP_EN = None

# ── Regex patterns ────────────────────────────────────────────────
EMAIL_RE    = re.compile(r"[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}")
PHONE_RE    = re.compile(r"(?:\+81|0)\d{1,4}[-\s]?\d{2,4}[-\s]?\d{4}")
JLPT_RE     = re.compile(r"JLPT\s*N?([1-5])", re.IGNORECASE)
TOEIC_RE    = re.compile(r"TOEIC[^\d]*(\d{3,4})", re.IGNORECASE)
TOEFL_RE    = re.compile(r"TOEFL\s*iBT?[^\d]*(\d{2,3})", re.IGNORECASE)
IELTS_RE    = re.compile(r"IELTS[^\d]*(\d\.\d)", re.IGNORECASE)
YEAR_RE     = re.compile(r"(19|20)\d{2}")
KANJI_RE    = re.compile(r"[\u4e00-\u9fff\u3400-\u4dbf]")

# Common tech skills lexicon (subset — production uses a 50K-term ontology)
TECH_SKILLS = {
    # Languages
    "Python","Go","Golang","Java","JavaScript","TypeScript","Rust","C++","C#","Ruby",
    "PHP","Swift","Kotlin","Scala","R","MATLAB",
    # Frameworks
    "React","Vue","Angular","Next.js","Django","FastAPI","Flask","Spring","Rails",
    "Laravel","Express","NestJS","Gin","Chi","Fiber",
    # Data / ML
    "PyTorch","TensorFlow","scikit-learn","Pandas","NumPy","Spark","Kafka","Airflow",
    # Infrastructure
    "Kubernetes","Docker","Terraform","Ansible","AWS","GCP","Azure","Cloudflare",
    "PostgreSQL","MySQL","MongoDB","Redis","Elasticsearch","Qdrant","Pinecone",
    # Methodologies
    "Agile","Scrum","TDD","CI/CD","DevOps","MLOps","SRE",
}
TECH_SKILLS_LOWER = {s.lower(): s for s in TECH_SKILLS}

# Japanese soft skill keywords
JP_SOFT_SKILLS = {"コミュニケーション","リーダーシップ","マネジメント","問題解決","チームワーク","プレゼンテーション"}


async def parse_profile(text: str, locale: str = "ja") -> dict:
    """
    Extract structured fields from raw resume text.
    Returns a dict matching the seeker_profiles + related tables schema.
    """
    # Guard against excessively long text
    text = text[:60000]

    result = {
        "email":           _extract_email(text),
        "phone":           _extract_phone(text),
        "language_scores": _extract_language_scores(text),
        "skills":          _extract_skills(text),
        "years_mentioned": YEAR_RE.findall(text),
        "has_kanji":       bool(KANJI_RE.search(text)),
        "raw_text_length": len(text),
    }

    # NLP-based entity extraction
    if locale == "ja" and NLP_JA:
        result.update(await _spacy_extract(text, NLP_JA))
    elif NLP_EN:
        result.update(await _spacy_extract(text, NLP_EN))

    return result


async def _spacy_extract(text: str, nlp) -> dict:
    """Run spaCy NER and return extracted entities."""
    doc = nlp(text[:50000])

    persons   = [ent.text for ent in doc.ents if ent.label_ == "PERSON"]
    orgs      = [ent.text for ent in doc.ents if ent.label_ == "ORG"]
    locations = [ent.text for ent in doc.ents if ent.label_ in ("GPE", "LOC")]
    dates     = [ent.text for ent in doc.ents if ent.label_ == "DATE"]

    # Extract noun phrases as potential job titles
    noun_phrases = [chunk.text.strip() for chunk in doc.noun_chunks
                    if 2 <= len(chunk.text.strip()) <= 60]

    return {
        "name_raw":     persons[0] if persons else None,
        "organizations": orgs[:20],
        "locations":    locations[:10],
        "date_mentions": dates[:20],
        "noun_phrases": noun_phrases[:30],
    }


def _extract_email(text: str) -> Optional[str]:
    match = EMAIL_RE.search(text)
    return match.group(0).lower() if match else None


def _extract_phone(text: str) -> Optional[str]:
    match = PHONE_RE.search(text)
    return match.group(0) if match else None


def _extract_language_scores(text: str) -> dict:
    scores = {}
    if m := JLPT_RE.search(text):
        scores["JLPT"] = f"N{m.group(1)}"
    if m := TOEIC_RE.search(text):
        try:
            scores["TOEIC"] = int(m.group(1))
        except ValueError:
            pass
    if m := TOEFL_RE.search(text):
        try:
            scores["TOEFL_iBT"] = int(m.group(1))
        except ValueError:
            pass
    if m := IELTS_RE.search(text):
        try:
            scores["IELTS"] = float(m.group(1))
        except ValueError:
            pass
    return scores


def _extract_skills(text: str) -> list[str]:
    """Case-insensitive skill matching against our tech lexicon."""
    found = set()
    words = re.findall(r"[\w\.\+\#]+", text)
    for word in words:
        canonical = TECH_SKILLS_LOWER.get(word.lower())
        if canonical:
            found.add(canonical)
    # Also check for Japanese soft skills
    for skill in JP_SOFT_SKILLS:
        if skill in text:
            found.add(skill)
    return sorted(found)
