package withered

import (
	"fmt"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// Merge combines the baseline roster with live data, never dropping a
// baseline monster just because the live source is missing it. The baseline
// is authoritative for a monster's identity, family, rank and recipes (it is
// the complete roster); the live source fills gaps the baseline leaves and
// contributes any monster the baseline doesn't have yet.
//
// Recipe parents are matched between the two sources by name, so a parent's
// number always refers to the merged roster regardless of which source the
// recipe came from.
func Merge(base, live *bestiary.Bestiary) (*bestiary.Bestiary, error) {
	monsters := make([]bestiary.Monster, 0, base.Len())
	index := make(map[string]int, base.Len())
	for _, m := range base.Monsters() {
		index[normalize(m.Name)] = len(monsters)
		monsters = append(monsters, cloneMonster(m))
	}

	// liveOrder places live-only monsters after every baseline monster,
	// keeping a stable, readable order.
	liveOrder := len(monsters) + 1
	for _, lm := range live.Monsters() {
		if i, ok := index[normalize(lm.Name)]; ok {
			fillGaps(&monsters[i], lm)
			continue
		}
		add := cloneMonster(lm)
		if add.Order == 0 {
			add.Order = liveOrder
		}
		liveOrder++
		index[normalize(add.Name)] = len(monsters)
		monsters = append(monsters, add)
	}

	resolveParents(monsters)

	merged, err := bestiary.New(monsters, mergeFamilies(base, live))
	if err != nil {
		return nil, fmt.Errorf("withered: merge: %w", err)
	}
	return merged, nil
}

// fillGaps enriches a baseline monster with live data where the baseline has
// none, leaving the baseline's identity, family, rank and recipes in place.
func fillGaps(base *bestiary.Monster, live bestiary.Monster) {
	if len(base.Recipes) == 0 && len(live.Recipes) > 0 {
		base.Recipes = cloneRecipes(live.Recipes)
	}
	if base.Habitat == (bestiary.Habitat{}) {
		base.Habitat = live.Habitat
	} else if base.Habitat.TimeOfDay == "" && live.Habitat.TimeOfDay != "" {
		base.Habitat.TimeOfDay = live.Habitat.TimeOfDay
	}
	base.Scoutable = base.Scoutable || live.Scoutable
	if base.EggType == "" {
		base.EggType = live.EggType
	}
	// Prefer game8's own icon where it has one; the baseline's GameWith icon
	// is the fallback for the monsters game8 hasn't published yet.
	if live.ImageURL != "" {
		base.ImageURL = live.ImageURL
	}
	// A baseline monster with recipes or a scouting spot is fully known;
	// only carry a live "unconfirmed" flag when the baseline still has
	// neither.
	if len(base.Recipes) == 0 && !base.Scoutable {
		base.Unconfirmed = live.Unconfirmed
	} else {
		base.Unconfirmed = nil
	}
}

// resolveParents sets each recipe parent's number from the final roster, by
// name, so numbers are consistent no matter which source a recipe came from.
func resolveParents(monsters []bestiary.Monster) {
	byName := make(map[string]int, len(monsters))
	for _, m := range monsters {
		byName[normalize(m.Name)] = m.Number
	}
	for i := range monsters {
		for ri := range monsters[i].Recipes {
			parents := monsters[i].Recipes[ri].Parents
			for pi := range parents {
				if parents[pi].Kind != bestiary.IngredientMonster {
					parents[pi].Number = 0
					continue
				}
				parents[pi].Number = byName[normalize(parents[pi].Name)]
			}
		}
	}
}

func mergeFamilies(base, live *bestiary.Bestiary) []bestiary.Family {
	out := make([]bestiary.Family, 0, len(base.Families()))
	seen := make(map[string]int, len(base.Families()))
	for _, f := range base.Families() {
		seen[f.Name] = len(out)
		out = append(out, f)
	}
	for _, f := range live.Families() {
		if i, ok := seen[f.Name]; ok {
			// Keep the live icon/url when the baseline lacks one.
			if out[i].ImageURL == "" {
				out[i].ImageURL = f.ImageURL
			}
			if out[i].URL == "" {
				out[i].URL = f.URL
			}
			continue
		}
		seen[f.Name] = len(out)
		out = append(out, f)
	}
	return out
}

func cloneMonster(m bestiary.Monster) bestiary.Monster {
	m.Recipes = cloneRecipes(m.Recipes)
	m.Unconfirmed = append([]string(nil), m.Unconfirmed...)
	return m
}

func cloneRecipes(recipes []bestiary.Recipe) []bestiary.Recipe {
	if len(recipes) == 0 {
		return nil
	}
	out := make([]bestiary.Recipe, len(recipes))
	for i, r := range recipes {
		out[i] = bestiary.Recipe{Kind: r.Kind, Parents: append([]bestiary.Ingredient(nil), r.Parents...)}
	}
	return out
}
