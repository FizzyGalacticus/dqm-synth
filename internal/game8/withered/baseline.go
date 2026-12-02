package withered

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// baselineJSON is the full Withered World roster, derived once from
// gamewith.ai's monster list (which, unlike game8, already covers every
// monster, rank and recipe). It is the baseline the live game8 data is
// merged onto, so a monster game8 hasn't published yet is never missing. It
// is a checked-in data file, regenerated out of band from the source in
// README when the roster changes.
//
//go:embed baseline/withered-world.json
var baselineJSON []byte

// baselineMonsterURL links a baseline monster to its gamewith.ai page.
const baselineMonsterURL = "https://gamewith.ai/dragon-quest-monsters-the-withered-world/en/monsters/"

// Baseline is the decoded roster embedded in the binary.
type Baseline struct {
	// Source and SourceURL credit where the data came from.
	Source    string `json:"source"`
	SourceURL string `json:"sourceUrl"`
	// ImageBase is GameWith's CDN path monster icons hang off, keyed by id
	// (ImageBase + id + ".webp"). It carries a deploy-version segment, so it
	// is refreshed whenever the roster is regenerated.
	ImageBase string            `json:"imageBase"`
	Families  []string          `json:"families"`
	Monsters  []BaselineMonster `json:"monsters"`
}

// BaselineMonster is one monster in the baseline roster.
type BaselineMonster struct {
	ID      int              `json:"id"`
	Name    string           `json:"name"`
	Slug    string           `json:"slug"`
	Family  string           `json:"family"`
	Rank    string           `json:"rank"`
	Order   int              `json:"order"`
	Recipes []BaselineRecipe `json:"recipes,omitempty"`
	Scout   []string         `json:"scout,omitempty"`
}

// BaselineRecipe is one synthesis recipe: kind is "family", "special" or
// "quadruple".
type BaselineRecipe struct {
	Kind    string           `json:"kind"`
	Parents []BaselineParent `json:"parents"`
}

// BaselineParent is one recipe parent: a specific monster (Name) or a family
// slot (Family, optionally limited to one Rank).
type BaselineParent struct {
	Name   string `json:"name,omitempty"`
	Family string `json:"family,omitempty"`
	Rank   string `json:"rank,omitempty"`
}

// DecodeBaseline parses the embedded roster.
func DecodeBaseline(raw []byte) (*Baseline, error) {
	var b Baseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("withered: decode baseline: %w", err)
	}
	if len(b.Monsters) == 0 {
		return nil, fmt.Errorf("withered: decode baseline: no monsters")
	}
	return &b, nil
}

// baselineMonsters converts the baseline into bestiary monsters and families.
// Recipe parents carry names only; Merge resolves their numbers.
func (b *Baseline) toBestiary() ([]bestiary.Monster, []bestiary.Family) {
	families := make([]bestiary.Family, 0, len(b.Families))
	for _, name := range b.Families {
		families = append(families, bestiary.Family{Name: name})
	}

	monsters := make([]bestiary.Monster, 0, len(b.Monsters))
	for _, m := range b.Monsters {
		mon := bestiary.Monster{
			Number:    m.ID,
			Order:     m.Order,
			Name:      strings.TrimSpace(m.Name),
			Rank:      strings.TrimSpace(m.Rank),
			Family:    strings.TrimSpace(m.Family),
			Recipes:   baselineRecipes(m.Recipes),
			Scoutable: len(m.Scout) > 0,
		}
		if m.Slug != "" {
			mon.URL = baselineMonsterURL + m.Slug
		}
		if b.ImageBase != "" {
			mon.ImageURL = fmt.Sprintf("%s%d.webp", b.ImageBase, m.ID)
		}
		if len(m.Scout) > 0 {
			mon.Habitat = bestiary.Habitat{Field: strings.Join(m.Scout, ", ")}
		} else if len(mon.Recipes) == 0 {
			// No recipe and no scouting spot in the complete roster means
			// the monster is obtained some other way (story, prize); don't
			// flag it unconfirmed the way a missing game8 page would be.
			mon.Unconfirmed = nil
		}
		monsters = append(monsters, mon)
	}
	return monsters, families
}

func baselineRecipes(recipes []BaselineRecipe) []bestiary.Recipe {
	if len(recipes) == 0 {
		return nil
	}
	out := make([]bestiary.Recipe, 0, len(recipes))
	for _, r := range recipes {
		parents := make([]bestiary.Ingredient, 0, len(r.Parents))
		for _, p := range r.Parents {
			if p.Family != "" {
				parents = append(parents, bestiary.Ingredient{
					Kind: bestiary.IngredientFamily,
					Name: strings.TrimSpace(p.Family),
					Rank: strings.TrimSpace(p.Rank),
				})
				continue
			}
			parents = append(parents, bestiary.Ingredient{
				Kind: bestiary.IngredientMonster,
				Name: strings.TrimSpace(p.Name),
			})
		}
		out = append(out, bestiary.Recipe{Kind: baselineKind(r.Kind), Parents: parents})
	}
	return out
}

func baselineKind(kind string) bestiary.RecipeKind {
	switch kind {
	case "quadruple":
		return bestiary.RecipeQuadruple
	case "special":
		return bestiary.RecipeSpecial
	default:
		return bestiary.RecipeFamily
	}
}

// baseline decodes the embedded roster into bestiary monsters and families.
func baseline() ([]bestiary.Monster, []bestiary.Family, error) {
	b, err := DecodeBaseline(baselineJSON)
	if err != nil {
		return nil, nil, err
	}
	monsters, families := b.toBestiary()
	return monsters, families, nil
}

// BaselineBestiary builds a bestiary from the embedded roster alone, with
// recipe parents resolved. It underlies the merged snapshot and is useful on
// its own in tests.
func BaselineBestiary() (*bestiary.Bestiary, error) {
	monsters, families, err := baseline()
	if err != nil {
		return nil, err
	}
	resolveParents(monsters)
	b, err := bestiary.New(monsters, families)
	if err != nil {
		return nil, fmt.Errorf("withered: baseline: %w", err)
	}
	return b, nil
}
