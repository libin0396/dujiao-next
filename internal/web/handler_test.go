package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	categorypresenter "github.com/dujiao-next/internal/modules/catalog/category/transport/presenter"
	productpresenter "github.com/dujiao-next/internal/modules/catalog/product/transport/presenter"
	contentpresenter "github.com/dujiao-next/internal/modules/content/transport/presenter"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

func TestValidateAdminPath(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantErr   bool
		errSubstr string
	}{
		{"valid default", "/admin", false, ""},
		{"valid custom", "/dj-mgmt-7x9k2", false, ""},
		{"valid with dashes", "/console-private", false, ""},

		{"empty", "", true, "must start with"},
		{"missing leading slash", "admin", true, "must start with"},
		{"only slash", "/", true, "cannot be"},
		{"trailing slash", "/admin/", true, "cannot end with"},
		{"trailing slash deep", "/foo/bar/", true, "cannot end with"},

		{"reserved api", "/api", true, "reserved"},
		{"reserved api prefix", "/api/v1", true, "reserved"},
		{"reserved uploads", "/uploads", true, "reserved"},
		{"reserved uploads prefix", "/uploads/x", true, "reserved"},
		{"reserved health", "/health", true, "reserved"},

		{"valid nested", "/ops/console", false, ""},
		{"valid underscores", "/dj_mgmt_7x9k2", false, ""},
		// 这几种在收紧校验之前就是合法的，不能因为一次安全加固把存量配置弄成起不来
		{"valid dot", "/ops.admin", false, ""},
		{"valid tilde", "/admin~private", false, ""},
		{"valid at sign", "/console@company", false, ""},

		// Gin 路由元字符：拼进 prefix + "/*filepath" 后会变成动态参数或 catch-all，
		// 前者把用户站路径吞成后台 SPA，后者直接让路由注册 panic
		{"gin param", "/:tenant", true, "invalid"},
		{"gin param nested", "/admin/:id", true, "invalid"},
		{"gin catch-all", "/*admin", true, "invalid"},
		{"gin catch-all nested", "/admin/*rest", true, "invalid"},

		{"double slash", "/admin//panel", true, "invalid"},
		{"space", "/my admin", true, "invalid"},
		{"tab", "/my\tadmin", true, "invalid"},
		{"backslash", "/admin\\panel", true, "invalid"},
		{"percent encoded", "/adm%2Fin", true, "invalid"},
		// "." / ".." 由字符集允许，但会被路径规范化吃掉，需要单独拒绝
		{"dot segment", "/../etc", true, "cannot contain"},
		{"single dot segment", "/./admin", true, "cannot contain"},
		{"trailing dot segment", "/admin/..", true, "cannot contain"},
		{"question mark", "/admin?x=1", true, "invalid"},
		{"hash", "/admin#top", true, "invalid"},
		{"control char", "/adm\x00in", true, "invalid"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateAdminPath(c.input)
			if c.wantErr {
				if err == nil {
					t.Fatalf("want error, got nil")
				}
				if c.errSubstr != "" && !strings.Contains(err.Error(), c.errSubstr) {
					t.Fatalf("error %q does not contain %q", err.Error(), c.errSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func newAdminFS(indexHTML string) fstest.MapFS {
	return fstest.MapFS{
		"index.html":     &fstest.MapFile{Data: []byte(indexHTML)},
		"assets/app.js":  &fstest.MapFile{Data: []byte("console.log('app');")},
		"assets/app.css": &fstest.MapFile{Data: []byte("body{}")},
		"favicon.ico":    &fstest.MapFile{Data: []byte("\x00\x00")},
	}
}

func TestRegisterAdmin_PlaceholderReplacement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	html := `<!doctype html><html><head><base href="__DJ_ADMIN_BASE__/"><title>x</title></head><body></body></html>`
	if err := RegisterAdmin(r, "/dj-mgmt-7x9k2", newAdminFS(html)); err != nil {
		t.Fatalf("RegisterAdmin: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/dj-mgmt-7x9k2/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), `<base href="/dj-mgmt-7x9k2/">`) {
		t.Fatalf("placeholder not replaced or missing leading slash; body = %s", body)
	}
	if strings.Contains(string(body), "__DJ_ADMIN_BASE__") {
		t.Fatalf("placeholder still present in body")
	}
}

// TestRegisterAdmin_BaseHrefIsAbsolute 防止 base href 退化成相对路径而触发
// 浏览器双前缀解析 bug（详见 handler.go:67 注释）。
func TestRegisterAdmin_BaseHrefIsAbsolute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name   string
		prefix string
		want   string
	}{
		{"default admin", "/admin", `<base href="/admin/">`},
		{"deep custom", "/dj-mgmt-7x9k2", `<base href="/dj-mgmt-7x9k2/">`},
		{"with multiple segments", "/console-private", `<base href="/console-private/">`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := gin.New()
			html := `<head><base href="__DJ_ADMIN_BASE__/"></head>`
			if err := RegisterAdmin(r, c.prefix, newAdminFS(html)); err != nil {
				t.Fatalf("RegisterAdmin: %v", err)
			}
			req := httptest.NewRequest(http.MethodGet, c.prefix+"/products/123/edit", nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			body := w.Body.String()
			if !strings.Contains(body, c.want) {
				t.Fatalf("history-fallback body for %s missing %q\nbody = %s", c.prefix, c.want, body)
			}
		})
	}
}

func TestRegisterAdmin_ServesRealAsset(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	if err := RegisterAdmin(r, "/admin", newAdminFS("<html></html>")); err != nil {
		t.Fatalf("RegisterAdmin: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/assets/app.js", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body, _ := io.ReadAll(w.Body)
	if string(body) != "console.log('app');" {
		t.Fatalf("body = %q", body)
	}
}

func TestRegisterAdmin_HistoryFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	html := `<!doctype html><html><head><base href="__DJ_ADMIN_BASE__/"></head><body>spa</body></html>`
	if err := RegisterAdmin(r, "/admin", newAdminFS(html)); err != nil {
		t.Fatalf("RegisterAdmin: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/products/123/edit", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "spa") {
		t.Fatalf("not index.html: %s", body)
	}
	ctype := w.Header().Get("Content-Type")
	if !strings.HasPrefix(ctype, "text/html") {
		t.Fatalf("content-type = %q, want text/html*", ctype)
	}
}

func TestRegisterAdmin_NilFS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := RegisterAdmin(r, "/admin", nil); err == nil {
		t.Fatal("want error for nil fs.FS, got nil")
	}
}

func TestRegisterAdmin_MissingIndex(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	fsys := fstest.MapFS{"assets/x.js": &fstest.MapFile{Data: []byte("x")}}
	if err := RegisterAdmin(r, "/admin", fsys); err == nil {
		t.Fatal("want error when index.html missing")
	}
}

func newUserFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":  &fstest.MapFile{Data: []byte("<html>user-spa</html>")},
		"assets/u.js": &fstest.MapFile{Data: []byte("console.log('u');")},
		"robots.txt":  &fstest.MapFile{Data: []byte("User-agent: *\n")},
	}
}

func TestRegisterUser_ServesIndex(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "user-spa") {
		t.Fatalf("body = %s", body)
	}
}

func TestRegisterUser_PrerendersPublicHomeOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte("<head></head><body>" + homePreviewSlot + `<div id="app"></div></body>`)}
	files[".vite/manifest.json"] = &fstest.MapFile{Data: []byte(`{"src/views/Home.vue":{"file":"assets/home.js","imports":["common"],"dynamicImports":["modal"]},"common":{"file":"assets/common.js","css":["assets/home.css"]},"modal":{"file":"assets/modal.js"}}`)}
	const brand = "</script><p>shop & brand>\u2028\u2029"
	const product = "</script><p>product & title>\u2028\u2029"
	if err := RegisterUser(r, files, func(req *http.Request) *HomeData {
		if req.Host != "shop.example" || req.URL.Query().Has("unavailable") {
			return nil
		}
		return &HomeData{
			Config:   map[string]interface{}{"brand": map[string]interface{}{"site_name": brand}},
			Template: "classic",
			Products: []productpresenter.Product{{Slug: "sample", Title: jsonmap.JSON{"zh-TW": product}}},
		}
	}); err != nil {
		t.Fatal(err)
	}

	for _, page := range []struct {
		url        string
		preview    bool
		statusCode int
	}{
		{"http://shop.example/", true, http.StatusOK},
		{"http://shop.example/?unavailable=1", false, http.StatusOK},
		{"http://reseller.example/", false, http.StatusOK},
		{"http://shop.example/index.html", false, http.StatusOK},
		{"http://shop.example/guest/orders", false, http.StatusOK},
		{"http://shop.example/api/missing", false, http.StatusNotFound},
	} {
		t.Run(page.url, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, page.url, nil)
			req.Header.Set("Accept-Language", "zh-TW")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			body := w.Body.String()
			if w.Code != page.statusCode || strings.Contains(body, brand) || strings.Contains(body, `id="dj-user-boot" data-live-home`) != page.preview {
				t.Fatalf("unexpected status/body: %d %s", w.Code, body)
			}
			if !page.preview {
				return
			}
			for _, want := range []string{`lang="zh-TW"`, `&lt;/script&gt;&lt;p&gt;shop &amp; brand&gt;`, `&lt;/script&gt;&lt;p&gt;product &amp; title&gt;`, `href="/products/sample"`, `href="/guest/orders">遊客查單`, `id="app"`, `href="/assets/home.js"`, `href="/assets/common.js"`, `href="/assets/home.css"`} {
				if !strings.Contains(body, want) {
					t.Errorf("home HTML missing %q", want)
				}
			}
			_, script, ok := strings.Cut(body, `<script id="__DJ_HOME_BOOTSTRAP__" type="application/json">`)
			payload, _, closed := strings.Cut(script, `</script>`)
			if !ok || !closed || strings.ContainsAny(payload, "<>&\u2028\u2029") || strings.Count(body, `</script>`) != 3 || strings.Contains(body, "modal.js") {
				t.Fatalf("unsafe bootstrap or incorrect preloads: %s", body)
			}
			if !strings.Contains(body, `data-live-product`) || !strings.Contains(body, `#dj-user-boot[data-live-home]{position:relative`) {
				t.Error("live home must expose real product links with and without JavaScript")
			}
			var decoded HomeData
			if err := json.Unmarshal([]byte(payload), &decoded); err != nil || len(decoded.Products) != 1 || decoded.Products[0].Title["zh-TW"] != product || decoded.Config["brand"].(map[string]interface{})["site_name"] != brand {
				t.Fatalf("invalid bootstrap: %s (%v)", payload, err)
			}
			if w.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(w.Header().Get("Vary"), "Accept-Language") {
				t.Errorf("unexpected preview cache headers: %v", w.Header())
			}
		})
	}
}

