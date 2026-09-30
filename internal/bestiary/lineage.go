package bestiary

import (
	"math"
	"slices"
)

// LineageEntry is one monster in a synthesis plan, with the recipe that
// needs the fewest base monsters.
type LineageEntry struct {
	// Monster includes its recipes.
	Monster Monster `json:"monster"`
	// Best is the index of the cheapest recipe, or -1 when the monster can
	// only be obtained directly (it has no recipes, or every recipe needs
	// itself).
	Best int `json:"best"`
	// Leaves is how many base monsters or family slots Best needs when every
	// parent is also made with its own best recipe; 1 when Best is -1.
	Leaves int `json:"leaves"`
}

// unreachable marks a monster none of whose recipes avoid cycles.
const unreachable = math.MaxInt

// planCosts finds each monster's cheapest recipe, measured in base monsters
// and family slots. Costs are relaxed until they settle, which copes with
// recipes that loop back on themselves. A monster whose every recipe loops
// back is treated as a base monster, since it must be obtained another way.
func (b *Bestiary) planCosts() (best, leaves map[int]int) {
	synth := make(map[int]int, len(b.monsters))
	best = make(map[int]int, len(b.monsters))
	base := make(map[int]bool)
	for _, m := range b.monsters {
		synth[m.Number] = unreachable
		best[m.Number] = -1
		if len(m.Recipes) == 0 {
			base[m.Number] = true
		}
	}

	ingredientCost := func(p Ingredient) int {
		if p.Kind != IngredientMonster || p.Number == 0 || base[p.Number] {
			return 1
		}
		return synth[p.Number]
	}

	relax := func() {
		for changed := true; changed; {
			changed = false
			for _, m := range b.monsters {
				if base[m.Number] {
					continue
				}
				for ri, r := range m.Recipes {
					total := 0
					for _, p := range r.Parents {
						c := ingredientCost(p)
						if c == unreachable {
							total = unreachable
							break
						}
						total += c
					}
					if total < synth[m.Number] {
						synth[m.Number] = total
						best[m.Number] = ri
						changed = true
					}
				}
			}
		}
	}

	// Anything still unreachable after relaxing depends on a loop. Monsters
	// on a loop become base monsters, then the rest are relaxed again.
	for {
		relax()
		stuck := map[int]bool{}
		for _, m := range b.monsters {
			if synth[m.Number] == unreachable && !base[m.Number] {
				stuck[m.Number] = true
			}
		}
		looped := false
		for n := range stuck {
			if b.loopsWithin(n, stuck) {
				base[n] = true
				looped = true
			}
		}
		if !looped {
			break
		}
	}

	leaves = make(map[int]int, len(synth))
	for n, c := range synth {
		if c == unreachable {
			c = 1
		}
		leaves[n] = c
	}
	return best, leaves
}

// loopsWithin reports whether monster n can reach itself through recipes
// whose parents are all in set.
func (b *Bestiary) loopsWithin(n int, set map[int]bool) bool {
	seen := map[int]bool{}
	stack := []int{n}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, r := range b.monsters[b.byNumber[cur]].Recipes {
			for _, p := range r.Parents {
				if p.Number == n {
					return true
				}
				if set[p.Number] && !seen[p.Number] {
					seen[p.Number] = true
					stack = append(stack, p.Number)
				}
			}
		}
	}
	return false
}

// Lineage returns the target and every monster reachable through any of
// its recipes, target first and the rest ordered by number, so a client can
// plan the synthesis and switch recipes without further requests.
func (b *Bestiary) Lineage(number int) ([]LineageEntry, bool) {
	if _, ok := b.byNumber[number]; !ok {
		return nil, false
	}

	seen := map[int]bool{number: true}
	queue := []int{number}
	for len(queue) > 0 {
		m := b.monsters[b.byNumber[queue[0]]]
		queue = queue[1:]
		for _, r := range m.Recipes {
			for _, p := range r.Parents {
				if _, known := b.byNumber[p.Number]; p.Kind != IngredientMonster || !known || seen[p.Number] {
					continue
				}
				seen[p.Number] = true
				queue = append(queue, p.Number)
			}
		}
	}

	numbers := make([]int, 0, len(seen))
	for n := range seen {
		if n != number {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	numbers = append([]int{number}, numbers...)

	out := make([]LineageEntry, 0, len(numbers))
	for _, n := range numbers {
		out = append(out, LineageEntry{
			Monster: b.monsters[b.byNumber[n]],
			Best:    b.best[n],
			Leaves:  b.leaves[n],
		})
	}
	return out, true
}
