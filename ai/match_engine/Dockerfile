# ════════════════════════════════════════════════════════════════
#  Match Engine Worker — Python 3.12
#  Bidirectional vector search + Claude AI scoring
# ════════════════════════════════════════════════════════════════

FROM python:3.12-slim AS base

RUN apt-get update && apt-get install -y --no-install-recommends \
      curl \
      && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir --upgrade pip && \
    pip install --no-cache-dir -r requirements.txt

COPY src/ ./src/

RUN useradd -m -u 1001 worker && chown -R worker:worker /app
USER worker

ENV PYTHONUNBUFFERED=1
ENV PYTHONPATH=/app

CMD ["python", "-m", "src.worker"]