func TestRegisterUser_StartupScreenAndDeferredStylesheet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := newUserFS()
	const stylesheet = `<link rel="stylesheet" crossorigin href="/assets/index-Ab_12.css">`
	const index = "<head>" + stylesheet + "</head><body>" + homePreviewSlot + `<div id="app"></div></body>`
	files["index.html"] = &fstest.MapFile{Data: []byte(index)}
	if err := RegisterUser(r, files, func(req *http.Request) *HomeData {
		if req.Host != "shop.example" || req.URL.Query().Has("fallback") {
			return nil
		}
		return &HomeData{Template: "classic"}
	}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"http://shop.example/", "http://shop.example/?q=a", "http://shop.example/products/sample", "http://shop.example/checkout", "http://shop.example/pay", "http://shop.example/guest/orders", "http://reseller.example/", "http://shop.example/?fallback=1"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		body := w.Body.String()
		head, _, _ := strings.Cut(body, "</head>")
		for _, want := range []string{`dj-user-starting`, `dujiao_theme`, `prefers-color-scheme`, `id="dj-user-boot"`, `data-failed`, `dj-user-boot-recovery`, `id="dj-home-main-css"`, `media="print"`, `onload="this.media='all'"`, `onerror="this.dataset.failed=''"`, "<noscript>" + stylesheet + "</noscript>", `href="/guest/orders"`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing %q", target, want)
			}
		}
		if beforeDeferred, _, _ := strings.Cut(head, `<link id="dj-home-main-css"`); strings.Contains(beforeDeferred, stylesheet) {
			t.Errorf("%s still has a render-blocking entry stylesheet", target)
		}
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s has unexpected cache control: %q", target, w.Header().Get("Cache-Control"))
		}
		if !strings.Contains(w.Header().Get("Vary"), "Accept-Language") {
			t.Errorf("%s has unexpected vary: %q", target, w.Header().Get("Vary"))
		}
		if strings.Contains(body, `class="dj-user-noscript-nav"`) == (target == "http://shop.example/") {
			t.Errorf("%s has incorrect no-script navigation fallback", target)
		}
	}
}

