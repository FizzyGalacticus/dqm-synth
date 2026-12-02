import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  DIRECT, ROOT, buildPlan, createBook, evaluate, groupSteps, leafKey, newTracked, obtainableDirectly, prune,
  recipeFor, recipeOptions, restore, serialize, stepIds, stepKey, track, untrack, updateTracked,
} from '../ui/js/lineage.js';

const mon = (number, name) => ({ kind: 'monster', name, number });
const fam = (name) => ({ kind: 'family', name });

// The Metal Slime line, as /api/lineage returns it for Metal King Slime,
// plus a monster with two recipes and a looping one.
function lineage() {
  return {
    target: 3,
    monsters: [
      { monster: { number: 3, name: 'Metal King Slime', rank: 'B', scoutable: true, recipes: [
        { kind: 'special', parents: [mon(2, 'Liquid Metal Slime'), mon(2, 'Liquid Metal Slime')] },
      ] }, best: 0, leaves: 4 },
      { monster: { number: 1, name: 'Metal Slime', rank: 'E', scoutable: true }, best: -1, leaves: 1 },
      { monster: { number: 2, name: 'Liquid Metal Slime', rank: 'C', scoutable: true, recipes: [
        { kind: 'special', parents: [mon(1, 'Metal Slime'), mon(1, 'Metal Slime')] },
      ] }, best: 0, leaves: 2 },
      { monster: { number: 4, name: 'Metal Dragon', rank: 'B', recipes: [
        { kind: 'special', parents: [mon(3, 'Metal King Slime'), mon(1, 'Metal Slime')] },
        { kind: 'family', parents: [fam('Dragon Family'), fam('Material Family')] },
      ] }, best: 1, leaves: 2 },
      { monster: { number: 5, name: 'Ouroboros', rank: 'S', eggType: 'Gold', recipes: [
        { kind: 'special', parents: [mon(5, 'Ouroboros'), { kind: 'monster', name: 'Ghost' }] },
      ] }, best: -1, leaves: 1 },
      { monster: { number: 6, name: 'Serpent', rank: 'A', recipes: [
        { kind: 'quadruple', parents: [mon(5, 'Ouroboros'), mon(6, 'Serpent'), mon(1, 'Metal Slime'), mon(99, 'Nobody')] },
      ] }, best: 0, leaves: 4 },
    ],
  };
}

const book = () => createBook(lineage());

// ids of steps, shown as "Name@id".
const names = (nodes) => nodes.map((n) => `${n.name}@${n.id}`);

describe('recipeFor', () => {
  const lms = () => book().get(2);

  it('breaks monsters down with their cheapest recipe by default', () => {
    assert.equal(recipeFor(lms()), 0);
    assert.equal(recipeFor(book().get(4)), 1);
    assert.equal(recipeFor(book().get(1)), DIRECT, 'no recipe');
  });

  it('stops at scoutable or hatchable monsters when breakDown is off', () => {
    assert.equal(recipeFor(lms(), { breakDown: false }), DIRECT);
    assert.equal(recipeFor(book().get(4), { breakDown: false }), 1, 'not obtainable directly');
    assert.equal(recipeFor(book().get(3), { breakDown: false, isRoot: true }), 0, 'the target is always made');
  });

  it('honors saved choices, ignoring invalid ones', () => {
    assert.equal(recipeFor(book().get(4), { choices: { 4: 0 } }), 0);
    assert.equal(recipeFor(lms(), { choices: { 2: DIRECT } }), DIRECT);
    assert.equal(recipeFor(lms(), { choices: { 2: DIRECT }, isRoot: true }), 0, 'the target cannot be skipped');
    assert.equal(recipeFor(lms(), { choices: { 2: 7 } }), 0, 'out of range falls back');
    assert.equal(recipeFor(lms(), { choices: { 2: 0 }, breakDown: false }), 0, 'a choice beats the switch');
  });

  it('knows what can be obtained directly', () => {
    assert.equal(obtainableDirectly({ scoutable: true }), true);
    assert.equal(obtainableDirectly({ eggType: 'Gold' }), true);
    assert.equal(obtainableDirectly({}), false);
  });
});

