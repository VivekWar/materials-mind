# /// script
# requires-python = ">=3.12,<3.13"
# dependencies = [
#     "torch==2.15.0",
#     "transformers==5.27.1",
#     "safetensors",
# ]
# ///
"""Encode the materials catalog and retrieval eval queries to compact JSON on stdout."""

from __future__ import annotations

import argparse
import contextlib
import json
import os
import sys
from pathlib import Path

os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
os.environ.setdefault("HF_HUB_DISABLE_PROGRESS_BARS", "1")

DEFAULT_MODEL = "sentence-transformers/all-MiniLM-L6-v2"
DEFAULT_REVISION = "1110a243fdf4706b3f48f1d95db1a4f5529b4d41"
BATCH_SIZE = 32

REPO_ROOT = Path(__file__).resolve().parent.parent
DEFAULT_CATALOG = REPO_ROOT / "data" / "material_embeddings_data.json"
DEFAULT_QUERIES = REPO_ROOT / "backend" / "retrieval" / "testdata" / "queries.json"


def material_text(item: dict) -> str:
    return (
        f"Material: {item.get('name', 'Unknown')}. "
        f"Category: {item.get('Category', 'Unknown')} - {item.get('subcategory', 'Unknown')}. "
        f"Applications: {item.get('usage_information', 'None')}"
    )


def load_encoder(model_dir: Path | None):
    import torch
    from transformers import AutoModel, AutoTokenizer
    from transformers.utils import logging as hf_logging

    hf_logging.disable_progress_bar()
    hf_logging.set_verbosity_error()

    if model_dir is not None:
        source = str(model_dir.expanduser())
        kwargs = {"local_files_only": True, "trust_remote_code": False}
    else:
        source = DEFAULT_MODEL
        kwargs = {"revision": DEFAULT_REVISION, "trust_remote_code": False}

    tokenizer = AutoTokenizer.from_pretrained(source, **kwargs)
    model = AutoModel.from_pretrained(source, use_safetensors=True, **kwargs)
    model.to(torch.device("cpu"))
    model.eval()
    return tokenizer, model


def encode_texts(texts: list[str], tokenizer, model) -> list[list[float]]:
    import torch
    import torch.nn.functional as F

    embeddings: list[list[float]] = []
    with torch.inference_mode():
        for start in range(0, len(texts), BATCH_SIZE):
            batch = texts[start : start + BATCH_SIZE]
            encoded = tokenizer(
                batch,
                padding=True,
                truncation=True,
                return_tensors="pt",
            )
            outputs = model(**encoded)
            token_embeddings = outputs.last_hidden_state
            mask = (
                encoded["attention_mask"]
                .unsqueeze(-1)
                .expand(token_embeddings.size())
                .to(token_embeddings.dtype)
            )
            pooled = (token_embeddings * mask).sum(dim=1) / mask.sum(dim=1).clamp(min=1e-9)
            normalized = F.normalize(pooled, p=2, dim=1)
            embeddings.extend(normalized.tolist())
    return embeddings


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Encode material catalog and eval queries into compact JSON on stdout."
    )
    parser.add_argument(
        "--model-dir",
        type=Path,
        default=None,
        help="Path to a local offline copy of the encoder model (safetensors).",
    )
    parser.add_argument(
        "--queries",
        type=Path,
        default=DEFAULT_QUERIES,
        help="Path to queries JSON array (default: backend/retrieval/testdata/queries.json).",
    )
    return parser.parse_args()


def main() -> None:
    args = parse_args()
    catalog = json.loads(DEFAULT_CATALOG.read_text(encoding="utf-8"))
    cases = json.loads(args.queries.read_text(encoding="utf-8"))

    material_texts = [material_text(item) for item in catalog]
    query_texts = [case["query"] for case in cases]

    with contextlib.redirect_stdout(sys.stderr):
        tokenizer, model = load_encoder(args.model_dir)
        catalog_embeddings = encode_texts(material_texts, tokenizer, model)
        case_embeddings = encode_texts(query_texts, tokenizer, model)

    output = {
        "catalog": [
            {**item, "embedding": emb}
            for item, emb in zip(catalog, catalog_embeddings, strict=True)
        ],
        "cases": [
            {**case, "embedding": emb}
            for case, emb in zip(cases, case_embeddings, strict=True)
        ],
    }
    sys.stdout.write(json.dumps(output, separators=(",", ":"), allow_nan=False) + "\n")
    sys.stdout.flush()


if __name__ == "__main__":
    main()