func TestRegisterUser_SkeletonRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte(`<head></head><body>` + homePreviewSlot + `<div id="app"></div></body>`)}
	if err := RegisterUser(r, files, func(*http.Request) *HomeData {
		return &HomeData{Template: "classic", Products: make([]productpresenter.Product, 7)}
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, page string }{
		{"/", "catalog"}, {"/?q=abc", "catalog"}, {"/products", "catalog"},
		{"/categories/example", "catalog"}, {"/products/example", "detail"},
		{"/guest/orders", "form"}, {"/checkout", "form"}, {"/about", "content"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
		body := w.Body.String()
		if !strings.Contains(body, `data-page="`+c.page+`"`) || strings.Contains(body, `class="dj-user-boot-spinner"`) {
			t.Errorf("%s missing %s skeleton or still shows spinner", c.path, c.page)
		}
		if c.path == "/" && !strings.Contains(body, `data-live-product`) {
			t.Error("homepage did not render a live product")
		}
		if c.path == "/" && !strings.Contains(body, `data-featured="true"`) {
			t.Error("homepage did not match the featured product group")
		}
	}
}

func TestHomeSkeletonUsesFirstCategoryGroup(t *testing.T) {
	const entry = `<div data-featured="false" data-list="false" data-banner="false"></div>`
	data := &HomeData{
		Config:     map[string]interface{}{"template_mode": "list"},
		Categories: []categorypresenter.Category{{ID: 1}, {ID: 2, ParentID: 1}, {ID: 3, ParentID: 1}},
		Products:   make([]productpresenter.Product, 7),
		Banners:    []contentpresenter.BannerResp{{}},
	}
	for i := range data.Products {
		data.Products[i].Category.ID = uint(2 + i%2)
	}
	body := string(homeSkeleton([]byte(entry), data))
	for _, want := range []string{`data-featured="true"`, `data-list="true"`, `data-banner="true"`} {
		if !strings.Contains(body, want) {
			t.Errorf("skeleton missing %s", want)
		}
	}
	data.Categories = []categorypresenter.Category{{ID: 2}, {ID: 3}}
	data.Config = nil
	data.Banners = nil
	if got := string(homeSkeleton([]byte(entry), data)); got != entry {
		t.Errorf("separate small groups or missing banner used an incorrect skeleton: %s", got)
	}
}

func TestRegisterUser_StartupLocaleAndAdminIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte(`<head></head><body><div id="app"></div></body>`)}
	if err := RegisterAdmin(r, "/console", newAdminFS(`<head></head><body>admin</body>`)); err != nil {
		t.Fatal(err)
	}
	if err := RegisterUser(r, files, nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ language, loading, retry, orders string }{
		{"zh-CN", "加载中...", "重试", "游客查单"},
		{"zh-TW", "載入中...", "重試", "遊客查單"},
		{"en-US", "Loading...", "Retry", "Look up an order"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/guest/orders", nil)
		req.Header.Set("Accept-Language", c.language)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		for _, want := range []string{c.loading, c.retry, c.orders} {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s startup missing %q", c.language, want)
			}
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/console/", nil))
	if strings.Contains(w.Body.String(), "dj-user-boot") {
		t.Error("user startup screen leaked into the admin SPA")
	}
}

func TestRegisterUser_HomeBootstrapScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte("<body>" + homePreviewSlot + `<div id="app"></div></body>`)}
	if err := RegisterUser(r, files, func(*http.Request) *HomeData { t.Error("filtered request fetched bootstrap"); return &HomeData{} }); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"/?q=stock", "/?page=1", "/?template=vault", "/?category_id=1"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
		if strings.Contains(w.Body.String(), `id="dj-user-boot" data-live-home`) {
			t.Errorf("%s must use the regular storefront entry", url)
		}
	}
}

