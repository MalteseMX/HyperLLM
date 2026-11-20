import type { AuthAdapter } from '@hyperllm/shared'
import type { AdminAccountDTO } from '../types/admin'
import { adminApi, adminClient } from './admin'

export const adminAuthAdapter: AuthAdapter<AdminAccountDTO> = {
  client: adminClient,
  login: adminApi.login,
  logout: async () => {
    await adminApi.logout()
  },
  getMe: adminApi.getMe,
  setupTOTP: adminApi.setupTOTP,
  confirmTOTP: adminApi.confirmTOTP,
  regenerateRecoveryCodes: adminApi.regenerateRecoveryCodes,
}
