import type { AdminManualRefundPayload, AdminRefundToWalletPayload } from '@/api/admin'

export type PendingOrderRefund =
  | { orderId: number; kind: 'wallet'; payload: AdminRefundToWalletPayload }
  | { orderId: number; kind: 'manual'; payload: AdminManualRefundPayload }

const storageKey = 'admin.pendingOrderRefund'

export function readPendingOrderRefund(): PendingOrderRefund | null {
  const stored = sessionStorage.getItem(storageKey)
  if (stored === null) return null
  const pending = JSON.parse(stored)
  if (!Number.isSafeInteger(pending?.orderId) || pending.orderId <= 0 ||
      !['wallet', 'manual'].includes(pending.kind) ||
      typeof pending.payload?.amount !== 'string' ||
      !/^[0-9a-f]{32}$/.test(pending.payload?.request_id) ||
      (pending.payload.remark !== undefined && typeof pending.payload.remark !== 'string') ||
      (pending.kind === 'manual' && typeof pending.payload.payment_fee_refunded !== 'boolean')) {
    throw new Error('Invalid pending refund')
  }
  return pending as PendingOrderRefund
}

export function savePendingOrderRefund(pending: PendingOrderRefund): void {
  if (readPendingOrderRefund()) throw new Error('Pending refund already exists')
  sessionStorage.setItem(storageKey, JSON.stringify(pending))
}

export function clearPendingOrderRefund(requestId: string): void {
  if (readPendingOrderRefund()?.payload.request_id === requestId) sessionStorage.removeItem(storageKey)
}
