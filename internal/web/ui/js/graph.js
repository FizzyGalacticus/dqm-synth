// Cytoscape rendering of synthesis trees. The style and positioning helpers
// are pure so they can be tested; createGraph needs the browser global
// `cytoscape` from the vendored script.

import { imageSrc } from './format.js';
import { SIZES, treeLayout } from './layout.js';
import { createInputLock } from './taps.js';

export const FONT = 'DotGothic16, ui-monospace, monospace';

export const RANK_COLORS = {
  G: '#a3a8bd',
  F: '#7ddc7a',
  E: '#4fd1c5',
  D: '#5aa9ff',
  C: '#b198ff',
  B: '#ff8fb1',
  A: '#ff9d4d',
  S: '#ffd84a',
  X: '#ff5c5c',
};

export const RECIPE_COLORS = {
  family: '#7fd1ff',
  special: '#ffd84a',
  quadruple: '#ff7ad9',
};

const WINDOW = '#000000';
const INK = '#ffffff';
const MUTED = '#8f88c4';
const CURSOR = '#ffd84a';

// graphStyle builds the stylesheet. Edges always leave and enter nodes along
// the layout direction, so their sideways runs fall in the empty gap between
// rows (or columns) instead of passing behind other nodes.
export function graphStyle(direction = 'vertical') {
  const style = [
    {
      selector: 'node',
      style: {
        'font-family': FONT,
        color: INK,
        'text-wrap': 'wrap',
        'text-valign': 'center',
        'text-halign': 'center',
        'background-color': WINDOW,
        'border-color': INK,
        'border-width': 3,
      },
    },
    {
      selector: 'node[kind = "monster"]',
      style: {
        shape: 'round-rectangle',
        width: SIZES.monster.w,
        height: SIZES.monster.h,
        label: 'data(label)',
        'font-size': 14,
        'line-height': 1.3,
        'text-max-width': 140,
        'text-justification': 'left',
        'text-margin-x': 26,
        'background-image': 'data(image)',
        'background-width': 48,
        'background-height': 48,
        'background-position-x': 10,
        'background-position-y': '50%',
        'background-clip': 'none',
        'background-image-smoothing': 'no',
      },
    },
    {
      selector: 'node[kind = "monster"][!image]',
      style: { 'text-margin-x': 0, 'text-justification': 'center' },
    },
    {
      selector: 'node[?root]',
      style: { 'border-width': 5, width: SIZES.root.w, height: SIZES.root.h, 'font-size': 16 },
    },
    {
      selector: 'node[?expandable]',
      style: { 'border-style': 'dashed', 'border-color': CURSOR },
    },
    {
      selector: 'node[?cycle]',
      style: { 'border-style': 'dotted', 'border-color': MUTED, color: MUTED },
    },
    {
      selector: 'node[kind = "family"]',
      style: {
        shape: 'round-hexagon',
        width: SIZES.family.w,
        height: SIZES.family.h,
        label: 'data(label)',
        'font-size': 14,
        'text-max-width': 160,
        'border-style': 'double',
        'border-width': 6,
      },
    },
    {
      selector: 'node[kind = "unknown"]',
      style: {
        shape: 'round-rectangle',
        width: SIZES.unknown.w,
        height: SIZES.unknown.h,
        label: 'data(label)',
        'font-size': 13,
        color: MUTED,
        'border-color': MUTED,
        'border-style': 'dashed',
      },
    },
    {
      selector: 'node[kind = "recipe"]',
      style: {
        shape: 'round-tag',
        width: 'data(width)',
        height: SIZES.recipe.h,
        label: 'data(label)',
        'font-size': 13,
        'background-color': '#1a1446',
        'border-width': 2,
      },
    },
    {
      selector: 'edge',
      style: {
        width: 3,
        'curve-style': 'taxi',
        'taxi-direction': direction === 'horizontal' ? 'horizontal' : 'vertical',
        'taxi-turn': '50%',
        'target-arrow-shape': 'triangle',
        'arrow-scale': 1.1,
        'line-color': INK,
        'target-arrow-color': INK,
      },
    },
  ];

  for (const [kind, color] of Object.entries(RECIPE_COLORS)) {
    style.push(
      { selector: `node[recipeKind = "${kind}"]`, style: { 'border-color': color, color } },
      { selector: `edge[recipeKind = "${kind}"]`, style: { 'line-color': color, 'target-arrow-color': color } },
    );
  }
  for (const [rank, color] of Object.entries(RANK_COLORS)) {
    style.push({
      selector: `node[kind = "monster"][rank = "${rank}"][!expandable][!cycle]`,
      style: { 'border-color': color },
    });
  }
  // Appended last so they win over the kind and rank colors above.
  style.push(
    { selector: 'node:selected', style: { 'border-color': CURSOR, 'border-width': 6, 'border-style': 'solid' } },
    { selector: '.faded', style: { opacity: 0.25 } },
  );
  return style;
}

