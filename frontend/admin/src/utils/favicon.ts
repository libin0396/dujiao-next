import { getImageUrl } from './image'

const SITE_ICON_LINK_ID = 'site-favicon'

export function resolveSiteIconHref(value: unknown): string {
  const icon = String(value || '').trim()
  return icon ? getImageUrl(icon) : ''
}

export function applySiteIcon(value: unknown) {
  const href = resolveSiteIconHref(value)
  const existing = document.getElementById(SITE_ICON_LINK_ID) as HTMLLinkElement | null
  if (!href) {
    existing?.remove()
    return
  }
  const link = existing ?? document.createElement('link')
  link.id = SITE_ICON_LINK_ID
  link.rel = 'icon'
  link.href = href
  if (!existing) document.head.appendChild(link)
}
