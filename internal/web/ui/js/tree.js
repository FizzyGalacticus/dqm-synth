// Converts synthesis trees from /api/tree into graph elements, and edits
// them immutably as the user expands and collapses branches.
//
// Every occurrence of a monster gets its own node, identified by its path
// from the root ("n", "n/r0", "n/r0/p1", ...), so a monster used in two
// branches appears twice rather than tangling the layout.

import { ingredientName, recipeShort } from './format.js';

export const ROOT_ID = 'n';

function recipeId(parentId, index) {
  return `${parentId}/r${index}`;
}

function parentId(recipeNodeId, index) {
  return `${recipeNodeId}/p${index}`;
}

// toElements flattens a tree into { nodes, edges }. Edges point from each
// ingredient to its recipe, and from each recipe to the monster it makes.
export function toElements(tree) {
  const nodes = [];
  const edges = [];
  visit(tree, ROOT_ID, nodes, edges);
  return { nodes, edges };
}

function visit(node, id, nodes, edges) {
  nodes.push(nodeData(node, id));

  const recipes = node.recipes ?? [];
  recipes.forEach((recipe, i) => {
    const rid = recipeId(id, i);
    nodes.push({
      id: rid,
      kind: 'recipe',
      recipeKind: recipe.kind,
      label: recipes.length > 1 ? `Option ${i + 1}: ${recipeShort(recipe.kind)}` : recipeShort(recipe.kind),
    });
    edges.push({ id: `${rid}>${id}`, source: rid, target: id, recipeKind: recipe.kind });

    recipe.parents.forEach((parent, j) => {
      const pid = parentId(rid, j);
      visit(parent, pid, nodes, edges);
      edges.push({ id: `${pid}>${rid}`, source: pid, target: rid, recipeKind: recipe.kind });
    });
  });
}

function nodeData(node, id) {
  if (node.kind === 'family') {
    return { id, kind: 'family', label: ingredientName(node), family: node.name, rank: node.rank ?? '' };
  }
  if (!node.monster) {
    return { id, kind: 'unknown', label: `${node.name}\n(not in the list)` };
  }

  const m = node.monster;
  const lines = [m.name, m.listNumber ? `#${m.listNumber}  Rank ${m.rank}` : `Rank ${m.rank}`];
  if (node.cycle) {
    lines.push('Repeats a monster above');
  } else if (node.expandable) {
    lines.push('Tap to show recipes');
  }
  return {
    id,
    kind: 'monster',
    label: lines.join('\n'),
    number: m.number,
    rank: m.rank,
    imageUrl: m.imageUrl ?? '',
    expandable: Boolean(node.expandable),
    cycle: Boolean(node.cycle),
    root: id === ROOT_ID,
  };
}

// nodeAt returns the tree node for a monster/family element id, or null.
export function nodeAt(tree, id) {
  const steps = parsePath(id);
  if (!steps) {
    return null;
  }
  let node = tree;
  for (const { recipe, parent } of steps) {
    node = node?.recipes?.[recipe]?.parents?.[parent];
  }
  return node ?? null;
}

// replaceAt returns a copy of tree with the node at id replaced by the
// result of update(node). Unchanged branches are shared.
export function replaceAt(tree, id, update) {
  const steps = parsePath(id);
  if (!steps) {
    return tree;
  }
  return replaceSteps(tree, steps, update);
}

function replaceSteps(node, steps, update) {
  if (!node) {
    return node;
  }
  if (steps.length === 0) {
    return update(node);
  }
  const [{ recipe, parent }, ...rest] = steps;
  const target = node.recipes?.[recipe]?.parents?.[parent];
  if (!target) {
    return node;
  }
  const recipes = node.recipes.map((r, i) => {
    if (i !== recipe) {
      return r;
    }
    const parents = r.parents.map((p, j) => (j === parent ? replaceSteps(p, rest, update) : p));
    return { ...r, parents };
  });
  return { ...node, recipes };
}

// graft swaps in a freshly fetched subtree for the node at id.
export function graft(tree, id, subtree) {
  return replaceAt(tree, id, () => subtree);
}

// collapse hides a node's recipes, leaving it expandable again.
export function collapse(tree, id) {
  return replaceAt(tree, id, (node) => {
    if (!node.recipes?.length) {
      return node;
    }
    const { recipes, ...rest } = node;
    return { ...rest, expandable: true };
  });
}

// canCollapse reports whether the node at id shows recipes that can be
// hidden. The root always stays expanded; it is the monster being viewed.
export function canCollapse(tree, id) {
  return id !== ROOT_ID && (nodeAt(tree, id)?.recipes?.length ?? 0) > 0;
}

// parsePath turns "n/r0/p1/r2/p0" into [{recipe:0,parent:1},{recipe:2,parent:0}].
// Recipe ids (ending in /rN) are not monster positions and return null.
export function parsePath(id) {
  if (typeof id !== 'string') {
    return null;
  }
  const parts = id.split('/');
  if (parts[0] !== ROOT_ID || parts.length % 2 === 0) {
    return null;
  }
  const steps = [];
  for (let i = 1; i < parts.length; i += 2) {
    const r = /^r(\d+)$/.exec(parts[i]);
    const p = /^p(\d+)$/.exec(parts[i + 1]);
    if (!r || !p) {
      return null;
    }
    steps.push({ recipe: Number(r[1]), parent: Number(p[1]) });
  }
  return steps;
}
