import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { canManageMember, canRemoveMember } from '../src/features/workspaces/member-permissions.ts'

test('only managers may manage members and only owners may manage owners', () => {
  assert.equal(canManageMember('member', 'member'), false)
  assert.equal(canManageMember(undefined, 'member'), false)
  assert.equal(canManageMember('admin', 'member'), true)
  assert.equal(canManageMember('admin', 'owner'), false)
  assert.equal(canManageMember('owner', 'owner'), true)
})

test('the last owner cannot be removed', () => {
  assert.equal(canRemoveMember('owner', 'owner', 1), false)
  assert.equal(canRemoveMember('owner', 'owner', 2), true)
  assert.equal(canRemoveMember('admin', 'owner', 2), false)
  assert.equal(canRemoveMember('admin', 'member', 1), true)
})
