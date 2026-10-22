import { expect, test } from '@playwright/test'
import { fail, mockApi, pageResult, respond, tokens } from './fixtures'

test('login requests a verification code only after credentials pass', async ({ page }) => {
  const submissions: Record<string, string>[] = []
  await mockApi(page, async (route, url) => {
    if (url.pathname.endsWith('/auth/login')) {
      const body = route.request().postDataJSON()
      submissions.push(body)
      if (!body.totpCode && !body.recoveryCode) {
        await fail(route, 'second factor required', 428, 'second_factor_required')
      } else {
        await respond(route, tokens)
      }
    } else {
      await respond(route, pageResult([]))
    }
  })
  await page.goto('/login')
  await expect(page.getByLabel('验证码', { exact: true })).toHaveCount(0)
  await expect(page.getByText('恢复码', { exact: true })).toHaveCount(0)
  await page.getByLabel('邮箱').fill('admin@example.com')
  await page.getByLabel('密码', { exact: true }).fill('test-password')
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByLabel('验证码', { exact: true })).toBeFocused()
  expect(submissions[0]).toEqual({ email: 'admin@example.com', password: 'test-password' })
  await page.getByLabel('验证码', { exact: true }).fill('123456')
  await page.getByRole('button', { name: '无法使用验证器？使用恢复码' }).click()
  await expect(page.getByLabel('恢复码', { exact: true })).toHaveValue('')
  await page.getByRole('button', { name: '验证并登录' }).click()
  await expect(page.getByText('请输入恢复码', { exact: true })).toBeVisible()
  expect(submissions).toHaveLength(1)
  await page.getByLabel('恢复码', { exact: true }).fill('saved-recovery-code')
  await page.getByRole('button', { name: '验证并登录' }).click()
  await expect(page).toHaveURL(/\/workspaces$/)
  expect(submissions[1]).toEqual({ email: 'admin@example.com', password: 'test-password', recoveryCode: 'saved-recovery-code' })
})

test('password-only accounts log in directly and invalid credentials stay on the first step', async ({ page }) => {
  let attempts = 0
  await mockApi(page, async (route, url) => {
    if (url.pathname.endsWith('/auth/login')) {
      attempts++
      if (attempts === 1) await fail(route, 'invalid email or password', 401, 'unauthenticated')
      else await respond(route, tokens)
    } else await respond(route, pageResult([]))
  })
  await page.goto('/login')
  await page.getByLabel('邮箱').fill('admin@example.com')
  await page.getByLabel('密码', { exact: true }).fill('test-password')
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByText('invalid email or password')).toBeVisible()
  await expect(page.getByLabel('邮箱')).toBeVisible()
  await expect(page.getByLabel('验证码', { exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page).toHaveURL(/\/workspaces$/)
})
