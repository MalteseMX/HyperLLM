import type { AuthAdapter } from '@hyperllm/shared'
import type { UserAccountDTO } from '../types/console'
import { consoleApi, consoleClient } from './console'

export const consoleAuthAdapter: AuthAdapter<UserAccountDTO> = {
  client: consoleClient,
  login: consoleApi.login,
  logout: async () => {
    await consoleApi.logout()
  },
  getMe: consoleApi.getMe,
  setupTOTP: consoleApi.setupTOTP,
  confirmTOTP: consoleApi.confirmTOTP,
  regenerateRecoveryCodes: consoleApi.regenerateRecoveryCodes,
}
