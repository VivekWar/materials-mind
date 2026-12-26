package repositories

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vivekwar/materials-mind/backend/domain"
)

func floatPtr(v float64) *float64 {
	return &v
}

func tempClause(glassArg, meltArg int) string {
	return fmt.Sprintf(
		"(((specific_properties->>'glass_transition_temp')::float >= $%d) OR ((specific_properties->>'glass_transition_temp') IS NULL AND (specific_properties->>'melting_point')::float >= $%d))",
		glassArg, meltArg,
	)
}

func normalizeSQL(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(s, "( ", "(")
	s = strings.ReplaceAll(s, " )", ")")
	return s
}

func TestPhysicalFilters(t *testing.T) {
	tests := []struct {
		name        string
		intent      domain.SearchIntent
		args        []any
		wantClauses []string
		wantArgs    []any
	}{
		{
			name: "empty intent with nil args",
		},
		{
			name:     "empty intent preserves existing args",
			args:     []any{"%steel%", "%metal%"},
			wantArgs: []any{"%steel%", "%metal%"},
		},
		{
			name: "yield strength numbered after existing arg",
			intent: domain.SearchIntent{
				MinYieldStrength: floatPtr(350),
			},
			args:        []any{"%steel%"},
			wantClauses: []string{"(specific_properties->>'yield_strength')::float >= $2"},
			wantArgs:    []any{"%steel%", 350.0},
		},
		{
			name: "density numbered after two existing args",
			intent: domain.SearchIntent{
				MaxDensity: floatPtr(4.5),
			},
			args:        []any{"%ti%", "%aero%"},
			wantClauses: []string{"(specific_properties->>'density')::float <= $3"},
			wantArgs:    []any{"%ti%", "%aero%", 4.5},
		},
		{
			name: "operating temperature preserves glass transition or melting fallback",
			intent: domain.SearchIntent{
				MinOperatingTemperature: floatPtr(600),
			},
			args:        []any{"a", "b", "c"},
			wantClauses: []string{tempClause(4, 5)},
			wantArgs:    []any{"a", "b", "c", 600.0, 700.0},
		},
		{
			name: "combined filters with no existing args",
			intent: domain.SearchIntent{
				MinYieldStrength:        floatPtr(500),
				MaxDensity:              floatPtr(8),
				MinOperatingTemperature: floatPtr(300),
			},
			wantClauses: []string{
				"(specific_properties->>'yield_strength')::float >= $1",
				"(specific_properties->>'density')::float <= $2",
				tempClause(3, 4),
			},
			wantArgs: []any{500.0, 8.0, 300.0, 400.0},
		},
		{
			name: "combined filters preserve prefix and order",
			intent: domain.SearchIntent{
				MinYieldStrength:        floatPtr(250.5),
				MaxDensity:              floatPtr(2.8),
				MinOperatingTemperature: floatPtr(150.25),
			},
			args: []any{"%alloy%", "%aerospace%"},
			wantClauses: []string{
				"(specific_properties->>'yield_strength')::float >= $3",
				"(specific_properties->>'density')::float <= $4",
				tempClause(5, 6),
			},
			wantArgs: []any{"%alloy%", "%aerospace%", 250.5, 2.8, 150.25, 250.25},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotClauses, gotArgs := physicalFilters(tc.intent, tc.args)

			if len(gotClauses) != len(tc.wantClauses) {
				t.Fatalf("got %d clauses %v, want %d clauses %v", len(gotClauses), gotClauses, len(tc.wantClauses), tc.wantClauses)
			}
			for i := range tc.wantClauses {
				if got, want := normalizeSQL(gotClauses[i]), normalizeSQL(tc.wantClauses[i]); got != want {
					t.Errorf("clause[%d] = %q, want %q", i, got, want)
				}
			}

			if len(tc.wantArgs) == 0 {
				if len(gotArgs) != 0 {
					t.Fatalf("got args %v, want empty", gotArgs)
				}
				return
			}
			if !reflect.DeepEqual(gotArgs, tc.wantArgs) {
				t.Fatalf("got args %#v, want %#v", gotArgs, tc.wantArgs)
			}
		})
	}
}
