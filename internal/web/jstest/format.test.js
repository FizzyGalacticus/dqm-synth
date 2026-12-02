import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  RANKS, familyLabel, familyName, habitatRows, imageSrc, ingredientName, monsterNumber, obtainMethods,
  recipeName, recipeShort, recipeText, topRank, unconfirmed,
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

  it('names families the way recipes do', () => {
    assert.equal(familyLabel('Slime Family'), 'Slime Family');
    assert.equal(familyLabel('Beast'), 'Beast Family');
    assert.equal(familyLabel('???'), '??? Family');
    assert.equal(familyName('Beast'), 'Any Beast Family');
    assert.equal(familyName('Undead', 'F'), 'Any F-rank Undead');
    assert.equal(familyName('Slime Family', 'A'), 'Any A-rank Slime');
    assert.equal(ingredientName({ kind: 'family', name: 'Undead', rank: 'F' }), 'Any F-rank Undead');
    assert.equal(ingredientName({ kind: 'family', name: 'Beast' }), 'Any Beast Family');
  });

  it('shows list numbers only when known', () => {
    assert.equal(monsterNumber({ number: 12, listNumber: 12 }), 'No. 12');
    assert.equal(monsterNumber({ number: 641404 }), '');
  });

  it('reports unconfirmed facts', () => {
    assert.equal(unconfirmed({ unconfirmed: ['recipes'] }, 'recipes'), true);
    assert.equal(unconfirmed({ unconfirmed: ['recipes'] }, 'scouting'), false);
    assert.equal(unconfirmed({}, 'recipes'), false);
    assert.equal(unconfirmed(undefined, 'recipes'), false);
  });

  it('finds the highest rank present', () => {
    assert.equal(topRank([{ rank: 'G' }, { rank: 'F' }, { rank: 'G' }]), 'F');
    assert.equal(topRank([{ rank: 'X' }, { rank: 'S' }]), 'X');
    assert.equal(topRank([]), '');
    assert.equal(topRank([{ rank: 'B' }, { rank: 'A' }], ['A', 'B']), 'B', 'follows the given order');
  });

  it('lists only known habitat details', () => {
    assert.deepEqual(habitatRows({ field: 'Plains', weather: 'Clear' }), [
      ['Location', 'Plains'],
      ['Weather', 'Clear'],
    ]);
    assert.deepEqual(habitatRows(), []);
    assert.deepEqual(habitatRows({ field: 'The Sogswamp', timeOfDay: 'Day, Night' }), [
      ['Location', 'The Sogswamp'],
      ['Time of day', 'Day, Night'],
    ]);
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
