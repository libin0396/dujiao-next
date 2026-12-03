import type { ApiResponse } from '../api/client'
import type { StorefrontTemplate } from '../templates/registry'
import type { PublicCategory } from './category'

export interface HomeBootstrap {
  config: Record<string, unknown>
  template: StorefrontTemplate
  categories: PublicCategory[]
  products: any[]
  pagination: NonNullable<ApiResponse['pagination']>
  banners: any[]
  posts: any[]
}

function takeJSON<T>(doc: Pick<Document, 'getElementById'>, id: string): T | undefined {
  const source = doc.getElementById(id)
  if (!source) return
  const raw = source.textContent
  source.remove()
  try {
    return JSON.parse(raw ?? '') as T
  } catch {
    // A partial document uses the regular API startup path.
  }
}

export function takeHomeBootstrap(doc: Pick<Document, 'getElementById'>): HomeBootstrap | undefined {
  const home = takeJSON<HomeBootstrap>(doc, '__DJ_HOME_BOOTSTRAP__')
  if (home?.config && home.pagination?.page === 1 && Array.isArray(home.categories) &&
    Array.isArray(home.products) && Array.isArray(home.banners) && Array.isArray(home.posts)) {
    return home
  }
}

export type BootstrappedProduct = Record<string, unknown> & { slug: string }

interface PageBootstrap {
  config: Record<string, unknown>
  route: string
  product?: BootstrappedProduct
}

export function takePageBootstrap(doc: Pick<Document, 'getElementById'>, pathname: string): PageBootstrap | undefined {
  const page = takeJSON<PageBootstrap>(doc, '__DJ_PAGE_BOOTSTRAP__')
  if (page?.route === pathname && page.config && typeof page.config === 'object' && !Array.isArray(page.config)) {
    return page
  }
}

export function takeProductBootstrap(meta: { pageProduct?: BootstrappedProduct }, slug: string) {
  const product = meta.pageProduct
  delete meta.pageProduct
  if (product?.slug === slug) return product
}

export function navigationServerClock(navigation: { requestStart: number; responseStart: number; serverTiming?: ReadonlyArray<{ name: string; description: string }> } | undefined, timeOrigin: number, now: number) {
  if (!navigation) return { clientReference: now }
  const clientReference = timeOrigin + (navigation.requestStart + navigation.responseStart) / 2
  const stamp = navigation.serverTiming?.find(metric => metric.name === 'djclock')?.description
  if (!stamp || !/^\d+$/.test(stamp)) return { clientReference }
  const serverTime = Number(stamp)
  return Number.isSafeInteger(serverTime) && serverTime > 0 ? { clientReference, serverTime } : { clientReference }
}
