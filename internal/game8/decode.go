// Package game8 adapts the monster data published by game8.co's Dragon Quest
// Monsters: The Dark Prince synthesis tools into a bestiary, and holds the
// HTTP plumbing shared with the other games' adapters (see package withered).
//
// game8 publishes the data as "tool structural mappings" in a few slightly
// different shapes. Parents may be referenced by name (including families
// such as "Slime Family") or by monster number, and the reverse-search tool
// additionally records each monster's family. Decode accepts all of them.
package game8

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// yes is the marker game8 uses for boolean columns.
const yes = "◯"

const familySuffix = " Family"

// Document is a decoded game8 tool structural mapping.
type Document struct {
	MonsterArraySchema struct {
		Monsters []rawMonster `json:"monsters"`
	} `json:"monsterArraySchema"`
	MonsterTypeArraySchema struct {
		MonsterTypes []rawFamily `json:"monsterTypes"`
	} `json:"monsterTypeArraySchema"`
}

type rawFamily struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	ImageURL string `json:"imageUrl"`
}

type rawMonster struct {
	MonsterID string    `json:"monsterId"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	ImageURL  string    `json:"imageUrl"`
	Icon      string    `json:"icon"`
	Rank      string    `json:"rank"`
	Type      string    `json:"type"`
	Field     string    `json:"field"`
	Season    string    `json:"season"`
	Weather   string    `json:"weather"`
	IsScout   string    `json:"isScout"`
	EggType   string    `json:"eggType"`
	Synthesis rawRecipe `json:"synthesis"`
	Special   rawRecipe `json:"specialSynthesis"`
	Quadruple rawRecipe `json:"quadrupleSynthesis"`
}

type rawRecipe struct {
	Parent1 rawRef `json:"parentMonster1"`
	Parent2 rawRef `json:"parentMonster2"`
	Parent3 rawRef `json:"parentMonster3"`
	Parent4 rawRef `json:"parentMonster4"`
	// Conditions is used by the reverse-search mapping to hold the second
	// family of a family synthesis.
	Conditions string `json:"conditions"`
}

func (r rawRecipe) refs() []rawRef {
	return []rawRef{r.Parent1, r.Parent2, r.Parent3, r.Parent4}
}

// rawRef references a parent either by name or by monster number ("id").
type rawRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (r rawRef) empty() bool {
	return strings.TrimSpace(r.ID) == "" && strings.TrimSpace(r.Name) == ""
}

// Decode parses a game8 tool structural mapping.
func Decode(data []byte) (*Document, error) {
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("game8: decode: %w", err)
	}
	if len(doc.MonsterArraySchema.Monsters) == 0 {
		return nil, fmt.Errorf("game8: decode: no monsters in document")
	}
	return &doc, nil
}

// Build converts the recipe document into a bestiary. Each extra document
// only contributes monster families (matched by monster number, then name)
// and family metadata; its recipes are ignored.
func Build(recipes *Document, extras ...*Document) (*bestiary.Bestiary, error) {
	c := newConverter(recipes, extras)
	monsters := make([]bestiary.Monster, 0, len(recipes.MonsterArraySchema.Monsters))
	for _, rm := range recipes.MonsterArraySchema.Monsters {
		m, err := c.monster(rm)
		if err != nil {
			return nil, err
		}
		monsters = append(monsters, m)
	}

	b, err := bestiary.New(monsters, c.families)
	if err != nil {
		return nil, fmt.Errorf("game8: %w", err)
	}
	return b, nil
}

// converter holds the lookup tables needed to resolve parent references.
type converter struct {
	families     []bestiary.Family
	isFamily     map[string]bool
	nameByNumber map[string]string
	numberByName map[string]int
	typeByNumber map[string]string
	typeByName   map[string]string
}

func newConverter(recipes *Document, extras []*Document) *converter {
	c := &converter{
		isFamily:     map[string]bool{},
		nameByNumber: map[string]string{},
		numberByName: map[string]int{},
		typeByNumber: map[string]string{},
		typeByName:   map[string]string{},
	}

	for _, doc := range append([]*Document{recipes}, extras...) {
		for _, f := range doc.MonsterTypeArraySchema.MonsterTypes {
			c.addFamily(bestiary.Family{Name: strings.TrimSpace(f.Name), URL: f.URL, ImageURL: f.ImageURL})
		}
		for _, rm := range doc.MonsterArraySchema.Monsters {
			family := strings.TrimSpace(rm.Type)
			if family == "" {
				continue
			}
			c.addFamily(bestiary.Family{Name: family})
			c.typeByNumber[strings.TrimSpace(rm.MonsterID)] = family
			c.typeByName[strings.ToLower(strings.TrimSpace(rm.Name))] = family
		}
	}

	for _, rm := range recipes.MonsterArraySchema.Monsters {
		id := strings.TrimSpace(rm.MonsterID)
		name := strings.TrimSpace(rm.Name)
		c.nameByNumber[id] = name
		if n, err := strconv.Atoi(id); err == nil {
			c.numberByName[strings.ToLower(name)] = n
		}
	}
	return c
}

func (c *converter) addFamily(f bestiary.Family) {
	if f.Name == "" || c.isFamily[f.Name] {
		return
	}
	c.isFamily[f.Name] = true
	c.families = append(c.families, f)
}

func (c *converter) monster(rm rawMonster) (bestiary.Monster, error) {
	id := strings.TrimSpace(rm.MonsterID)
	number, err := strconv.Atoi(id)
	if err != nil || number <= 0 {
		return bestiary.Monster{}, fmt.Errorf("game8: monster %q has invalid monsterId %q", rm.Name, rm.MonsterID)
	}
	name := strings.TrimSpace(rm.Name)

	return bestiary.Monster{
		Number:     number,
		ListNumber: number,
		Name:       name,
		Rank:       strings.TrimSpace(rm.Rank),
		Family:     c.familyOf(id, name, rm.Type),
		URL:        rm.URL,
		ImageURL:   firstNonEmpty(rm.ImageURL, rm.Icon),
		EggType:    strings.TrimSpace(rm.EggType),
		Scoutable:  strings.TrimSpace(rm.IsScout) == yes,
		Habitat: bestiary.Habitat{
			Field:   englishList(rm.Field),
			Season:  englishList(rm.Season),
			Weather: englishList(rm.Weather),
		},
		Recipes: c.recipes(rm),
	}, nil
}

func (c *converter) familyOf(id, name, own string) string {
	if f := strings.TrimSpace(own); f != "" {
		return f
	}
	if f, ok := c.typeByNumber[id]; ok {
		return f
	}
	return c.typeByName[strings.ToLower(name)]
}

func (c *converter) recipes(rm rawMonster) []bestiary.Recipe {
	var out []bestiary.Recipe
	for _, r := range []struct {
		kind bestiary.RecipeKind
		raw  rawRecipe
	}{
		{bestiary.RecipeFamily, rm.Synthesis},
		{bestiary.RecipeSpecial, rm.Special},
		{bestiary.RecipeQuadruple, rm.Quadruple},
	} {
		if parents := c.parents(r.raw); len(parents) > 0 {
			out = append(out, bestiary.Recipe{Kind: r.kind, Parents: parents})
		}
	}
	return out
}

func (c *converter) parents(r rawRecipe) []bestiary.Ingredient {
	refs := r.refs()
	// The reverse-search mapping stores the second family of a family
	// synthesis in "conditions" instead of parentMonster2.
	if cond := strings.TrimSpace(r.Conditions); cond != "" && refs[1].empty() {
		refs[1] = rawRef{Name: cond}
	}

	var out []bestiary.Ingredient
	for _, ref := range refs {
		if ref.empty() {
			continue
		}
		out = append(out, c.ingredient(ref))
	}
	return out
}

func (c *converter) ingredient(ref rawRef) bestiary.Ingredient {
	if id := strings.TrimSpace(ref.ID); id != "" {
		n, err := strconv.Atoi(id)
		name, known := c.nameByNumber[id]
		if err != nil || !known {
			return bestiary.Ingredient{Kind: bestiary.IngredientMonster, Name: "#" + id}
		}
		return bestiary.Ingredient{Kind: bestiary.IngredientMonster, Name: name, Number: n}
	}

	name := strings.TrimSpace(ref.Name)
	if c.isFamily[name] || strings.HasSuffix(name, familySuffix) {
		return bestiary.Ingredient{Kind: bestiary.IngredientFamily, Name: name}
	}
	return bestiary.Ingredient{
		Kind:   bestiary.IngredientMonster,
		Name:   name,
		Number: c.numberByName[strings.ToLower(name)],
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
