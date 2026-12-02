import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  ROOT_ID, canCollapse, collapse, graft, nodeAt, parsePath, replaceAt, toElements,
} from '../ui/js/tree.js';

const summary = (number, name, rank = 'G', imageUrl = '') => ({ number, listNumber: number, name, rank, imageUrl });

// Healslime = special(Slime + Dracky) | family(Slime Family + Demon Family)
// where Dracky is depth-limited and Slime has no recipes.
function healslime() {
  return {
    kind: 'monster',
    name: 'Healslime',
    monster: summary(3, 'Healslime', 'F', 'https://img.game8.jp/3.png'),
    recipes: [
      {
        kind: 'special',
        parents: [
          { kind: 'monster', name: 'Slime', monster: summary(1, 'Slime') },
          { kind: 'monster', name: 'Dracky', monster: summary(2, 'Dracky'), expandable: true },
        ],
      },
      {
        kind: 'family',
        parents: [
          { kind: 'family', name: 'Slime Family' },
          { kind: 'family', name: 'Demon Family' },
        ],
      },
    ],
  };
}

describe('toElements', () => {
  it('creates recipe junctions between a monster and its parents', () => {
    const { nodes, edges } = toElements(healslime());

    assert.deepEqual(nodes.map((n) => [n.id, n.kind, n.label]), [
      ['n', 'monster', 'Healslime\n#3  Rank F'],
      ['n/r0', 'recipe', 'Option 1: Special'],
      ['n/r0/p0', 'monster', 'Slime\n#1  Rank G'],
      ['n/r0/p1', 'monster', 'Dracky\n#2  Rank G\nTap to show recipes'],
      ['n/r1', 'recipe', 'Option 2: Family'],
      ['n/r1/p0', 'family', 'Any Slime Family'],
      ['n/r1/p1', 'family', 'Any Demon Family'],
    ]);

    assert.deepEqual(edges.map((e) => [e.source, e.target, e.recipeKind]), [
      ['n/r0', 'n', 'special'],
      ['n/r0/p0', 'n/r0', 'special'],
      ['n/r0/p1', 'n/r0', 'special'],
      ['n/r1', 'n', 'family'],
      ['n/r1/p0', 'n/r1', 'family'],
      ['n/r1/p1', 'n/r1', 'family'],
    ]);
  });

  it('carries monster metadata for styling and taps', () => {
    const { nodes } = toElements(healslime());
    assert.deepEqual(nodes[0], {
      id: 'n',
      kind: 'monster',
      label: 'Healslime\n#3  Rank F',
      number: 3,
      rank: 'F',
      imageUrl: 'https://img.game8.jp/3.png',
      expandable: false,
      cycle: false,
      root: true,
    });
    assert.equal(nodes[3].expandable, true);
    assert.equal(nodes[3].root, false);
    assert.equal(nodes[5].family, 'Slime Family');
  });

  it('labels a lone recipe without an option number', () => {
    const tree = { ...healslime(), recipes: [healslime().recipes[0]] };
    assert.equal(toElements(tree).nodes[1].label, 'Special');
  });

  it('marks cycles and unresolved monsters', () => {
    const tree = {
      kind: 'monster',
      name: 'Ouroboros',
      monster: summary(9, 'Ouroboros', 'S'),
      recipes: [{
        kind: 'quadruple',
        parents: [
          { kind: 'monster', name: 'Ouroboros', monster: summary(9, 'Ouroboros', 'S'), cycle: true },
          { kind: 'monster', name: 'Ghost' },
        ],
      }],
    };
    const { nodes } = toElements(tree);
    assert.equal(nodes[1].label, '4-way');
    assert.equal(nodes[2].label, 'Ouroboros\n#9  Rank S\nRepeats a monster above');
    assert.equal(nodes[2].cycle, true);
    assert.deepEqual(nodes[3], { id: 'n/r0/p1', kind: 'unknown', label: 'Ghost\n(not in the list)' });
  });

  it('handles a leaf root', () => {
    const { nodes, edges } = toElements({ kind: 'monster', name: 'Slime', monster: summary(1, 'Slime') });
    assert.equal(nodes.length, 1);
    assert.equal(edges.length, 0);
  });
});

