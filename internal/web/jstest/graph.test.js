import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  RANK_COLORS, RECIPE_COLORS, anchorPositions, graphStyle, nudge, recipeWidth, seedPosition, toCytoscape,
} from '../ui/js/graph.js';
import { RANKS } from '../ui/js/format.js';

describe('graph', () => {
  it('styles every node kind, recipe kind and rank', () => {
    const selectors = graphStyle().map((s) => s.selector);
    for (const kind of ['monster', 'family', 'recipe', 'unknown']) {
      assert.ok(selectors.includes(`node[kind = "${kind}"]`), kind);
    }
    for (const kind of Object.keys(RECIPE_COLORS)) {
      assert.ok(selectors.includes(`edge[recipeKind = "${kind}"]`), kind);
      assert.ok(selectors.includes(`node[recipeKind = "${kind}"]`), kind);
    }
    assert.deepEqual(Object.keys(RANK_COLORS), RANKS);
    for (const rank of RANKS) {
      assert.ok(selectors.some((s) => s.includes(`[rank = "${rank}"]`)), rank);
    }
  });

  it('routes edges through the gaps between rows or columns', () => {
    const edgeStyle = (direction) => graphStyle(direction).find((s) => s.selector === 'edge').style;
    assert.equal(edgeStyle()['taxi-direction'], 'vertical');
    assert.equal(edgeStyle('vertical')['taxi-direction'], 'vertical');
    assert.equal(edgeStyle('horizontal')['taxi-direction'], 'horizontal');
    assert.equal(edgeStyle()['curve-style'], 'taxi');
    assert.equal(edgeStyle()['taxi-turn'], '50%');
  });

  it('lets selection and fading override kind and rank colors', () => {
    const selectors = graphStyle().map((s) => s.selector);
    assert.deepEqual(selectors.slice(-2), ['node:selected', '.faded']);
  });

  it('anchors a layout on the node the user acted on', () => {
    const positions = { n: { x: 0, y: 0 }, 'n/r0': { x: 10, y: 80 }, 'n/r0/p0': { x: -40, y: 160 } };
    const anchored = anchorPositions(positions, 'n/r0/p0', { 'n/r0/p0': { x: 100, y: 500 } });
    assert.deepEqual(anchored, {
      n: { x: 140, y: 340 },
      'n/r0': { x: 150, y: 420 },
      'n/r0/p0': { x: 100, y: 500 },
    });
    assert.equal(anchorPositions(positions, 'n/r0/p0', {}), positions, 'no previous position');
    assert.equal(anchorPositions(positions, undefined, { n: { x: 1, y: 1 } }), positions, 'no anchor');
  });

  it('nudges a box into view by the smallest pan', () => {
    assert.deepEqual(nudge({ x1: 100, x2: 300, y1: 100, y2: 300 }, 800, 600, 40), { x: 0, y: 0 });
    assert.deepEqual(nudge({ x1: 100, x2: 300, y1: 500, y2: 700 }, 800, 600, 40), { x: 0, y: -140 });
    assert.deepEqual(nudge({ x1: -50, x2: 100, y1: 100, y2: 200 }, 800, 600, 40), { x: 90, y: 0 });
    assert.deepEqual(nudge({ x1: 700, x2: 1700, y1: 0, y2: 10 }, 800, 600, 40), { x: -660, y: 40 },
      'too wide to fit: keep the leading edge visible');
  });

  it('converts elements, proxies images and sizes recipe tags', () => {
    const out = toCytoscape({
      nodes: [
        { id: 'n', kind: 'monster', imageUrl: 'https://img.game8.jp/a.png' },
        { id: 'n/r0', kind: 'recipe', label: 'Special' },
      ],
      edges: [{ id: 'n/r0>n', source: 'n/r0', target: 'n' }],
    });
    assert.deepEqual(out, [
      {
        group: 'nodes',
        data: { id: 'n', kind: 'monster', imageUrl: 'https://img.game8.jp/a.png', image: '/img?src=https%3A%2F%2Fimg.game8.jp%2Fa.png' },
      },
      { group: 'nodes', data: { id: 'n/r0', kind: 'recipe', label: 'Special', width: recipeWidth('Special') } },
      { group: 'edges', data: { id: 'n/r0>n', source: 'n/r0', target: 'n' } },
    ]);
  });

  it('sizes recipe tags by label length', () => {
    assert.ok(recipeWidth('Option 2: Special') > recipeWidth('4-way'));
    assert.equal(recipeWidth(''), 30);
  });

  it('seeds new nodes at their nearest rendered ancestor', () => {
    const previous = { n: { x: 0, y: 0 }, 'n/r0/p1': { x: 50, y: 90 } };
    assert.deepEqual(seedPosition('n', previous), { x: 0, y: 0 });
    assert.deepEqual(seedPosition('n/r0/p1/r0/p0', previous), { x: 50, y: 90 });
    assert.deepEqual(seedPosition('n/r1', previous), { x: 0, y: 0 });
    assert.equal(seedPosition('n', {}), undefined);

    const seeded = seedPosition('n/r0/p1', previous);
    seeded.x = 999;
    assert.equal(previous['n/r0/p1'].x, 50, 'returns a copy');

    const [node] = toCytoscape({ nodes: [{ id: 'n/r0/p1/r0', kind: 'recipe', label: 'x' }], edges: [] }, previous);
    assert.deepEqual(node.position, { x: 50, y: 90 });
  });
});
