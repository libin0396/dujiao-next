import assert from 'node:assert/strict'
import test from 'node:test'
import * as bootstrap from '../src/utils/homeBootstrap.ts'

test('uses the timestamp from the revalidated document rather than cached markup', () => {
  assert.equal(typeof bootstrap.navigationServerClock, 'function')
  const current = {
    requestStart: 100,
    responseStart: 300,
    serverTiming: [{ name: 'cfCacheStatus', description: 'DYNAMIC' }, { name: 'djclock', description: '1200' }],
  }
  assert.deepEqual(bootstrap.navigationServerClock(current, 1000, 1500), { clientReference: 1200, serverTime: 1200 })
})

test('keeps the local clock when no trustworthy navigation timestamp is available', () => {
  assert.equal(typeof bootstrap.navigationServerClock, 'function')
  const current = { requestStart: 100, responseStart: 300, serverTiming: [{ name: 'djclock', description: 'wrong' }] }
  assert.deepEqual(bootstrap.navigationServerClock(current, 1000, 1500), { clientReference: 1200 })
  assert.deepEqual(bootstrap.navigationServerClock(undefined, 1000, 1500), { clientReference: 1500 })
})
