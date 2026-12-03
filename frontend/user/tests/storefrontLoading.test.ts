import assert from 'node:assert/strict'
import test from 'node:test'
import { createNavigationLoading, revealAfterHomeStyles, trackFirstPage, waitForFirstPage } from '../src/utils/storefrontLoading.ts'

class DeferredStylesheet extends EventTarget {
  media = 'print'
  sheet: object | null = null
  hasAttribute() { return false }
}

test('a stalled first-page request reveals the frame at the deadline', async ({ mock }) => {
  mock.timers.enable({ apis: ['setTimeout'] })
  let revealed = false
  trackFirstPage(new Promise(() => {}))
  const ready = waitForFirstPage().then(() => { revealed = true })
  mock.timers.tick(2699)
  await new Promise<void>((resolve) => setImmediate(resolve))
  assert.equal(revealed, false)
  mock.timers.tick(1)
  await new Promise<void>((resolve) => setImmediate(resolve))
  assert.equal(revealed, true)
  await ready
})

test('keeps the startup screen until the main stylesheet can be applied', () => {
  const link = new DeferredStylesheet()
  let revealed = 0
  revealAfterHomeStyles(link as unknown as HTMLLinkElement, () => true, () => {
    assert.equal(link.media, 'all')
    revealed++
  }, () => assert.fail('unexpected recovery screen'))
  assert.equal(revealed, 0)
  link.sheet = { cssRules: [{}] }
  link.dispatchEvent(new Event('load'))
  link.dispatchEvent(new Event('load'))
  assert.equal(revealed, 1)
})

test('offers recovery instead of revealing unstyled content when the stylesheet fails', () => {
  const link = new DeferredStylesheet()
  let failed = 0
  revealAfterHomeStyles(link as unknown as HTMLLinkElement, () => false, () => assert.fail('unstyled app revealed'), () => failed++)
  link.dispatchEvent(new Event('error'))
  assert.equal(link.media, 'print')
  assert.equal(failed, 1)
})

test('offers recovery when no stylesheet event arrives by the deadline', ({ mock }) => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const link = new DeferredStylesheet()
  let failed = 0
  revealAfterHomeStyles(link as unknown as HTMLLinkElement, () => false, () => assert.fail('unstyled app revealed'), () => failed++)
  mock.timers.tick(12_000)
  assert.equal(failed, 1)
})

test('navigation loading is delayed for 150 ms and ignores completion of an older navigation', ({ mock }) => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const changes: boolean[] = []
  const navigation = createNavigationLoading((shown) => changes.push(shown))
  const fast = {}, slow = {}, latest = {}
  navigation.start(fast)
  mock.timers.tick(149)
  navigation.finish(fast)
  mock.timers.tick(150)
  assert.deepEqual(changes, [])
  navigation.start(slow)
  mock.timers.tick(150)
  navigation.start(latest)
  navigation.finish(slow)
  assert.deepEqual(changes, [true])
  navigation.finish(latest)
  assert.deepEqual(changes, [true, false])
})

test('an empty CSSOM sheet does not prove a stylesheet loaded successfully', () => {
  const link = new DeferredStylesheet()
  link.sheet = { cssRules: [] }
  revealAfterHomeStyles(link as unknown as HTMLLinkElement, () => false, () => assert.fail('empty stylesheet revealed the app'), () => {})
  link.dispatchEvent(new Event('error'))
  assert.equal(link.media, 'print')
})

test('keeps the startup screen when media changed but styles have not been applied', () => {
  const link = new DeferredStylesheet()
  link.sheet = { cssRules: [{}] }
  let applied = false
  let revealed = false
  let frame: FrameRequestCallback | undefined
  const original = globalThis.requestAnimationFrame
  globalThis.requestAnimationFrame = (callback) => { frame = callback; return 1 }
  try {
    revealAfterHomeStyles(link as unknown as HTMLLinkElement, () => applied, () => { revealed = true }, () => assert.fail('unexpected recovery screen'))
    assert.equal(link.media, 'all')
    assert.equal(revealed, false)
    applied = true
    assert(frame)
    frame(performance.now())
    assert.equal(revealed, true)
  } finally {
    globalThis.requestAnimationFrame = original
  }
})
