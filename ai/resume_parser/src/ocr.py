"""
OCR module — extracts raw text from PDF and DOCX files.
Uses PyPDF2 for text-layer PDFs and Tesseract LSTM for scanned images.
"""

import io
import logging
from pathlib import Path
from typing import Optional

import pytesseract
from PIL import Image
import PyPDF2
from docx import Document

logger = logging.getLogger(__name__)

# Tesseract config: LSTM engine, Japanese+English
TESS_CONFIG = "--oem 1 --psm 6"
TESS_LANG = "jpn+eng"


async def extract_text(file_bytes: bytes, filename: str) -> str:
    """
    Extract raw text from a PDF or DOCX file.
    Falls back to OCR if the PDF has no text layer (scanned document).
    """
    suffix = Path(filename).suffix.lower()

    if suffix == ".pdf":
        return await _extract_pdf(file_bytes)
    elif suffix in (".docx", ".doc"):
        return await _extract_docx(file_bytes)
    else:
        raise ValueError(f"Unsupported file type: {suffix}")


async def _extract_pdf(file_bytes: bytes) -> str:
    """Extract text from PDF. Uses Tesseract OCR if no text layer is detected."""
    reader = PyPDF2.PdfReader(io.BytesIO(file_bytes))
    text_parts = []

    for page_num, page in enumerate(reader.pages):
        text = page.extract_text() or ""
        text = text.strip()

        if len(text) < 50:
            # Likely a scanned page — run OCR
            logger.info(f"Page {page_num+1}: insufficient text ({len(text)} chars), running OCR")
            ocr_text = await _ocr_pdf_page(file_bytes, page_num)
            text_parts.append(ocr_text)
        else:
            text_parts.append(text)

    full_text = "\n\n".join(text_parts)
    logger.info(f"PDF extraction complete: {len(full_text)} chars from {len(reader.pages)} pages")
    return full_text


async def _ocr_pdf_page(pdf_bytes: bytes, page_num: int) -> str:
    """Convert a single PDF page to an image and run Tesseract OCR."""
    try:
        # pdf2image requires poppler — available in the Docker image
        from pdf2image import convert_from_bytes
        images = convert_from_bytes(
            pdf_bytes,
            first_page=page_num + 1,
            last_page=page_num + 1,
            dpi=300,
        )
        if not images:
            return ""
        img = images[0]
        text = pytesseract.image_to_string(img, lang=TESS_LANG, config=TESS_CONFIG)
        return text.strip()
    except Exception as e:
        logger.error(f"OCR failed for page {page_num}: {e}")
        return ""


async def _extract_docx(file_bytes: bytes) -> str:
    """Extract text from a DOCX file preserving paragraph structure."""
    doc = Document(io.BytesIO(file_bytes))
    paragraphs = []
    for para in doc.paragraphs:
        text = para.text.strip()
        if text:
            paragraphs.append(text)
    # Also extract table content
    for table in doc.tables:
        for row in table.rows:
            for cell in row.cells:
                if cell.text.strip():
                    paragraphs.append(cell.text.strip())
    full_text = "\n".join(paragraphs)
    logger.info(f"DOCX extraction complete: {len(full_text)} chars")
    return full_text


def clean_text(text: str) -> str:
    """Normalize whitespace and remove control characters."""
    import re
    text = re.sub(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]", "", text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    text = re.sub(r"[ \t]{2,}", " ", text)
    return text.strip()
