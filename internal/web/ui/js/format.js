// Display helpers shared by the graph and the side panels. Pure functions
// only, so they can be unit tested outside the browser.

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

export function ingredientName(ingredient) {
  if (ingredient.kind === 'family') {
    return `Any ${ingredient.name}`;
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