func TestRegisterUser_ServesAsset(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/assets/u.js", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body, _ := io.ReadAll(w.Body)
	if string(body) != "console.log('u');" {
		t.Fatalf("body = %q", body)
	}
}

func TestRegisterUser_HistoryFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/products/some-slug", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "user-spa") {
		t.Fatalf("did not fallback to index.html: %s", body)
	}
}

// TestRegisterUser_ReservedPathsStay404 保证未命中的后端接口不会被 SPA 兜底成
// 200 HTML —— 否则 API 客户端会拿 index.html 去解析 JSON。
func TestRegisterUser_ReservedPathsStay404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	for _, p := range []string{
		"/api",
		"/api/v1/nonexistent",
		"/uploads/missing.png",
		"/health/subpath",
	} {
		t.Run(p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", w.Code)
			}
			if strings.Contains(w.Body.String(), "user-spa") {
				t.Fatalf("reserved path fell back to SPA index: %s", w.Body.String())
			}
		})
	}
}

// TestRegisterUser_NonReservedLookalikeStillServesSPA 确认保留前缀判断是按路径段
// 匹配的，不会误伤 /apiary 这类只是恰好同前缀的前端路由。
func TestRegisterUser_NonReservedLookalikeStillServesSPA(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	for _, p := range []string{"/apiary", "/uploads-guide", "/healthy"} {
		t.Run(p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", w.Code)
			}
			if !strings.Contains(w.Body.String(), "user-spa") {
				t.Fatalf("expected SPA fallback, got: %s", w.Body.String())
			}
		})
	}
}