const PADDING = 40;

// anchorPositions shifts a layout so the node at anchorId keeps the model
// position it had before, keeping the node the user acted on still on
// screen. Returns positions unchanged when there is nothing to anchor to.
export function anchorPositions(positions, anchorId, previous = {}) {
  const before = previous[anchorId];
  const after = positions[anchorId];
  if (!before || !after) {
    return positions;
  }
  const dx = before.x - after.x;
  const dy = before.y - after.y;
  const out = {};
  for (const [id, p] of Object.entries(positions)) {
    out[id] = { x: p.x + dx, y: p.y + dy };
  }
  return out;
}

// nudge returns the smallest pan that brings a rendered bounding box inside
// a viewport of the given size, favoring its top-left edge when it cannot
// fit entirely.
export function nudge(box, width, height, pad = PADDING) {
  const axis = (lo, hi, size) => {
    let d = 0;
    if (hi + d > size - pad) {
      d = size - pad - hi;
    }
    if (lo + d < pad) {
      d = pad - lo;
    }
    return d;
  };
  return { x: axis(box.x1, box.x2, width), y: axis(box.y1, box.y2, height) };
}

// recipeWidth sizes a recipe tag to its label; DotGothic16 is monospaced.
export function recipeWidth(label) {
  return Math.round(label.length * 7.2 + 30);
}

// seedPosition finds where a node should start animating from: its own
// previous position, else that of its nearest ancestor that was on screen.
export function seedPosition(id, previous) {
  for (let path = id; path; path = path.slice(0, Math.max(path.lastIndexOf('/'), 0))) {
    if (previous[path]) {
      return { ...previous[path] };
    }
  }
  return undefined;
}

// toCytoscape converts elements from tree.toElements into cytoscape's shape.
// previous maps node ids to positions from the last render.
export function toCytoscape({ nodes, edges }, previous = {}) {
  return [
    ...nodes.map((node) => {
      const data = { ...node };
      if (node.imageUrl) {
        data.image = imageSrc(node.imageUrl);
      }
      if (node.kind === 'recipe') {
        data.width = recipeWidth(node.label);
      }
      const position = seedPosition(node.id, previous);
      return position ? { group: 'nodes', data, position } : { group: 'nodes', data };
    }),
    ...edges.map((data) => ({ group: 'edges', data })),
  ];
}

