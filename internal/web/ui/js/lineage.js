// Synthesis tracking: turns a monster's lineage (from /api/lineage) into a
// step-by-step plan and works out what to gather and synthesize next.
//
// A plan is a tree. Each node is either a step (a monster to synthesize with
// a chosen recipe) or a leaf (a monster to scout or hatch, or a family
// slot). Node ids are paths that include the recipe index, like
// "n/r0/p1", so switching a monster's recipe gives its subtree new ids and
// resets only that subtree's progress.

export const ROOT = 'n';
export const DIRECT = -1;
const SAVE_VERSION = 1;

// createBook indexes a /api/lineage response by monster number.
export function createBook(lineage) {
  return new Map(lineage.monsters.map((e) => [e.monster.number, e]));
}

// obtainableDirectly reports whether a monster can be scouted or hatched.
export function obtainableDirectly(monster) {
  return Boolean(monster.scoutable || monster.eggType);
}

// recipeFor decides which recipe (or DIRECT) a monster uses in the plan.
// The target is always synthesized. Elsewhere a saved choice wins; failing
// that, monsters are broken down with their cheapest recipe unless
// breakDown is off and they can be scouted or hatched.
export function recipeFor(entry, { isRoot = false, choices = {}, breakDown = true } = {}) {
  const recipes = entry.monster.recipes ?? [];
  const saved = choices[entry.monster.number];
  const valid = (i) => Number.isInteger(i) && i >= 0 && i < recipes.length;

  if (saved === DIRECT && !isRoot) {
    return DIRECT;
  }
  if (valid(saved)) {
    return saved;
  }
  if (!isRoot && !breakDown && obtainableDirectly(entry.monster)) {
    return DIRECT;
  }
  return valid(entry.best) ? entry.best : DIRECT;
}

// buildPlan builds the plan tree for the target.
export function buildPlan(book, target, options = {}) {
  const entry = book.get(target);
  if (!entry) {
    return null;
  }
  return planMonster(book, entry, ROOT, new Set(), options, true);
}

function planMonster(book, entry, id, ancestors, options, isRoot) {
  const m = entry.monster;
  const node = { id, kind: 'monster', name: m.name, number: m.number, monster: summary(m), recipe: DIRECT };

  if (ancestors.has(m.number)) {
    return { ...node, leaf: 'loop' };
  }
  const recipe = recipeFor(entry, { ...options, isRoot });
  if (recipe === DIRECT) {
    const hasRecipes = (m.recipes?.length ?? 0) > 0 && entry.best !== DIRECT;
    return { ...node, leaf: hasRecipes ? 'direct' : 'base' };
  }

  const next = new Set(ancestors).add(m.number);
  const r = m.recipes[recipe];
  return {
    ...node,
    recipe,
    recipeKind: r.kind,
    parents: r.parents.map((p, j) => planIngredient(book, p, `${id}/r${recipe}/p${j}`, next, options)),
  };
}

function planIngredient(book, p, id, ancestors, options) {
  if (p.kind === 'family') {
    return { id, kind: 'family', name: p.name, family: p.name, rank: p.rank ?? '', recipe: DIRECT, leaf: 'family' };
  }
  const entry = p.number ? book.get(p.number) : undefined;
  if (!entry) {
    return { id, kind: 'unknown', name: p.name, recipe: DIRECT, leaf: 'unknown' };
  }
  return planMonster(book, entry, id, ancestors, options, false);
}

function summary(m) {
  const { recipes, ...rest } = m;
  return rest;
}

export function isStep(node) {
  return node.recipe !== DIRECT;
}

// stepKey identifies interchangeable steps: same monster, same recipe.
export function stepKey(node) {
  return `${node.number}:${node.recipe}`;
}

// leafKey identifies interchangeable leaves.
export function leafKey(node) {
  if (node.kind === 'family') {
    return node.rank ? `family:${node.family}:${node.rank}` : `family:${node.family}`;
  }
  return node.number ? `monster:${node.number}` : `unknown:${node.name}`;
}