func TestRegisterUser_DoesNotShadowExistingRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/ping", func(c *gin.Context) {
		c.String(http.StatusOK, "pong")
	})
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Body.String() != "pong" {
		t.Fatalf("body = %s, want pong", w.Body.String())
	}
}

// SPA 入口被长期缓存会让升级后的浏览器继续加载上一版 chunk，与新后端形成契约错配，
// 因此入口必须回源校验；只有 assets/ 下带内容 hash 的产物才允许强缓存。
func TestCacheControlHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name string
		path string
		want string
	}{
		{"user index", "/", indexCacheControl},
		{"user history fallback", "/products/1", indexCacheControl},
		{"user hashed asset", "/assets/u.js", hashedAssetCacheControl},
		{"user unhashed file", "/robots.txt", indexCacheControl},
		{"admin index", "/admin/", indexCacheControl},
		{"admin history fallback", "/admin/orders/1", indexCacheControl},
		{"admin hashed asset", "/admin/assets/app.js", hashedAssetCacheControl},
	}

	r := gin.New()
	if err := RegisterAdmin(r, "/admin", newAdminFS("<html>admin-spa</html>")); err != nil {
		t.Fatalf("RegisterAdmin: %v", err)
	}
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d", w.Code)
			}
			if got := w.Header().Get("Cache-Control"); got != tc.want {
				t.Fatalf("Cache-Control = %q, want %q", got, tc.want)
			}
		})
	}
}
