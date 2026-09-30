import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { familyHash, monsterHash, parseHash } from '../ui/js/router.js';

describe('router', () => {
  it('parses monster routes', () => {
    assert.deepEqual(parseHash('#/monster/12'), { view: 'monster', number: 12 });
    assert.deepEqual(parseHash('#monster/7'), { view: 'monster', number: 7 });
  });

  it('rejects malformed monster numbers', () => {
    for (const hash of ['#/monster/', '#/monster/0', '#/monster/-3', '#/monster/12abc', '#/monster/1.5', '#/monster/012']) {
      assert.deepEqual(parseHash(hash), { view: 'home' }, hash);
    }
  });

  it('parses family routes', () => {
    assert.deepEqual(parseHash('#/family/Slime%20Family'), { view: 'family', name: 'Slime Family' });
    assert.deepEqual(parseHash('#/family/%3F%3F%3F%20Family'), { view: 'family', name: '??? Family' });
    assert.deepEqual(parseHash('#/family/%E0%A4%A'), { view: 'home' });
    assert.deepEqual(parseHash('#/family/'), { view: 'home' });
  });

  it('defaults to home', () => {
    for (const hash of ['', '#', '#/', '#/elsewhere', undefined, null]) {
      assert.deepEqual(parseHash(hash), { view: 'home' }, String(hash));
    }
  });

  it('builds hashes that round-trip', () => {
    assert.equal(monsterHash(42), '#/monster/42');
    assert.deepEqual(parseHash(monsterHash(42)), { view: 'monster', number: 42 });
    assert.equal(familyHash('??? Family'), '#/family/%3F%3F%3F%20Family');
    assert.deepEqual(parseHash(familyHash('??? Family')), { view: 'family', name: '??? Family' });
  });
});
