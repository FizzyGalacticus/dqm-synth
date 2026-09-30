import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  RANKS, habitatRows, imageSrc, ingredientName, obtainMethods, recipeName, recipeShort, recipeText,
  relativeTime, statusText,
} from '../ui/js/format.js';

describe('format', () => {
  it('orders ranks from weakest to strongest', () => {
    assert.deepEqual(RANKS, ['G', 'F', 'E', 'D', 'C', 'B', 'A', 'S', 'X']);
  });

  it('names recipe kinds', () => {
    assert.equal(recipeName('family'), 'Family synthesis');
    assert.equal(recipeName('special'), 'Special synthesis');
    assert.equal(recipeName('quadruple'), '4-monster synthesis');
    assert.equal(recipeName('mystery'), 'Synthesis');
    assert.equal(recipeShort('quadruple'), '4-way');
    assert.equal(recipeShort('nope'), 'Synthesis');
  });

  it('routes images through the proxy', () => {
    assert.equal(imageSrc(''), '');
    assert.equal(imageSrc(undefined), '');
    assert.equal(
      imageSrc('https://img.game8.jp/1/a.png/show?x=1&y=2'),
      '/img?src=https%3A%2F%2Fimg.game8.jp%2F1%2Fa.png%2Fshow%3Fx%3D1%26y%3D2',
    );
  });

  it('describes ingredients and recipes', () => {
    assert.equal(ingredientName({ kind: 'family', name: 'Slime Family' }), 'Any Slime Family');
    assert.equal(ingredientName({ kind: 'monster', name: 'Dracky' }), 'Dracky');
    assert.equal(
      recipeText([{ kind: 'monster', name: 'Slime' }, { kind: 'family', name: 'Beast Family' }]),
      'Slime + Any Beast Family',
    );
  });

  it('lists only known habitat details', () => {
    assert.deepEqual(habitatRows({ field: 'Plains', weather: 'Clear' }), [
      ['Location', 'Plains'],
      ['Weather', 'Clear'],
    ]);
    assert.deepEqual(habitatRows(), []);
  });

  it('describes how to obtain a monster', () => {
    assert.deepEqual(obtainMethods({ scoutable: true, eggType: 'Gold' }, 2), ['Scout', 'Synthesis', 'Gold egg']);
    assert.deepEqual(obtainMethods({ scoutable: false }), []);
  });

  it('formats relative times', () => {
    const now = new Date('2026-01-02T12:00:00Z');
    assert.equal(relativeTime('2026-01-02T11:59:30Z', now), 'just now');
    assert.equal(relativeTime('2026-01-02T11:59:00Z', now), '1 minute ago');
    assert.equal(relativeTime('2026-01-02T11:15:00Z', now), '45 minutes ago');
    assert.equal(relativeTime(new Date('2026-01-02T09:00:00Z'), now), '3 hours ago');
    assert.equal(relativeTime('2025-12-31T12:00:00Z', now), '2 days ago');
    assert.equal(relativeTime('not a date', now), 'unknown');
  });

  it('summarizes data status', () => {
    const now = new Date('2026-01-02T12:00:00Z');
    assert.equal(
      statusText({ origin: 'source', monsters: 526, loadedAt: '2026-01-02T10:00:00Z' }, now),
      '526 monsters, pulled from game8 2 hours ago',
    );
    assert.equal(statusText({ origin: 'initial', monsters: 526 }, now), '526 monsters from built-in data');
    assert.equal(
      statusText({ origin: 'initial', monsters: 526, lastError: 'boom' }, now),
      '526 monsters from built-in data. game8 is unreachable right now.',
    );
  });
});
