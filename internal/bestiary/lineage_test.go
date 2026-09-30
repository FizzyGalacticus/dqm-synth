package bestiary_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// metalFixture models the Metal Slime line plus recipe choices and cycles:
//
//	1 Metal Slime        base monster
//	2 Liquid Metal Slime = Metal Slime + Metal Slime
//	3 Metal King Slime   = Liquid Metal Slime + Liquid Metal Slime
//	4 Metal Dragon       = special(Metal King Slime + Metal Slime)   5 leaves
//	                     | family(Dragon Family + Material Family)  2 leaves
//	5 Ouroboros          = special(Ouroboros + Metal Slime)          only loops
//	6 Serpent            = special(Ouroboros + Ghost)                Ouroboros is a base monster
//	7 Yin = special(Yang + Metal Slime), 8 Yang = special(Yin + Metal Slime)
//	9 Loner              unrelated
func metalFixture(t *testing.T) *bestiary.Bestiary {
	t.Helper()
	ms := monster(1, "Metal Slime")
	b, err := bestiary.New([]bestiary.Monster{
		{Number: 1, Name: "Metal Slime", Scoutable: true},
		{Number: 2, Name: "Liquid Metal Slime", Scoutable: true, Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{ms, ms}},
		}},
		{Number: 3, Name: "Metal King Slime", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{monster(2, "Liquid Metal Slime"), monster(2, "Liquid Metal Slime")}},
		}},
		{Number: 4, Name: "Metal Dragon", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{monster(3, "Metal King Slime"), ms}},
			{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{family("Dragon Family"), family("Material Family")}},
		}},
		{Number: 5, Name: "Ouroboros", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{monster(5, "Ouroboros"), ms}},
		}},
		{Number: 6, Name: "Serpent", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{
				monster(5, "Ouroboros"), {Kind: bestiary.IngredientMonster, Name: "Ghost"},
			}},
		}},
		{Number: 7, Name: "Yin", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{monster(8, "Yang"), ms}},
		}},
		{Number: 8, Name: "Yang", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{monster(7, "Yin"), ms}},
		}},
		{Number: 9, Name: "Loner"},
	}, nil)
	require.NoError(t, err)
	return b
}

// plan summarizes lineage entries as number -> [best, leaves].
func plan(entries []bestiary.LineageEntry) map[int][2]int {
	out := map[int][2]int{}
	for _, e := range entries {
		out[e.Monster.Number] = [2]int{e.Best, e.Leaves}
	}
	return out
}

func TestLineageUnknownMonster(t *testing.T) {
	_, ok := metalFixture(t).Lineage(99)
	assert.False(t, ok)
}

func TestLineageBreaksScoutableMonstersDown(t *testing.T) {
	entries, ok := metalFixture(t).Lineage(3)
	require.True(t, ok)

	assert.Equal(t, map[int][2]int{
		3: {0, 4}, // two Liquid Metal Slimes, each two Metal Slimes
		2: {0, 2}, // scoutable, but still broken down by default
		1: {-1, 1},
	}, plan(entries))
}

func TestLineageOrderAndRecipes(t *testing.T) {
	entries, ok := metalFixture(t).Lineage(4)
	require.True(t, ok)

	numbers := make([]int, 0, len(entries))
	for _, e := range entries {
		numbers = append(numbers, e.Monster.Number)
	}
	assert.Equal(t, []int{4, 1, 2, 3}, numbers, "target first, then by number")
	assert.Len(t, entries[0].Monster.Recipes, 2, "entries carry recipes so clients can switch")
}

func TestLineagePicksCheapestRecipe(t *testing.T) {
	entries, ok := metalFixture(t).Lineage(4)
	require.True(t, ok)
	assert.Equal(t, [2]int{1, 2}, plan(entries)[4], "family recipe needs 2 slots versus 5 monsters")
}

func TestLineageSelfLoopIsBaseMonster(t *testing.T) {
	entries, ok := metalFixture(t).Lineage(5)
	require.True(t, ok)
	assert.Equal(t, map[int][2]int{5: {-1, 1}, 1: {-1, 1}}, plan(entries))

	entries, ok = metalFixture(t).Lineage(6)
	require.True(t, ok)
	assert.Equal(t, [2]int{0, 2}, plan(entries)[6], "a looping parent and an unresolved parent count as one each")
}

func TestLineageMutualLoopIsBaseMonsters(t *testing.T) {
	entries, ok := metalFixture(t).Lineage(7)
	require.True(t, ok)
	assert.Equal(t, map[int][2]int{7: {-1, 1}, 8: {-1, 1}, 1: {-1, 1}}, plan(entries))
}

func TestLineageBaseMonster(t *testing.T) {
	entries, ok := metalFixture(t).Lineage(9)
	require.True(t, ok)
	require.Len(t, entries, 1)
	assert.Equal(t, [2]int{-1, 1}, plan(entries)[9])
}
