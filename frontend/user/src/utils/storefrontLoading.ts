export function revealAfterHomeStyles(link: HTMLLinkElement, stylesApplied: () => boolean, reveal: () => void, failed: () => void) {
  const isLoaded = () => {
    try {
      return (link.sheet?.cssRules.length ?? 0) > 0
    } catch {
      return false
    }
  }
  let frame = 0
  const cleanup = () => {
    clearTimeout(timer)
    if (frame) cancelAnimationFrame(frame)
    link.removeEventListener('load', onLoad)
    link.removeEventListener('error', onError)
  }
  const onError = () => {
    cleanup()
    failed()
  }
  const revealWhenStyled = () => {
    frame = 0
    if (stylesApplied()) {
      cleanup()
      reveal()
    } else {
      frame = requestAnimationFrame(revealWhenStyled)
    }
  }
  const onLoad = () => {
    if (!isLoaded() || frame) return
    link.media = 'all'
    revealWhenStyled()
  }
  const timer = setTimeout(onError, 12_000)
  link.fetchPriority = 'high'
  link.addEventListener('load', onLoad)
  link.addEventListener('error', onError)
  if (link.hasAttribute?.('data-failed')) onError()
  else onLoad()
}

export function createNavigationLoading(setVisible: (visible: boolean) => void) {
  let current: object | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let visible = false
  return {
    start(target: object) {
      current = target
      clearTimeout(timer)
      if (!visible) {
        timer = setTimeout(() => {
          visible = true
          setVisible(true)
        }, 150)
      }
    },
    finish(target: object) {
      if (current !== target) return
      current = undefined
      clearTimeout(timer)
      if (visible) {
        visible = false
        setVisible(false)
      }
    },
  }
}

let firstPageWork: Promise<unknown>[] | undefined = []

export function trackFirstPage<T>(work: Promise<T>): Promise<T> {
  firstPageWork?.push(work)
  return work
}

export function waitForFirstPage() {
  const work = firstPageWork ?? []
  firstPageWork = undefined
  if (!work.length) return Promise.resolve()
  let timer: ReturnType<typeof setTimeout> | undefined
  const deadline = new Promise<void>((resolve) => { timer = setTimeout(resolve, 2700) })
  return Promise.race([Promise.allSettled(work), deadline]).finally(() => clearTimeout(timer))
}
