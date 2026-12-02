package bestiary

// MaxTreeDepth bounds how many monster generations Tree expands, keeping the
// response size manageable since recipes branch quickly.
const MaxTreeDepth = 5

// NodeKind identifies what a TreeNode represents.
type NodeKind string

const (
	// NodeMonster is a node for a specific (possibly unresolved) monster.
	NodeMonster NodeKind = "monster"
	// NodeFamily is a node for "any monster of this family", optionally of
	// one rank only.
	NodeFamily NodeKind = "family"
)

// TreeNode is one node in a synthesis tree. A monster node branches into its
// recipes, and each recipe branches into its parent nodes.
type TreeNode struct {
	Kind NodeKind `json:"kind"`
	Name string   `json:"name"`
	// Rank limits a family node to monsters of one rank.
	Rank string `json:"rank,omitempty"`
	// Monster is set for monster nodes that resolve to a known monster.
	Monster *Monster `json:"monster,omitempty"`
	// Recipes is populated when the node was expanded.
	Recipes []TreeRecipe `json:"recipes,omitempty"`
	// Expandable is true when the node has recipes that were not expanded
	// because the depth limit was reached.
	Expandable bool `json:"expandable,omitempty"`
	// Cycle is true when the monster is already one of this node's
	// ancestors, so it is not expanded again.
	Cycle bool `json:"cycle,omitempty"`
}

// TreeRecipe is a recipe within a synthesis tree.
type TreeRecipe struct {
	Kind    RecipeKind `json:"kind"`
	Parents []TreeNode `json:"parents"`
}

// Tree builds the synthesis tree rooted at the given monster, expanding up
// to depth generations of parents. depth is clamped to [0, MaxTreeDepth].
func (b *Bestiary) Tree(number, depth int) (TreeNode, bool) {
	root, ok := b.Monster(number)
	if !ok {
		return TreeNode{}, false
	}
	depth = min(max(depth, 0), MaxTreeDepth)
	return b.expand(root, depth, map[int]bool{}), true
}

func (b *Bestiary) expand(m Monster, depth int, path map[int]bool) TreeNode {
	node := monsterNode(m)
	if path[m.Number] {
		node.Cycle = true
		return node
	}
	if depth == 0 {
		node.Expandable = len(m.Recipes) > 0
		return node
	}

	path[m.Number] = true
	defer delete(path, m.Number)

	node.Recipes = make([]TreeRecipe, 0, len(m.Recipes))
	for _, r := range m.Recipes {
		tr := TreeRecipe{Kind: r.Kind, Parents: make([]TreeNode, 0, len(r.Parents))}
		for _, p := range r.Parents {
			tr.Parents = append(tr.Parents, b.ingredientNode(p, depth-1, path))
		}
		node.Recipes = append(node.Recipes, tr)
	}
	return node
}

func (b *Bestiary) ingredientNode(p Ingredient, depth int, path map[int]bool) TreeNode {
	if p.Kind == IngredientFamily {
		return TreeNode{Kind: NodeFamily, Name: p.Name, Rank: p.Rank}
	}
	parent, ok := b.Monster(p.Number)
	if !ok {
		return TreeNode{Kind: NodeMonster, Name: p.Name}
	}
	return b.expand(parent, depth, path)
}

func monsterNode(m Monster) TreeNode {
	summary := m
	summary.Recipes = nil
	return TreeNode{Kind: NodeMonster, Name: m.Name, Monster: &summary}
}
