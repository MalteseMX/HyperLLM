import type { WorkspaceMember } from '../../lib/api/types.ts'

type Role = WorkspaceMember['role']

export function canManageMember(actor: Role | undefined, target: Role): boolean {
  return actor === 'owner' || (actor === 'admin' && target !== 'owner')
}

export function canRemoveMember(actor: Role | undefined, target: Role, ownerCount: number): boolean {
  return canManageMember(actor, target) && (target !== 'owner' || ownerCount > 1)
}
