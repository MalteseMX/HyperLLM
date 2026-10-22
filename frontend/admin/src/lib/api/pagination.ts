import type { PageParams } from '@/lib/api/endpoints'
import type { PageResult } from '@/lib/api/types'

export async function loadAllOptions<T extends { id: string }>(
  fetchPage: (page: PageParams, signal?: AbortSignal) => Promise<PageResult<T>>,
  signal?: AbortSignal,
): Promise<T[]> {
  const items = new Map<string, T>()
  let offset = 0

  while (true) {
    signal?.throwIfAborted()
    const page = await fetchPage({ limit: 200, offset }, signal)
    signal?.throwIfAborted()
    for (const item of page.items) {
      items.set(item.id, item)
    }
    const nextOffset = page.offset + page.items.length
    if (
      page.items.length === 0 ||
      page.items.length < page.limit ||
      (page.total !== null && nextOffset >= page.total)
    ) {
      return [...items.values()]
    }
    if (nextOffset <= offset) {
      throw new Error('资源分页未前进，请重试。')
    }
    offset = nextOffset
  }
}