describe('buildPlan', () => {
  it('returns null for an unknown target', () => {
    assert.equal(buildPlan(book(), 42), null);
  });

  it('plans Metal King Slime down to four Metal Slimes', () => {
    const plan = buildPlan(book(), 3);
    assert.equal(plan.id, ROOT);
    assert.equal(plan.recipe, 0);
    assert.equal(plan.recipeKind, 'special');
    assert.deepEqual(plan.parents.map((p) => [p.id, p.name, p.recipe]), [
      ['n/r0/p0', 'Liquid Metal Slime', 0],
      ['n/r0/p1', 'Liquid Metal Slime', 0],
    ]);
    const leaves = plan.parents.flatMap((p) => p.parents);
    assert.deepEqual(leaves.map((l) => [l.name, l.leaf]), [
      ['Metal Slime', 'base'], ['Metal Slime', 'base'], ['Metal Slime', 'base'], ['Metal Slime', 'base'],
    ]);
    assert.equal(plan.monster.recipes, undefined, 'nodes carry summaries, not recipes');
  });

  it('marks families, unresolved monsters, loops and skipped monsters as leaves', () => {
    const serpent = buildPlan(book(), 6);
    assert.deepEqual(serpent.parents.map((p) => [p.name, p.leaf]), [
      ['Ouroboros', 'base'],
      ['Serpent', 'loop'],
      ['Metal Slime', 'base'],
      ['Nobody', 'unknown'],
    ]);

    const dragon = buildPlan(book(), 4);
    assert.deepEqual(dragon.parents.map((p) => [p.kind, p.family, p.leaf]), [
      ['family', 'Dragon Family', 'family'],
      ['family', 'Material Family', 'family'],
    ]);

    const skipped = buildPlan(book(), 3, { choices: { 2: DIRECT } });
    assert.deepEqual(skipped.parents.map((p) => [p.name, p.leaf]), [
      ['Liquid Metal Slime', 'direct'], ['Liquid Metal Slime', 'direct'],
    ]);
  });

  it('uses the recipe index in ids so switching recipes changes them', () => {
    const special = buildPlan(book(), 4, { choices: { 4: 0 } });
    assert.deepEqual(special.parents.map((p) => p.id), ['n/r0/p0', 'n/r0/p1']);
    assert.equal(special.parents[0].name, 'Metal King Slime');
    assert.equal(special.parents[0].parents[0].id, 'n/r0/p0/r0/p0');
    const family = buildPlan(book(), 4);
    assert.deepEqual(family.parents.map((p) => p.id), ['n/r1/p0', 'n/r1/p1']);
  });
});

