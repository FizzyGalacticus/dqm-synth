// Page wiring: search, browsing, the synthesis graph and the detail panel.

import { createApi } from './api.js';
import { clear, el } from './dom.js';
import {
  RANKS, habitatRows, imageSrc, ingredientName, obtainMethods, recipeName, statusText,
} from './format.js';
import { createGraph } from './graph.js';
import {
  buildPlan, createBook, evaluate, prune, restore, serialize, track, untrack, updateTracked,
} from './lineage.js';
import { familyHash, monsterHash, parseHash } from './router.js';
import { createTapGuard } from './taps.js';
import { renderTracker } from './tracker.js';
import { ROOT_ID, canCollapse, collapse, graft, nodeAt, toElements } from './tree.js';

const api = createApi();
const $ = (id) => document.getElementById(id);

const state = {
  tree: null,
  rootNumber: null,
  depth: 2,
  direction: 'vertical',
  rank: '',
  family: '',
  selectedId: null,
  detailToken: 0,
};

let graph;
const tapGuard = createTapGuard();

// ---------------------------------------------------------------- helpers

function icon(url, size = 32) {
  if (!url) {
    return el('span', { class: 'icon icon-missing', style: `width:${size}px;height:${size}px`, 'aria-hidden': 'true' });
  }
  return el('img', {
    class: 'icon',
    src: imageSrc(url),
    alt: '',
    width: size,
    height: size,
    loading: 'lazy',
    onerror: (e) => e.target.classList.add('icon-missing'),
  });
}

function rankBadge(rank) {
  return el('span', { class: `rank rank-${rank}`, title: `Rank ${rank}` }, rank);
}

function monsterLink(m, { current = false } = {}) {
  return el('a', { class: 'monster-link', href: monsterHash(m.number), 'aria-current': current ? 'true' : null },
    icon(m.imageUrl, 28), el('span', { class: 'monster-link-name' }, m.name), rankBadge(m.rank));
}

function ingredientChip(p) {
  if (p.kind === 'family') {
    return el('a', { class: 'chip chip-family', href: familyHash(p.name) }, ingredientName(p));
  }
  if (!p.monster) {
    return el('span', { class: 'chip chip-unknown' }, p.name);
  }
  return el('a', { class: 'chip', href: monsterHash(p.monster.number) }, icon(p.monster.imageUrl, 20), p.monster.name);
}

function recipeBlock(kind, parents, title) {
  const parts = [];
  parents.forEach((p, i) => {
    if (i > 0) {
      parts.push(el('span', { class: 'plus', 'aria-hidden': 'true' }, '+'));
    }
    parts.push(ingredientChip(p));
  });
  return el('li', { class: `recipe recipe-${kind}` },
    el('p', { class: 'recipe-title' }, title ?? recipeName(kind)),
    el('div', { class: 'recipe-parts' }, parts));
}

function showError(message) {
  const box = $('graph-error');
  box.textContent = message;
  box.hidden = !message;
}

// ---------------------------------------------------------------- graph

async function loadTree(number) {
  showError('');
  try {
    const tree = await api.tree(number, state.depth);
    state.tree = tree;
    state.rootNumber = number;
    state.selectedId = ROOT_ID;
    $('stage-empty').hidden = true;
    // The legend has done its job once a graph is on screen; keep it one
    // tap away instead of covering nodes.
    $('legend').open = false;
    graph.render(toElements(tree), { selectId: ROOT_ID });
  } catch (err) {
    showError(`Couldn't load that synthesis tree: ${err.message}`);
  }
}

async function expand(id, number) {
  // Ignore taps until the new parents have loaded and settled into place.
  graph.setBusy(true);
  try {
    const subtree = await api.tree(number, 1);
    state.tree = graft(state.tree, id, subtree);
    graph.render(toElements(state.tree), { focusId: id, selectId: id });
    refreshDetailActions(id);
  } catch (err) {
    showError(`Couldn't show those recipes: ${err.message}`);
  } finally {
    graph.setBusy(false);
  }
}

function hideRecipes(id) {
  state.tree = collapse(state.tree, id);
  graph.render(toElements(state.tree), { focusId: id, selectId: id });
  refreshDetailActions(id);
}

