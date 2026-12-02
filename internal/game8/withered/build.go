package withered

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

const familySuffix = " Family"

// rankFamilyRE matches parents such as "F-rank Undead".
var rankFamilyRE = regexp.MustCompile(`^([A-Za-z])-[Rr]ank (.+)$`)

// Build converts the list and pages into a bestiary. Monsters are numbered
// by their game8 article id, since the list has no in-game numbers yet, and
// kept in the list's order. Monsters without a game8 page are skipped.
func Build(d *Data) (*bestiary.Bestiary, error) {
	items := d.List.Items()
	c := converter{numberByName: make(map[string]int, len(items))}
	for _, it := range items {
		if n, err := strconv.Atoi(archiveID(it.URL)); err == nil {
			c.numberByName[normalize(it.Name)] = n
		}
	}

	monsters := make([]bestiary.Monster, 0, len(items))
	for i, it := range items {
		id := archiveID(it.URL)
		number, err := strconv.Atoi(id)
		if err != nil || number <= 0 {
			continue
		}
		page := d.Pages[id]
		monsters = append(monsters, c.monster(it, page, number, i+1))
	}

	b, err := bestiary.New(monsters, families(&d.List))
	if err != nil {
		return nil, fmt.Errorf("withered: %w", err)
	}
	return b, nil
}

type converter struct {
	numberByName map[string]int
}

func (c converter) monster(it Item, page Page, number, order int) bestiary.Monster {
	m := bestiary.Monster{
		Number:   number,
		Order:    order,
		Name:     strings.TrimSpace(it.Name),
		Rank:     strings.TrimSpace(it.Rank),
		Family:   strings.TrimSpace(it.Family),
		URL:      strings.TrimSpace(it.URL),
		ImageURL: strings.TrimSpace(it.ImageURL),
		EggType:  strings.TrimSpace(it.EggType),
	}
	if n, err := strconv.Atoi(strings.TrimSpace(it.SortNumber)); err == nil && n > 0 {
		m.ListNumber = n
	}

	for _, parents := range page.Recipes {
		m.Recipes = append(m.Recipes, c.recipe(parents))
	}
	if len(m.Recipes) == 0 && !page.NoSynthesis {
		m.Unconfirmed = append(m.Unconfirmed, bestiary.UnconfirmedRecipes)
	}

	m.Habitat = habitat(page.Scout, it.ScoutLocation)
	m.Scoutable = m.Habitat.Field != ""
	if !m.Scoutable && page.ScoutPending {
		m.Unconfirmed = append(m.Unconfirmed, bestiary.UnconfirmedScouting)
	}
	return m
}

// recipe classifies a recipe as special when it names only specific
// monsters, and as a family synthesis otherwise.
func (c converter) recipe(names []string) bestiary.Recipe {
	r := bestiary.Recipe{Kind: bestiary.RecipeSpecial}
	for _, name := range names {
		p := c.ingredient(name)
		if p.Kind == bestiary.IngredientFamily {
			r.Kind = bestiary.RecipeFamily
		}
		r.Parents = append(r.Parents, p)
	}
	return r
}

func (c converter) ingredient(name string) bestiary.Ingredient {
	name = strings.TrimSpace(name)
	if family, ok := strings.CutSuffix(name, familySuffix); ok {
		return bestiary.Ingredient{Kind: bestiary.IngredientFamily, Name: strings.TrimSpace(family)}
	}
	if m := rankFamilyRE.FindStringSubmatch(name); m != nil {
		return bestiary.Ingredient{
			Kind: bestiary.IngredientFamily,
			Name: strings.TrimSpace(m[2]),
			Rank: strings.ToUpper(m[1]),
		}
	}
	return bestiary.Ingredient{Kind: bestiary.IngredientMonster, Name: name, Number: c.numberByName[normalize(name)]}
}

// habitat describes the scouting spots. When every spot has the same times
// they go in TimeOfDay; otherwise each location carries its own.
func habitat(spots []Spot, fallback string) bestiary.Habitat {
	if len(spots) == 0 {
		return bestiary.Habitat{Field: strings.TrimSpace(fallback)}
	}
	same := true
	for _, s := range spots[1:] {
		if !slices.Equal(s.Times, spots[0].Times) {
			same = false
		}
	}

	locations := make([]string, 0, len(spots))
	for _, s := range spots {
		loc := s.Location
		if !same && len(s.Times) > 0 {
			loc += " (" + strings.Join(s.Times, ", ") + ")"
		}
		locations = append(locations, loc)
	}
	h := bestiary.Habitat{Field: strings.Join(locations, ", ")}
	if same {
		h.TimeOfDay = strings.Join(spots[0].Times, ", ")
	}
	return h
}

// families lists the families offered by the list's family filter, with
// their icons.
func families(l *List) []bestiary.Family {
	var out []bestiary.Family
	for _, f := range l.Filters {
		if f.ID != "family" {
			continue
		}
		for _, o := range f.Options {
			name := strings.TrimSpace(o.Value)
			if name == "" {
				continue
			}
			out = append(out, bestiary.Family{Name: name, ImageURL: l.IconMapping[o.IconMappingKey]})
		}
	}
	return out
}

func normalize(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
