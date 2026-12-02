package game8_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
	"github.com/FizzyGalacticus/dqm-synth/internal/game8"
)

func load(t *testing.T, name string) *game8.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	doc, err := game8.Decode(data)
	require.NoError(t, err)
	return doc
}

func mon(n int, name string) bestiary.Ingredient {
	return bestiary.Ingredient{Kind: bestiary.IngredientMonster, Name: name, Number: n}
}

func fam(name string) bestiary.Ingredient {
	return bestiary.Ingredient{Kind: bestiary.IngredientFamily, Name: name}
}

func TestDecodeErrors(t *testing.T) {
	_, err := game8.Decode([]byte(`{not json`))
	assert.ErrorContains(t, err, "game8: decode")

	_, err = game8.Decode([]byte(`{"monsterArraySchema":{"monsters":[]}}`))
	assert.ErrorContains(t, err, "no monsters")

	_, err = game8.Decode([]byte(`{"header":{"code":403}}`))
	assert.ErrorContains(t, err, "no monsters", "an API error body is not a valid document")
}

func TestBuildByName(t *testing.T) {
	b, err := game8.Build(load(t, "by_name.json"))
	require.NoError(t, err)
	require.Equal(t, 3, b.Len())

	slime, ok := b.Monster(1)
	require.True(t, ok)
	assert.Equal(t, bestiary.Monster{
		Number:     1,
		ListNumber: 1,
		Name:       "Slime",
		Rank:       "G",
		URL:        "https://example.com/slime",
		ImageURL:   "https://img.example.com/slime.png",
		EggType:    "White",
		Scoutable:  true,
		Habitat:    bestiary.Habitat{Field: "(Terrestria) Plains", Season: "Any Season", Weather: "Clear, Sandstorm"},
	}, slime)

	shell, ok := b.Monster(2)
	require.True(t, ok)
	assert.False(t, shell.Scoutable)
	assert.Equal(t, []bestiary.Recipe{
		{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{fam("Slime Family"), fam("Beast Family")}},
		{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{
			mon(1, "Slime"),
			{Kind: bestiary.IngredientMonster, Name: "Mystery Beast"},
		}},
	}, shell.Recipes, "names are trimmed and unknown names stay unresolved")

	king, ok := b.Monster(3)
	require.True(t, ok)
	assert.Equal(t, []bestiary.Recipe{
		{Kind: bestiary.RecipeQuadruple, Parents: []bestiary.Ingredient{
			mon(1, "Slime"), mon(1, "Slime"), mon(2, "Shell Slime"), fam("Odd Family"),
		}},
	}, king.Recipes, "undeclared names ending in Family are families")

	f, ok := b.Family("Slime Family")
	require.True(t, ok)
	assert.Equal(t, "https://example.com/slime-family", f.URL)
	assert.Equal(t, "https://img.example.com/slime-family.png", f.ImageURL)
}

func TestBuildByID(t *testing.T) {
	b, err := game8.Build(load(t, "by_id.json"))
	require.NoError(t, err)

	shell, ok := b.Monster(2)
	require.True(t, ok)
	assert.Equal(t, []bestiary.Recipe{
		{Kind: bestiary.RecipeSpecial, Parents: []bestiary.Ingredient{
			mon(1, "Slime"),
			{Kind: bestiary.IngredientMonster, Name: "#77"},
		}},
	}, shell.Recipes)
}

func TestBuildReverseDocument(t *testing.T) {
	b, err := game8.Build(load(t, "reverse.json"))
	require.NoError(t, err)

	slime, ok := b.Monster(1)
	require.True(t, ok)
	assert.Equal(t, "Slime Family", slime.Family)
	assert.Equal(t, "https://img.example.com/slime-icon.png", slime.ImageURL)

	shell, ok := b.Monster(2)
	require.True(t, ok)
	assert.Equal(t, []bestiary.Recipe{
		{Kind: bestiary.RecipeFamily, Parents: []bestiary.Ingredient{fam("Slime Family"), fam("Beast Family")}},
	}, shell.Recipes, "the second family is recovered from conditions")
}

func TestBuildWithFamilies(t *testing.T) {
	b, err := game8.Build(load(t, "by_name.json"), load(t, "reverse.json"))
	require.NoError(t, err)

	for number, want := range map[int]string{
		1: "Slime Family",
		2: "Slime Family",
		3: "??? Family", // matched by number even though the name differs
	} {
		m, ok := b.Monster(number)
		require.True(t, ok)
		assert.Equal(t, want, m.Family, m.Name)
	}

	shell, ok := b.Monster(2)
	require.True(t, ok)
	assert.Len(t, shell.Recipes, 2, "recipes come only from the recipe document")

	assert.True(t, b.IsFamily("??? Family"))
	assert.Len(t, b.Members("Slime Family"), 2)
}

func TestBuildFamilyFallsBackToName(t *testing.T) {
	recipes, err := game8.Decode([]byte(`{"monsterArraySchema":{"monsters":[{"monsterId":"5","name":"Slime"}]}}`))
	require.NoError(t, err)
	extra, err := game8.Decode([]byte(`{"monsterArraySchema":{"monsters":[{"monsterId":"1","name":"SLIME","type":"Slime Family"}]}}`))
	require.NoError(t, err)

	b, err := game8.Build(recipes, extra)
	require.NoError(t, err)
	m, ok := b.Monster(5)
	require.True(t, ok)
	assert.Equal(t, "Slime Family", m.Family)
}

func TestBuildErrors(t *testing.T) {
	tests := map[string]string{
		"invalid monsterId":  `{"monsterArraySchema":{"monsters":[{"monsterId":"abc","name":"Slime"}]}}`,
		"zero monsterId":     `{"monsterArraySchema":{"monsters":[{"monsterId":"0","name":"Slime"}]}}`,
		"duplicate monsters": `{"monsterArraySchema":{"monsters":[{"monsterId":"1","name":"A"},{"monsterId":"1","name":"B"}]}}`,
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			doc, err := game8.Decode([]byte(raw))
			require.NoError(t, err)
			_, err = game8.Build(doc)
			assert.Error(t, err)
		})
	}
}

func TestSnapshot(t *testing.T) {
	b, err := game8.Snapshot()
	require.NoError(t, err)
	assert.Greater(t, b.Len(), 500)

	withRecipes, unresolved, withoutFamily := 0, 0, 0
	for _, m := range b.Monsters() {
		if len(m.Recipes) > 0 {
			withRecipes++
		}
		if m.Family == "" {
			withoutFamily++
		}
		for _, r := range m.Recipes {
			for _, p := range r.Parents {
				if p.Kind == bestiary.IngredientMonster && p.Number == 0 {
					unresolved++
				}
			}
		}
	}
	assert.Greater(t, withRecipes, 400)
	assert.Zero(t, unresolved, "every parent in the snapshot should resolve")
	assert.Zero(t, withoutFamily, "every monster in the snapshot should have a family")
}
