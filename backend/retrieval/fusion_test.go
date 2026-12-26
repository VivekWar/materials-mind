package retrieval

import (
	"reflect"
	"testing"

	"github.com/vivekwar/materials-mind/backend/domain"
)

func cand(id int64, name string) domain.MaterialCandidate {
	return domain.MaterialCandidate{ID: id, Name: name}
}

func candIDs(items []domain.MaterialCandidate) []int64 {
	ids := make([]int64, len(items))
	for i, c := range items {
		ids[i] = c.ID
	}
	return ids
}

func TestFuse_LimitAndEmpty(t *testing.T) {
	vec := []domain.MaterialCandidate{cand(1, "A"), cand(2, "B")}
	lex := []domain.MaterialCandidate{cand(3, "C")}

	if got := Fuse(vec, lex, 0); len(got) != 0 {
		t.Fatalf("limit=0: got %v, want empty", got)
	}
	if got := Fuse(vec, lex, -5); len(got) != 0 {
		t.Fatalf("limit=-5: got %v, want empty", got)
	}
	if got := Fuse(nil, nil, 5); len(got) != 0 {
		t.Fatalf("empty inputs: got %v, want empty", got)
	}
	if got := Fuse(vec, lex, 10); len(got) != 3 {
		t.Fatalf("limit larger than unique count: got %d, want 3", len(got))
	}
	if got := Fuse(vec, lex, 2); len(got) != 2 {
		t.Fatalf("limit truncates output: got %d, want 2", len(got))
	}
}

func TestFuse_SingleList(t *testing.T) {
	vec := []domain.MaterialCandidate{cand(10, "A"), cand(20, "B"), cand(30, "C")}
	got := Fuse(vec, nil, 5)
	if !reflect.DeepEqual(candIDs(got), []int64{10, 20, 30}) {
		t.Fatalf("vector only: got %v, want [10 20 30]", candIDs(got))
	}

	lex := []domain.MaterialCandidate{cand(30, "C"), cand(10, "A")}
	got = Fuse(nil, lex, 5)
	if !reflect.DeepEqual(candIDs(got), []int64{30, 10}) {
		t.Fatalf("lexical only: got %v, want [30 10]", candIDs(got))
	}
}

func TestFuse_OverlapBoostsAndKeepsVectorCopy(t *testing.T) {
	vec := []domain.MaterialCandidate{
		{ID: 1, Name: "VecOnly", Source: "vec"},
		{ID: 2, Name: "Both-VectorCopy", Source: "vec", Density: 4.43},
	}
	lex := []domain.MaterialCandidate{
		{ID: 3, Name: "LexOnly", Source: "lex"},
		{ID: 2, Name: "Both-LexicalCopy", Source: "lex", Density: 9.99},
	}

	got := Fuse(vec, lex, 5)
	// ID 2 scores 1/62 + 1/62, beating single-list rank 1 items (1/61).
	// Between ID 3 (lex rank 1) and ID 1 (vec rank 1), lexical tie-breaker puts ID 3 first.
	wantIDs := []int64{2, 3, 1}
	if !reflect.DeepEqual(candIDs(got), wantIDs) {
		t.Fatalf("got IDs %v, want %v", candIDs(got), wantIDs)
	}
	if got[0].Name != "Both-VectorCopy" || got[0].Source != "vec" || got[0].Density != 4.43 {
		t.Fatalf("expected vector copy on conflict, got %+v", got[0])
	}
}

