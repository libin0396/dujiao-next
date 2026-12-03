package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	productpresenter "github.com/dujiao-next/internal/modules/catalog/product/transport/presenter"
	contentpresenter "github.com/dujiao-next/internal/modules/content/transport/presenter"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

func TestUserBootContainsOnlyRequestedSkeleton(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}}
	if err := RegisterUser(router, files, nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, want string }{
		{"/", "catalog"}, {"/products/sample", "detail"}, {"/guest/orders", "form"}, {"/about", "content"},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
		body := w.Body.String()
		for _, name := range []string{"catalog", "detail", "form", "content"} {
			if strings.Contains(body, `class="dj-skeleton-`+name+`"`) != (name == c.want) {
				t.Errorf("%s has incorrect %s skeleton", c.path, name)
			}
		}
	}
}

func TestHomeLiveMarkupKeepsEscapedProductLinksWithoutOldPreview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}}
	const hostile = `</script><img src=x onerror=alert(1)>&` + "\u2028\u2029"
	if err := RegisterUser(router, files, func(*http.Request) *HomeData {
		return &HomeData{Template: "classic", Config: map[string]interface{}{"brand": map[string]interface{}{"site_name": hostile}}, Products: []productpresenter.Product{{Slug: "sample", Title: jsonmap.JSON{"zh-CN": hostile}}}}
	}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	body := w.Body.String()
	if !strings.Contains(body, `data-live-home`) || !strings.Contains(body, `data-live-product`) || !strings.Contains(body, `href="/products/sample"`) || !strings.Contains(body, `href="/guest/orders"`) {
		t.Error("live homepage lost its safe product or navigation links")
	}
	if strings.Contains(body, `storefront-home-preview`) || strings.Contains(body, hostile) || !strings.Contains(body, `&lt;/script&gt;`) {
		t.Error("homepage exposed the old visual preview or failed to escape untrusted content")
	}
}

func TestClassicLiveHomeListAndBanner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, c := range []struct {
		name    string
		config  map[string]interface{}
		banners []contentpresenter.BannerResp
		want    string
	}{
		{"list", map[string]interface{}{"template_mode": "list"}, nil, `data-list="true"`},
		{"banner", nil, []contentpresenter.BannerResp{{Title: jsonmap.JSON{"zh-CN": "促销"}, Image: "/uploads/banner.jpg", LinkType: "internal", LinkValue: "/products"}}, `class="dj-live-hero"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			router := gin.New()
			files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}}
			if err := RegisterUser(router, files, func(*http.Request) *HomeData {
				return &HomeData{Template: "classic", Config: c.config, Banners: c.banners, Products: []productpresenter.Product{{Slug: "sample"}}}
			}); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
			body := w.Body.String()
			if !strings.Contains(body, `id="dj-user-boot" data-live-home`) || !strings.Contains(body, `data-live-product`) || !strings.Contains(body, c.want) {
				t.Errorf("classic %s did not render its live layout", c.name)
			}
		})
	}
}

func TestLiveHomeStyleScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}}
	if err := RegisterUser(router, files, func(req *http.Request) *HomeData {
		if req.Host != "shop.example" {
			return nil
		}
		return &HomeData{Template: "classic"}
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		url  string
		live bool
	}{
		{"http://shop.example/", true},
		{"http://shop.example/?q=test", false},
		{"http://shop.example/products/example", false},
		{"http://shop.example/guest/orders", false},
		{"http://reseller.example/", false},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.url, nil))
		if strings.Contains(w.Body.String(), `<style id="dj-home-live-css">`) != c.live {
			t.Errorf("unexpected homepage CSS scope for %s", c.url)
		}
	}
}
