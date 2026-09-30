// Hash routes keep selections linkable without any server-side routing:
//   #/monster/12          a monster's synthesis tree
//   #/family/Slime%20Family  a family's members

export function parseHash(hash) {
  const path = (hash ?? '').replace(/^#\/?/, '');
  const [view, ...rest] = path.split('/');
  const arg = rest.join('/');

  if (view === 'monster') {
    const number = Number.parseInt(arg, 10);
    if (Number.isInteger(number) && number > 0 && String(number) === arg) {
      return { view: 'monster', number };
    }
  }
  if (view === 'family' && arg) {
    try {
      return { view: 'family', name: decodeURIComponent(arg) };
    } catch {
      // Malformed escapes fall through to home.
    }
  }
  return { view: 'home' };
}

export function monsterHash(number) {
  return `#/monster/${number}`;
}

export function familyHash(name) {
  return `#/family/${encodeURIComponent(name)}`;
}
