// Package bestiary models a Dragon Quest Monsters game's monster list and the
// synthesis recipes that produce each monster. It knows nothing about which
// game the data belongs to.
//
// A Bestiary is immutable once built, so it is safe for concurrent use.
package bestiary

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// RecipeKind identifies the synthesis method a recipe uses.
type RecipeKind string

const (
	// RecipeFamily is the standard two-parent synthesis, typically keyed on
	// the parents' families rather than specific monsters.
	RecipeFamily RecipeKind = "family"
	// RecipeSpecial is a two-parent synthesis requiring specific monsters.
	RecipeSpecial RecipeKind = "special"
	// RecipeQuadruple is a four-parent synthesis.
	RecipeQuadruple RecipeKind = "quadruple"
)

// IngredientKind identifies what an Ingredient refers to.
type IngredientKind string

const (
	// IngredientMonster refers to one specific monster.
	IngredientMonster IngredientKind = "monster"
	// IngredientFamily refers to any monster of a family, optionally limited
	// to one rank (e.g. "any F-rank Undead").
	IngredientFamily IngredientKind = "family"
)

// Facts that a data source has not confirmed yet, listed in
// Monster.Unconfirmed.
const (
	// UnconfirmedRecipes means the monster may have recipes nobody has
	// published yet, so an empty Recipes list is not proof it can't be
	// synthesized.
	UnconfirmedRecipes = "recipes"
	// UnconfirmedScouting means it is not yet known where, or whether, the
	// monster can be scouted.
	UnconfirmedScouting = "scouting"
)

// ErrEmpty is returned by New when no monsters are supplied.
var ErrEmpty = errors.New("bestiary: no monsters")

// Habitat describes where a monster can be scouted.
type Habitat struct {
	Field   string `json:"field,omitempty"`
	Season  string `json:"season,omitempty"`
	Weather string `json:"weather,omitempty"`
	// TimeOfDay lists when the monster appears, such as "Day, Night".
	TimeOfDay string `json:"timeOfDay,omitempty"`
}

// Ingredient is one parent in a synthesis recipe.
type Ingredient struct {
	Kind IngredientKind `json:"kind"`
	// Name is the monster's name, or the family's name for family
	// ingredients.
	Name string `json:"name"`
	// Rank limits a family ingredient to monsters of one rank; empty means
	// any rank.
	Rank string `json:"rank,omitempty"`
	// Number is the monster's list number; zero for families and for
	// monsters that could not be resolved.
	Number int `json:"number,omitempty"`
}

// Recipe is one way of synthesizing a monster.
type Recipe struct {
	Kind    RecipeKind   `json:"kind"`
	Parents []Ingredient `json:"parents"`
}

// Monster is a single entry in the bestiary.
type Monster struct {
	// Number identifies the monster within its game. It is the in-game
	// list number when the source has one, or another stable id otherwise.
	Number int `json:"number"`
	// ListNumber is the monster's number in the in-game list, when known.
	ListNumber int `json:"listNumber,omitempty"`
	// Order positions the monster in listings; monsters are ordered by
	// Order, then Number, so a zero Order everywhere orders by Number.
	Order     int      `json:"-"`
	Name      string   `json:"name"`
	Rank      string   `json:"rank"`
	Family    string   `json:"family,omitempty"`
	URL       string   `json:"url,omitempty"`
	ImageURL  string   `json:"imageUrl,omitempty"`
	EggType   string   `json:"eggType,omitempty"`
	Scoutable bool     `json:"scoutable"`
	Habitat   Habitat  `json:"habitat"`
	Recipes   []Recipe `json:"recipes,omitempty"`
	// Unconfirmed lists facts the source has not confirmed yet; see
	// UnconfirmedRecipes and UnconfirmedScouting.
	Unconfirmed []string `json:"unconfirmed,omitempty"`
}