function onMonsterNode(data) {
  state.selectedId = data.id;
  if (data.expandable) {
    tapGuard.noteExpand(data.id);
    expand(data.id, data.number);
  }
  showMonster(data.number, data.id);
}

// Double-tapping an expanded monster hides its recipes again.
function onMonsterDoubleTap(data) {
  if (tapGuard.expandedBySameGesture(data.id) || !canCollapse(state.tree, data.id)) {
    return;
  }
  hideRecipes(data.id);
}

function onFamilyNode(data) {
  state.selectedId = data.id;
  showFamily(data.family);
}

// ---------------------------------------------------------------- detail panel

function detailActions(nodeId) {
  const actions = el('div', { class: 'detail-actions', id: 'detail-actions' });
  const node = nodeId ? nodeAt(state.tree, nodeId) : null;
  if (!node?.monster) {
    return actions;
  }
  if (nodeId !== ROOT_ID) {
    actions.append(el('a', { class: 'button', href: monsterHash(node.monster.number) }, 'Center graph on this monster'));
  }
  if (canCollapse(state.tree, nodeId)) {
    actions.append(el('button', { type: 'button', class: 'button', onclick: () => hideRecipes(nodeId) }, 'Hide its recipes'));
  } else if (node.expandable) {
    actions.append(el('button', { type: 'button', class: 'button', onclick: () => expand(nodeId, node.monster.number) }, 'Show its recipes'));
  }
  return actions;
}

function refreshDetailActions(nodeId) {
  const current = $('detail-actions');
  if (current && state.selectedId === nodeId) {
    current.replaceWith(detailActions(nodeId));
  }
}

function openDetail(...children) {
  const panel = clear($('detail'));
  panel.append(
    el('button', { type: 'button', class: 'detail-close', 'aria-label': 'Close details', onclick: () => { panel.hidden = true; } }, '×'),
    ...children.filter(Boolean),
  );
  panel.hidden = false;
  panel.scrollTop = 0;
}

async function showMonster(number, nodeId) {
  const token = ++state.detailToken;
  let data;
  try {
    data = await api.monster(number);
  } catch (err) {
    showError(`Couldn't load that monster: ${err.message}`);
    return;
  }
  if (token !== state.detailToken) {
    return;
  }

  const { monster: m, recipes, usedIn } = data;
  const methods = obtainMethods(m, recipes.length);
  const habitat = habitatRows(m.habitat);

  openDetail(
    el('div', { class: 'detail-head' },
      icon(m.imageUrl, 64),
      el('div', {},
        el('h2', { class: 'detail-name' }, m.name),
        el('p', { class: 'detail-sub' },
          el('span', {}, `No. ${m.number}`), rankBadge(m.rank),
          m.family ? el('a', { href: familyHash(m.family) }, m.family) : null))),
    detailActions(nodeId),
    recipes.length ? trackButton(m.number) : null,

    el('h3', { class: 'window-title' }, 'How to get it'),
    methods.length ? el('p', {}, methods.join(', ')) : el('p', { class: 'muted' }, 'game8 lists no way to obtain this monster yet.'),
    habitat.length
      ? el('dl', { class: 'facts' }, habitat.flatMap(([k, v]) => [el('dt', {}, k), el('dd', {}, v)]))
      : null,

    el('h3', { class: 'window-title' }, recipes.length > 1 ? `Ways to make it (${recipes.length})` : 'Ways to make it'),
    recipes.length
      ? el('ol', { class: 'recipes' }, recipes.map((r) => recipeBlock(r.kind, r.parents)))
      : el('p', { class: 'muted' }, 'It can’t be synthesized.'),

    el('h3', { class: 'window-title' }, usedIn.length ? `Used to make (${usedIn.length})` : 'Used to make'),
    usedIn.length
      ? el('ul', { class: 'recipes' }, usedIn.map((u) => recipeBlock(u.kind, u.parents, `${u.child.name}, by ${recipeName(u.kind).toLowerCase()}`)))
      : el('p', { class: 'muted' }, 'No recipe uses this monster as a parent.'),

    m.url ? el('a', { class: 'external', href: m.url, target: '_blank', rel: 'noopener noreferrer' }, 'Read the full game8 entry') : null,
  );
}

