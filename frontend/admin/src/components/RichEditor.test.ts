import { afterEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import RichEditor from './RichEditor.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/admin/MediaPicker.vue', () => ({ default: { render: () => null } }))

let app: App | undefined
let root: HTMLDivElement | undefined

afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.restoreAllMocks()
})

it('updates editor content without emitting or registering duplicate link extensions', async () => {
  const warning = vi.spyOn(console, 'warn').mockImplementation(() => {})
  const updated = vi.fn()
  const content = ref('<p>Before</p>')
  root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp({
    render: () => h(RichEditor, { modelValue: content.value, 'onUpdate:modelValue': updated }),
  })
  app.mount(root)
  await vi.waitFor(() => expect(root?.querySelector('.ProseMirror')?.textContent).toContain('Before'))
  expect(warning.mock.calls.flat().join(' ')).not.toContain('Duplicate extension names')

  content.value = '<p><a href="https://example.com">After</a></p>'
  await nextTick()
  await vi.waitFor(() => expect(root?.querySelector('.ProseMirror a')?.textContent).toBe('After'))
  expect(updated).not.toHaveBeenCalled()
})


it('preserves formatted text when pasting into the editor', async () => {
  const updated = vi.fn()
  root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp(RichEditor, { modelValue: '<p></p>', 'onUpdate:modelValue': updated })
  app.mount(root)
  await vi.waitFor(() => expect(root?.querySelector('.ProseMirror')).not.toBeNull())
  const editable = root.querySelector<HTMLElement>('.ProseMirror')!
  editable.focus()
  const paste = new Event('paste', { bubbles: true, cancelable: true })
  Object.defineProperty(paste, 'clipboardData', {
    value: {
      getData: (type: string) => ({ 'text/html': '<p><strong>Pasted</strong></p>', 'text/plain': 'Pasted' }[type] || ''),
      files: [],
    },
  })
  editable.dispatchEvent(paste)
  await vi.waitFor(() => expect(root?.querySelector('.ProseMirror strong')?.textContent).toBe('Pasted'))
  expect(updated).toHaveBeenCalledWith(expect.stringContaining('<strong>Pasted</strong>'))
})
