// Display helpers shared by the graph and the side panels. Pure functions
// only, so they can be unit tested outside the browser.

// RANKS is the rank order used when a game doesn't list its own.
export const RANKS = ['G', 'F', 'E', 'D', 'C', 'B', 'A', 'S', 'X'];

const RECIPE_NAMES = {
  family: 'Family synthesis',
  special: 'Special synthesis',
  quadruple: '4-monster synthesis',
};

const RECIPE_SHORT = {
  family: 'Family',
  special: 'Special',
  quadruple: '4-way',
};

export function recipeName(kind) {
  return RECIPE_NAMES[kind] ?? 'Synthesis';
}

export function recipeShort(kind) {
  return RECIPE_SHORT[kind] ?? 'Synthesis';
}

// imageSrc routes game8 images through the server's same-origin proxy.
export function imageSrc(url) {
  if (!url) {
    return '';
  }
  return `/img?src=${encodeURIComponent(url)}`;
}

// familyLabel names a family the way recipes do: "Slime Family". Some
// games' family names already include the word.
export function familyLabel(name) {
  return /\bfamily$/i.test(name) ? name : `${name} Family`;
}

// familyName describes a family slot, which may be limited to one rank:
// "Any Slime Family" or "Any F-rank Undead".
export function familyName(name, rank) {
  return rank ? `Any ${rank}-rank ${name.replace(/ family$/i, '')}` : `Any ${familyLabel(name)}`;
}

export function ingredientName(ingredient) {
  if (ingredient.kind === 'family') {
    return familyName(ingredient.name, ingredient.rank);
  }
  return ingredient.name;
}

export function recipeText(parents) {
  return parents.map(ingredientName).join(' + ');
}

// habitatRows lists the known scouting conditions as [label, value] pairs.
export function habitatRows(habitat = {}) {
  return [
    ['Location', habitat.field],
    ['Season', habitat.season],
    ['Weather', habitat.weather],
    ['Time of day', habitat.timeOfDay],
  ].filter(([, value]) => Boolean(value));
}

// obtainMethods describes every way a monster can be acquired.
export function obtainMethods(monster, recipeCount = 0) {
  const methods = [];
  if (monster.scoutable) {
    methods.push('Scout');
  }
  if (recipeCount > 0) {
    methods.push('Synthesis');
  }
  if (monster.eggType) {
    methods.push(`${monster.eggType} egg`);
  }
  return methods;
}

// unconfirmed reports whether the data source hasn't confirmed a fact about
// the monster yet: 'recipes' or 'scouting'.
export function unconfirmed(monster, fact) {
  return Boolean(monster?.unconfirmed?.includes(fact));
}

// monsterNumber is the "No. 12" shown for a monster, or '' when its number
// in the in-game list isn't known.
export function monsterNumber(monster) {
  return monster.listNumber ? `No. ${monster.listNumber}` : '';
}

// topRank picks the highest rank, in ranks order, that any monster has.
export function topRank(monsters, ranks = RANKS) {
  const present = new Set(monsters.map((m) => m.rank));
  return [...ranks].reverse().find((r) => present.has(r)) ?? '';
}

const MINUTE = 60 * 1000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

export function relativeTime(date, now = new Date()) {
  const then = date instanceof Date ? date : new Date(date);
  const elapsed = now.getTime() - then.getTime();
  if (Number.isNaN(elapsed)) {
    return 'unknown';
  }
  if (elapsed < MINUTE) {
    return 'just now';
  }
  if (elapsed < HOUR) {
    return plural(Math.floor(elapsed / MINUTE), 'minute');
  }
  if (elapsed < DAY) {
    return plural(Math.floor(elapsed / HOUR), 'hour');
  }
  return plural(Math.floor(elapsed / DAY), 'day');
}

function plural(n, unit) {
  return `${n} ${unit}${n === 1 ? '' : 's'} ago`;
}

// statusText summarizes where the data came from for the footer.
export function statusText(status, now = new Date()) {
  const count = `${status.monsters} monsters`;
  if (status.origin === 'source') {
    return `${count}, pulled from game8 ${relativeTime(status.loadedAt, now)}`;
  }
  if (status.lastError) {
    return `${count} from built-in data. game8 is unreachable right now.`;
  }
  return `${count} from built-in data`;
}
