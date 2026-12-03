import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick, reactive, type App } from 'vue'
import OrderDetailDialog from './OrderDetailDialog.vue'
import { adminAPI } from '@/api/admin'
import { readPendingOrderRefund } from '@/utils/pendingOrderRefund'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'zh-CN' } }),
}))
vi.mock('@/api/admin', () => ({
  adminAPI: { getOrder: vi.fn(), getProcurementOrders: vi.fn(), manualRefundOrder: vi.fn(), refundOrderToWallet: vi.fn() },
}))
vi.mock('@/components/IdCell.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/components/ui/dialog', () => {
  const component = { template: '<div><slot /></div>' }
  return { Dialog: component, DialogScrollContent: component, DialogHeader: component, DialogTitle: component }
})
vi.mock('@/components/ui/card', () => {
  const component = { template: '<div><slot /></div>' }
  return { Card: component, CardContent: component }
})
vi.mock('@/components/ui/table', () => {
  const component = { template: '<div><slot /></div>' }
  return { Table: component, TableBody: component, TableCell: component, TableHead: component, TableHeader: component, TableRow: component }
})
vi.mock('@/components/ui/button', () => ({ Button: { template: '<button><slot /></button>' } }))
vi.mock('@/components/ui/input', () => ({
  Input: { props: ['modelValue'], emits: ['update:modelValue'], template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />' },
}))
vi.mock('@/components/ui/checkbox', () => ({
  Checkbox: { props: ['modelValue'], emits: ['update:modelValue'], template: '<input type="checkbox" :checked="modelValue" @change="$emit(\'update:modelValue\', $event.target.checked)" />' },
}))

const order = {
  id: 12, order_no: 'test-order', user_id: 0, status: 'delivered',
  paid_at: '2026-11-30T00:00:00Z', total_amount: '10.00',
  refunded_amount: '0.00', currency: 'CNY', items: [],
}
let app: App | undefined
let root: HTMLDivElement

async function openDialog(viewOrder = order) {
  root = document.createElement('div')
  document.body.appendChild(root)
  const props = reactive({ modelValue: false, order: viewOrder, siteCurrency: 'CNY', maxRefundDays: 0 })
  app = createApp({ components: { OrderDetailDialog }, setup: () => ({ props }), template: '<OrderDetailDialog v-bind="props" />' })
  app.mount(root)
  props.modelValue = true
  await vi.waitFor(() => expect(root.querySelector('input[placeholder="admin.orders.refundAmountPlaceholder"]')).not.toBeNull())
}

function submitRefund(key = 'admin.orders.manualRefundSubmit') {
  const button = [...root.querySelectorAll('button')].find(item => item.textContent?.includes(key))
  expect(button).toBeDefined()
  button!.closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
}

beforeEach(() => {
  sessionStorage.clear()
  vi.clearAllMocks()
  vi.mocked(adminAPI.getOrder).mockResolvedValue({ data: { data: { ...order } } } as never)
  vi.mocked(adminAPI.getProcurementOrders).mockResolvedValue({ data: { data: [] } } as never)
})

afterEach(() => {
  app?.unmount()
  app = undefined
  root?.remove()
})

describe('order refund retries', () => {
  it('restores the submitted request after an uncertain result and retries even after the order is fully refunded', async () => {
    vi.mocked(adminAPI.manualRefundOrder)
      .mockRejectedValueOnce(new Error('timeout'))
      .mockRejectedValueOnce(Object.assign(new Error('forbidden'), { statusCode: 403 }))
      .mockResolvedValueOnce({ data: {} } as never)
    await openDialog()
    const input = root.querySelector<HTMLInputElement>('input[placeholder="admin.orders.refundAmountPlaceholder"]')!
    input.value = '2.00'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    submitRefund()
    await vi.waitFor(() => expect(adminAPI.manualRefundOrder).toHaveBeenCalledTimes(1))
    await vi.waitFor(() => expect(root.textContent).toContain('timeout'))
    const pending = readPendingOrderRefund()!
    expect(pending.payload.request_id).toMatch(/^[a-f0-9]{32}$/)
    app?.unmount()
    root.remove()
    vi.mocked(adminAPI.getOrder).mockResolvedValue({ data: { data: { ...order, status: 'refunded', refunded_amount: '10.00' } } } as never)
    await openDialog()
    const restored = root.querySelector<HTMLInputElement>('input[placeholder="admin.orders.refundAmountPlaceholder"]')!
    expect(restored.value).toBe('2.00')
    expect(restored.disabled).toBe(true)
    submitRefund()
    await vi.waitFor(() => expect(adminAPI.manualRefundOrder).toHaveBeenCalledTimes(2))
    expect(vi.mocked(adminAPI.manualRefundOrder).mock.calls[1]).toEqual(vi.mocked(adminAPI.manualRefundOrder).mock.calls[0])
    await vi.waitFor(() => expect(root.textContent).toContain('forbidden'))
    expect(readPendingOrderRefund()).toEqual(pending)
    submitRefund()
    await vi.waitFor(() => expect(adminAPI.manualRefundOrder).toHaveBeenCalledTimes(3))
    expect(vi.mocked(adminAPI.manualRefundOrder).mock.calls[2]).toEqual(vi.mocked(adminAPI.manualRefundOrder).mock.calls[0])
    await vi.waitFor(() => expect(readPendingOrderRefund()).toBeNull())
  })

  it('releases a confirmed rejection and uses a fresh request id for a new wallet refund', async () => {
    const walletOrder = { ...order, user_id: 7 }
    vi.mocked(adminAPI.getOrder).mockResolvedValue({ data: { data: walletOrder } } as never)
    const rejected = Object.assign(new Error('rejected'), { statusCode: 400 })
    vi.mocked(adminAPI.refundOrderToWallet).mockRejectedValueOnce(rejected).mockResolvedValueOnce({ data: {} } as never)
    await openDialog(walletOrder)
    const input = root.querySelector<HTMLInputElement>('input[placeholder="admin.orders.refundAmountPlaceholder"]')!
    input.value = '2.00'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    submitRefund('admin.orders.refundSubmit')
    await vi.waitFor(() => expect(root.textContent).toContain('rejected'))
    expect(readPendingOrderRefund()).toBeNull()
    expect(input.disabled).toBe(false)
    const firstRequest = vi.mocked(adminAPI.refundOrderToWallet).mock.calls[0]![1].request_id
    submitRefund('admin.orders.refundSubmit')
    await vi.waitFor(() => expect(adminAPI.refundOrderToWallet).toHaveBeenCalledTimes(2))
    expect(vi.mocked(adminAPI.refundOrderToWallet).mock.calls[1]![1].request_id).not.toBe(firstRequest)
    await vi.waitFor(() => expect(readPendingOrderRefund()).toBeNull())
  })
})
