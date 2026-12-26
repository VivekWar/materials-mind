package retrieval

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/vivekwar/materials-mind/backend/domain"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func named(names ...string) []domain.MaterialCandidate {
	out := make([]domain.MaterialCandidate, len(names))
	for i, n := range names {
		out[i] = domain.MaterialCandidate{ID: int64(i + 1), Name: n}
	}
	return out
}

func TestScoreAt5(t *testing.T) {
	const tol = 1e-12

	tests := []struct {
		name     string
		ranked   []domain.MaterialCandidate
		relevant []string
		wantHit  float64
		wantRR   float64
		wantNDCG float64
	}{
		{
			name:     "empty ranked",
			ranked:   nil,
			relevant: []string{"A"},
		},
		{
			name:     "empty relevant",
			ranked:   named("A", "B"),
			relevant: nil,
		},
		{
			name:     "both empty",
			ranked:   nil,
			relevant: nil,
		},
		{
			name:     "single relevant at rank 1",
			ranked:   named("A", "B", "C"),
			relevant: []string{"A"},
			wantHit:  1,
			wantRR:   1,
			wantNDCG: 1,
		},
		{
			name:     "single relevant at rank 2",
			ranked:   named("X", "A", "Y"),
			relevant: []string{"A"},
			wantHit:  1,
			wantRR:   0.5,
			// (1/log2(3)) / (1/log2(2))
			wantNDCG: 0.6309297535714575,
		},
		{
			name:     "single relevant at rank 3",
			ranked:   named("X", "Y", "A"),
			relevant: []string{"A"},
			wantHit:  1,
			wantRR:   1.0 / 3.0,
			// (1/log2(4)) / (1/log2(2)) = 0.5
			wantNDCG: 0.5,
		},
		{
			name:     "single relevant at rank 5",
			ranked:   named("X1", "X2", "X3", "X4", "A", "X5"),
			relevant: []string{"A"},
			wantHit:  1,
			wantRR:   0.2,
			// (1/log2(6)) / (1/log2(2))
			wantNDCG: 0.38685280723454163,
		},
		{
			name:     "relevant only at rank 6 ignored",
			ranked:   named("X1", "X2", "X3", "X4", "X5", "A"),
			relevant: []string{"A"},
		},
		{
			name:     "case-sensitive and exact match required",
			ranked:   named("ti-6al-4v", "Grade 5 (Ti-6Al-4V) "),
			relevant: []string{"Grade 5 (Ti-6Al-4V)"},
		},
		{
			name:     "duplicate hits and duplicate relevant names counted once",
			ranked:   named("A", "A", "B", "X", "Y"),
			relevant: []string{"A", "B", "A"},
			wantHit:  1,
			wantRR:   1,
			// dcg  = 1/log2(2) + 1/log2(4) = 1.5
			// idcg = 1/log2(2) + 1/log2(3) = 1.6309297535714575
			wantNDCG: 1.5 / 1.6309297535714575,
		},
		{
			name:     "more than five unique relevant normalizes by ideal top 5",
			ranked:   named("X1", "R1", "X2", "R2", "X3", "R3"),
			relevant: []string{"R1", "R2", "R3", "R4", "R5", "R6", "R7"},
			wantHit:  1,
			wantRR:   0.5,
			// dcg  = 1/log2(3) + 1/log2(5)
			// idcg = sum_{i=0..4} 1/log2(i+2)
			wantNDCG: (0.6309297535714575 + 0.43067655807339306) /
				(1.0 + 0.6309297535714575 + 0.5 + 0.43067655807339306 + 0.38685280723454163),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hit, rr, ndcg := ScoreAt5(tc.ranked, tc.relevant)
			if !almostEqual(hit, tc.wantHit, tol) {
				t.Errorf("hit = %.15f, want %.15f", hit, tc.wantHit)
			}
			if !almostEqual(rr, tc.wantRR, tol) {
				t.Errorf("rr = %.15f, want %.15f", rr, tc.wantRR)
			}
			if !almostEqual(ndcg, tc.wantNDCG, tol) {
				t.Errorf("ndcg = %.15f, want %.15f", ndcg, tc.wantNDCG)
			}
		})
	}
}

func TestQueriesFixture(t *testing.T) {
	type fixtureQuery struct {
		Query    string   `json:"query"`
		Relevant []string `json:"relevant"`
		Kind     string   `json:"kind"`
	}
	type catalogEntry struct {
		Name     string `json:"name"`
		Category string `json:"Category"`
	}

	rawFixture, err := os.ReadFile("testdata/queries.json")
	if err != nil {
		t.Fatalf("read queries fixture: %v", err)
	}
	var queries []fixtureQuery
	dec := json.NewDecoder(bytes.NewReader(rawFixture))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&queries); err != nil {
		t.Fatalf("decode queries fixture: %v", err)
	}

	rawCatalog, err := os.ReadFile("../../data/material_embeddings_data.json")
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var catalog []catalogEntry
	if err := json.Unmarshal(rawCatalog, &catalog); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}

	catalogCats := make(map[string]string, len(catalog))
	allCatalogCats := make(map[string]bool)
	for _, entry := range catalog {
		catalogCats[entry.Name] = entry.Category
		allCatalogCats[entry.Category] = true
	}

	if len(queries) != 40 {
		t.Fatalf("got %d queries, want 40", len(queries))
	}

	wantKinds := map[string]int{
		"grade":       10,
		"acronym":     10,
		"formulation": 10,
		"descriptive": 10,
	}
	gotKinds := make(map[string]int)
	seenQueries := make(map[string]bool, len(queries))
	seenGold := make(map[string]bool, len(queries))
	hitCategories := make(map[string]bool)

	for i, q := range queries {
		trimmed := strings.TrimSpace(q.Query)
		if trimmed == "" {
			t.Errorf("query[%d] is empty", i)
		}
		lower := strings.ToLower(trimmed)
		if seenQueries[lower] {
			t.Errorf("duplicate query[%d]: %q", i, q.Query)
		}
		seenQueries[lower] = true

		if _, ok := wantKinds[q.Kind]; !ok {
			t.Errorf("query[%d] has unexpected kind %q", i, q.Kind)
		}
		gotKinds[q.Kind]++

		if len(q.Relevant) == 0 {
			t.Errorf("query[%d] %q has empty relevant list", i, q.Query)
		}
		localRel := make(map[string]bool, len(q.Relevant))
		for _, name := range q.Relevant {
			if strings.TrimSpace(name) == "" {
				t.Errorf("query[%d] %q contains empty relevant name", i, q.Query)
				continue
			}
			if localRel[name] {
				t.Errorf("query[%d] %q repeats relevant name %q", i, q.Query, name)
			}
			localRel[name] = true
			if seenGold[name] {
				t.Errorf("gold name %q reused across multiple queries", name)
			}
			seenGold[name] = true

			cat, exists := catalogCats[name]
			if !exists {
				t.Errorf("query[%d] %q references unknown catalog name %q", i, q.Query, name)
				continue
			}
			hitCategories[cat] = true
		}
	}

	for kind, want := range wantKinds {
		if gotKinds[kind] != want {
			t.Errorf("kind %q count = %d, want %d", kind, gotKinds[kind], want)
		}
	}
	for cat := range allCatalogCats {
		if !hitCategories[cat] {
			t.Errorf("catalog category %q is not covered by queries fixture", cat)
		}
	}
}
