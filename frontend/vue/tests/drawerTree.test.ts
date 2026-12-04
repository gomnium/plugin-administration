import { test } from 'node:test'
import assert from 'node:assert/strict'
import { move, ordered, type Node } from '../drawerTree.ts'

test('moving a group preserves children and rejects cycles', () => {
  const group = (id: string, parent: string | null): Node => ({
    id, parent, owner: 'directory', kind: 'group', title: id, target: '', position: 0,
  })
  const nodes = [group('people', null), group('team', 'people'), group('settings', null)]
  assert.equal(move(nodes, 'people', 'team'), nodes)
  const moved = ordered(move(nodes, 'people', 'settings'))
  assert.deepEqual(moved.map(n => [n.id, n.parent]), [
    ['settings', null], ['people', 'settings'], ['team', 'people'],
  ])
  const siblings = ordered(move(nodes, 'settings', null, 'people'))
  assert.deepEqual(siblings.map(n => [n.id, n.position]), [
    ['settings', 10], ['people', 20], ['team', 10],
  ])
})
