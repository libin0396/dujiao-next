package web

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"regexp"
	"strings"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/i18n"
)

//go:embed user_boot.css
var userBootCSS string

//go:embed user_boot_catalog.css
var userBootCatalogCSS string

//go:embed user_boot_detail.css
var userBootDetailCSS string

//go:embed user_boot_form.css
var userBootFormCSS string

//go:embed user_boot_content.css
var userBootContentCSS string

func withUserPageStyles(index []byte, page string) []byte {
	var css string
	if !bytes.Contains(index, []byte(`id="dj-user-boot" data-live-home`)) {
		switch page {
		case "catalog":
			css = userBootCatalogCSS
		case "detail":
			css = userBootDetailCSS
		case "form":
			css = userBootFormCSS
		default:
			css = userBootContentCSS
		}
	}
	var style string
	if css != "" {
		style = `<style id="dj-user-boot-page-css">` + css + `</style>`
	}
	return bytes.Replace(index, []byte("<!-- dj-user-skeleton-css -->"), []byte(style), 1)
}

var entryStylesheet = regexp.MustCompile(`<link rel="stylesheet" crossorigin href="/assets/index-[A-Za-z0-9_-]+\.css">`)

func userNavigation(locale string) string {
	return `<a href="/">` + html.EscapeString(i18n.T(locale, "storefront.home_title")) + `</a><a href="/products">` + html.EscapeString(i18n.T(locale, "storefront.products")) + `</a><a href="/guest/orders">` + html.EscapeString(i18n.T(locale, "storefront.guest_orders")) + `</a>`
}

func userNoscriptNavigation(locale string) string {
	return `<noscript><nav class="dj-user-noscript-nav">` + userNavigation(locale) + `</nav></noscript>`
}

func userSkeletonPage(path string) string {
	switch {
	case path == "/", path == "/index.html", path == "/products", strings.HasPrefix(path, "/categories/"):
		return "catalog"
	case strings.HasPrefix(path, "/products/"):
		return "detail"
	case path == "/guest/orders", strings.HasPrefix(path, "/guest/orders/"), path == "/checkout", strings.HasPrefix(path, "/checkout/"):
		return "form"
	default:
		return "content"
	}
}

func withUserBoot(index []byte, locale string) []byte {
	boot := userBootMarkup(locale)
	const themeScript = `<script>(function(){var root=document.documentElement;root.classList.add('dj-user-starting');var dark=false;try{var theme=localStorage.getItem('dujiao_theme');dark=theme?theme==='dark':window.matchMedia('(prefers-color-scheme: dark)').matches}catch(e){try{dark=window.matchMedia('(prefers-color-scheme: dark)').matches}catch(e){}}if(dark)root.classList.add('dark');setTimeout(function(){if(root.classList.contains('dj-user-starting')){var boot=document.getElementById('dj-user-boot');if(boot&&!boot.hasAttribute('data-live-home'))boot.dataset.failed=''}},25000)})()</script>`
	critical := themeScript + `<style id="dj-user-boot-css">` + userBootCSS + `</style><!-- dj-user-skeleton-css --><noscript><style>#dj-user-boot:not([data-live-home]){display:none}#dj-user-boot[data-live-home]{position:relative;width:auto;height:auto;overflow:visible}#app{display:none}</style></noscript>`
	index = bytes.Replace(index, []byte("<head>"), []byte("<head>"+critical), 1)
	index = bytes.Replace(index, []byte("<body>"), []byte("<body>"+boot), 1)
	stylesheet := entryStylesheet.Find(index)
	if stylesheet == nil {
		return index
	}
	deferred := bytes.Replace(stylesheet, []byte("<link "), []byte(`<link id="dj-home-main-css" media="print" onload="this.media='all'" onerror="this.dataset.failed=''" `), 1)
	return bytes.Replace(index, stylesheet, []byte(string(deferred)+"<noscript>"+string(stylesheet)+"</noscript>"), 1)
}

func readHomeAssets(fsys fs.FS, index []byte) map[string][]byte {
	return readPageAssets(fsys, index, "Home")
}

func readPageAssets(fsys fs.FS, index []byte, page string) map[string][]byte {
	var manifest map[string]struct {
		File    string   `json:"file"`
		CSS     []string `json:"css"`
		Imports []string `json:"imports"`
	}
	raw, err := fs.ReadFile(fsys, ".vite/manifest.json")
	if err != nil || json.Unmarshal(raw, &manifest) != nil {
		return nil
	}
	classic := "src/views/" + page + ".vue"
	vault := "src/templates/vault/" + page + ".vue"
	atelier := "src/templates/atelier/" + page + ".vue"
	if manifest[vault].File == "" {
		vault = classic
	}
	if manifest[atelier].File == "" {
		atelier = classic
	}
	homes := map[string][]string{
		constants.StorefrontTemplateClassic: {classic},
		constants.StorefrontTemplateVault:   {vault, "src/templates/vault/layout/VaultLayout.vue"},
		constants.StorefrontTemplateAtelier: {atelier, "src/templates/atelier/layout/AtelierLayout.vue"},
	}
	result := make(map[string][]byte, len(homes))
	for storefront, entries := range homes {
		var links bytes.Buffer
		seen := map[string]bool{}
		add := func(file, relation string) {
			if seen[file] || !fs.ValidPath(file) || !strings.HasPrefix(file, "assets/") || bytes.Contains(index, []byte(`="/`+file+`"`)) {
				return
			}
			seen[file] = true
			fmt.Fprintf(&links, "<link %s href=\"/%s\">\n", relation, html.EscapeString(file))
		}
		var visit func(string)
		visit = func(key string) {
			entry := manifest[key]
			if seen[key] || entry.File == "" {
				return
			}
			seen[key] = true
			add(entry.File, `rel="modulepreload" crossorigin`)
			for _, file := range entry.CSS {
				add(file, `rel="preload" as="style"`)
			}
			for _, dependency := range entry.Imports {
				visit(dependency)
			}
		}
		for _, entry := range entries {
			visit(entry)
		}
		links.WriteString("</head>")
		result[storefront] = links.Bytes()
	}
	return result
}