// evaluate summarizes progress. done holds completed step ids; a completed
// step covers everything beneath it, since that monster is already made.
export function evaluate(plan, done) {
  const doneSet = done instanceof Set ? done : new Set(done);
  const result = { total: 0, completed: 0, ready: [], waiting: [], inHand: [], gather: [], complete: false };
  if (!plan) {
    return result;
  }
  const gather = new Map();

  const walk = (node, covered) => {
    if (!isStep(node)) {
      if (!covered) {
        const key = leafKey(node);
        const g = gather.get(key) ?? { key, node, count: 0 };
        g.count += 1;
        gather.set(key, g);
      }
      return;
    }
    result.total += 1;
    const isDone = doneSet.has(node.id);
    if (covered || isDone) {
      result.completed += 1;
    }
    if (isDone && !covered) {
      result.inHand.push(node);
    }
    if (!covered && !isDone) {
      const childSteps = node.parents.filter(isStep);
      const readyNow = childSteps.every((c) => doneSet.has(c.id));
      (readyNow ? result.ready : result.waiting).push(node);
    }
    for (const p of node.parents) {
      walk(p, covered || isDone);
    }
  };
  walk(plan, false);

  result.gather = [...gather.values()];
  result.complete = doneSet.has(plan.id) || !isStep(plan);
  return result;
}

// groupSteps merges interchangeable steps, keeping first-seen order. Each
// group lists its step ids and how many of that monster are already made
// and waiting to be used.
export function groupSteps(steps, inHand = []) {
  const groups = new Map();
  for (const node of steps) {
    const key = stepKey(node);
    const g = groups.get(key) ?? { key, node, ids: [], made: 0 };
    g.ids.push(node.id);
    groups.set(key, g);
  }
  for (const node of inHand) {
    const g = groups.get(stepKey(node));
    if (g) {
      g.made += 1;
    }
  }
  return [...groups.values()];
}

// stepIds lists every step id in a plan.
export function stepIds(plan) {
  const ids = new Set();
  const walk = (node) => {
    if (isStep(node)) {
      ids.add(node.id);
      node.parents.forEach(walk);
    }
  };
  if (plan) {
    walk(plan);
  }
  return ids;
}

// prune drops completed ids that no longer exist in the plan (for example
// after switching a recipe), keeping the order used for undo.
export function prune(plan, done) {
  const ids = stepIds(plan);
  return done.filter((id) => ids.has(id));
}

// recipeOptions lists the ways a monster can be made in the plan.
export function recipeOptions(entry, { isRoot = false } = {}) {
  const recipes = entry.monster.recipes ?? [];
  const options = recipes.map((r, i) => ({ value: i, recipe: r }));
  if (!isRoot && obtainableDirectly(entry.monster)) {
    options.push({ value: DIRECT });
  }
  return options;
}

// Tracked monsters are saved as one list:
//   { v, open, items: [{ target, choices, done, breakDown }] }
// open is the target whose checklist is expanded, or null.

export function newTracked(target) {
  return { target, choices: {}, done: [], breakDown: true };
}

// track adds target to the list (once) and returns a new list.
export function track(items, target) {
  if (items.some((t) => t.target === target)) {
    return items;
  }
  return [...items, newTracked(target)];
}

export function untrack(items, target) {
  return items.filter((t) => t.target !== target);
}

// updateTracked replaces one tracked monster via update(item).
export function updateTracked(items, target, update) {
  return items.map((t) => (t.target === target ? update(t) : t));
}

export function serialize({ open = null, items = [] }) {
  return JSON.stringify({ v: SAVE_VERSION, open, items });
}

// restore parses saved tracking, dropping anything malformed so a bad saved
// value can't break the page.
export function restore(raw) {
  const empty = { open: null, items: [] };
  let data;
  try {
    data = JSON.parse(raw);
  } catch {
    return empty;
  }
  if (!data || data.v !== SAVE_VERSION || !Array.isArray(data.items)) {
    return empty;
  }
  const items = [];
  for (const raw of data.items) {
    const item = restoreItem(raw);
    if (item && !items.some((t) => t.target === item.target)) {
      items.push(item);
    }
  }
  const open = items.some((t) => t.target === data.open) ? data.open : null;
  return { open, items };
}

function restoreItem(data) {
  if (!data || !Number.isInteger(data.target) || data.target < 1) {
    return null;
  }
  const choices = {};
  for (const [k, v] of Object.entries(data.choices ?? {})) {
    if (/^\d+$/.test(k) && Number.isInteger(v) && v >= DIRECT) {
      choices[k] = v;
    }
  }
  const done = Array.isArray(data.done) ? data.done.filter((id) => typeof id === 'string' && id.startsWith(ROOT)) : [];
  return { target: data.target, choices, done, breakDown: data.breakDown !== false };
}
