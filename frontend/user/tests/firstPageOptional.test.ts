import assert from 'node:assert/strict'
import test from 'node:test'
import { trackFirstPage, waitForFirstPage } from '../src/utils/storefrontLoading.ts'

test('the first page reveals after the tracked catalog even if a secondary response is pending', async ({ mock }) => {
  mock.timers.enable({ apis: ['setTimeout'] })
  let completeCatalog!: () => void
  let completeNews!: () => void
  const catalog = new Promise<void>((resolve) => { completeCatalog = resolve })
  const news = new Promise<void>((resolve) => { completeNews = resolve })
  let newsReady = false
  void news.then(() => { newsReady = true })
  trackFirstPage(catalog)
  const frame = waitForFirstPage()
  completeCatalog()
  await frame
  assert.equal(newsReady, false)
  completeNews()
  await news
  assert.equal(newsReady, true)
})
