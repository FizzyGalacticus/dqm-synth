package bestiary_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

func TestTreeUnknownMonster(t *testing.T) {
	_, ok := fixture(t).Tree(99, 1)
	assert.False(t, ok)
}

func TestTreeDepthZero(t *testing.T) {
	b := fixture(t)

	node, ok := b.Tree(3, 0)
	require.True(t, ok)
	assert.Equal(t, bestiary.NodeMonster, node.Kind)
	assert.Equal(t, "Healslime", node.Name)
	require.NotNil(t, node.Monster)
	assert.Nil(t, node.Monster.Recipes, "tree summaries omit recipes")
	assert.Empty(t, node.Recipes)
	assert.True(t, node.Expandable)

	leaf, ok := b.Tree(1, 0)
	require.True(t, ok)
	assert.False(t, leaf.Expandable, "monsters without recipes are not expandable")
}

func TestTreeMultipleRecipes(t *testing.T) {
	node, ok := fixture(t).Tree(3, 1)
	require.True(t, ok)

	require.Len(t, node.Recipes, 2)
	assert.False(t, node.Expandable)

	special := node.Recipes[0]
	assert.Equal(t, bestiary.RecipeSpecial, special.Kind)
	require.Len(t, special.Parents, 2)
	assert.Equal(t, "Slime", special.Parents[0].Name)
	assert.Equal(t, "Dracky", special.Parents[1].Name)
	assert.False(t, special.Parents[0].Expandable)

	fam := node.Recipes[1]
	assert.Equal(t, bestiary.RecipeFamily, fam.Kind)
	assert.Equal(t, []bestiary.TreeNode{
		{Kind: bestiary.NodeFamily, Name: "Slime Family"},
		{Kind: bestiary.NodeFamily, Name: "Demon Family"},
	}, fam.Parents)
}

func TestTreeDepthLimitMarksExpandable(t *testing.T) {
	node, ok := fixture(t).Tree(4, 1)
	require.True(t, ok)

	require.Len(t, node.Recipes, 1)
	parents := node.Recipes[0].Parents
	require.Len(t, parents, 4)
	assert.Equal(t, "Healslime", parents[2].Name)
	assert.True(t, parents[2].Expandable)
	assert.Empty(t, parents[2].Recipes)

	deeper, ok := fixture(t).Tree(4, 2)
	require.True(t, ok)
	assert.Len(t, deeper.Recipes[0].Parents[2].Recipes, 2)
}

func TestTreeCycle(t *testing.T) {
	node, ok := fixture(t).Tree(5, bestiary.MaxTreeDepth)
	require.True(t, ok)

	parents := node.Recipes[0].Parents
	require.Len(t, parents, 2)

	self := parents[1]
	assert.Equal(t, "Ouroboros", self.Name)
	assert.True(t, self.Cycle)
	assert.Empty(t, self.Recipes)

	king := parents[0]
	assert.False(t, king.Cycle)
	require.Len(t, king.Recipes, 1)
	// Healslime appears twice as a sibling; siblings are not ancestors, so
	// both are expanded.
	assert.Len(t, king.Recipes[0].Parents[2].Recipes, 2)
	assert.Len(t, king.Recipes[0].Parents[3].Recipes, 2)
}

func TestTreeUnresolvedParent(t *testing.T) {
	node, ok := fixture(t).Tree(6, 2)
	require.True(t, ok)

	unknown := node.Recipes[0].Parents[1]
	assert.Equal(t, bestiary.TreeNode{Kind: bestiary.NodeMonster, Name: "Unknown One"}, unknown)
}

func TestTreeClampsDepth(t *testing.T) {
	b := fixture(t)

	neg, ok := b.Tree(3, -4)
	require.True(t, ok)
	assert.True(t, neg.Expandable)

	huge, ok := b.Tree(3, 1000)
	require.True(t, ok)
	assert.Len(t, huge.Recipes, 2)
}

func TestTreeRankedFamily(t *testing.T) {
	b, err := bestiary.New([]bestiary.Monster{
		{Number: 1, Name: "Walking Corpse", Recipes: []bestiary.Recipe{{
			Kind: bestiary.RecipeFamily,
			Parents: []bestiary.Ingredient{
				{Kind: bestiary.IngredientFamily, Name: "Undead", Rank: "F"},
				{Kind: bestiary.IngredientFamily, Name: "Beast"},
			},
		}}},
	}, nil)
	require.NoError(t, err)

	node, ok := b.Tree(1, 1)
	require.True(t, ok)
	assert.Equal(t, []bestiary.TreeNode{
		{Kind: bestiary.NodeFamily, Name: "Undead", Rank: "F"},
		{Kind: bestiary.NodeFamily, Name: "Beast"},
	}, node.Recipes[0].Parents)
}
