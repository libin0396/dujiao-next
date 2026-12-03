import assert from 'node:assert/strict'
import test from 'node:test'
import * as bootstrap from '../src/utils/homeBootstrap.ts'

function documentWith(value: unknown) {
  let removed = false
  return {
    getElementById(id: string) {
      assert.equal(id, '__DJ_PAGE_BOOTSTRAP__')
      return removed ? null : { textContent: JSON.stringify(value), remove: () => { removed = true } }
    },
  } as unknown as Document
}

test('takes the inline page config and product once for the exact document path', () => {
  assert.equal(typeof bootstrap.takePageBootstrap, 'function')
  const payload = { route: '/products/first', config: { server_time: 123 }, product: { slug: 'first' } }
  const doc = documentWith(payload)
  assert.deepEqual(bootstrap.takePageBootstrap(doc, '/products/first'), payload)
  assert.equal(bootstrap.takePageBootstrap(doc, '/products/first'), undefined)
})

test('discards a different-path payload and accepts config-only pages', () => {
  assert.equal(typeof bootstrap.takePageBootstrap, 'function')
  const config = { title: 'Store' }
  const mismatched = documentWith({ route: '/guest/orders', config })
  assert.equal(bootstrap.takePageBootstrap(mismatched, '/about'), undefined)
  assert.equal(bootstrap.takePageBootstrap(mismatched, '/guest/orders'), undefined)
  assert.deepEqual(bootstrap.takePageBootstrap(documentWith({ route: '/about', config }), '/about'), { route: '/about', config })
})

test('cannot reuse an inlined product for a later slug', () => {
  assert.equal(typeof bootstrap.takeProductBootstrap, 'function')
  const first = { slug: 'first', price_amount: '8.73' }
  const meta = { pageProduct: first }
  assert.equal(bootstrap.takeProductBootstrap(meta, 'second'), undefined)
  assert.equal(bootstrap.takeProductBootstrap(meta, 'first'), undefined)
  assert.equal(bootstrap.takeProductBootstrap({ pageProduct: first }, 'first'), first)
})
