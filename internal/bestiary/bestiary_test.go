package bestiary_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

func monster(n int, name string) bestiary.Ingredient {
	return bestiary.Ingredient{Kind: bestiary.IngredientMonster, Name: name, Number: n}
}

func family(name string) bestiary.Ingredient {
	return bestiary.Ingredient{Kind: bestiary.IngredientFamily, Name: name}
}

// fixture builds a small bestiary:
//
//	1 Slime       (Slime Family, G)
//	2 Dracky      (Demon Family, G)
//	3 Healslime   = special(Slime + Dracky) | family(Slime Family + Demon Family)
//	4 King Slime  = quadruple(Slime, Slime, Healslime, Healslime)
//	5 Ouroboros   = special(King Slime + Ouroboros)  (self-referential cycle)
//	6 Mystery     = special(Slime + "Unknown One")  (unresolved parent)
func fixture(t *testing.T) *bestiary.Bestiary {
	t.Helper()
	b, err := bestiary.New([]bestiary.Monster{
		{Number: 4, Name: "King Slime", Rank: "A", Family: "Slime Family", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeQuadruple, Parents: []bestiary.Ingredient{
				monster(1, "Slime"), monster(1, "Slime"), monster(3, "Healslime"), monster(3, "Healslime"),
			}},
		}},
		{Number: 1, Name: "Slime", Rank: "G", Family: "Slime Family", Scoutable: true},
		{Number: 2, Name: "Dracky", Rank: "G", Family: "Demon Family", Scoutable: true},
		{Number: 3, Name: "Healslime", Rank: "F", Family: "Slime Family", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{monster(1, "Slime"), monster(2, "Dracky")}},
			{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{family("Slime Family"), family("Demon Family")}},
		}},
		{Number: 5, Name: "Ouroboros", Rank: "S", Family: "Dragon Family", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{monster(4, "King Slime"), monster(5, "Ouroboros")}},
		}},
		{Number: 6, Name: "Mystery", Rank: "B", Recipes: []bestiary.Recipe{
			{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{
				monster(1, "Slime"), {Kind: bestiary.IngredientMonster, Name: "Unknown One"},
			}},
		}},
	}, []bestiary.Family{
		{Name: "Slime Family", URL: "https://example.com/slime"},
		{Name: "??? Family"},
	})
	require.NoError(t, err)
	return b
}

func TestNew(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		_, err := bestiary.New(nil, nil)
		assert.ErrorIs(t, err, bestiary.ErrEmpty)
	})

	t.Run("duplicate number", func(t *testing.T) {
		_, err := bestiary.New([]bestiary.Monster{{Number: 1, Name: "A"}, {Number: 1, Name: "B"}}, nil)
		assert.ErrorContains(t, err, "duplicate monster number 1")
	})

	t.Run("duplicate name ignores case", func(t *testing.T) {
		_, err := bestiary.New([]bestiary.Monster{{Number: 1, Name: "Slime"}, {Number: 2, Name: "slime "}}, nil)
		assert.ErrorContains(t, err, "duplicate monster name")
	})

	t.Run("does not alias input", func(t *testing.T) {
		in := []bestiary.Monster{{Number: 2, Name: "B"}, {Number: 1, Name: "A"}}
		b, err := bestiary.New(in, nil)
		require.NoError(t, err)
		assert.Equal(t, 2, in[0].Number, "input order must be preserved")
		assert.Equal(t, 1, b.Monsters()[0].Number)
	})
}

func TestLookups(t *testing.T) {
	b := fixture(t)

	assert.Equal(t, 6, b.Len())
	numbers := make([]int, 0, b.Len())
	for _, m := range b.Monsters() {
		numbers = append(numbers, m.Number)
	}
	assert.Equal(t, []int{1, 2, 3, 4, 5, 6}, numbers)

	m, ok := b.Monster(3)
	require.True(t, ok)
	assert.Equal(t, "Healslime", m.Name)

	_, ok = b.Monster(99)
	assert.False(t, ok)

	m, ok = b.MonsterByName("  kInG sLiMe ")
	require.True(t, ok)
	assert.Equal(t, 4, m.Number)

	_, ok = b.MonsterByName("nope")
	assert.False(t, ok)
}

func TestFamilies(t *testing.T) {
	b := fixture(t)

	names := make([]string, 0)
	for _, f := range b.Families() {
		names = append(names, f.Name)
	}
	assert.Equal(t, []string{"Slime Family", "??? Family", "Demon Family", "Dragon Family"}, names,
		"declared families come first, then families discovered on monsters")

	f, ok := b.Family("Slime Family")
	require.True(t, ok)
	assert.Equal(t, "https://example.com/slime", f.URL, "declared metadata wins over discovered")

	assert.True(t, b.IsFamily("Demon Family"))
	assert.False(t, b.IsFamily("Slime"))

	var members []string
	for _, m := range b.Members("Slime Family") {
		members = append(members, m.Name)
	}
	assert.Equal(t, []string{"Slime", "Healslime", "King Slime"}, members)
	assert.Empty(t, b.Members("??? Family"))
}

func TestUsedIn(t *testing.T) {
	b := fixture(t)

	assert.Equal(t, []bestiary.Usage{
		{Child: 3, Recipe: 0},
		{Child: 4, Recipe: 0},
		{Child: 6, Recipe: 0},
	}, b.UsedIn(1), "duplicate parents within one recipe are counted once")
	assert.Equal(t, []bestiary.Usage{{Child: 5, Recipe: 0}}, b.UsedIn(5))
	assert.Empty(t, b.UsedIn(6))
}

func TestOrderOverridesNumber(t *testing.T) {
	b, err := bestiary.New([]bestiary.Monster{
		{Number: 300, Order: 1, Name: "First", Family: "Undead"},
		{Number: 100, Order: 3, Name: "Third", Family: "Undead"},
		{Number: 200, Order: 2, Name: "Second", Family: "Undead"},
	}, nil)
	require.NoError(t, err)

	var names []string
	for _, m := range b.Monsters() {
		names = append(names, m.Name)
	}
	assert.Equal(t, []string{"First", "Second", "Third"}, names)
	assert.Equal(t, "First", b.Members("Undead")[0].Name)
	assert.Equal(t, "First", b.Search(bestiary.Query{})[0].Name)
}
