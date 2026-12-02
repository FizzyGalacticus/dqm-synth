package withered

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// baseMon is a small stand-in baseline: a complete roster where recipes and
// scouting are already known.
func baseMon(t *testing.T) *bestiary.Bestiary {
	t.Helper()
	b, err := bestiary.New([]bestiary.Monster{
		{Number: 1, Order: 1, Name: "Slime", Rank: "G", Family: "Slime", Scoutable: true,
			Habitat: bestiary.Habitat{Field: "Witherwood Plains"}, ImageURL: "https://assets.gamewith.ai/slime.webp"},
		{Number: 2, Order: 2, Name: "Ghost", Rank: "F", Family: "Undead"},
		{Number: 3, Order: 3, Name: "Walking Corpse", Rank: "F", Family: "Undead", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{
				{Kind: bestiary.IngredientFamily, Name: "Undead", Rank: "F"},
				{Kind: bestiary.IngredientMonster, Name: "Ghost"},
			}},
		}},
	}, []bestiary.Family{{Name: "Slime"}, {Name: "Undead"}})
	require.NoError(t, err)
	return b
}

func TestMergeKeepsBaselineAndFillsGaps(t *testing.T) {
	// Live game8 data: knows Walking Corpse under a different id with no
	// recipe yet but a scouting spot, and is missing Ghost entirely.
	live, err := bestiary.New([]bestiary.Monster{
		{Number: 900, Name: "Slime", Rank: "G", Family: "Slime"},
		{Number: 903, Name: "Walking Corpse", Rank: "F", Family: "Undead",
			Scoutable: true, Habitat: bestiary.Habitat{Field: "The Sogswamp", TimeOfDay: "Night"},
			ImageURL: "https://img.game8.jp/corpse.png", Unconfirmed: []string{bestiary.UnconfirmedRecipes}},
	}, []bestiary.Family{{Name: "Slime", ImageURL: "https://img/slime.png"}})
	require.NoError(t, err)

	m, err := Merge(baseMon(t), live)
	require.NoError(t, err)

	assert.Equal(t, 3, m.Len(), "no baseline monster is dropped")
	ghost, ok := m.Monster(2)
	assert.True(t, ok, "Ghost, absent from game8, survives")
	assert.Equal(t, "Ghost", ghost.Name)

	corpse, _ := m.MonsterByName("Walking Corpse")
	assert.Equal(t, 3, corpse.Number, "keeps the baseline id, not the game8 id")
	require.Len(t, corpse.Recipes, 1, "baseline recipe is kept over the empty game8 one")
	assert.Equal(t, "The Sogswamp", corpse.Habitat.Field, "game8 fills the missing habitat")
	assert.True(t, corpse.Scoutable)
	assert.Equal(t, "https://img.game8.jp/corpse.png", corpse.ImageURL, "game8's own icon wins where it has one")
	assert.Empty(t, corpse.Unconfirmed, "a monster with a recipe is not unconfirmed")

	slime, _ := m.MonsterByName("Slime")
	assert.Equal(t, "https://assets.gamewith.ai/slime.webp", slime.ImageURL,
		"the baseline GameWith icon stays when game8 has none")

	// A family slot resolves its parent number against the merged roster.
	rec := corpse.Recipes[0]
	assert.Equal(t, "F", rec.Parents[0].Rank)
	assert.Equal(t, 0, rec.Parents[0].Number, "family slots carry no number")
	assert.Equal(t, 2, rec.Parents[1].Number, "Ghost resolves to its baseline number")

	f, ok := m.Family("Slime")
	require.True(t, ok)
	assert.Equal(t, "https://img/slime.png", f.ImageURL, "live family icon fills the baseline gap")
}

func TestMergeAddsLiveOnlyMonsters(t *testing.T) {
	live, err := bestiary.New([]bestiary.Monster{
		{Number: 950, Name: "DLC Dragon", Rank: "X", Family: "Dragon", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{
				{Kind: bestiary.IngredientMonster, Name: "Slime"},
				{Kind: bestiary.IngredientMonster, Name: "Walking Corpse"},
			}},
		}},
	}, []bestiary.Family{{Name: "Dragon"}})
	require.NoError(t, err)

	m, err := Merge(baseMon(t), live)
	require.NoError(t, err)
	assert.Equal(t, 4, m.Len())

	dragon, ok := m.Monster(950)
	require.True(t, ok, "a monster only game8 has is added")
	assert.Greater(t, dragon.Order, 3, "and sorts after the baseline")
	// Its parents resolve against the merged roster.
	assert.Equal(t, 1, dragon.Recipes[0].Parents[0].Number)
	assert.Equal(t, 3, dragon.Recipes[0].Parents[1].Number)
	assert.True(t, m.IsFamily("Dragon"), "a new family is added too")
}

func TestBaselineBestiary(t *testing.T) {
	b, err := BaselineBestiary()
	require.NoError(t, err)
	assert.Equal(t, 576, b.Len(), "the embedded roster is complete")

	// Families match the game's eight.
	assert.ElementsMatch(t,
		[]string{"Slime", "Dragon", "Nature", "Beast", "Material", "Demon", "Undead", "???"},
		familyNames(b))

	corpse, ok := b.MonsterByName("Walking Corpse")
	require.True(t, ok)
	assert.Equal(t,
		"https://assets.gamewith.ai/dragon-quest-monsters-the-withered-world/1796178046695-877/icons/monsters/210.webp",
		corpse.ImageURL, "every baseline monster links to its GameWith icon by id")
	require.GreaterOrEqual(t, len(corpse.Recipes), 1)
	fam := corpse.Recipes[0]
	assert.Equal(t, bestiary.RecipeFamily, fam.Kind)
	assert.Equal(t, "Undead", fam.Parents[0].Name)
	assert.Equal(t, "F", fam.Parents[0].Rank, "the rank-limited family slot survives")

	// Every monster recipe parent resolves to a real monster.
	for _, m := range b.Monsters() {
		for _, r := range m.Recipes {
			for _, p := range r.Parents {
				if p.Kind == bestiary.IngredientMonster {
					_, ok := b.Monster(p.Number)
					assert.True(t, ok, "%s: parent %q unresolved", m.Name, p.Name)
				} else {
					assert.True(t, b.IsFamily(p.Name), "%s: unknown family %q", m.Name, p.Name)
				}
			}
		}
	}
}

func familyNames(b *bestiary.Bestiary) []string {
	var names []string
	for _, f := range b.Families() {
		names = append(names, f.Name)
	}
	return names
}
