// Renders the Tracking tab: one row per tracked monster, with the open one
// expanded into a checklist of what to gather and synthesize next.

import { clear, el } from './dom.js';
import {
  familyName, imageSrc, recipeShort, recipeText, unconfirmed,
} from './format.js';
import { DIRECT, ROOT, groupSteps, recipeOptions } from './lineage.js';

function icon(url, size) {
  return url
    ? el('img', { class: 'icon', src: imageSrc(url), alt: '', width: size, height: size, loading: 'lazy' })
    : el('span', { class: 'icon', style: `width:${size}px;height:${size}px`, 'aria-hidden': 'true' });
}

function progressBar(completed, total, label) {
  const pct = total ? Math.round((completed / total) * 100) : 100;
  return el('div', { class: 'progress', role: 'progressbar', 'aria-valuemin': 0, 'aria-valuemax': total, 'aria-valuenow': completed, 'aria-label': label },
    el('span', { class: 'progress-fill', style: `width:${pct}%` }));
}

// howToGet explains where a gathered monster comes from.
function howToGet(node) {
  if (node.kind === 'family') {
    return node.rank ? `Any ${node.rank}-rank monster from this family` : 'Any monster from this family';
  }
  if (node.kind === 'unknown') {
    return 'Not in the monster list';
  }
  const m = node.monster;
  const ways = [];
  if (m.scoutable) {
    ways.push(m.habitat?.field ? `Scout in ${m.habitat.field}` : 'Scout it');
  }
  if (m.eggType) {
    ways.push(`Hatch a ${m.eggType} egg`);
  }
  if (node.leaf === 'loop') {
    ways.push('Its recipe needs itself, so get one another way');
  }
  if (ways.length) {
    return ways.join(' or ');
  }
  if (unconfirmed(m, 'scouting') || unconfirmed(m, 'recipes')) {
    return "game8 hasn't confirmed how to get it yet";
  }
  return 'Check game8 for how to get it';
}

function optionLabel(option) {
  if (option.value === DIRECT) {
    return 'Scout or hatch it instead';
  }
  return `${recipeShort(option.recipe.kind)}: ${recipeText(option.recipe.parents)}`;
}

function recipePicker(item, entry, node, handlers) {
  const options = recipeOptions(entry, { isRoot: node.id === ROOT });
  if (options.length < 2) {
    return null;
  }
  const select = el('select', {
    'aria-label': `Recipe for ${node.name}`,
    onchange: (e) => handlers.onChoice(item.target, node.number, Number(e.target.value)),
  }, options.map((o) => el('option', { value: o.value, selected: o.value === node.recipe }, optionLabel(o))));
  return el('label', { class: 'step-recipe' }, el('span', {}, 'Recipe'), select);
}

function gatherList(item, book, gather, handlers) {
  const { hrefs } = handlers;
  return el('ul', { class: 'gather' }, gather.map(({ node, count }) => {
    const entry = node.number ? book.get(node.number) : null;
    const name = node.kind === 'family'
      ? el('a', { href: hrefs.family(node.family, node.rank) }, familyName(node.family, node.rank))
      : node.number ? el('a', { href: hrefs.monster(node.number) }, node.name) : el('span', {}, node.name);
    const synthesize = node.leaf === 'direct' && entry
      ? el('button', {
        type: 'button',
        class: 'link-button',
        onclick: () => handlers.onChoice(item.target, node.number, entry.best),
      }, 'Synthesize it instead')
      : null;
    return el('li', { class: 'gather-item' },
      el('span', { class: 'count' }, `${count}×`),
      node.monster ? icon(node.monster.imageUrl, 28) : el('span', { class: 'icon family-icon', 'aria-hidden': 'true' }),
      el('div', { class: 'gather-text' }, name, el('p', { class: 'hint' }, howToGet(node)), synthesize));
  }));
}

// Long gather lists collapse so the next synthesis stays in view.
const GATHER_OPEN_LIMIT = 8;

function gatherSection(item, book, gather, handlers) {
  if (!gather.length) {
    return el('div', {},
      el('h3', { class: 'tracked-heading' }, 'Gather'),
      el('p', { class: 'hint' }, 'You have everything you need.'));
  }
  const total = gather.reduce((n, g) => n + g.count, 0);
  const title = gather.length > 1 ? `Gather (${total} monsters, ${gather.length} kinds)` : `Gather (${total})`;
  return el('details', { class: 'tracked-gather', open: gather.length <= GATHER_OPEN_LIMIT },
    el('summary', { class: 'tracked-heading' }, title),
    gatherList(item, book, gather, handlers));
}

function pips(made, needed) {
  return el('span', { class: 'pips', 'aria-label': `${made} of ${needed} made` },
    Array.from({ length: needed }, (_, i) => el('span', { class: i < made ? 'pip pip-made' : 'pip' })));
}

