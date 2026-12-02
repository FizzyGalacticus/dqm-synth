import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  familyHash, homeHash, monsterHash, parseHash,
} from '../ui/js/router.js';

const WW = 'withered-world';

describe('router', () => {
  it('parses monster routes', () => {
    assert.deepEqual(parseHash('#/withered-world/monster/641404'), { game: WW, view: 'monster', number: 641404 });
    assert.deepEqual(parseHash('#withered-world/monster/7'), { game: WW, view: 'monster', number: 7 });
  });

  it('parses links from before there were several games', () => {
    assert.deepEqual(parseHash('#/monster/12'), { game: null, view: 'monster', number: 12 });
    assert.deepEqual(parseHash('#monster/7'), { game: null, view: 'monster', number: 7 });
    assert.deepEqual(parseHash('#/family/Slime%20Family'), { game: null, view: 'family', name: 'Slime Family' });
  });

  it('rejects malformed monster numbers', () => {
    for (const n of ['', '0', '-3', '12abc', '1.5', '012']) {
      assert.deepEqual(parseHash(`#/monster/${n}`), { game: null, view: 'home' }, n);
      assert.deepEqual(parseHash(`#/${WW}/monster/${n}`), { game: WW, view: 'home' }, n);
    }
  });

  it('parses family routes, with an optional rank', () => {
    assert.deepEqual(parseHash('#/dark-prince/family/%3F%3F%3F%20Family'), { game: 'dark-prince', view: 'family', name: '??? Family' });
    assert.deepEqual(parseHash('#/withered-world/family/Undead?rank=F'), { game: WW, view: 'family', name: 'Undead', rank: 'F' });
    assert.deepEqual(parseHash('#/withered-world/family/Undead?rank='), { game: WW, view: 'family', name: 'Undead' });
    assert.deepEqual(parseHash('#/withered-world/family/%E0%A4%A'), { game: WW, view: 'home' });
    assert.deepEqual(parseHash('#/withered-world/family/'), { game: WW, view: 'home' });
  });

  it('parses game home routes', () => {
    assert.deepEqual(parseHash('#/withered-world'), { game: WW, view: 'home' });
    assert.deepEqual(parseHash('#/withered-world/'), { game: WW, view: 'home' });
  });

  it('defaults to home without a game', () => {
    for (const hash of ['', '#', '#/', undefined, null, '#/Not A Game']) {
      assert.deepEqual(parseHash(hash), { game: null, view: 'home' }, String(hash));
    }
  });

  it('builds hashes that round-trip', () => {
    assert.equal(homeHash(WW), '#/withered-world');
    assert.deepEqual(parseHash(homeHash(WW)), { game: WW, view: 'home' });
    assert.equal(monsterHash(WW, 42), '#/withered-world/monster/42');
    assert.deepEqual(parseHash(monsterHash(WW, 42)), { game: WW, view: 'monster', number: 42 });
    assert.equal(familyHash('dark-prince', '??? Family'), '#/dark-prince/family/%3F%3F%3F%20Family');
    assert.deepEqual(parseHash(familyHash('dark-prince', '??? Family')), { game: 'dark-prince', view: 'family', name: '??? Family' });
    assert.equal(familyHash(WW, 'Undead', 'F'), '#/withered-world/family/Undead?rank=F');
    assert.deepEqual(parseHash(familyHash(WW, 'Undead', 'F')), { game: WW, view: 'family', name: 'Undead', rank: 'F' });
  });
});
