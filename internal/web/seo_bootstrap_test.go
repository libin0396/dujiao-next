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
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

func TestRouteSpecificSkeletonCSS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}}
	if err := RegisterUser(r, files, nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, include, exclude string }{
		{"/products/item", `.dj-skeleton-detail-grid`, `.dj-skeleton-catalog aside`},
		{"/guest/orders", `.dj-skeleton-fields`, `.dj-skeleton-detail-grid`},
		{"/about", `.dj-skeleton-content`, `.dj-skeleton-catalog aside`},
		{"/products", `.dj-skeleton-catalog aside`, `.dj-skeleton-fields`},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
		if !strings.Contains(w.Body.String(), c.include) || strings.Contains(w.Body.String(), c.exclude) {
			t.Errorf("%s contains the wrong route CSS", c.path)
		}
	}
}

func TestServerSchemasAndProductImagePreload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}}
	const hostile = `</script><img src=x onerror=alert(1)>&` + "\u2028\u2029"
	price := money.FromDecimal(decimal.RequireFromString("9.61"))
	product := productpresenter.Product{Slug: "sample", Title: jsonmap.JSON{"zh-CN": hostile}, SeoMeta: jsonmap.JSON{"description": "detail only"}, PriceAmount: price, IsSoldOut: true, Images: jsonslice.Strings{"/uploads/a.png?x=1&y=2", "/uploads/b.png"}}
	config := map[string]interface{}{"brand": map[string]interface{}{"site_name": hostile, "site_url": "https://shop.example"}, "currency": "CNY"}
	if err := RegisterUser(r, files, func(req *http.Request) *HomeData {
		if req.Host != "shop.example" {
			return nil
		}
		return &HomeData{Config: config, Template: "classic", Products: []productpresenter.Product{product}}
	}, func(req *http.Request) *PageData {
		if req.Host != "shop.example" {
			return nil
		}
		data := &PageData{Config: config}
		if req.URL.Path == "/products/sample" {
			data.Product = &product
		}
		return data
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		target, id string
		preload    bool
	}{
		{"https://shop.example/", "dj-home-schema", false},
		{"https://shop.example/products/sample", "dj-product-schema", true},
		{"https://shop.example/?q=x", "", false},
		{"https://shop.example/about", "", false},
		{"https://reseller.example/products/sample", "", false},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.target, nil))
		body := w.Body.String()
		_, tail, found := strings.Cut(body, `<script id="`+c.id+`" type="application/ld+json">`)
		if found != (c.id != "") {
			t.Errorf("%s schema presence = %t", c.target, found)
		}
		if c.id == "" && (strings.Contains(body, `id="dj-home-schema"`) || strings.Contains(body, `id="dj-product-schema"`)) {
			t.Errorf("%s exposed an out-of-scope schema", c.target)
		}
		if found {
			payload, _, closed := strings.Cut(tail, "</script>")
			if !closed || strings.ContainsAny(payload, "<>&\u2028\u2029") {
				t.Errorf("%s unsafe JSON-LD: %q", c.target, payload)
			}
			var schema map[string]interface{}
			if err := json.Unmarshal([]byte(payload), &schema); err != nil {
				t.Errorf("%s invalid schema: %v", c.target, err)
			}
			if c.id == "dj-product-schema" {
				offers, _ := schema["offers"].(map[string]interface{})
				if schema["name"] != hostile || offers["price"] != "9.61" || offers["availability"] != "https://schema.org/OutOfStock" {
					t.Errorf("wrong live product schema: %+v", schema)
				}
			}
			if !strings.Contains(payload, `"price":"9.61"`) || !strings.Contains(payload, `"availability":"https://schema.org/OutOfStock"`) || strings.Contains(payload, `"image":`) || strings.Contains(payload, `"description":`) {
				t.Errorf("expected only minimal live product fields in %s", c.target)
			}
		}
		if strings.Contains(body, `rel="preload" as="image"`) != c.preload {
			t.Errorf("%s wrong first image preload", c.target)
		}
		if c.preload && (!strings.Contains(body, `href="/uploads/a.png?x=1&amp;y=2"`) || strings.Contains(body, `href="/uploads/b.png"`)) {
			t.Errorf("%s preloaded the wrong image", c.target)
		}
	}
}

func TestProductImagePreloadRejectsUnsafeURLs(t *testing.T) {
	for _, raw := range []string{"", "javascript:alert(1)", "data:image/png;base64,AA", "//evil.example/image.png", "https://user:secret@example.com/p.png", " /uploads/p.png", "/uploads/a\n.png"} {
		data := &PageData{Route: "/products/item", Product: &productpresenter.Product{Slug: "item", Images: jsonslice.Strings{raw}}}
		body := string(renderProductSEO([]byte(`<head></head>`), data, "zh-CN"))
		if strings.Contains(body, `rel="preload" as="image"`) || strings.Contains(body, `"image":`) {
			t.Errorf("unsafe image %q received a preload or schema image", raw)
		}
	}
}

func TestProductSchemaUsesPublicPromotionAndNormalizedCurrency(t *testing.T) {
	promotion := money.FromDecimal(decimal.RequireFromString("0.50"))
	data := &PageData{Route: "/products/item", Config: map[string]interface{}{"currency": "cny"}, Product: &productpresenter.Product{
		Slug: "item", PriceAmount: money.FromDecimal(decimal.RequireFromString("1.00")), PromotionPriceAmount: &promotion,
	}}
	body := string(renderProductSEO([]byte(`<head></head>`), data, "zh-CN"))
	if !strings.Contains(body, `"price":"0.50"`) || !strings.Contains(body, `"priceCurrency":"CNY"`) || !strings.Contains(body, `"availability":"https://schema.org/InStock"`) {
		t.Errorf("incorrect public offer schema: %s", body)
	}
}

func TestHomePrioritizesOnlyFirstVisibleImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}}
	if err := RegisterUser(r, files, func(*http.Request) *HomeData {
		return &HomeData{Template: "classic", Products: []productpresenter.Product{
			{Slug: "first", Images: jsonslice.Strings{"/uploads/first.png"}},
			{Slug: "second", Images: jsonslice.Strings{"/uploads/second.png"}},
		}}
	}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	body := w.Body.String()
	if strings.Count(body, `fetchpriority="high"`) != 1 || !strings.Contains(body, `<img src="/uploads/first.png" alt="" fetchpriority="high" loading="eager">`) || !strings.Contains(body, `<img src="/uploads/second.png" alt="" loading="lazy">`) {
		t.Error("homepage should prioritize only the first visible product image")
	}
}
