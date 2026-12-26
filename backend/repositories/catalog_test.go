package repositories

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vivekwar/materials-mind/backend/domain"
)

// Synthetic vectors put the first catalog records closest to the query.
// This exercises SQL filtering and ranking independently of any embedding model.
func TestCatalogConstraintsBeforeLimit(t *testing.T) {
	url := os.Getenv("MATERIALS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set MATERIALS_TEST_DATABASE_URL to a test database with pgvector")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1 // the temporary table belongs to this session
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TEMP TABLE materials(
        id bigint, name text, category text, subcategory text, formula text,
        specific_properties jsonb, source text, embedding vector(2))`)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../data/material_embeddings_data.json")
	if err != nil {
		t.Fatal(err)
	}
	result, err := pool.Exec(ctx, `INSERT INTO pg_temp.materials
        SELECT i, item->>'name', item->>'Category', item->>'subcategory', item->>'formula',
            item->'all_properties', 'fixture', ARRAY[1, i::real / 500]::vector
        FROM jsonb_array_elements($1::jsonb) WITH ORDINALITY AS catalog(item,i)`, string(data))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewMaterialRepository(pool)
	// Grade identifiers survive both punctuation and unrelated query words.
	for _, test := range []struct{ query, want string }{
		{"compare 4140 with other alloy steels", "AISI 4140"},
		{"PVDF?", "Polyvinylidene Fluoride (PVDF)"},
	} {
		hits, err := repo.SearchByIntent(ctx, domain.SearchIntent{Domain: "Aerospace"}, test.query, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) == 0 || hits[0].Name != test.want {
			t.Fatalf("query %q did not rank %q first", test.query, test.want)
		}
	}
	query := []float32{1, 0}
	baseline, err := repo.SearchByVector(ctx, query, 5, domain.SearchIntent{})
	if err != nil {
		t.Fatal(err)
	}
	if len(baseline) != 5 {
		t.Fatalf("expected five baseline rows, got %d", len(baseline))
	}
	strength, density, temp := 350.0, 4.5, 150.0
	intent := domain.SearchIntent{MinYieldStrength: &strength, MaxDensity: &density, MinOperatingTemperature: &temp}
	for _, m := range baseline {
		if m.Density <= density {
			t.Fatalf("baseline no longer exercises invalid top five: %s", m.Name)
		}
	}
	ranked, err := repo.SearchByVector(ctx, query, 5, intent)
	if err != nil {
		t.Fatal(err)
	}
	matches, err := repo.SearchByIntent(ctx, intent, "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(ranked) != 5 || len(matches) < 5 {
		t.Fatalf("too few matches: vector=%d, SQL=%d", len(ranked), len(matches))
	}
	valid := map[int64]bool{}
	for _, m := range matches {
		if m.Density <= 0 || m.Density > density || m.YieldStrength < strength || m.MeltingPoint < temp+100 {
			t.Fatalf("ineligible material %s", m.Name)
		}
		valid[m.ID] = true
	}
	idx := 0
	for id := int64(1); id <= result.RowsAffected() && idx < len(ranked); id++ {
		if !valid[id] {
			continue
		}
		if ranked[idx].ID != id {
			t.Fatalf("rank %d: got id %d, want %d", idx, ranked[idx].ID, id)
		}
		idx++
	}
	t.Logf("%d fixture records, %d eligible, top five eligible before 0/5, after %d/5", result.RowsAffected(), len(matches), idx)
	if idx != 5 {
		t.Fatal("expected five distinct eligible records")
	}
	density = 3.0
	none, err := repo.SearchByVector(ctx, query, 5, intent)
	if err != nil {
		t.Fatal(err)
	}
	if len(none) != 0 {
		t.Fatalf("impossible bounds returned %d candidates", len(none))
	}
}
