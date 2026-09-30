import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { SIZES, SPACING, nodeSize, treeLayout } from '../ui/js/layout.js';
import { collapse, graft, toElements } from '../ui/js/tree.js';

const summary = (number, name) => ({ number, name, rank: 'G', imageUrl: '' });
const leaf = (number, name, extra = {}) => ({ kind: 'monster', name, monster: summary(number, name), ...extra });

// Root with two recipes: special(A + B) and quadruple(C, D, E, F).
// B is expandable so tests can graft recipes under it.
function tree() {
  return {
    ...leaf(1, 'Root'),
    recipes: [
      { kind: 'special', parents: [leaf(2, 'A'), leaf(3, 'B', { expandable: true })] },
      { kind: 'quadruple', parents: [leaf(4, 'C'), leaf(5, 'D'), leaf(6, 'E'), { kind: 'family', name: 'Slime Family' }] },
    ],
  };
}

const bSubtree = {
  ...leaf(3, 'B'),
  recipes: [
    { kind: 'special', parents: [leaf(7, 'G'), leaf(8, 'H'), leaf(9, 'I')] },
    { kind: 'family', parents: [{ kind: 'family', name: 'Beast Family' }, { kind: 'family', name: 'Demon Family' }] },
  ],
};

function layout(t, direction) {
  const elements = toElements(t);
  // graph.toCytoscape adds recipe widths before layout; mirror that.
  elements.nodes = elements.nodes.map((n) => (n.kind === 'recipe' ? { ...n, width: 90 } : n));
  return { elements, positions: treeLayout(elements, direction) };
}

// levelOrder groups node ids by their depth coordinate, ordered across.
function levelOrder(positions, axis = 'y', across = 'x') {
  const levels = new Map();
  for (const [id, p] of Object.entries(positions)) {
    const key = Math.round(p[axis]);
    levels.set(key, [...(levels.get(key) ?? []), [id, p[across]]]);
  }
  return [...levels.entries()]
    .sort(([a], [b]) => a - b)
    .map(([, ids]) => ids.sort((a, b) => a[1] - b[1]).map(([id]) => id));
}

function assertNoOverlap(elements, positions, direction = 'vertical') {
  const boxes = elements.nodes.map((n) => {
    const { w, h } = nodeSize(n);
    const p = positions[n.id];
    return { id: n.id, x1: p.x - w / 2, x2: p.x + w / 2, y1: p.y - h / 2, y2: p.y + h / 2 };
  });
  for (let i = 0; i < boxes.length; i++) {
    for (let j = i + 1; j < boxes.length; j++) {
      const a = boxes[i];
      const b = boxes[j];
      const overlap = a.x1 < b.x2 && b.x1 < a.x2 && a.y1 < b.y2 && b.y1 < a.y2;
      assert.ok(!overlap, `${a.id} overlaps ${b.id} (${direction})`);
    }
  }
}

describe('nodeSize', () => {
  it('sizes each kind of node', () => {
    assert.deepEqual(nodeSize({ kind: 'monster' }), SIZES.monster);
    assert.deepEqual(nodeSize({ kind: 'monster', root: true }), SIZES.root);
    assert.deepEqual(nodeSize({ kind: 'family' }), SIZES.family);
    assert.deepEqual(nodeSize({ kind: 'unknown' }), SIZES.unknown);
    assert.deepEqual(nodeSize({ kind: 'recipe', width: 120 }), { w: 120, h: SIZES.recipe.h });
    assert.deepEqual(nodeSize({ kind: 'recipe' }), { w: 80, h: SIZES.recipe.h });
  });
});

describe('treeLayout', () => {
  it('returns nothing for an empty graph', () => {
    assert.deepEqual(treeLayout({ nodes: [], edges: [] }), {});
  });

  it('centers a lone root at the origin', () => {
    const { positions } = layout(leaf(1, 'Solo'));
    assert.deepEqual(positions, { n: { x: 0, y: 0 } });
  });

  it('keeps recipes and parents in data order, left to right', () => {
    const { positions } = layout(tree());
    assert.deepEqual(levelOrder(positions), [
      ['n'],
      ['n/r0', 'n/r1'],
      ['n/r0/p0', 'n/r0/p1', 'n/r1/p0', 'n/r1/p1', 'n/r1/p2', 'n/r1/p3'],
    ]);
  });

  it('puts ingredients below what they make, parents centered over their block', () => {
    const { positions } = layout(tree());
    assert.ok(positions['n/r0'].y > positions.n.y);
    assert.ok(positions['n/r0/p0'].y > positions['n/r0'].y);
    const mid = (positions['n/r0/p0'].x + positions['n/r0/p1'].x) / 2;
    assert.equal(positions['n/r0'].x, mid);
  });

  it('spaces siblings and levels', () => {
    const { positions } = layout(tree());
    const gap = positions['n/r0/p1'].x - positions['n/r0/p0'].x;
    assert.equal(gap, SIZES.monster.w + SPACING.vertical.sibling);
    const levelGap = positions['n/r0'].y - positions.n.y;
    assert.equal(levelGap, SIZES.root.h / 2 + SPACING.vertical.level + SIZES.recipe.h / 2);
  });

  it('does not overlap nodes in either direction', () => {
    const expanded = graft(tree(), 'n/r0/p1', bSubtree);
    for (const direction of ['vertical', 'horizontal']) {
      const { elements, positions } = layout(expanded, direction);
      assertNoOverlap(elements, positions, direction);
    }
  });

  it('never reorders existing nodes when a branch expands or collapses', () => {
    const before = layout(tree()).positions;
    const expanded = graft(tree(), 'n/r0/p1', bSubtree);
    const after = layout(expanded).positions;
    const collapsed = layout(collapse(expanded, 'n/r0/p1')).positions;

    const existing = (order, known) => order.map((ids) => ids.filter((id) => id in known)).filter((ids) => ids.length);
    assert.deepEqual(existing(levelOrder(after), before), levelOrder(before));
    assert.deepEqual(levelOrder(collapsed), levelOrder(before), 'collapsing restores the original order');
    assert.deepEqual(collapsed, before, 'and the original positions');
  });

  it('lays out sideways with ingredients to the left', () => {
    const { positions } = layout(tree(), 'horizontal');
    assert.ok(positions['n/r0'].x < positions.n.x);
    assert.ok(positions['n/r0/p0'].x < positions['n/r0'].x);
    assert.deepEqual(levelOrder(positions, 'x', 'y').reverse(), [
      ['n'],
      ['n/r0', 'n/r1'],
      ['n/r0/p0', 'n/r0/p1', 'n/r1/p0', 'n/r1/p1', 'n/r1/p2', 'n/r1/p3'],
    ]);
  });

  it('ignores edges to unknown nodes and survives malformed cycles', () => {
    const positions = treeLayout({
      nodes: [{ id: 'a', kind: 'monster' }, { id: 'b', kind: 'monster' }],
      edges: [
        { source: 'b', target: 'a' },
        { source: 'a', target: 'b' },
        { source: 'ghost', target: 'a' },
      ],
    });
    assert.ok(positions.a && positions.b);
  });
});
