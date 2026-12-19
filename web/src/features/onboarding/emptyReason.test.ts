import { describe, expect, it } from 'vite-plus/test'
import { emptyReasonOf, emptyReasons } from './emptyReason'

describe('emptyReasonOf', () => {
  it.each(emptyReasons)('reads %s', (reason) => {
    expect(emptyReasonOf({ empty_reason: reason })).toBe(reason)
  })

  it('reads none when the server sent none', () => {
    expect(emptyReasonOf({})).toBeNull()
  })

  it.each(['', 'whatever', 'constructor', 'SIGNED_OUT'])(
    'reads %j as none, so a newer server falls back to the generic text',
    (reason) => {
      expect(emptyReasonOf({ empty_reason: reason })).toBeNull()
    },
  )
})