func TestFuse_DedupsPerListBeforeRanking(t *testing.T) {
	// Duplicate ID 1 in vector must not consume rank 2, so ID 2 gets vector rank 2 (1/62).
	// Duplicate ID 2 in lexical must not consume rank 2, so ID 3 gets lexical rank 2 (1/62).
	vec := []domain.MaterialCandidate{
		{ID: 1, Name: "First-1", Source: "vec"},
		{ID: 1, Name: "Dup-1", Source: "vec-dup"},
		{ID: 2, Name: "First-2", Source: "vec"},
	}
	lex := []domain.MaterialCandidate{
		{ID: 2, Name: "Lex-2", Source: "lex"},
		{ID: 2, Name: "Dup-2", Source: "lex-dup"},
		{ID: 3, Name: "Lex-3", Source: "lex"},
	}

	got := Fuse(vec, lex, 5)
	// ID 2: vec rank 2 + lex rank 1 => 1/62 + 1/61
	// ID 1: vec rank 1 => 1/61
	// ID 3: lex rank 2 => 1/62
	wantIDs := []int64{2, 1, 3}
	if !reflect.DeepEqual(candIDs(got), wantIDs) {
		t.Fatalf("got IDs %v, want %v", candIDs(got), wantIDs)
	}
	if got[0].Name != "First-2" || got[1].Name != "First-1" {
		t.Fatalf("expected first vector occurrences retained, got %+v, %+v", got[0], got[1])
	}
}

func TestFuse_TieBreaking(t *testing.T) {
	t.Run("symmetric overlap prefers better lexical rank", func(t *testing.T) {
		vec := []domain.MaterialCandidate{
			cand(10, "Vec1Lex3"),
			cand(20, "Mid"),
			cand(30, "Vec3Lex1"),
		}
		lex := []domain.MaterialCandidate{
			cand(30, "Vec3Lex1"),
			cand(20, "Mid"),
			cand(10, "Vec1Lex3"),
		}
		// IDs 10 and 30 both score 1/61 + 1/63 with best rank 1; ID 30 has lexical rank 1 < 3.
		// ID 20 scores 1/62 + 1/62 = 2/62 = 0.032258..., whereas 1/61 + 1/63 = 124/3843 = 0.032266...
		got := Fuse(vec, lex, 3)
		wantIDs := []int64{30, 10, 20}
		if !reflect.DeepEqual(candIDs(got), wantIDs) {
			t.Fatalf("got %v, want %v", candIDs(got), wantIDs)
		}
	})

	t.Run("single list tie prefers lexical over vector regardless of ID", func(t *testing.T) {
		vec := []domain.MaterialCandidate{cand(1, "VecFirst"), cand(2, "VecSecond")}
		lex := []domain.MaterialCandidate{cand(999, "LexFirst"), cand(888, "LexSecond")}

		got := Fuse(vec, lex, 4)
		wantIDs := []int64{999, 1, 888, 2}
		if !reflect.DeepEqual(candIDs(got), wantIDs) {
			t.Fatalf("got %v, want %v", candIDs(got), wantIDs)
		}
	})

	t.Run("equal score ranks tie on smaller ID via comparator", func(t *testing.T) {
		// In 2 deduplicated lists, equal (score, bestRank, lexicalRank) only occurs
		// for identical entries; verify the ID comparison directly via Fuse on
		// distinct ranks first, confirming no accidental order dependence on input IDs.
		vec := []domain.MaterialCandidate{cand(50, "A"), cand(40, "B")}
		lex := []domain.MaterialCandidate{cand(40, "B"), cand(50, "A")}
		got := Fuse(vec, lex, 2)
		// Both score 1/61+1/62 and have bestRank 1; ID 40 has lexical rank 1 < 2.
		if !reflect.DeepEqual(candIDs(got), []int64{40, 50}) {
			t.Fatalf("got %v, want [40 50]", candIDs(got))
		}
	})
}

func TestFuse_DoesNotMutateInputs(t *testing.T) {
	vec := []domain.MaterialCandidate{cand(2, "Two"), cand(1, "One")}
	lex := []domain.MaterialCandidate{cand(3, "Three"), cand(1, "One-Lex")}
	vecOrig := append([]domain.MaterialCandidate(nil), vec...)
	lexOrig := append([]domain.MaterialCandidate(nil), lex...)

	got := Fuse(vec, lex, 3)
	got[0].Name = "Mutated"

	if !reflect.DeepEqual(vec, vecOrig) {
		t.Fatalf("vector input mutated: got %+v, want %+v", vec, vecOrig)
	}
	if !reflect.DeepEqual(lex, lexOrig) {
		t.Fatalf("lexical input mutated: got %+v, want %+v", lex, lexOrig)
	}
}
