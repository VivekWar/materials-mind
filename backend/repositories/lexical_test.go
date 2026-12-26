package repositories

import (
	"context"
	"strings"
	"testing"

	"github.com/vivekwar/materials-mind/backend/domain"
)

func TestLexicalTerms(t *testing.T) {
	cases := map[string]string{
		"for the In and As": "in | as",
		"Ti-6Al-4V":         "ti | 6al | 4v",
		"AISI 4140 (steel)": "aisi | 4140 | steel",
		"'steel':* | !iron": "steel | iron",
		"%%_":               "",
	}
	for input, want := range cases {
		if got := lexicalTerms(input); got != want {
			t.Errorf("%q gave %q, want %q", input, got, want)
		}
	}
	if len(strings.Split(lexicalTerms(strings.Repeat("a ", 40)), " | ")) != 32 {
		t.Fatal("unbounded keyword count")
	}
}

func TestEmptyTermsDoNotRankEveryMaterial(t *testing.T) {
	repo := NewMaterialRepository(nil)
	for _, q := range []string{"", "?!", "with the"} {
		rows, err := repo.SearchByIntent(context.Background(), domain.SearchIntent{}, q, 5)
		if err != nil || len(rows) != 0 {
			t.Errorf("query %q returned %d results and %v", q, len(rows), err)
		}
	}
}
