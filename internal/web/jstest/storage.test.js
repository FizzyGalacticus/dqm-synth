import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  GAME_KEY, LEGACY_GAME, chooseGame, migrateLegacy, trackingKey,
} from '../ui/js/storage.js';

// memoryStorage implements the parts of the Storage API the app uses.
function memoryStorage(initial = {}) {
  const data = new Map(Object.entries(initial));
  return {
    getItem: (k) => (data.has(k) ? data.get(k) : null),
    setItem: (k, v) => data.set(k, String(v)),
    removeItem: (k) => data.delete(k),
    dump: () => Object.fromEntries(data),
  };
}

const GAMES = ['dark-prince', 'withered-world'];

describe('storage keys', () => {
  it('keeps each game apart', () => {
    assert.equal(trackingKey('dark-prince'), 'dqm-synth:dark-prince:tracking');
    assert.equal(trackingKey('withered-world'), 'dqm-synth:withered-world:tracking');
    assert.notEqual(trackingKey('dark-prince'), trackingKey('withered-world'));
    assert.equal(GAME_KEY, 'dqm-synth:game');
    assert.equal(LEGACY_GAME, 'dark-prince');
  });
});

describe('migrateLegacy', () => {
  it('moves old tracking to the Dark Prince', () => {
    const s = memoryStorage({ 'dqm-synth:tracking': '{"v":1}' });
    migrateLegacy(s);
    assert.deepEqual(s.dump(), { 'dqm-synth:dark-prince:tracking': '{"v":1}' });
  });

  it('never overwrites newer data', () => {
    const s = memoryStorage({ 'dqm-synth:tracking': 'old', 'dqm-synth:dark-prince:tracking': 'new' });
    migrateLegacy(s);
    assert.deepEqual(s.dump(), { 'dqm-synth:dark-prince:tracking': 'new' });
  });

  it('leaves other games alone', () => {
    const s = memoryStorage({ 'dqm-synth:withered-world:tracking': 'ww' });
    migrateLegacy(s);
    assert.deepEqual(s.dump(), { 'dqm-synth:withered-world:tracking': 'ww' });
  });
});

describe('chooseGame', () => {
  it('follows the game in the link', () => {
    assert.equal(chooseGame(GAMES, { game: 'withered-world', view: 'home' }, 'dark-prince'), 'withered-world');
  });

  it('sends old links to the Dark Prince', () => {
    assert.equal(chooseGame(GAMES, { game: null, view: 'monster', number: 3 }, 'withered-world'), 'dark-prince');
    assert.equal(chooseGame(GAMES, { game: null, view: 'family', name: 'Slime Family' }, 'withered-world'), 'dark-prince');
  });

  it('otherwise uses the last game picked, then the first', () => {
    assert.equal(chooseGame(GAMES, { game: null, view: 'home' }, 'withered-world'), 'withered-world');
    assert.equal(chooseGame(GAMES, { game: 'nope', view: 'home' }, 'withered-world'), 'withered-world');
    assert.equal(chooseGame(GAMES, { game: null, view: 'home' }, 'nope'), 'dark-prince');
    assert.equal(chooseGame(GAMES, { game: null, view: 'home' }, null), 'dark-prince');
    assert.equal(chooseGame(['withered-world'], { game: null, view: 'monster', number: 1 }, null), 'withered-world');
  });
});
