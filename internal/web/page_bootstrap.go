package web

import (
	"bytes"
	"encoding/json"
	"html"
	"net/url"
	"strings"

	"github.com/dujiao-next/internal/i18n"
	productpresenter "github.com/dujiao-next/internal/modules/catalog/product/transport/presenter"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// PageData contains only the same public information returned by the storefront APIs.
type PageData struct {
	Config  map[string]interface{}    `json:"config"`
	Route   string                    `json:"route"`
	Product *productpresenter.Product `json:"product,omitempty"`
}

func pageAssetName(path string) string {
	switch {
	case path == "/" || path == "/index.html":
		return "Home"
	case path == "/products" || strings.HasPrefix(path, "/categories/"):
		return "Products"
	case strings.HasPrefix(path, "/products/"):
		return "ProductDetail"
	case path == "/guest/orders":
		return "GuestOrders"
	case path == "/about":
		return "About"
	default:
		return ""
	}
}

func renderPageBootstrap(index []byte, data *PageData, assets []byte) []byte {
	payload, err := json.Marshal(data)
	if err != nil {
		return index
	}
	if len(assets) > 0 {
		index = bytes.Replace(index, []byte("</head>"), assets, 1)
	}
	script := append([]byte(`<script id="__DJ_PAGE_BOOTSTRAP__" type="application/json">`), payload...)
	script = append(script, []byte(`</script>`)...)
	return bytes.Replace(index, []byte("</body>"), append(script, []byte("</body>")...), 1)
}

func safePublicImage(raw string) string {
	if raw == "" || strings.TrimSpace(raw) != raw || strings.Contains(raw, `\`) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	if u.IsAbs() {
		if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return ""
		}
		return raw
	}
	if u.Host != "" || strings.HasPrefix(raw, "//") {
		return ""
	}
	if !strings.HasPrefix(raw, "/") {
		return "/" + raw
	}
	return raw
}

func schemaBase(config map[string]interface{}) string {
	brand, _ := config["brand"].(map[string]interface{})
	if typed, ok := config["brand"].(jsonmap.JSON); ok {
		brand = typed
	}
	raw, _ := brand["site_url"].(string)
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return strings.TrimRight(u.String(), "/")
}

func appendJSONLD(index []byte, id string, value interface{}) []byte {
	payload, err := json.Marshal(value)
	if err != nil {
		return index
	}
	markup := append([]byte(`<script id="`+id+`" type="application/ld+json">`), payload...)
	markup = append(markup, []byte(`</script></head>`)...)
	return bytes.Replace(index, []byte("</head>"), markup, 1)
}

func renderHomeSEO(index []byte, data *HomeData, locale string) []byte {
	brand, _ := data.Config["brand"].(map[string]interface{})
	if typed, ok := data.Config["brand"].(jsonmap.JSON); ok {
		brand = typed
	}
	name, _ := brand["site_name"].(string)
	base := schemaBase(data.Config)
	if name == "" {
		name = i18n.T(locale, "storefront.home_title")
	}
	website := map[string]interface{}{"@type": "WebSite", "name": name}
	if base != "" {
		website["url"] = base + "/"
	}
	currency, _ := data.Config["currency"].(string)
	items := make([]map[string]interface{}, 0, len(data.Products))
	for _, product := range data.Products {
		items = append(items, map[string]interface{}{
			"@type": "ListItem", "position": len(items) + 1,
			"item": productStructuredData(product, base, currency, locale),
		})
	}
	return appendJSONLD(index, "dj-home-schema", map[string]interface{}{
		"@context": "https://schema.org", "@graph": []interface{}{website, map[string]interface{}{"@type": "ItemList", "itemListElement": items}},
	})
}

func productStructuredData(product productpresenter.Product, base, currency, locale string) map[string]interface{} {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if len(currency) != 3 || strings.Trim(currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		currency = "CNY"
	}
	price := product.PriceAmount
	if promo := product.PromotionPriceAmount; promo != nil && !promo.Decimal.IsNegative() && promo.Decimal.LessThan(price.Decimal) {
		price = *promo
	}
	availability := "https://schema.org/InStock"
	if product.IsSoldOut || product.StockStatus == "out_of_stock" {
		availability = "https://schema.org/OutOfStock"
	}
	return map[string]interface{}{
		"@type": "Product", "name": homeText(product.Title, locale, product.Slug),
		"url":    base + "/products/" + url.PathEscape(product.Slug),
		"offers": map[string]interface{}{"@type": "Offer", "price": price.String(), "priceCurrency": currency, "availability": availability},
	}
}

func renderProductSEO(index []byte, data *PageData, locale string) []byte {
	if data == nil || data.Product == nil || !strings.HasPrefix(data.Route, "/products/") || strings.Contains(strings.TrimPrefix(data.Route, "/products/"), "/") {
		return index
	}
	product := data.Product
	currency, _ := data.Config["currency"].(string)
	productSchema := productStructuredData(*product, schemaBase(data.Config), currency, locale)
	productSchema["@context"] = "https://schema.org"
	if len(product.Images) > 0 {
		if image := safePublicImage(product.Images[0]); image != "" {
			preload := `<link rel="preload" as="image" href="` + html.EscapeString(image) + `" fetchpriority="high"></head>`
			index = bytes.Replace(index, []byte("</head>"), []byte(preload), 1)
		}
	}
	return appendJSONLD(index, "dj-product-schema", productSchema)
}
