package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	productpresenter "github.com/dujiao-next/internal/modules/catalog/product/transport/presenter"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

func TestUserIndexGzipWithoutEdgeTransform(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := RegisterUser(r, newUserFS(), nil); err != nil {
		t.Fatal(err)
	}
	request := func(encoding, tag string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "https://shop.example/", nil)
		req.Header.Set("Accept-Encoding", encoding)
		req.Header.Set("If-None-Match", tag)
		r.ServeHTTP(w, req)
		return w
	}
	plain := request("gzip;q=0, *;q=1", "")
	encoded := request("br, gzip", "")
	if plain.Header().Get("Content-Encoding") != "" || encoded.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("unexpected negotiated encodings %q, %q", plain.Header().Get("Content-Encoding"), encoded.Header().Get("Content-Encoding"))
	}
	reader, err := gzip.NewReader(encoded.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil || string(body) != plain.Body.String() {
		t.Fatal("gzipped response differs from unencoded HTML")
	}
	tag := encoded.Header().Get("ETag")
	if tag == "" || tag != plain.Header().Get("ETag") {
		t.Fatal("weak tag changed across encodings")
	}
	cached := request("gzip", tag)
	for _, w := range []*httptest.ResponseRecorder{plain, encoded, cached} {
		if strings.Join(w.Header().Values("Cache-Control"), ", ") != "no-cache, no-transform" || !strings.Contains(strings.Join(w.Header().Values("Vary"), ", "), "Accept-Encoding") {
			t.Fatalf("incorrect cache headers: %v", w.Header())
		}
	}
	if cached.Code != http.StatusNotModified || cached.Body.Len() != 0 || cached.Header().Get("Content-Encoding") != "" {
		t.Fatalf("conditional response status=%d body=%d bytes headers=%v", cached.Code, cached.Body.Len(), cached.Header())
	}
}

