// Thin client for the JSON API. The fetch function is injectable for tests.
//
// createApi(fetch, game) talks to one game's endpoints under
// /api/games/{game}; without a game it uses the unprefixed endpoints, which
// serve the server's default game.

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

export function createApi(fetchFn = globalThis.fetch.bind(globalThis), game = '') {
  const base = game ? `/api/games/${encodeURIComponent(game)}` : '/api';

  async function get(path, params = {}) {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries(params)) {
      if (value !== undefined && value !== null && value !== '') {
        query.set(key, String(value));
      }
    }
    const qs = query.toString();
    const res = await fetchFn(qs ? `${path}?${qs}` : path, { headers: { Accept: 'application/json' } });

    let body = null;
    try {
      body = await res.json();
    } catch {
      // Leave body null; handled below.
    }
    if (!res.ok) {
      throw new ApiError(body?.error ?? `Request failed with status ${res.status}`, res.status);
    }
    if (body === null) {
      throw new ApiError('The server sent an unreadable response', res.status);
    }
    return body;
  }

  return {
    games: () => get('/api/games'),
    status: () => get(`${base}/status`),
    search: ({ q, rank, family, limit } = {}) => get(`${base}/monsters`, { q, rank, family, limit }),
    monster: (number) => get(`${base}/monsters/${number}`),
    tree: (number, depth) => get(`${base}/tree/${number}`, { depth }),
    lineage: (number) => get(`${base}/lineage/${number}`),
    families: () => get(`${base}/families`),
    family: (name, rank) => get(`${base}/families/${encodeURIComponent(name)}`, { rank }),
  };
}
