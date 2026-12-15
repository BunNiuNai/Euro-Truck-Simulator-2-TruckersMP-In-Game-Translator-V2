import assert from 'node:assert/strict'
import test from 'node:test'
import { clampContextMenuPosition } from '../src/overlay/contextMenuGeometry.ts'

test('context menu stays inside the viewport with a two-pixel margin', () => {
  assert.deepEqual(clampContextMenuPosition(500, 400, 800, 600, 150, 62), {
    left: 500,
    top: 400,
  })
  assert.deepEqual(clampContextMenuPosition(790, 590, 800, 600, 150, 62), {
    left: 648,
    top: 536,
  })
})

test('negative, non-finite and oversized menu positions are clamped safely', () => {
  assert.deepEqual(clampContextMenuPosition(-10, -20, 800, 600, 150, 62), {
    left: 0,
    top: 0,
  })
  assert.deepEqual(clampContextMenuPosition(Number.NaN, Number.POSITIVE_INFINITY, 800, 600, 150, 62), {
    left: 0,
    top: 0,
  })
  assert.deepEqual(clampContextMenuPosition(20, 20, 100, 40, 150, 62), {
    left: 0,
    top: 0,
  })
})