async function showFamily(name) {
  const token = ++state.detailToken;
  let data;
  try {
    data = await api.family(name);
  } catch (err) {
    showError(`Couldn't load that family: ${err.message}`);
    return;
  }
  if (token !== state.detailToken) {
    return;
  }
  openDetail(
    el('div', { class: 'detail-head' },
      data.family.imageUrl ? icon(data.family.imageUrl, 64) : null,
      el('div', {},
        el('h2', { class: 'detail-name' }, data.family.name),
        el('p', { class: 'detail-sub' }, `${data.family.count} monsters`))),
    el('p', {}, 'A family synthesis slot accepts any one of these monsters.'),
    el('ul', { class: 'monster-list' }, data.members.map((m) => el('li', {}, monsterLink(m)))),
  );
}

// ---------------------------------------------------------------- search

function setupSearch() {
  const input = $('search-input');
  const list = $('search-results');
  let results = [];
  let active = -1;
  let timer;
  let token = 0;

  function close() {
    list.hidden = true;
    input.setAttribute('aria-expanded', 'false');
    input.removeAttribute('aria-activedescendant');
    active = -1;
  }

  function highlight(index) {
    active = index;
    [...list.children].forEach((li, i) => li.setAttribute('aria-selected', String(i === index)));
    if (index >= 0) {
      input.setAttribute('aria-activedescendant', `search-option-${index}`);
      list.children[index]?.scrollIntoView({ block: 'nearest' });
    }
  }

  function pick(m) {
    close();
    input.value = '';
    location.hash = monsterHash(m.number);
    input.blur();
  }

  function render() {
    clear(list);
    if (!results.length) {
      list.append(el('li', { class: 'search-empty' }, `No monster matches “${input.value.trim()}”. Try part of the name.`));
    }
    results.forEach((m, i) => {
      list.append(el('li', {
        id: `search-option-${i}`,
        role: 'option',
        'aria-selected': 'false',
        onmousedown: (e) => { e.preventDefault(); pick(m); },
        onmousemove: () => highlight(i),
      }, icon(m.imageUrl, 28), el('span', { class: 'monster-link-name' }, m.name), rankBadge(m.rank)));
    });
    list.hidden = false;
    input.setAttribute('aria-expanded', 'true');
    highlight(results.length ? 0 : -1);
  }

  async function run() {
    const q = input.value.trim();
    if (!q) {
      close();
      return;
    }
    const mine = ++token;
    try {
      const found = await api.search({ q, limit: 12 });
      if (mine === token) {
        results = found;
        render();
      }
    } catch (err) {
      showError(`Search failed: ${err.message}`);
    }
  }

  input.addEventListener('input', () => {
    clearTimeout(timer);
    timer = setTimeout(run, 120);
  });
  input.addEventListener('keydown', (e) => {
    if (list.hidden) {
      return;
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      highlight(Math.min(active + 1, results.length - 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      highlight(Math.max(active - 1, 0));
    } else if (e.key === 'Enter' && results[active]) {
      e.preventDefault();
      pick(results[active]);
    } else if (e.key === 'Escape') {
      close();
    }
  });
  input.addEventListener('blur', close);
  document.addEventListener('keydown', (e) => {
    if (e.key === '/' && document.activeElement !== input && !(e.target instanceof HTMLInputElement)) {
      e.preventDefault();
      input.focus();
    }
  });
}

// ---------------------------------------------------------------- browse

async function loadBrowse() {
  const list = $('browse-list');
  try {
    const monsters = await api.search({ rank: state.rank, family: state.family, limit: 1000 });
    const current = parseHash(location.hash);
    clear(list).append(...monsters.map((m) => el('li', {},
      monsterLink(m, { current: current.view === 'monster' && current.number === m.number }))));
    if (!monsters.length) {
      list.append(el('li', { class: 'muted' }, 'No monsters match both filters.'));
    }
  } catch (err) {
    clear(list).append(el('li', { class: 'muted' }, `Couldn't load the list: ${err.message}`));
  }
}

function markCurrent() {
  const current = parseHash(location.hash);
  for (const a of $('browse-list').querySelectorAll('a')) {
    const isCurrent = current.view === 'monster' && a.getAttribute('href') === monsterHash(current.number);
    if (isCurrent) {
      a.setAttribute('aria-current', 'true');
    } else {
      a.removeAttribute('aria-current');
    }
  }
}

function setupBrowse() {
  const ranks = $('rank-filter');
  const buttons = ['', ...RANKS].map((rank) => el('button', {
    type: 'button',
    class: rank ? `rank-button rank-${rank}` : 'rank-button',
    'aria-pressed': String(rank === state.rank),
    onclick: () => {
      state.rank = rank;
      buttons.forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.rank === rank)));
      loadBrowse();
    },
    dataset: { rank },
  }, rank || 'All'));
  ranks.append(...buttons);

  $('family-filter').addEventListener('change', (e) => {
    state.family = e.target.value;
    loadBrowse();
  });
}

