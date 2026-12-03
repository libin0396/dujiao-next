package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	productpresenter "github.com/dujiao-next/internal/modules/catalog/product/transport/presenter"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

func TestUserPageBootstrap(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte("<head></head><body>" + homePreviewSlot + `<div id="app"></div></body>`)}
	files[".vite/manifest.json"] = &fstest.MapFile{Data: []byte(`{"src/views/ProductDetail.vue":{"file":"assets/detail.js","imports":["shared"],"dynamicImports":["modal"]},"shared":{"file":"assets/shared.js","css":["assets/detail.css"]},"modal":{"file":"assets/modal.js"}}`)}
	const dangerous = "</script><p>bad & name>\u2028\u2029"
	var calls int
	load := func(req *http.Request) *PageData {
		calls++
		if req.Host != "shop.example" {
			return nil
		}
		data := &PageData{Config: map[string]interface{}{"storefront_template": "classic", "brand": dangerous}}
		if req.URL.Path == "/products/example" {
			data.Product = &productpresenter.Product{Slug: "example", Title: jsonmap.JSON{"en-US": dangerous}}
		}
		return data
	}
	if err := RegisterUser(r, files, nil, load); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, method, target, route string
		bootstrap, product, assets  bool
	}{
		{"detail", http.MethodGet, "https://shop.example/products/example", "/products/example", true, true, true},
		{"product-unavailable", http.MethodGet, "https://shop.example/products/unavailable", "/products/unavailable", true, false, true},
		{"encoded-route", http.MethodGet, "https://shop.example/about?from=one", "/about", true, false, false},
		{"reseller", http.MethodGet, "https://reseller.example/products/example", "", false, false, false},
		{"post", http.MethodPost, "https://shop.example/products/example", "", false, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(test.method, test.target, nil))
			body := w.Body.String()
			_, tail, found := strings.Cut(body, `<script id="__DJ_PAGE_BOOTSTRAP__" type="application/json">`)
			if found != test.bootstrap {
				t.Fatalf("bootstrap = %v, want %v", found, test.bootstrap)
			}
			if !found {
				return
			}
			payload, _, closed := strings.Cut(tail, "</script>")
			if !closed || strings.ContainsAny(payload, "<>&\u2028\u2029") {
				t.Fatalf("unsafe JSON in bootstrap: %q", payload)
			}
			var got PageData
			if err := json.Unmarshal([]byte(payload), &got); err != nil {
				t.Fatal(err)
			}
			if got.Route != test.route || got.Config["brand"] != dangerous || (got.Product != nil) != test.product {
				t.Fatalf("unexpected page data: %+v", got)
			}
			if test.product && got.Product.Title["en-US"] != dangerous {
				t.Fatalf("product title changed: %+v", got.Product.Title)
			}
			if strings.Contains(body, `href="/assets/detail.js"`) != test.assets || strings.Contains(body, "modal.js") {
				t.Fatalf("unexpected page modulepreloads")
			}
			if w.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(w.Header().Get("Vary"), "Accept-Language") {
				t.Fatalf("unexpected cache headers: %v", w.Header())
			}
		})
	}
	if calls != 4 {
		t.Fatalf("page loader calls = %d, want 4 GET calls", calls)
	}
}

func TestPageBootstrapTemplatePreloads(t *testing.T) {
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte("<head></head><body>" + homePreviewSlot + `<div id="app"></div></body>`)}
	files[".vite/manifest.json"] = &fstest.MapFile{Data: []byte(`{"src/views/Home.vue":{"file":"assets/home.js"},"src/views/Products.vue":{"file":"assets/products.js"},"src/templates/vault/Products.vue":{"file":"assets/vault-products.js"},"src/templates/vault/Home.vue":{"file":"assets/vault-home.js"},"src/templates/vault/layout/VaultLayout.vue":{"file":"assets/vault-layout.js"},"src/templates/atelier/Products.vue":{"file":"assets/atelier-products.js"},"src/templates/atelier/layout/AtelierLayout.vue":{"file":"assets/atelier-layout.js"}}`)}
	for _, test := range []struct{ template, mode, want, excluded string }{
		{"classic", "card", "products.js", "vault-products.js"},
		{"vault", "card", "vault-products.js", "atelier-products.js"},
		{"atelier", "card", "atelier-products.js", "vault-products.js"},
		{"vault", "list", "vault-home.js", "vault-products.js"},
	} {
		t.Run(test.template+"-"+test.mode, func(t *testing.T) {
			r := gin.New()
			load := func(*http.Request) *PageData {
				return &PageData{Config: map[string]interface{}{"storefront_template": test.template, "template_mode": test.mode}}
			}
			if err := RegisterUser(r, files, nil, load); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://shop.example/products", nil))
			body := w.Body.String()
			if !strings.Contains(body, `href="/assets/`+test.want+`"`) || strings.Contains(body, `href="/assets/`+test.excluded+`"`) {
				t.Fatalf("unexpected preloaded entry for %s/%s", test.template, test.mode)
			}
		})
	}
}
