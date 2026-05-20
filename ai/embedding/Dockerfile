# ════════════════════════════════════════════════════════════════
#  Embedding Service — Python 3.12 + HuggingFace Transformers
#  Serves multilingual-e5-large via FastAPI HTTP endpoint
#  CPU-only base (swap for nvidia/cuda base for GPU nodes)
# ════════════════════════════════════════════════════════════════

FROM python:3.12-slim AS base

RUN apt-get update && apt-get install -y --no-install-recommends \
      curl \
      libgomp1 \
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
# HuggingFace cache directory (mount as volume to persist model downloads)
ENV HF_HOME=/root/.cache/huggingface
ENV TRANSFORMERS_CACHE=/root/.cache/huggingface/transformers

EXPOSE 8080
CMD ["uvicorn", "src.server:app", "--host", "0.0.0.0", "--port", "8080", "--workers", "1"]
