import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from './client'

vi.mock('@/i18n', () => ({ default: { global: { t: (key: string) => key, locale: { value: 'zh-CN' } } } }))
vi.mock('@/utils/notify', () => ({ notifyError: vi.fn() }))

afterEach(() => vi.unstubAllGlobals())

describe('admin request errors', () => {
  it('preserves the status code of a confirmed business rejection', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true, json: async () => ({ status_code: 409, msg: 'conflict' }),
    }))
    await expect(api.post('/admin/orders/12/manual-refund', {})).rejects.toMatchObject({
      message: 'conflict', statusCode: 409,
    })
  })

  it('leaves the status unknown after a network failure', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('network failure')))
    await expect(api.post('/admin/orders/12/manual-refund', {})).rejects.toMatchObject({
      statusCode: undefined,
    })
  })
})