describe('evaluate', () => {
  it('starts with the Metal Slime pairs ready and everything to gather', () => {
    const state = evaluate(buildPlan(book(), 3), []);
    assert.equal(state.total, 3);
    assert.equal(state.completed, 0);
    assert.deepEqual(names(state.ready), ['Liquid Metal Slime@n/r0/p0', 'Liquid Metal Slime@n/r0/p1']);
    assert.deepEqual(names(state.waiting), ['Metal King Slime@n']);
    assert.deepEqual(state.gather.map((g) => [g.key, g.count]), [['monster:1', 4]]);
    assert.equal(state.complete, false);
  });

  it('moves to the Liquid Metal Slime pair once both are made', () => {
    const plan = buildPlan(book(), 3);

    const one = evaluate(plan, ['n/r0/p0']);
    assert.equal(one.completed, 1);
    assert.deepEqual(names(one.ready), ['Liquid Metal Slime@n/r0/p1']);
    assert.deepEqual(names(one.inHand), ['Liquid Metal Slime@n/r0/p0']);
    assert.deepEqual(one.gather.map((g) => [g.key, g.count]), [['monster:1', 2]], 'made monsters need no gathering');

    const both = evaluate(plan, new Set(['n/r0/p0', 'n/r0/p1']));
    assert.deepEqual(names(both.ready), ['Metal King Slime@n']);
    assert.deepEqual(both.waiting, []);
    assert.deepEqual(both.gather, []);

    const done = evaluate(plan, ['n/r0/p0', 'n/r0/p1', 'n']);
    assert.equal(done.complete, true);
    assert.equal(done.completed, 3);
    assert.deepEqual(done.ready, []);
    assert.deepEqual(done.inHand.map((n) => n.id), ['n'], 'the finished target is in hand');
  });

  it('counts steps beneath a finished step as complete', () => {
    const state = evaluate(buildPlan(book(), 3), ['n']);
    assert.equal(state.completed, 3);
    assert.equal(state.complete, true);
    assert.deepEqual(state.gather, []);
  });

  it('gathers families and unresolved monsters', () => {
    const dragon = evaluate(buildPlan(book(), 4), []);
    assert.deepEqual(dragon.gather.map((g) => [g.key, g.count]), [
      ['family:Dragon Family', 1], ['family:Material Family', 1],
    ]);
    const serpent = evaluate(buildPlan(book(), 6), []);
    assert.deepEqual(serpent.gather.map((g) => g.key), ['monster:5', 'monster:6', 'monster:1', 'unknown:Nobody']);
  });

  it('handles a missing plan', () => {
    assert.deepEqual(evaluate(null, []), {
      total: 0, completed: 0, ready: [], waiting: [], inHand: [], gather: [], complete: false,
    });
  });
});

describe('groupSteps', () => {
  it('merges identical steps and counts those already made', () => {
    const plan = buildPlan(book(), 3);
    const start = evaluate(plan, []);
    const [group] = groupSteps(start.ready, start.inHand);
    assert.equal(group.key, '2:0');
    assert.deepEqual(group.ids, ['n/r0/p0', 'n/r0/p1']);
    assert.equal(group.made, 0);

    const later = evaluate(plan, ['n/r0/p0']);
    const [next] = groupSteps(later.ready, later.inHand);
    assert.deepEqual(next.ids, ['n/r0/p1']);
    assert.equal(next.made, 1, 'one Liquid Metal Slime is already made');
  });

  it('keeps first-seen order across different steps', () => {
    const plan = buildPlan(book(), 4, { choices: { 4: 0 } });
    const state = evaluate(plan, []);
    assert.deepEqual(groupSteps(state.ready).map((g) => g.node.name), ['Liquid Metal Slime']);
    assert.deepEqual(groupSteps(state.waiting).map((g) => g.node.name), ['Metal Dragon', 'Metal King Slime']);
  });
});

describe('ranked family slots', () => {
  it('keeps the rank on the leaf and gathers ranks separately', () => {
    const lineage = {
      target: 10,
      monsters: [{
        monster: {
          number: 10,
          name: 'Walking Corpse',
          recipes: [{
            kind: 'family',
            parents: [{ kind: 'family', name: 'Undead', rank: 'F' }, { kind: 'family', name: 'Undead' }],
          }],
        },
        best: 0,
        leaves: 2,
      }],
    };
    const plan = buildPlan(createBook(lineage), 10);
    assert.deepEqual(plan.parents.map((p) => [p.family, p.rank, p.leaf]), [
      ['Undead', 'F', 'family'],
      ['Undead', '', 'family'],
    ]);
    assert.deepEqual(evaluate(plan, []).gather.map((g) => [g.key, g.count]), [
      ['family:Undead:F', 1], ['family:Undead', 1],
    ]);
  });
});