// Family is a monster family, such as "Slime Family".
type Family struct {
	Name     string `json:"name"`
	URL      string `json:"url,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
}

// Usage records that a monster is a parent in another monster's recipe.
type Usage struct {
	// Child is the number of the monster the recipe produces.
	Child int `json:"child"`
	// Recipe is the index into the child's Recipes.
	Recipe int `json:"recipe"`
}

// Bestiary is an indexed, read-only collection of monsters and families.
type Bestiary struct {
	monsters []Monster // sorted by Order, then Number
	byNumber map[int]int
	byName   map[string]int
	families []Family
	byFamily map[string]Family
	members  map[string][]int
	usedIn   map[int][]Usage
	best     map[int]int // cheapest recipe per monster; see Lineage
	leaves   map[int]int
}

// New indexes the given monsters and families. Monster numbers and names
// must be unique.
func New(monsters []Monster, families []Family) (*Bestiary, error) {
	if len(monsters) == 0 {
		return nil, ErrEmpty
	}

	b := &Bestiary{
		monsters: slices.Clone(monsters),
		byNumber: make(map[int]int, len(monsters)),
		byName:   make(map[string]int, len(monsters)),
		byFamily: make(map[string]Family, len(families)),
		members:  make(map[string][]int),
		usedIn:   make(map[int][]Usage),
	}
	slices.SortFunc(b.monsters, func(a, c Monster) int {
		return cmp.Or(cmp.Compare(a.Order, c.Order), cmp.Compare(a.Number, c.Number))
	})

	for i, m := range b.monsters {
		if _, dup := b.byNumber[m.Number]; dup {
			return nil, fmt.Errorf("bestiary: duplicate monster number %d", m.Number)
		}
		key := normalize(m.Name)
		if _, dup := b.byName[key]; dup {
			return nil, fmt.Errorf("bestiary: duplicate monster name %q", m.Name)
		}
		b.byNumber[m.Number] = i
		b.byName[key] = i
	}

	for _, f := range families {
		b.addFamily(f)
	}

	for _, m := range b.monsters {
		if m.Family != "" {
			b.addFamily(Family{Name: m.Family})
			b.members[m.Family] = append(b.members[m.Family], m.Number)
		}
		b.indexUsage(m)
	}
	b.best, b.leaves = b.planCosts()

	return b, nil
}

func (b *Bestiary) addFamily(f Family) {
	if _, ok := b.byFamily[f.Name]; ok {
		return
	}
	b.byFamily[f.Name] = f
	b.families = append(b.families, f)
}

func (b *Bestiary) indexUsage(m Monster) {
	for ri, r := range m.Recipes {
		seen := make(map[int]bool, len(r.Parents))
		for _, p := range r.Parents {
			if p.Kind != IngredientMonster || p.Number == 0 || seen[p.Number] {
				continue
			}
			seen[p.Number] = true
			b.usedIn[p.Number] = append(b.usedIn[p.Number], Usage{Child: m.Number, Recipe: ri})
		}
	}
}

// Len reports the number of monsters.
func (b *Bestiary) Len() int {
	return len(b.monsters)
}

// Monsters returns all monsters in listing order. The returned slice must
// not be modified.
func (b *Bestiary) Monsters() []Monster {
	return b.monsters
}

// Families returns all known families in the order they were first seen.
func (b *Bestiary) Families() []Family {
	return b.families
}

// Monster looks up a monster by number.
func (b *Bestiary) Monster(number int) (Monster, bool) {
	i, ok := b.byNumber[number]
	if !ok {
		return Monster{}, false
	}
	return b.monsters[i], true
}

// MonsterByName looks up a monster by name, ignoring case and surrounding
// whitespace.
func (b *Bestiary) MonsterByName(name string) (Monster, bool) {
	i, ok := b.byName[normalize(name)]
	if !ok {
		return Monster{}, false
	}
	return b.monsters[i], true
}

// Family looks up a family by exact name.
func (b *Bestiary) Family(name string) (Family, bool) {
	f, ok := b.byFamily[name]
	return f, ok
}

// IsFamily reports whether name is a known family.
func (b *Bestiary) IsFamily(name string) bool {
	_, ok := b.byFamily[name]
	return ok
}

// Members returns the monsters belonging to a family, in listing order.
func (b *Bestiary) Members(family string) []Monster {
	numbers := b.members[family]
	out := make([]Monster, 0, len(numbers))
	for _, n := range numbers {
		out = append(out, b.monsters[b.byNumber[n]])
	}
	return out
}

// UsedIn returns the recipes in which the monster is a parent.
func (b *Bestiary) UsedIn(number int) []Usage {
	return b.usedIn[number]
}

func normalize(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
