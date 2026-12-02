// Browser storage keys. Every game keeps its own saved data, so tracking a
// monster in one game never touches another game's progress.

// LEGACY_GAME is the game that existed before games could be chosen: links
// without a game, and data saved under the old keys, belong to it.
export const LEGACY_GAME = 'dark-prince';

const PREFIX = 'dqm-synth';
const LEGACY_TRACKING_KEY = `${PREFIX}:tracking`;

// GAME_KEY remembers which game the visitor picked last.
export const GAME_KEY = `${PREFIX}:game`;

export function trackingKey(game) {
  return `${PREFIX}:${game}:tracking`;
}

// migrateLegacy moves tracking saved before there were several games to the
// legacy game's key, unless that key already has data. Storage errors are
// left to the caller.
export function migrateLegacy(storage) {
  const old = storage.getItem(LEGACY_TRACKING_KEY);
  if (old === null) {
    return;
  }
  const key = trackingKey(LEGACY_GAME);
  if (storage.getItem(key) === null) {
    storage.setItem(key, old);
  }
  storage.removeItem(LEGACY_TRACKING_KEY);
}

// chooseGame picks the game to show: the one in the link, else the
// legacy game for a link from before games existed, else the last one
// picked, else the first offered.
export function chooseGame(gameIds, route, saved) {
  const known = (id) => Boolean(id) && gameIds.includes(id);
  if (known(route.game)) {
    return route.game;
  }
  if (route.game === null && route.view !== 'home' && known(LEGACY_GAME)) {
    return LEGACY_GAME;
  }
  if (known(saved)) {
    return saved;
  }
  return gameIds[0];
}
