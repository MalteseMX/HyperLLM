import { useState } from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { FilterBar } from '../filter-bar'

function Harness({ onSubmit }: { onSubmit: () => void }) {
  const [val, setVal] = useState('')
  return (
    <FilterBar
      searchValue={val}
      onSearchChange={setVal}
      onSearchSubmit={onSubmit}
      searchPlaceholder="搜索"
    />
  )
}

describe('FilterBar IME safety', () => {
  it('blocks premature Enter submission while IME is composing', () => {
    const onSubmit = vi.fn()
    render(<Harness onSubmit={onSubmit} />)

    const input = screen.getByRole('searchbox')
    fireEvent.compositionStart(input)
    fireEvent.keyDown(input, { key: 'Enter', isComposing: true })
    expect(onSubmit).not.toHaveBeenCalled()

    fireEvent.compositionEnd(input)
    fireEvent.submit(input.closest('form')!)
    expect(onSubmit).toHaveBeenCalledTimes(1)
  })
})
