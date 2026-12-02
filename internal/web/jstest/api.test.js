import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { ApiError, createApi } from '../ui/js/api.js';

// fakeFetch records requested URLs and answers with the given responses.
function fakeFetch(respond) {
  const calls = [];
  const fn = async (url, init) => {
    calls.push({ url, init });
    return respond(url);
  };
  return { fn, calls };
}

function json(status, body) {
  return { ok: status >= 200 && status < 300, status, json: async () => body };
}

describe('api', () => {
  it('builds URLs and skips empty params', async () => {
    const { fn, calls } = fakeFetch(() => json(200, []));
    const api = createApi(fn);

    await api.status();
    await api.search({ q: 'slime king', rank: '', family: 'Slime Family', limit: 10 });
    await api.search();
    await api.monster(12);
    await api.tree(12, 0);
    await api.lineage(58);
    await api.families();
    await api.family('??? Family');

    assert.deepEqual(calls.map((c) => c.url), [
      '/api/status',
      '/api/monsters?q=slime+king&family=Slime+Family&limit=10',
      '/api/monsters',
      '/api/monsters/12',
      '/api/tree/12?depth=0',
      '/api/lineage/58',
      '/api/families',
      '/api/families/%3F%3F%3F%20Family',
    ]);
    assert.equal(calls[0].init.headers.Accept, 'application/json');
  });

  it('prefixes a game\'s endpoints', async () => {
    const { fn, calls } = fakeFetch(() => json(200, []));
    const api = createApi(fn, 'withered-world');

    await api.games();
    await api.status();
    await api.search({ q: 'corpse' });
    await api.monster(641404);
    await api.tree(641404, 2);
    await api.lineage(641404);
    await api.families();
    await api.family('Undead', 'F');
    await api.family('Undead');

    assert.deepEqual(calls.map((c) => c.url), [
      '/api/games',
      '/api/games/withered-world/status',
      '/api/games/withered-world/monsters?q=corpse',
      '/api/games/withered-world/monsters/641404',
      '/api/games/withered-world/tree/641404?depth=2',
      '/api/games/withered-world/lineage/641404',
      '/api/games/withered-world/families',
      '/api/games/withered-world/families/Undead?rank=F',
      '/api/games/withered-world/families/Undead',
    ]);
  });

  it('returns parsed bodies', async () => {
    const api = createApi(fakeFetch(() => json(200, { monsters: 3 })).fn);
    assert.deepEqual(await api.status(), { monsters: 3 });
  });

  it('surfaces server error messages', async () => {
    const api = createApi(fakeFetch(() => json(404, { error: 'monster not found' })).fn);
    await assert.rejects(api.monster(99), (err) => {
      assert.ok(err instanceof ApiError);
      assert.equal(err.message, 'monster not found');
      assert.equal(err.status, 404);
      return true;
    });
  });

  it('handles unreadable responses', async () => {
    const broken = { ok: false, status: 502, json: async () => { throw new SyntaxError('bad'); } };
    const api = createApi(async () => broken);
    await assert.rejects(api.status(), { name: 'ApiError', message: 'Request failed with status 502' });

    const empty = { ok: true, status: 200, json: async () => { throw new SyntaxError('bad'); } };
    await assert.rejects(createApi(async () => empty).status(), { message: 'The server sent an unreadable response' });
  });

  it('propagates network failures', async () => {
    const api = createApi(async () => { throw new TypeError('offline'); });
    await assert.rejects(api.status(), { name: 'TypeError', message: 'offline' });
  });
});
