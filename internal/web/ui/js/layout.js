// A deterministic tidy-tree layout for synthesis trees.
//
// General graph layouts (like dagre) reorder siblings to reduce edge
// crossings, so expanding one branch can shuffle unrelated monsters. A
// synthesis tree never has crossings to avoid, so this layout simply keeps
// data order: recipes left to right as listed, and each recipe's parents
// left to right as listed. Expanding a node only widens its own subtree;
// everything else slides aside without changing order.

export const SIZES = {
  monster: { w: 216, h: 70 },
  root: { w: 236, h: 80 },
  family: { w: 190, h: 56 },
  unknown: { w: 190, h: 56 },
  recipe: { h: 26 },
};

// nodeSize returns a node's width and height in model units.
export function nodeSize(data) {
  if (data.kind === 'recipe') {
    return { w: data.width ?? 80, h: SIZES.recipe.h };
  }
  if (data.kind === 'monster' && data.root) {
    return { ...SIZES.root };
  }
  return { ...(SIZES[data.kind] ?? SIZES.monster) };
}

export const SPACING = {
  vertical: { sibling: 28, level: 54 },
  horizontal: { sibling: 24, level: 70 },
};

// treeLayout positions nodes (centers) for elements produced by
// tree.toElements, whose edges run from each ingredient to what it makes.
// "vertical" puts ingredients below what they make; "horizontal" puts them
// to the left.
export function treeLayout({ nodes, edges }, direction = 'vertical') {
  if (!nodes.length) {
    return {};
  }
  const horizontal = direction === 'horizontal';
  const spacing = horizontal ? SPACING.horizontal : SPACING.vertical;

  const data = new Map(nodes.map((n) => [n.id, n]));
  const children = new Map(nodes.map((n) => [n.id, []]));
  const hasParent = new Set();
  for (const e of edges) {
    if (children.has(e.target) && data.has(e.source)) {
      children.get(e.target).push(e.source);
      hasParent.add(e.source);
    }
  }
  const root = nodes.find((n) => !hasParent.has(n.id)) ?? nodes[0];

  // breadth runs across siblings; depth runs from the root outwards.
  const breadthOf = (id) => (horizontal ? nodeSize(data.get(id)).h : nodeSize(data.get(id)).w);
  const depthOf = (id) => (horizontal ? nodeSize(data.get(id)).w : nodeSize(data.get(id)).h);

  // Pass 1: level of each node, the thickest node per level, and the
  // breadth each subtree needs.
  const level = new Map();
  const levelDepth = [];
  const span = new Map();
  const measure = (id, lvl, seen) => {
    if (seen.has(id)) {
      return 0; // Guard against malformed input; trees have no cycles.
    }
    seen.add(id);
    level.set(id, lvl);
    levelDepth[lvl] = Math.max(levelDepth[lvl] ?? 0, depthOf(id));
    const kids = children.get(id);
    let total = 0;
    kids.forEach((kid, i) => {
      total += measure(kid, lvl + 1, seen) + (i > 0 ? spacing.sibling : 0);
    });
    const width = Math.max(breadthOf(id), total);
    span.set(id, width);
    return width;
  };
  measure(root.id, 0, new Set());

  // Offset of each level's center line from the root's.
  const levelOffset = [0];
  for (let i = 1; i < levelDepth.length; i++) {
    levelOffset[i] = levelOffset[i - 1] + levelDepth[i - 1] / 2 + spacing.level + levelDepth[i] / 2;
  }

  // Pass 2: center each node over the block its children occupy.
  const positions = {};
  const placed = new Set();
  const place = (id, start) => {
    placed.add(id);
    const width = span.get(id);
    const center = start + width / 2;
    const kids = children.get(id);
    const kidsWidth = kids.reduce((sum, kid, i) => sum + span.get(kid) + (i > 0 ? spacing.sibling : 0), 0);
    let cursor = center - kidsWidth / 2;
    for (const kid of kids) {
      if (!span.has(kid) || placed.has(kid)) {
        continue;
      }
      place(kid, cursor);
      cursor += span.get(kid) + spacing.sibling;
    }
    const depth = levelOffset[level.get(id)];
    positions[id] = horizontal ? { x: -depth, y: center } : { x: center, y: depth };
  };
  place(root.id, -span.get(root.id) / 2);
  return positions;
}