describe('keys and ids', () => {
  it('builds keys', () => {
    assert.equal(stepKey({ number: 2, recipe: 0 }), '2:0');
    assert.equal(leafKey({ kind: 'family', family: 'Slime Family' }), 'family:Slime Family');
    assert.equal(leafKey({ kind: 'family', family: 'Undead', rank: 'F' }), 'family:Undead:F');
    assert.notEqual(leafKey({ kind: 'family', family: 'Undead', rank: 'F' }), leafKey({ kind: 'family', family: 'Undead', rank: 'G' }));
    assert.equal(leafKey({ kind: 'monster', number: 7 }), 'monster:7');
    assert.equal(leafKey({ kind: 'unknown', name: 'Ghost' }), 'unknown:Ghost');
  });

  it('lists step ids and prunes stale progress in order', () => {
    const plan = buildPlan(book(), 3);
    assert.deepEqual([...stepIds(plan)], ['n', 'n/r0/p0', 'n/r0/p1']);
    assert.deepEqual(stepIds(null).size, 0);
    assert.deepEqual(prune(plan, ['n/r0/p1', 'n/r9/p0', 'n/r0/p0']), ['n/r0/p1', 'n/r0/p0']);

    const skipped = buildPlan(book(), 3, { choices: { 2: DIRECT } });
    assert.deepEqual(prune(skipped, ['n/r0/p0', 'n']), ['n'], 'skipped steps drop out');
  });
});

describe('recipeOptions', () => {
  it('lists recipes plus obtaining directly when possible', () => {
    assert.deepEqual(recipeOptions(book().get(2)).map((o) => o.value), [0, DIRECT]);
    assert.deepEqual(recipeOptions(book().get(2), { isRoot: true }).map((o) => o.value), [0]);
    assert.deepEqual(recipeOptions(book().get(4)).map((o) => o.value), [0, 1]);
    assert.equal(recipeOptions(book().get(4))[1].recipe.kind, 'family');
    assert.deepEqual(recipeOptions(book().get(1)).map((o) => o.value), [DIRECT]);
  });
});

describe('tracked list', () => {
  it('adds each monster once and removes by target', () => {
    let items = track([], 3);
    items = track(items, 4);
    items = track(items, 3);
    assert.deepEqual(items.map((t) => t.target), [3, 4]);
    assert.deepEqual(items[0], newTracked(3));
    assert.deepEqual(untrack(items, 3).map((t) => t.target), [4]);
  });

  it('updates one tracked monster without touching the others', () => {
    const items = [newTracked(3), newTracked(4)];
    const next = updateTracked(items, 4, (t) => ({ ...t, done: ['n'] }));
    assert.deepEqual(next[1].done, ['n']);
    assert.equal(next[0], items[0]);
    assert.deepEqual(items[1].done, [], 'original untouched');
  });
});

describe('persistence', () => {
  it('round-trips tracking state', () => {
    const saved = {
      open: 4,
      items: [
        { target: 3, choices: { 2: DIRECT }, done: ['n/r0/p0'], breakDown: true },
        { target: 4, choices: { 4: 0 }, done: [], breakDown: false },
      ],
    };
    assert.deepEqual(restore(serialize(saved)), saved);
  });

  it('returns an empty list for unusable data', () => {
    const empty = { open: null, items: [] };
    for (const raw of [null, '', 'not json', '{}', '[]', '{"v":2,"items":[]}', '{"v":1,"items":{}}']) {
      assert.deepEqual(restore(raw), empty, String(raw));
    }
  });

  it('drops malformed items, duplicates and bad fields', () => {
    const raw = JSON.stringify({
      v: 1,
      open: 9,
      items: [
        { target: 3, choices: { 2: -1, x: 0, 4: 'a', 5: -2 }, done: ['n', 5, 'bogus'], breakDown: 'yes' },
        { target: 3 },
        { target: 0 },
        { target: 'x' },
        null,
      ],
    });
    assert.deepEqual(restore(raw), {
      open: null,
      items: [{ target: 3, choices: { 2: -1 }, done: ['n'], breakDown: true }],
    });
  });
});
