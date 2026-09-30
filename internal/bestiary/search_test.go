package bestiary_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

func names(ms []bestiary.Monster) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Name)
	}
	return out
}

func TestSearch(t *testing.T) {
	b := fixture(t)

	tests := []struct {
		name  string
		query bestiary.Query
		want  []string
	}{
		{
			name:  "zero query returns everything by number",
			query: bestiary.Query{},
			want:  []string{"Slime", "Dracky", "Healslime", "King Slime", "Ouroboros", "Mystery"},
		},
		{
			name:  "exact then prefix then word prefix then substring",
			query: bestiary.Query{Text: "SLIME"},
			want:  []string{"Slime", "King Slime", "Healslime"},
		},
		{
			name:  "rank filter is case-insensitive",
			query: bestiary.Query{Rank: "g"},
			want:  []string{"Slime", "Dracky"},
		},
		{
			name:  "family filter",
			query: bestiary.Query{Family: "Slime Family", Text: "heal"},
			want:  []string{"Healslime"},
		},
		{
			name:  "limit",
			query: bestiary.Query{Text: "slime", Limit: 2},
			want:  []string{"Slime", "King Slime"},
		},
		{
			name:  "no match",
			query: bestiary.Query{Text: "metal"},
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, names(b.Search(tt.query)))
		})
	}
}