// createGraph mounts cytoscape in container. Handlers receive element data.
export function createGraph(container, { onMonster, onMonsterDoubleTap, onFamily } = {}) {
  const { cytoscape } = globalThis;
  // Nodes briefly overlap while a layout animates, which cytoscape reports
  // as console warnings; they are expected here.
  cytoscape.warnings(false);

  const reducedMotion = globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  const cy = cytoscape({
    container,
    style: graphStyle(),
    minZoom: 0.15,
    maxZoom: 2.5,
    boxSelectionEnabled: false,
    autoungrabify: true,
  });
  let direction = 'vertical';
  let running = null;
  let refitWhenDone = false;
  const lock = createInputLock();
  const data = (handler) => lock.guard((evt) => handler?.(evt.target.data()));

  cy.on('tap', 'node[kind = "monster"]', data(onMonster));
  cy.on('dbltap', 'node[kind = "monster"]', data(onMonsterDoubleTap));
  cy.on('tap', 'node[kind = "family"]', data(onFamily));

  // Tapping an option highlights the branch that makes it.
  cy.on('tap', 'node[kind = "recipe"]', lock.guard((evt) => {
    const branch = evt.target.predecessors().union(evt.target).union(evt.target.outgoers());
    cy.elements().addClass('faded');
    branch.removeClass('faded');
  }));
  cy.on('tap', (evt) => {
    if (evt.target === cy) {
      cy.elements().removeClass('faded');
    }
  });

  // runLayout moves nodes to their tree positions. With a focus node that
  // was already on screen, the view stays put around it; otherwise the whole
  // tree is fitted into view.
  function runLayout({ focusId, previous = {} } = {}) {
    const elements = {
      nodes: cy.nodes().map((n) => n.data()),
      edges: cy.edges().map((e) => e.data()),
    };
    const anchored = Boolean(focusId && previous[focusId]);
    const positions = anchorPositions(treeLayout(elements, direction), focusId, previous);

    // Stop any animation still in flight so two layouts never pull the same
    // nodes in different directions.
    running?.stop();
    cy.stop(true);
    cy.nodes().stop(true);
    lock.release('pan');
    lock.hold('layout');
    const layout = cy.layout({
      name: 'preset',
      positions: (node) => positions[node.id()],
      fit: !anchored,
      padding: PADDING,
      animate: !reducedMotion,
      animationDuration: 260,
      animationEasing: 'ease-in-out-cubic',
    });
    running = layout;
    layout.one('layoutstop', () => {
      if (running !== layout) {
        return;
      }
      running = null;
      // Settle every node exactly on its target, even if an animation was
      // cut short.
      cy.nodes().positions((node) => positions[node.id()] ?? node.position());
      lock.release('layout');
      // An animated layout computes its fit up front, so a resize during
      // the animation leaves it fitted to the old size.
      if (refitWhenDone) {
        refitWhenDone = false;
        cy.fit(undefined, PADDING);
        return;
      }
      // Pan only as far as needed to bring the focus node's parents
      // into view.
      const focus = anchored ? cy.getElementById(focusId) : null;
      if (focus && focus.nonempty()) {
        const pan = nudge(focus.union(focus.predecessors()).renderedBoundingBox(), cy.width(), cy.height());
        if (pan.x || pan.y) {
          lock.hold('pan');
          cy.animate({ panBy: pan }, { duration: reducedMotion ? 0 : 200, complete: () => lock.release('pan') });
        }
      }
    });
    layout.run();
  }

  return {
    // setBusy blocks node taps while the app loads data for the graph.
    setBusy(busy) {
      if (busy) {
        lock.hold('loading');
      } else {
        lock.release('loading');
      }
    },
    render(elements, { focusId, selectId } = {}) {
      const previous = {};
      cy.nodes().forEach((n) => {
        previous[n.id()] = n.position();
      });
      cy.batch(() => {
        cy.elements().remove();
        cy.add(toCytoscape(elements, previous));
      });
      if (selectId) {
        cy.getElementById(selectId).select();
      }
      runLayout({ focusId, previous });
    },
    select(id) {
      cy.elements().unselect();
      cy.getElementById(id).select();
    },
    setDirection(next) {
      direction = next;
      cy.style(graphStyle(direction));
      runLayout();
    },
    fit() {
      cy.animate({ fit: { padding: PADDING }, duration: reducedMotion ? 0 : 200 });
    },
    zoom(factor) {
      cy.zoom({ level: cy.zoom() * factor, renderedPosition: { x: cy.width() / 2, y: cy.height() / 2 } });
    },
    // resize refits after the container changes size, e.g. when the
    // detail panel opens beside the graph.
    resize() {
      cy.resize();
      if (running) {
        refitWhenDone = true;
      } else if (cy.elements().nonempty()) {
        cy.fit(undefined, PADDING);
      }
    },
    clear() {
      cy.elements().remove();
    },
  };
}
