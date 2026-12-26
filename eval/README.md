# Material lookup evaluation

The [40 labeled queries](../backend/retrieval/testdata/queries.json) ask for specific materials in the [500-row catalog](../data/material_embeddings_data.json). Each query has one expected catalog name. The cases were written with AI assistance before scoring. They are development examples. No user traffic or independently judged test set was available.

| Retrieval method | Target in top 5 | MRR@5 | nDCG@5 |
|---|---:|---:|---:|
| MiniLM cosine similarity | 31/40 | 0.711 | 0.727 |
| PostgreSQL full-text ranking | 31/40 | 0.725 | 0.738 |
| Reciprocal rank fusion | 34/40 | 0.732 | 0.761 |

[Per-query results with the first returned material](results.csv)

| Query type | Vector hits | Keyword hits | Combined hits |
|---|---:|---:|---:|
| Grades | 10/10 | 10/10 | 10/10 |
| Acronyms | 10/10 | 10/10 | 10/10 |
| Formulations | 7/10 | 9/10 | 9/10 |
| Descriptions | 4/10 | 2/10 | 5/10 |

The combined ranking missed five descriptions and one formulation. For example, it returned white cast iron first for the low-expansion iron–nickel alloy prompt and missed Invar 36 entirely in the top five. The catalog contains only eight distinct application descriptions across 500 rows. The text encoder gets the name, category, subcategory and application description. It never sees the expected answer or the numeric property fields.

## Reproduce

Use Go, uv and a test PostgreSQL database with the `vector` extension enabled and permission to create temporary tables. Set `MATERIALS_TEST_DATABASE_URL` to that database. From the repository root, run the following in Bash or Zsh.

```sh
set -o pipefail
uv run eval/encode.py | (cd backend && go run ./cmd/retrieval-eval) > /tmp/materials-results.csv
```

The first run downloads the Python packages and a pinned [MiniLM checkpoint](https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2/tree/1110a243fdf4706b3f48f1d95db1a4f5529b4d41). For a local checkpoint, pass `--model-dir /path/to/model` to the Python script. To evaluate different queries, supply `--queries path/to/queries.json` using the same schema. The runner creates a session-local table using 384-dimensional vectors and discards it when the connection closes. It does not read or modify the deployed catalog.

## What the numbers mean

The recorded runs used PGlite 0.6.4 with its pgvector package 0.2.0, exact cosine search and CPU inference. Both runs produced the same CSV. The runner calls the Go repository methods with empty constraints. Each method returns up to 20 candidates. Fusion sums `1 / (60 + rank)` across lists for each material ID. A missing entry contributes zero.

Hit rate counts queries with the expected name among the first five. MRR averages the reciprocal of the first correct rank. nDCG discounts lower ranks logarithmically. All three metrics score zero for a miss. With one relevant material per query, nDCG and reciprocal rank measure similar behavior.

These numbers isolate lookup quality. They do not cover Gemini embeddings, approximate HNSW recall, intent extraction, domain reranking or the quality of generated recommendations. The [separate catalog test](../backend/repositories/catalog_test.go) checks numeric filters with controlled vectors.
