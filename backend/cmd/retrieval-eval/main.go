// Command retrieval-eval compares the production retrieval paths on a temporary
// pgvector catalog. No hosted embedding or response generation is involved.
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vivekwar/materials-mind/backend/domain"
	"github.com/vivekwar/materials-mind/backend/repositories"
	"github.com/vivekwar/materials-mind/backend/retrieval"
)

type example struct {
	Kind, Query string
	Relevant    []string
	Embedding   []float32
}

type dataset struct {
	Catalog json.RawMessage
	Cases   []example
}

// Every connection shadows any persistent materials table with a private
// session-local copy. No Gemini vectors are overwritten or compared to MiniLM.
func openCatalog(ctx context.Context, url string, rows json.RawMessage) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 1
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `CREATE TEMP TABLE materials (
            id bigint, name text NOT NULL UNIQUE, category text, subcategory text,
            formula text, specific_properties jsonb, source text, embedding vector(384) NOT NULL)`)
		if err != nil {
			return err
		}
		result, err := conn.Exec(ctx, `INSERT INTO pg_temp.materials
            SELECT i, item->>'name', item->>'Category', item->>'subcategory', item->>'formula',
                item->'all_properties', 'fixture', (item->>'embedding')::vector
            FROM jsonb_array_elements($1::jsonb) WITH ORDINALITY AS catalog(item,i)`, string(rows))
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return errors.New("empty catalog")
		}
		return nil
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

type totals struct{ hit, rr, ndcg float64 }

func run(ctx context.Context, input io.Reader, output io.Writer) error {
	url := os.Getenv("MATERIALS_TEST_DATABASE_URL")
	if url == "" {
		return errors.New("set MATERIALS_TEST_DATABASE_URL to a test database with pgvector enabled")
	}
	var data dataset
	if err := json.NewDecoder(input).Decode(&data); err != nil {
		return err
	}
	if len(data.Cases) == 0 || len(data.Catalog) == 0 {
		return errors.New("expected catalog and cases from encode.py")
	}
	pool, err := openCatalog(ctx, url, data.Catalog)
	if err != nil {
		return err
	}
	defer pool.Close()
	repo := repositories.NewMaterialRepository(pool)
	modes := []string{"vector", "lexical", "fusion"}
	sums := make([]totals, len(modes))
	w := csv.NewWriter(output)
	if err = w.Write([]string{"kind", "query", "mode", "hit_at_5", "rr_at_5", "ndcg_at_5", "first_result"}); err != nil {
		return err
	}
	for _, c := range data.Cases {
		if c.Query == "" || len(c.Embedding) != 384 || len(c.Relevant) == 0 {
			return fmt.Errorf("invalid example %q", c.Query)
		}
		var intent domain.SearchIntent
		vec, err := repo.SearchByVector(ctx, c.Embedding, retrieval.PoolDepth, intent)
		if err != nil {
			return fmt.Errorf("vector: %w", err)
		}
		lex, err := repo.SearchByIntent(ctx, intent, c.Query, retrieval.PoolDepth)
		if err != nil {
			return fmt.Errorf("lexical: %w", err)
		}
		for i, ranked := range [][]domain.MaterialCandidate{vec, lex, retrieval.Fuse(vec, lex, 5)} {
			hit, rr, ndcg := retrieval.ScoreAt5(ranked, c.Relevant)
			sums[i].hit += hit
			sums[i].rr += rr
			sums[i].ndcg += ndcg
			first := ""
			if len(ranked) > 0 {
				first = ranked[0].Name
			}
			if err = w.Write([]string{c.Kind, c.Query, modes[i], fmt.Sprint(hit), fmt.Sprintf("%.6f", rr), fmt.Sprintf("%.6f", ndcg), first}); err != nil {
				return err
			}
		}
	}
	w.Flush()
	if err = w.Error(); err != nil {
		return err
	}
	n := float64(len(data.Cases))
	for i, s := range sums {
		fmt.Fprintf(os.Stderr, "%s  hits %.0f/%.0f  MRR@5 %.3f  nDCG@5 %.3f\n", modes[i], s.hit, n, s.rr/n, s.ndcg/n)
	}
	return nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := run(ctx, os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}
