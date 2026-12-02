// Hash routes keep selections linkable without any server-side routing:
//   #/withered-world                              a game's home
//   #/withered-world/monster/641404               a monster's synthesis tree
//   #/withered-world/family/Undead                a family's members
//   #/withered-world/family/Undead?rank=F         its F-rank members only
//
// Links from before there were several games have no game segment
// (#/monster/12, #/family/Slime%20Family); they parse with game: null.

const VIEWS = new Set(['monster', 'family']);
const GAME_ID = /^[a-z0-9][a-z0-9-]*$/;

export function parseHash(hash) {
  const raw = (hash ?? '').replace(/^#\/?/, '');
  const [path, query = ''] = raw.split('?');
  let segments = path.split('/');

  let game = null;
  if (!VIEWS.has(segments[0]) && GAME_ID.test(segments[0])) {
    game = segments[0];
    segments = segments.slice(1);
  }
  const [view, ...rest] = segments;
  const arg = rest.join('/');

  if (view === 'monster') {
    const number = Number.parseInt(arg, 10);
    if (Number.isInteger(number) && number > 0 && String(number) === arg) {
      return { game, view: 'monster', number };
    }
  }
  if (view === 'family' && arg) {
    try {
      const route = { game, view: 'family', name: decodeURIComponent(arg) };
      const rank = new URLSearchParams(query).get('rank');
      if (rank) {
        route.rank = rank;
      }
      return route;
    } catch {
      // Malformed escapes fall through to home.
    }
  }
  return { game, view: 'home' };
}

export function homeHash(game) {
  return `#/${game}`;
}

export function monsterHash(game, number) {
  return `#/${game}/monster/${number}`;
}

export function familyHash(game, name, rank = '') {
  const hash = `#/${game}/family/${encodeURIComponent(name)}`;
  return rank ? `${hash}?rank=${encodeURIComponent(rank)}` : hash;
}