describe('paths', () => {
  it('parses monster positions', () => {
    assert.deepEqual(parsePath('n'), []);
    assert.deepEqual(parsePath('n/r0/p1'), [{ recipe: 0, parent: 1 }]);
    assert.deepEqual(parsePath('n/r1/p0/r2/p3'), [{ recipe: 1, parent: 0 }, { recipe: 2, parent: 3 }]);
  });

  it('rejects recipe ids and garbage', () => {
    for (const id of ['n/r0', 'x', 'n/p0/r0', 'n/r0/px', '', undefined, 5]) {
      assert.equal(parsePath(id), null, String(id));
    }
  });

  it('finds nodes', () => {
    const tree = healslime();
    assert.equal(nodeAt(tree, ROOT_ID), tree);
    assert.equal(nodeAt(tree, 'n/r0/p1').name, 'Dracky');
    assert.equal(nodeAt(tree, 'n/r5/p0'), null);
    assert.equal(nodeAt(tree, 'n/r0'), null);
  });
});

describe('editing', () => {
  it('grafts a subtree without mutating the original', () => {
    const tree = healslime();
    const before = structuredClone(tree);
    const subtree = {
      kind: 'monster',
      name: 'Dracky',
      monster: summary(2, 'Dracky'),
      recipes: [{ kind: 'special', parents: [{ kind: 'monster', name: 'Bat', monster: summary(8, 'Bat') }] }],
    };

    const next = graft(tree, 'n/r0/p1', subtree);

    assert.deepEqual(tree, before);
    assert.equal(nodeAt(next, 'n/r0/p1'), subtree);
    assert.equal(next.recipes[1], tree.recipes[1], 'untouched branches are shared');
    assert.equal(next.recipes[0].parents[0], tree.recipes[0].parents[0]);
    assert.ok(toElements(next).nodes.some((n) => n.id === 'n/r0/p1/r0/p0'));
  });

  it('grafts at the root', () => {
    const replacement = { kind: 'monster', name: 'X' };
    assert.equal(graft(healslime(), ROOT_ID, replacement), replacement);
  });

  it('ignores invalid paths', () => {
    const tree = healslime();
    assert.equal(graft(tree, 'n/r9/p9', {}), tree);
    assert.equal(replaceAt(tree, 'garbage', () => ({})), tree);
  });

  it('collapses a node back to expandable', () => {
    const tree = healslime();
    const next = collapse(tree, ROOT_ID);
    assert.equal(next.recipes, undefined);
    assert.equal(next.expandable, true);
    assert.equal(next.name, 'Healslime');
    assert.equal(tree.recipes.length, 2, 'original untouched');
  });

  it('leaves leaves alone when collapsing', () => {
    const tree = healslime();
    const next = collapse(tree, 'n/r0/p0');
    assert.equal(nodeAt(next, 'n/r0/p0'), tree.recipes[0].parents[0]);
  });
});

describe('canCollapse', () => {
  const expanded = graft(healslime(), 'n/r0/p1', {
    kind: 'monster',
    name: 'Dracky',
    monster: summary(2, 'Dracky'),
    recipes: [{ kind: 'special', parents: [{ kind: 'monster', name: 'Bat', monster: summary(8, 'Bat') }] }],
  });

  it('allows collapsing expanded non-root monsters', () => {
    assert.equal(canCollapse(expanded, 'n/r0/p1'), true);
  });

  it('keeps the root expanded', () => {
    assert.equal(canCollapse(expanded, ROOT_ID), false);
  });

  it('rejects nodes with nothing to hide', () => {
    assert.equal(canCollapse(expanded, 'n/r0/p0'), false, 'leaf monster');
    assert.equal(canCollapse(healslime(), 'n/r0/p1'), false, 'still collapsed');
    assert.equal(canCollapse(expanded, 'n/r1/p0'), false, 'family');
    assert.equal(canCollapse(expanded, 'n/r0'), false, 'recipe tag');
    assert.equal(canCollapse(null, 'n/r0/p1'), false, 'no tree');
  });
});

describe('games without list numbers', () => {
  it('labels monsters by rank only and keeps family ranks', () => {
    const { nodes } = toElements({
      kind: 'monster',
      name: 'Walking Corpse',
      monster: { number: 641404, name: 'Walking Corpse', rank: 'F' },
      recipes: [{ kind: 'family', parents: [{ kind: 'family', name: 'Undead', rank: 'F' }] }],
    });
    assert.equal(nodes[0].label, 'Walking Corpse\nRank F');
    assert.equal(nodes[0].number, 641404);
    const family = nodes.find((n) => n.kind === 'family');
    assert.deepEqual([family.label, family.family, family.rank], ['Any F-rank Undead', 'Undead', 'F']);
  });
});

