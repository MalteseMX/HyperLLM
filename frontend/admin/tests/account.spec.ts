import { expect, test } from '@playwright/test'
import { admin, respond, startAdmin } from './fixtures'

const setup = { secret: 'JBSWY3DPEHPK3PXP', otpauthUri: 'otpauth://totp/HyperLLM:test?secret=JBSWY3DPEHPK3PXP&issuer=HyperLLM' }

for (const imageFails of [false, true]) {
  test(`authenticator enrollment supports ${imageFails ? 'manual fallback' : 'scanning'}`, async ({ page }) => {
    let confirms = 0
    await startAdmin(page, '/account', async (route, url) => {
      if (url.pathname.endsWith('/auth/totp/setup')) {
        await respond(route, { ...setup, otpauthUri: imageFails ? 'x'.repeat(16000) : setup.otpauthUri })
      } else if (url.pathname.endsWith('/auth/totp/confirm')) {
        confirms++
        await respond(route, { codes: ['recovery-one', 'recovery-two'] })
      } else {
        await respond(route, null)
      }
    })
    await page.route('**/api/v1/admin/admins/me', (route) => respond(route, { ...admin, totpEnabled: false }))
    await page.reload()
    await page.getByRole('button', { name: '启用两步验证', exact: true }).click()
    if (imageFails) {
      await expect(page.getByRole('alert')).toContainText('二维码生成失败')
    } else {
      await expect(page.getByRole('img', { name: /使用验证器扫描/ })).toHaveAttribute('src', /^data:image\/png;base64,/)
    }
    expect(confirms).toBe(0)
    await page.getByText('无法扫码？手动输入密钥', { exact: true }).click()
    await expect(page.getByText(setup.secret, { exact: true })).toBeVisible()
    await page.getByLabel('验证码', { exact: true }).fill('123456')
    await page.getByRole('button', { name: '确认启用', exact: true }).click()
    await expect(page.getByRole('dialog', { name: '恢复码', exact: true })).toBeVisible()
    await expect(page.getByText('recovery-one', { exact: true })).toBeVisible()
    expect(confirms).toBe(1)
  })
}
