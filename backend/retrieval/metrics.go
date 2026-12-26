package retrieval

import (
	"math"

	"github.com/vivekwar/materials-mind/backend/domain"
)

const metricCutoff = 5

// ScoreAt5 computes Hit@5, MRR@5 (reciprocal rank), and NDCG@5 over the first
// five ranked candidates using exact, case-sensitive Name matching and binary
// gains. Duplicate hits count once, and NDCG is normalized by the ideal DCG of
// min(5, uniqueRelevant). Returns zeros when ranked or relevant is empty.
func ScoreAt5(ranked []domain.MaterialCandidate, relevant []string) (hit, reciprocalRank, ndcg float64) {
	if len(ranked) == 0 || len(relevant) == 0 {
		return 0, 0, 0
	}

	relSet := make(map[string]struct{}, len(relevant))
	for _, name := range relevant {
		relSet[name] = struct{}{}
	}

	seenHits := make(map[string]struct{}, min(metricCutoff, len(relSet)))
	limit := min(len(ranked), metricCutoff)
	dcg := 0.0

	for i := 0; i < limit; i++ {
		name := ranked[i].Name
		if _, ok := relSet[name]; !ok {
			continue
		}
		if _, dup := seenHits[name]; dup {
			continue
		}
		seenHits[name] = struct{}{}
		if hit == 0 {
			hit = 1
			reciprocalRank = 1.0 / float64(i+1)
		}
		dcg += 1.0 / math.Log2(float64(i+2))
	}

	idealCount := min(metricCutoff, len(relSet))
	idcg := 0.0
	for i := 0; i < idealCount; i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}
	return hit, reciprocalRank, dcg / idcg
}