function stepCard(item, book, group, handlers) {
  const { node, ids, made } = group;
  const needed = ids.length + made;
  const entry = book.get(node.number);
  const parts = [];
  node.parents.forEach((p, i) => {
    if (i > 0) {
      parts.push(el('span', { class: 'plus', 'aria-hidden': 'true' }, '+'));
    }
    parts.push(el('span', { class: p.kind === 'family' ? 'chip chip-family' : 'chip' },
      p.monster ? icon(p.monster.imageUrl, 20) : null,
      p.kind === 'family' ? familyName(p.family, p.rank) : p.name));
  });

  return el('li', { class: `step recipe-${node.recipeKind}` },
    el('button', {
      type: 'button',
      class: 'step-button',
      onclick: () => handlers.onDone(item.target, ids[0]),
    },
    el('span', { class: 'step-head' },
      icon(node.monster.imageUrl, 32),
      el('span', { class: 'step-name' }, node.name),
      needed > 1 ? pips(made, needed) : null),
    el('span', { class: 'recipe-parts' }, parts),
    el('span', { class: 'step-action' }, needed > 1 ? `Tap when you've made one (${made} of ${needed})` : 'Tap when synthesized')),
    entry ? recipePicker(item, entry, node, handlers) : null);
}

function waitingList(item, book, groups, handlers) {
  return el('ul', { class: 'waiting' }, groups.map(({ node, ids }) => {
    const entry = book.get(node.number);
    return el('li', {},
      el('p', { class: 'waiting-name' }, icon(node.monster.imageUrl, 24), `${ids.length > 1 ? `${ids.length}× ` : ''}${node.name}`),
      el('p', { class: 'hint' }, `From ${recipeText(node.parents)}`),
      entry ? recipePicker(item, entry, node, handlers) : null);
  }));
}

function checklist(view, handlers) {
  const { item, book, plan, state } = view;
  const target = book.get(item.target).monster;
  const body = el('div', { class: 'tracked-body' });

  if (state.complete) {
    body.append(el('p', { class: 'tracked-complete' }, `You've made ${target.name}!`));
  } else {
    const ready = groupSteps(state.ready, state.inHand);
    const waiting = groupSteps(state.waiting);
    body.append(
      el('label', { class: 'switch' },
        el('input', {
          type: 'checkbox',
          checked: item.breakDown,
          onchange: (e) => handlers.onBreakDown(item.target, e.target.checked),
        }),
        'Break down monsters I can scout'),
      gatherSection(item, book, state.gather, handlers),
      el('h3', { class: 'tracked-heading' }, 'Synthesize next'),
      el('ol', { class: 'steps' }, ready.map((g) => stepCard(item, book, g, handlers))),
      ...(waiting.length
        ? [el('details', { class: 'tracked-later' },
          el('summary', {}, `Later (${waiting.reduce((n, g) => n + g.ids.length, 0)})`),
          waitingList(item, book, waiting, handlers))]
        : []),
    );
  }

  body.append(el('div', { class: 'tracked-actions' },
    item.done.length
      ? el('button', { type: 'button', class: 'button', onclick: () => handlers.onUndo(item.target) }, 'Undo last step')
      : null,
    el('a', { class: 'button', href: handlers.hrefs.monster(item.target) }, 'Show graph'),
    item.done.length
      ? el('button', { type: 'button', class: 'button', onclick: () => handlers.onReset(item.target) }, 'Start over')
      : null,
    el('button', { type: 'button', class: 'button', onclick: () => handlers.onRemove(item.target) }, 'Stop tracking')));

  return body;
}

function row(view, open, handlers) {
  const { item, book, state, error } = view;
  const entry = book?.get(item.target);
  const name = entry?.monster.name ?? `Monster #${item.target}`;
  let status = 'Loading…';
  if (error) {
    status = `Couldn't load: ${error}`;
  } else if (state?.complete) {
    status = 'Done!';
  } else if (state) {
    status = `${state.completed} of ${state.total} syntheses`;
  }
  const readyCount = state && !state.complete ? state.ready.length : 0;

  const li = el('li', { class: `tracked${open ? ' tracked-open' : ''}` },
    el('button', {
      type: 'button',
      class: 'tracked-row',
      'aria-expanded': String(open),
      onclick: () => handlers.onToggle(item.target),
    },
    icon(entry?.monster.imageUrl, 36),
    el('span', { class: 'tracked-summary' },
      el('span', { class: 'tracked-name' }, name),
      el('span', { class: 'hint' }, status),
      state ? progressBar(state.completed, state.total, `${name} progress`) : null),
    readyCount ? el('span', { class: 'ready-badge', title: 'Syntheses you can do now' }, `${readyCount} ready`) : null));

  if (open && state) {
    li.append(checklist(view, handlers));
  } else if (open && error) {
    li.append(el('div', { class: 'tracked-body' },
      el('button', { type: 'button', class: 'button', onclick: () => handlers.onRemove(item.target) }, 'Stop tracking')));
  }
  return li;
}

// renderTracker draws the tab. views has one entry per tracked monster:
// { item, book, plan, state, error }. handlers.hrefs builds links for the
// current game: monster(number) and family(name, rank).
export function renderTracker(container, { views, open }, handlers) {
  clear(container);
  if (!views.length) {
    container.append(
      el('p', { class: 'tracker-empty' }, 'Track a monster to get a step-by-step checklist for making it.'),
      el('p', { class: 'hint' }, 'Open any monster that can be synthesized and choose "Track this monster".'),
    );
    return;
  }
  container.append(el('ul', { class: 'tracked-list' }, views.map((v) => row(v, v.item.target === open, handlers))));
}
