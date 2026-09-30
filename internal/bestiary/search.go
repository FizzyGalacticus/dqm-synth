package bestiary

import (
	"cmp"
	"slices"
	"strings"
)

// Query filters and ranks monsters. The zero value matches every monster.
type Query struct {
	// Text matches against the monster name, ignoring case.
	Text string
	// Rank, if set, restricts results to a single rank (e.g. "S").
	Rank string
	// Family, if set, restricts results to a single family.
	Family string
	// Limit caps the number of results; zero or less means no limit.
	Limit int
}

// match scores how well a monster matches the text; lower is better and
// -1 means no match.
func match(m Monster, text string) int {
	if text == "" {
		return 0
	}
	name := strings.ToLower(m.Name)
	switch {
	case name == text:
		return 0
	case strings.HasPrefix(name, text):
		return 1
	case wordPrefix(name, text):
		return 2
	case strings.Contains(name, text):
		return 3
	}
	return -1
}

func wordPrefix(name, text string) bool {
	for word := range strings.FieldsFuncSeq(name, func(r rune) bool { return r == ' ' || r == '-' }) {
		if strings.HasPrefix(word, text) {
			return true
		}
	}
	return false
}

// Search returns monsters matching q, best matches first and ties broken by
// monster number.
func (b *Bestiary) Search(q Query) []Monster {
	text := normalize(q.Text)
	type hit struct {
		score int
		m     Monster
	}
	var hits []hit
	for _, m := range b.monsters {
		if q.Rank != "" && !strings.EqualFold(m.Rank, q.Rank) {
			continue
		}
		if q.Family != "" && m.Family != q.Family {
			continue
		}
		score := match(m, text)
		if score < 0 {
			continue
		}
		hits = append(hits, hit{score: score, m: m})
	}

	slices.SortStableFunc(hits, func(a, c hit) int { return cmp.Compare(a.score, c.score) })
	if q.Limit > 0 && len(hits) > q.Limit {
		hits = hits[:q.Limit]
	}

	out := make([]Monster, len(hits))
	for i, h := range hits {
		out[i] = h.m
	}
	return out
}
