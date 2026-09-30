import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { DOUBLE_TAP_MS, createInputLock, createTapGuard } from '../ui/js/taps.js';

describe('tap guard', () => {
  function clock(start = 1000) {
    let t = start;
    return { now: () => t, advance: (ms) => { t += ms; } };
  }

  it('flags a double-tap that began by expanding the same node', () => {
    const c = clock();
    const guard = createTapGuard(500, c.now);
    guard.noteExpand('n/r0/p1');
    c.advance(200);
    assert.equal(guard.expandedBySameGesture('n/r0/p1'), true);
  });

  it('allows collapsing once the double-tap window has passed', () => {
    const c = clock();
    const guard = createTapGuard(500, c.now);
    guard.noteExpand('n/r0/p1');
    c.advance(500);
    assert.equal(guard.expandedBySameGesture('n/r0/p1'), false);
  });

  it('ignores expansions of other nodes', () => {
    const c = clock();
    const guard = createTapGuard(500, c.now);
    guard.noteExpand('n/r0/p0');
    assert.equal(guard.expandedBySameGesture('n/r0/p1'), false);
  });

  it('starts with nothing expanded', () => {
    assert.equal(createTapGuard().expandedBySameGesture('n'), false);
    assert.equal(DOUBLE_TAP_MS, 500);
  });
});

describe('input lock', () => {
  it('runs guarded handlers only while nothing holds the lock', () => {
    const lock = createInputLock();
    const calls = [];
    const handler = lock.guard((...args) => calls.push(args));

    handler('a', 1);
    lock.hold('layout');
    handler('b');
    assert.equal(lock.locked, true);
    lock.release('layout');
    handler('c');

    assert.deepEqual(calls, [['a', 1], ['c']]);
  });

  it('stays locked until every reason is released', () => {
    const lock = createInputLock();
    lock.hold('loading');
    lock.hold('layout');
    lock.release('loading');
    assert.equal(lock.locked, true);
    lock.release('layout');
    assert.equal(lock.locked, false);
  });

  it('treats repeated holds of one reason as a single hold', () => {
    const lock = createInputLock();
    lock.hold('pan');
    lock.hold('pan');
    lock.release('pan');
    assert.equal(lock.locked, false);
    lock.release('never-held');
    assert.equal(lock.locked, false);
  });

  it('tolerates a missing handler', () => {
    assert.doesNotThrow(() => createInputLock().guard(undefined)('x'));
  });
});
