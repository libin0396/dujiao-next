import { beforeEach, describe, expect, it } from 'vitest'
import { clearPendingOrderRefund, readPendingOrderRefund, savePendingOrderRefund } from './pendingOrderRefund'

const refund = {
  orderId: 12,
  kind: 'wallet' as const,
  payload: { amount: '2.00', remark: 'refund', request_id: '0123456789abcdef0123456789abcdef' },
}

beforeEach(() => sessionStorage.clear())

describe('pending order refund', () => {
  it('persists the original request across reloads and refuses to replace it', () => {
    savePendingOrderRefund(refund)
    expect(readPendingOrderRefund()).toEqual(refund)
    expect(() => savePendingOrderRefund({ ...refund, orderId: 13 })).toThrow()
    expect(readPendingOrderRefund()).toEqual(refund)
  })

  it('only clears the operation with the matching request id', () => {
    savePendingOrderRefund(refund)
    clearPendingOrderRefund('ffffffffffffffffffffffffffffffff')
    expect(readPendingOrderRefund()).toEqual(refund)
    clearPendingOrderRefund(refund.payload.request_id)
    expect(readPendingOrderRefund()).toBeNull()
  })

  it('fails closed if persisted data is malformed', () => {
    sessionStorage.setItem('admin.pendingOrderRefund', '{broken')
    expect(() => readPendingOrderRefund()).toThrow()
  })
})
