import { strict as assert } from 'node:assert'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { toast } from 'sonner'
import { createServer } from 'vite'

const root = fileURLToPath(new URL('..', import.meta.url))
let server
let notifyError
let ApiError

before(async () => {
  server = await createServer({
    root,
    configFile: false,
    resolve: { alias: { '@': `${root}/src` } },
    server: { middlewareMode: true },
    appType: 'custom',
  })
  ;({ notifyError } = await server.ssrLoadModule('/src/lib/notify.ts'))
  ;({ ApiError } = await server.ssrLoadModule('/src/lib/api/client.ts'))
})

after(async () => {
  await server.close()
})

test('operation errors use sonner and preserve request and field details', () => {
  notifyError('保存失败', new ApiError(400, 'invalid', '输入无效', 'request-123', [
    { field: 'name', code: 'required', message: '不能为空' },
  ]))
  const notification = toast.getHistory().at(-1)
  assert.equal(notification.type, 'error')
  assert.equal(notification.title, '保存失败')
  assert.equal(notification.description, '输入无效 · name: 不能为空 · requestId: request-123')
})

test('unknown errors provide a retry message', () => {
  notifyError('登录失败', null)
  const notification = toast.getHistory().at(-1)
  assert.equal(notification.type, 'error')
  assert.equal(notification.description, '请重试')
})
