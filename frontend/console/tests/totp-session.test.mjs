import { strict as assert } from 'node:assert'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

const root = fileURLToPath(new URL('..', import.meta.url))
let server
let session
let endpoints
let client
const originalFetch = globalThis.fetch

before(async () => {
  const storage = new Map()
  globalThis.window = { localStorage: {
    getItem: (key) => storage.get(key) ?? null,
    setItem: (key, value) => storage.set(key, value),
    removeItem: (key) => storage.delete(key),
  } }
  server = await createServer({
    root,
    configFile: false,
    resolve: { alias: { '@': `${root}/src` } },
    server: { middlewareMode: true },
    appType: 'custom',
  })
  session = await server.ssrLoadModule('/src/lib/session.ts')
  endpoints = await server.ssrLoadModule('/src/lib/api/endpoints.ts')
  client = await server.ssrLoadModule('/src/lib/api/client.ts')
})

after(async () => {
  globalThis.fetch = originalFetch
  delete globalThis.window
  await server.close()
})

function envelope(status, code, message, data = null) {
  return new Response(JSON.stringify({ code, message, data, errors: [], requestId: 'test' }), { status })
}

function startSession() {
  session.beginSession({ accessToken: 'old-access', refreshToken: 'old-refresh' })
}

test('an incorrect TOTP leaves the current session intact', async () => {
  startSession()
  let calls = 0
  globalThis.fetch = async () => {
    calls += 1
    return envelope(401, 'unauthenticated', 'invalid totp code')
  }
  await assert.rejects(endpoints.confirmTotp('000000'), /invalid totp code/)
  assert.equal(calls, 1)
  assert.equal(session.getAccessToken(), 'old-access')
  assert.equal(session.getRefreshToken(), 'old-refresh')
})

test('an expired access token refreshes before retrying TOTP confirmation', async () => {
  startSession()
  const paths = []
  globalThis.fetch = async (url) => {
    paths.push(url)
    if (paths.length === 1) return envelope(401, 'unauthenticated', 'access token expired')
    if (paths.length === 2) return envelope(200, 'ok', 'ok', { accessToken: 'new-access', refreshToken: 'new-refresh' })
    return envelope(200, 'ok', 'ok', { codes: ['recovery-code'] })
  }
  assert.deepEqual(await endpoints.confirmTotp('123456'), { codes: ['recovery-code'] })
  assert.equal(paths.length, 3)
  assert.match(paths[1], /\/auth\/refresh$/)
  assert.equal(session.getAccessToken(), 'new-access')
  assert.equal(session.getRefreshToken(), 'new-refresh')
})


test('an unexpected unauthorized response clears the session', async () => {
  startSession()
  globalThis.fetch = async () => new Response('unauthorized', { status: 401 })
  await assert.rejects(client.request('/test', { retryOn401: false }))
  assert.equal(session.getAccessToken(), null)
  assert.equal(session.getRefreshToken(), null)
})