async function loadFamilies() {
  try {
    const families = await api.families();
    $('family-filter').append(...families.map((f) => el('option', { value: f.name }, `${f.name} (${f.count})`)));
  } catch {
    // The filter simply stays at "Every family".
  }
}

async function loadQuickPicks() {
  try {
    const top = await api.search({ rank: 'X' });
    clear($('quick-picks')).append(...top.map((m) => monsterLink(m)));
  } catch {
    // Quick picks are optional.
  }
}

async function loadStatus() {
  try {
    $('status').textContent = statusText(await api.status());
  } catch {
    $('status').textContent = 'Can’t reach the server.';
  }
}

// ---------------------------------------------------------------- tracking

// Tracked monsters live in this browser's localStorage. Each one's lineage
// (every monster and recipe it could need) is fetched once per page load.
const TRACKING_KEY = 'dqm-synth:tracking';
const tracking = {
  open: null,
  items: [],
  books: new Map(),
  errors: new Map(),
  loading: new Set(),
};

function loadTracking() {
  try {
    Object.assign(tracking, restore(localStorage.getItem(TRACKING_KEY)));
  } catch {
    // Storage can be unavailable (private windows, blocked site data).
  }
}

function saveTracking() {
  try {
    localStorage.setItem(TRACKING_KEY, serialize(tracking));
  } catch {
    // Tracking still works for this visit.
  }
}

async function loadBook(target) {
  tracking.loading.add(target);
  try {
    tracking.books.set(target, createBook(await api.lineage(target)));
    tracking.errors.delete(target);
  } catch (err) {
    tracking.errors.set(target, err.message);
  } finally {
    tracking.loading.delete(target);
    renderTracking();
  }
}

function trackingViews() {
  return tracking.items.map((item) => {
    const book = tracking.books.get(item.target);
    if (!book) {
      if (!tracking.errors.has(item.target) && !tracking.loading.has(item.target)) {
        loadBook(item.target);
      }
      return { item, error: tracking.errors.get(item.target) };
    }
    const plan = buildPlan(book, item.target, item);
    const done = prune(plan, item.done);
    let current = item;
    if (done.length !== item.done.length) {
      // A recipe change replaced part of the plan; drop its old progress.
      current = { ...item, done };
      tracking.items = updateTracked(tracking.items, item.target, () => current);
      saveTracking();
    }
    return { item: current, book, plan, state: evaluate(plan, done) };
  });
}

function renderTracking() {
  renderTracker($('tracker'), { views: trackingViews(), open: tracking.open }, trackingHandlers);
  $('tracking-count').textContent = tracking.items.length ? ` (${tracking.items.length})` : '';
  refreshTrackButton();
}

function changeTracked(target, update) {
  tracking.items = updateTracked(tracking.items, target, update);
  saveTracking();
  renderTracking();
}

const trackingHandlers = {
  onToggle(target) {
    tracking.open = tracking.open === target ? null : target;
    tracking.errors.delete(target);
    saveTracking();
    renderTracking();
  },
  onDone(target, id) {
    changeTracked(target, (t) => ({ ...t, done: t.done.includes(id) ? t.done : [...t.done, id] }));
  },
  onUndo(target) {
    changeTracked(target, (t) => ({ ...t, done: t.done.slice(0, -1) }));
  },
  onChoice(target, number, value) {
    changeTracked(target, (t) => ({ ...t, choices: { ...t.choices, [number]: value } }));
  },
  onBreakDown(target, breakDown) {
    changeTracked(target, (t) => ({ ...t, breakDown }));
  },
  onReset(target) {
    const name = tracking.books.get(target)?.get(target)?.monster.name ?? 'this monster';
    if (window.confirm(`Start ${name} over? Your recipe choices are kept.`)) {
      changeTracked(target, (t) => ({ ...t, done: [] }));
    }
  },
  onRemove(target) {
    const item = tracking.items.find((t) => t.target === target);
    const name = tracking.books.get(target)?.get(target)?.monster.name ?? 'this monster';
    if (item?.done.length && !window.confirm(`Stop tracking ${name}? Its progress will be lost.`)) {
      return;
    }
    tracking.items = untrack(tracking.items, target);
    if (tracking.open === target) {
      tracking.open = null;
    }
    saveTracking();
    renderTracking();
  },
};

