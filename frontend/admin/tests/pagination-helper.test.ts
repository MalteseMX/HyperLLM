import assert from 'node:assert/strict'
import test from 'node:test'
import { loadAllOptions } from '../src/lib/api/pagination.ts'
import type { PageParams } from '../src/lib/api/endpoints.ts'
import type { PageResult } from '../src/lib/api/types.ts'

type Item = { id: string }

function result(items: Item[], offset: number, limit: number, total: number | null = null): PageResult<Item> {
  return { items, offset, limit, total }
}

test('loads beyond 200 candidates and deduplicates ids', async () => {
  const offsets: number[] = []
  const signal = new AbortController().signal
  const all = await loadAllOptions(async (page, requestSignal) => {
    assert.equal(requestSignal, signal)
    assert.equal(page.limit, 200)
    offsets.push(page.offset ?? 0)
    if (page.offset === 0) {
      return result(Array.from({ length: 200 }, (_, i) => ({ id: String(i) })), 0, 200)
    }
    return result([{ id: '199' }, { id: '200' }], 200, 200)
  }, signal)
  assert.deepEqual(offsets, [0, 200])
  assert.equal(all.length, 201)
  assert.equal(all.at(-1)?.id, '200')
})

test('uses the server page size and handles an empty final page', async () => {
  const offsets: number[] = []
  const all = await loadAllOptions(async (page) => {
    const offset = page.offset ?? 0
    offsets.push(offset)
    return result(offset < 4 ? [{ id: String(offset) }, { id: String(offset + 1) }] : [], offset, 2)
  })
  assert.deepEqual(offsets, [0, 2, 4])
  assert.equal(all.length, 4)
})

test('stops when the known total is covered', async () => {
  let calls = 0
  await loadAllOptions(async () => {
    calls++
    return result([{ id: 'one' }], 0, 1, 1)
  })
  assert.equal(calls, 1)
})

test('propagates a later-page failure without returning partial options', async () => {
  const failure = new Error('second page failed')
  await assert.rejects(loadAllOptions(async (page) => {
    if (page.offset === 0) return result([{ id: 'one' }], 0, 1)
    throw failure
  }), failure)
})

test('honors cancellation before requesting any pages', async () => {
  const controller = new AbortController()
  controller.abort()
  let called = false
  await assert.rejects(loadAllOptions(async () => {
    called = true
    return result([], 0, 200)
  }, controller.signal), { name: 'AbortError' })
  assert.equal(called, false)
})

test('honors cancellation while a page is in flight', async () => {
  const controller = new AbortController()
  await assert.rejects(loadAllOptions(async () => {
    controller.abort()
    return result([{ id: 'one' }], 0, 200)
  }, controller.signal), { name: 'AbortError' })
})

test('rejects pages that do not advance the offset', async () => {
  const fetchPage = async (_page: PageParams) => result([{ id: 'one' }], 0, 1)
  await assert.rejects(loadAllOptions(fetchPage), /资源分页未前进/)
})