func TestUserIndexETagRealTimeContentAndClock(t *testing.T) {
	gin.SetMode(gin.TestMode)
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte("<head></head><body>" + homePreviewSlot + `<div id="app"></div></body>`)}
	config := map[string]interface{}{"server_time": int64(1), "brand": map[string]interface{}{"site_name": "server_time:keep", "server_time": "nested-clock-kept"}}
	product := productpresenter.Product{Slug: "example", Title: jsonmap.JSON{"zh-CN": "server_time:product"}, PriceAmount: money.FromDecimal(decimal.RequireFromString("8.73")), StockStatus: "in_stock", ManualStockAvailable: 20}
	home := func(*http.Request) *HomeData {
		return &HomeData{Template: "classic", Config: config, Products: []productpresenter.Product{product}}
	}
	page := func(*http.Request) *PageData { return &PageData{Config: config, Product: &product} }
	r := gin.New()
	if err := RegisterUser(r, files, home, page); err != nil {
		t.Fatal(err)
	}
	request := func(method, path, lang, etag string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://shop.example"+path, nil)
		req.Header.Set("Accept-Language", lang)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	checkHeaders := func(w *httptest.ResponseRecorder) {
		t.Helper()
		if w.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(w.Header().Get("Vary"), "Accept-Language") || !strings.Contains(w.Header().Get("Vary"), "X-Lang") {
			t.Fatalf("incorrect cache headers: %v", w.Header())
		}
		clock := w.Header().Get("Server-Timing")
		if !strings.HasPrefix(clock, `djclock;desc="`) || !strings.HasSuffix(clock, `"`) {
			t.Fatalf("invalid clock header %q", clock)
		}
		millis, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(clock, `djclock;desc="`), `"`), 10, 64)
		if err != nil || millis < time.Now().Add(-time.Minute).UnixMilli() || millis > time.Now().Add(time.Minute).UnixMilli() {
			t.Fatalf("clock not fresh: %q", clock)
		}
	}
	first := request(http.MethodGet, "/", "zh-CN", "")
	checkHeaders(first)
	etag := first.Header().Get("ETag")
	if first.Code != 200 || !strings.HasPrefix(etag, `W/"`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("missing weak ETag: status %d tag %q", first.Code, etag)
	}
	if strings.Contains(first.Body.String(), `"server_time":1`) || !strings.Contains(first.Body.String(), "server_time:keep") || !strings.Contains(first.Body.String(), "server_time:product") || !strings.Contains(first.Body.String(), "nested-clock-kept") || config["server_time"] != int64(1) {
		t.Fatalf("clock present=%v brand=%v product=%v nested=%v source=%v", strings.Contains(first.Body.String(), `"server_time":1`), strings.Contains(first.Body.String(), "server_time:keep"), strings.Contains(first.Body.String(), "server_time:product"), strings.Contains(first.Body.String(), "nested-clock-kept"), config["server_time"])
	}
	config["server_time"] = int64(2)
	cached := request(http.MethodGet, "/", "zh-CN", etag)
	checkHeaders(cached)
	if cached.Code != 304 || cached.Body.Len() != 0 || cached.Header().Get("ETag") != etag {
		t.Fatalf("unchanged response status=%d body=%q etag=%q", cached.Code, cached.Body.String(), cached.Header().Get("ETag"))
	}
	head := request(http.MethodHead, "/", "zh-CN", etag)
	checkHeaders(head)
	if head.Code != 304 || head.Body.Len() != 0 {
		t.Fatalf("HEAD conditional status=%d body=%q", head.Code, head.Body.String())
	}
	head = request(http.MethodHead, "/", "zh-CN", "")
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("ETag") != etag {
		t.Fatalf("HEAD mismatch status=%d etag=%q", head.Code, head.Header().Get("ETag"))
	}
	product.PriceAmount = money.FromDecimal(decimal.RequireFromString("9.61"))
	priceChanged := request(http.MethodGet, "/", "zh-CN", etag)
	if priceChanged.Code != 200 || priceChanged.Header().Get("ETag") == etag || !strings.Contains(priceChanged.Body.String(), "9.61") {
		t.Fatal("price-only change did not invalidate the ETag")
	}
	product.ManualStockAvailable--
	quantityChanged := request(http.MethodGet, "/", "zh-CN", priceChanged.Header().Get("ETag"))
	if quantityChanged.Code != 200 || quantityChanged.Header().Get("ETag") == priceChanged.Header().Get("ETag") || !strings.Contains(quantityChanged.Body.String(), `"manual_stock_available":19`) {
		t.Fatal("one-unit change in public stock did not invalidate the ETag")
	}
	product.IsSoldOut = true
	product.StockStatus = "out_of_stock"
	changed := request(http.MethodGet, "/", "zh-CN", quantityChanged.Header().Get("ETag"))
	if changed.Code != 200 || changed.Header().Get("ETag") == quantityChanged.Header().Get("ETag") || !strings.Contains(changed.Body.String(), "out_of_stock") {
		t.Fatalf("stock change not reflected: status=%d", changed.Code)
	}
	stockETag := changed.Header().Get("ETag")
	product.StockStatus = "in_stock"
	product.IsSoldOut = false
	stockChanged := request(http.MethodGet, "/", "zh-CN", stockETag)
	if stockChanged.Code != 200 || stockChanged.Header().Get("ETag") == stockETag || !strings.Contains(stockChanged.Body.String(), "in_stock") {
		t.Fatal("stock-only change did not invalidate the ETag")
	}
	changed = stockChanged
	for _, match := range []string{changed.Header().Get("ETag"), strings.TrimPrefix(changed.Header().Get("ETag"), "W/"), `"other", ` + changed.Header().Get("ETag"), "*"} {
		if got := request(http.MethodGet, "/", "zh-CN", match); got.Code != http.StatusNotModified || got.Body.Len() != 0 {
			t.Fatalf("If-None-Match %q returned %d", match, got.Code)
		}
	}
	otherLanguage := request(http.MethodGet, "/", "en-US", changed.Header().Get("ETag"))
	if otherLanguage.Code != 200 || otherLanguage.Header().Get("ETag") == changed.Header().Get("ETag") {
		t.Fatal("language variant reused ETag")
	}
	deep := request(http.MethodGet, "/products/example", "zh-CN", "")
	checkHeaders(deep)
	if deep.Code != 200 || !strings.Contains(deep.Body.String(), "9.61") || strings.Contains(deep.Body.String(), `"server_time":2`) {
		t.Fatal("deep bootstrap has stale product or clock")
	}
	deepCached := request(http.MethodGet, "/products/example", "zh-CN", deep.Header().Get("ETag"))
	if deepCached.Code != 304 || deepCached.Body.Len() != 0 {
		t.Fatal("deep bootstrap not conditionally cacheable")
	}
	product.PriceAmount = money.FromDecimal(decimal.RequireFromString("7.25"))
	deepChanged := request(http.MethodGet, "/products/example", "zh-CN", deep.Header().Get("ETag"))
	if deepChanged.Code != 200 || deepChanged.Header().Get("ETag") == deep.Header().Get("ETag") || !strings.Contains(deepChanged.Body.String(), "7.25") {
		t.Fatal("deep product price change did not invalidate the ETag")
	}
}

func TestUserETagDoesNotAffectOtherRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	files := newUserFS()
	files["index.html"] = &fstest.MapFile{Data: []byte("<head></head><body>" + homePreviewSlot + `<div id="app"></div></body>`)}
	if err := RegisterAdmin(r, "/private-admin", newAdminFS("<html>admin</html>")); err != nil {
		t.Fatal(err)
	}
	if err := RegisterUser(r, files, nil); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/private-admin/", http.StatusOK},
		{http.MethodGet, "/assets/u.js", http.StatusOK},
		{http.MethodGet, "/api/v1/unknown", http.StatusNotFound},
		{http.MethodPost, "/unknown", http.StatusOK},
	} {
		t.Run(test.method+test.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(test.method, "https://shop.example"+test.path, nil))
			if w.Code != test.want || w.Header().Get("Server-Timing") != "" || w.Header().Get("ETag") != "" {
				t.Fatalf("route changed: status %d headers %v", w.Code, w.Header())
			}
		})
	}
}
