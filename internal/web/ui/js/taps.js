// A double-tap starts with a single tap, and a single tap on a collapsed
// node expands it. The guard lets the double-tap handler tell "double-tapped
// an expanded node" (collapse it) from "the tap that just expanded this node"
// (leave it expanded).

export const DOUBLE_TAP_MS = 500;

export function createTapGuard(windowMs = DOUBLE_TAP_MS, now = () => Date.now()) {
  let last = { id: null, at: -Infinity };
  return {
    // noteExpand records that a tap just expanded the node.
    noteExpand(id) {
      last = { id, at: now() };
    },
    // expandedBySameGesture reports whether a double-tap on id began with
    // the tap that expanded it.
    expandedBySameGesture(id) {
      return last.id === id && now() - last.at < windowMs;
    },
  };
}

// createInputLock tracks reasons the graph is busy (loading data, animating
// a layout, panning). Guarded handlers are ignored while any reason is held,
// so a tap can't land on a node that is still moving into place.
export function createInputLock() {
  const holds = new Set();
  return {
    hold(reason) {
      holds.add(reason);
    },
    release(reason) {
      holds.delete(reason);
    },
    get locked() {
      return holds.size > 0;
    },
    guard(handler) {
      return (...args) => {
        if (holds.size === 0) {
          handler?.(...args);
        }
      };
    },
  };
}