function startTracking(number) {
  tracking.items = track(tracking.items, number);
  tracking.open = number;
  saveTracking();
  selectTab('tracking');
  renderTracking();
}

function trackButton(number) {
  const tracked = tracking.items.some((t) => t.target === number);
  return el('button', {
    type: 'button',
    id: 'track-button',
    class: tracked ? 'button track-button' : 'button track-button track-button-start',
    dataset: { number },
    onclick: () => (tracked ? trackingHandlers.onRemove(number) : startTracking(number)),
  }, tracked ? 'Stop tracking' : 'Track this monster');
}

function refreshTrackButton() {
  const current = $('track-button');
  if (current) {
    current.replaceWith(trackButton(Number(current.dataset.number)));
  }
}

function selectTab(name) {
  for (const [tab, panel] of [['tab-list', 'panel-list'], ['tab-tracking', 'panel-tracking']]) {
    const selected = tab === `tab-${name}`;
    $(tab).setAttribute('aria-selected', String(selected));
    $(tab).tabIndex = selected ? 0 : -1;
    $(panel).hidden = !selected;
  }
}

function setupTabs() {
  $('tab-list').addEventListener('click', () => selectTab('list'));
  $('tab-tracking').addEventListener('click', () => selectTab('tracking'));
  $('tab-list').parentElement.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
      const next = document.activeElement === $('tab-list') ? 'tracking' : 'list';
      selectTab(next);
      $(`tab-${next}`).focus();
    }
  });
  // Keep other open tabs of the app in sync.
  window.addEventListener('storage', (e) => {
    if (e.key === TRACKING_KEY) {
      loadTracking();
      renderTracking();
    }
  });
}

// ---------------------------------------------------------------- toolbar & routing

function setupToolbar() {
  $('depth').addEventListener('change', (e) => {
    state.depth = Number(e.target.value);
    if (state.rootNumber) {
      loadTree(state.rootNumber);
    }
  });
  $('direction').addEventListener('click', (e) => {
    state.direction = state.direction === 'vertical' ? 'horizontal' : 'vertical';
    e.currentTarget.setAttribute('aria-pressed', String(state.direction === 'horizontal'));
    graph.setDirection(state.direction);
  });
  $('fit').addEventListener('click', () => graph.fit());
  $('zoom-in').addEventListener('click', () => graph.zoom(1.25));
  $('zoom-out').addEventListener('click', () => graph.zoom(0.8));
  let resizeTimer;
  new ResizeObserver(() => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => graph.resize(), 60);
  }).observe($('graph'));
}

function route() {
  const r = parseHash(location.hash);
  markCurrent();
  if (r.view === 'monster') {
    if (r.number !== state.rootNumber) {
      loadTree(r.number);
    }
    state.selectedId = ROOT_ID;
    showMonster(r.number, ROOT_ID);
    return;
  }
  if (r.view === 'family') {
    showFamily(r.name);
    return;
  }
  state.rootNumber = null;
  state.tree = null;
  graph.clear();
  $('stage-empty').hidden = false;
  $('detail').hidden = true;
}

async function init() {
  try {
    await document.fonts.load('14px DotGothic16');
  } catch {
    // Canvas labels fall back to monospace.
  }
  graph = createGraph($('graph'), {
    onMonster: onMonsterNode,
    onMonsterDoubleTap,
    onFamily: onFamilyNode,
  });
  setupSearch();
  setupBrowse();
  setupToolbar();
  setupTabs();
  loadTracking();
  renderTracking();
  window.addEventListener('hashchange', route);

  loadStatus();
  setInterval(loadStatus, 5 * 60 * 1000);
  loadFamilies();
  loadQuickPicks();
  await loadBrowse();
  route();
}

init();
