package retrieval

import (
	"math"
	"sort"

	"github.com/vivekwar/materials-mind/backend/domain"
)

const (
	rrfK     = 60
	unranked = math.MaxInt
)

type fusedEntry struct {
	candidate   domain.MaterialCandidate
	score       float64
	vectorRank  int
	lexicalRank int
}

// Fuse combines vector and lexical candidate lists using reciprocal rank fusion (k=60).
// Each list is deduplicated by ID keeping its first occurrence (ranks start at 1).
// When an ID appears in both lists, the vector candidate copy is preserved.
// Ties break by best rank, then lexical rank, then smaller ID.
func Fuse(vector, lexical []domain.MaterialCandidate, limit int) []domain.MaterialCandidate {
	if limit <= 0 {
		return []domain.MaterialCandidate{}
	}

	entries := make(map[int64]*fusedEntry, len(vector)+len(lexical))

	seenVector := make(map[int64]struct{}, len(vector))
	vectorRank := 0
	for _, c := range vector {
		if _, dup := seenVector[c.ID]; dup {
			continue
		}
		seenVector[c.ID] = struct{}{}
		vectorRank++
		entries[c.ID] = &fusedEntry{
			candidate:   c,
			score:       1.0 / float64(rrfK+vectorRank),
			vectorRank:  vectorRank,
			lexicalRank: unranked,
		}
	}

	seenLexical := make(map[int64]struct{}, len(lexical))
	lexicalRank := 0
	for _, c := range lexical {
		if _, dup := seenLexical[c.ID]; dup {
			continue
		}
		seenLexical[c.ID] = struct{}{}
		lexicalRank++
		if e, exists := entries[c.ID]; exists {
			e.lexicalRank = lexicalRank
			e.score += 1.0 / float64(rrfK+lexicalRank)
			continue
		}
		entries[c.ID] = &fusedEntry{
			candidate:   c,
			score:       1.0 / float64(rrfK+lexicalRank),
			vectorRank:  unranked,
			lexicalRank: lexicalRank,
		}
	}

	ranked := make([]*fusedEntry, 0, len(entries))
	for _, e := range entries {
		ranked = append(ranked, e)
	}

	sort.Slice(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.score != b.score {
			return a.score > b.score
		}
		bestA := min(a.vectorRank, a.lexicalRank)
		bestB := min(b.vectorRank, b.lexicalRank)
		if bestA != bestB {
			return bestA < bestB
		}
		if a.lexicalRank != b.lexicalRank {
			return a.lexicalRank < b.lexicalRank
		}
		return a.candidate.ID < b.candidate.ID
	})

	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	out := make([]domain.MaterialCandidate, len(ranked))
	for i, e := range ranked {
		out[i] = e.candidate
	}
	return out
}
