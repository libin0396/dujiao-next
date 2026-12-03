package web

import (
	"html"

	"github.com/dujiao-next/internal/i18n"
)

func userBootLabels(locale string) [2]string {
	labels := map[string][2]string{
		i18n.LocaleZH: {"加载中...", "重试"},
		i18n.LocaleTW: {"載入中...", "重試"},
		i18n.LocaleEN: {"Loading...", "Retry"},
	}[locale]
	if labels[0] == "" {
		return [2]string{"加载中...", "重试"}
	}
	return labels
}

func userBootMarkup(locale string) string {
	labels := userBootLabels(locale)
	return `<div id="dj-user-boot" data-page="content" data-featured="false" data-list="false" data-banner="false" role="status" aria-live="polite" aria-label="` + html.EscapeString(labels[0]) + `"><!-- dj-user-skeleton --><nav class="dj-user-boot-recovery"><a href="">` + html.EscapeString(labels[1]) + `</a>` + userNavigation(locale) + `</nav></div>` + userNoscriptNavigation(locale)
}

func userSkeleton(page string) string {
	const card = `<div class="dj-skeleton-card" data-skeleton-card><i></i><span><b></b><b></b><b></b></span></div>`
	const field = `<div><b></b><i></i></div>`
	var content string
	switch page {
	case "catalog":
		content = `<div class="dj-skeleton-banner"></div><div class="dj-skeleton-catalog"><aside><i></i><b></b><b></b><b></b></aside><section><div class="dj-skeleton-heading"><i></i><b></b></div><div class="dj-skeleton-grid">` + card + card + card + card + card + card + card + `</div></section></div>`
	case "detail":
		content = `<div class="dj-skeleton-detail"><div class="dj-skeleton-breadcrumb"></div><div class="dj-skeleton-detail-grid"><div class="dj-skeleton-media"></div><div class="dj-skeleton-panel"><b></b><b></b><b></b><b></b></div></div></div>`
	case "form":
		content = `<div class="dj-skeleton-form"><div class="dj-skeleton-title"></div><div class="dj-skeleton-fields">` + field + field + field + `<i></i></div></div>`
	default:
		content = `<div class="dj-skeleton-content"><div class="dj-skeleton-title"></div><div class="dj-skeleton-panel"><b></b><b></b><b></b></div></div>`
	}
	return `<div class="dj-skeleton" aria-hidden="true"><header class="dj-skeleton-header"><i></i><span><b></b><b></b><b></b></span><i></i></header><main class="dj-skeleton-main">` + content + `</main></div>`
}
