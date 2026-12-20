import assert from 'node:assert/strict'
import test from 'node:test'
import { distanceFromBottom, nextFollowState } from '../src/composables/stickyScroll.ts'

test('near the bottom always resumes following', () => {
  assert.equal(
    nextFollowState(false, 500, { scrollTop: 3214, scrollHeight: 3480, clientHeight: 266 }),
    true,
  )
  assert.equal(
    nextFollowState(true, 3204, { scrollTop: 3214, scrollHeight: 3480, clientHeight: 266 }),
    true,
  )
  assert.equal(distanceFromBottom({ scrollTop: 3214, scrollHeight: 3480, clientHeight: 266 }), 0)
})

test('a real upward scroll away from the bottom stops following', () => {
  assert.equal(
    nextFollowState(true, 3214, { scrollTop: 3134, scrollHeight: 3480, clientHeight: 266 }),
    false,
  )
  // While already following was stopped, scrolling down but still far from bottom stays stopped.
  assert.equal(
    nextFollowState(false, 3134, { scrollTop: 3150, scrollHeight: 3480, clientHeight: 266 }),
    false,
  )
})

test('shrinking the viewport does not stop following', () => {
  // Reproduced in Chromium: at the bottom at font 14, shrinking the client height
  // from 266 to 136 made the browser shift scrollTop 5709 -> 5722 and fire scroll,
  // leaving a 117px gap.  That must not be mistaken for the user scrolling up.
  assert.equal(
    nextFollowState(true, 5709, { scrollTop: 5722, scrollHeight: 5975, clientHeight: 136 }),
    true,
  )
  // Same failure with the default font: client height 266 -> 36, scrollTop 3214 -> 3333.
  assert.equal(
    nextFollowState(true, 3214, { scrollTop: 3333, scrollHeight: 3480, clientHeight: 36 }),
    true,
  )
})

test('content growth while following keeps following even before re-pinning', () => {
  assert.equal(
    nextFollowState(true, 3214, { scrollTop: 3214, scrollHeight: 3599, clientHeight: 266 }),
    true,
  )
  // Removing the oldest item at max_messages can move scrollTop by itself, but the
  // scroll event is still at the bottom (gap 0), so following stays on.
  assert.equal(
    nextFollowState(true, 5506, { scrollTop: 5449, scrollHeight: 5715, clientHeight: 266 }),
    true,
  )
})

test('a gap above threshold without an upward scroll preserves the previous state', () => {
  const grown = { scrollTop: 3000, scrollHeight: 3500, clientHeight: 185 }
  assert.equal(nextFollowState(true, 3000, grown), true)
  assert.equal(nextFollowState(false, 3000, grown), false)
})
