// Thin client for the JSON API. The fetch function is injectable for tests.

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

export function createApi(fetchFn = globalThis.fetch.bind(globalThis)) {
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
    status: () => get('/api/status'),
    search: ({ q, rank, family, limit } = {}) => get('/api/monsters', { q, rank, family, limit }),
    monster: (number) => get(`/api/monsters/${number}`),
    tree: (number, depth) => get(`/api/tree/${number}`, { depth }),
    lineage: (number) => get(`/api/lineage/${number}`),
    families: () => get('/api/families'),
    family: (name) => get(`/api/families/${encodeURIComponent(name)}`),
  };
}
