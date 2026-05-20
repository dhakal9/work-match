# ════════════════════════════════════════════════════════════════
#  Resume Parser Worker — Python 3.12 Dockerfile
#  Includes: Tesseract OCR, spaCy Japanese/English models
# ════════════════════════════════════════════════════════════════

FROM python:3.12-slim AS base

# System dependencies for Tesseract + OpenCV + spaCy
RUN apt-get update && apt-get install -y --no-install-recommends \
      tesseract-ocr \
      tesseract-ocr-jpn \
      tesseract-ocr-jpn-vert \
      tesseract-ocr-eng \
      libtesseract-dev \
      poppler-utils \
      libglib2.0-0 \
      libsm6 \
      libxext6 \
      libxrender-dev \
      libgomp1 \
      curl \
      && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# ── Python dependencies ──────────────────────────────────────────
COPY requirements.txt .
RUN pip install --no-cache-dir --upgrade pip && \
    pip install --no-cache-dir -r requirements.txt

# ── Download spaCy language models ───────────────────────────────
RUN python -m spacy download ja_core_news_lg && \
    python -m spacy download en_core_web_sm

# ── Application code ─────────────────────────────────────────────
COPY src/ ./src/

# Non-root user for security
RUN useradd -m -u 1001 worker && chown -R worker:worker /app
USER worker

ENV PYTHONUNBUFFERED=1
ENV PYTHONPATH=/app

CMD ["python", "-m", "src.worker"]
