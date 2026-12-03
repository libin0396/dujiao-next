package web

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/i18n"
	categorypresenter "github.com/dujiao-next/internal/modules/catalog/category/transport/presenter"
	productpresenter "github.com/dujiao-next/internal/modules/catalog/product/transport/presenter"
	contentpresenter "github.com/dujiao-next/internal/modules/content/transport/presenter"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

const homePreviewSlot = "<!-- storefront-home-preview -->"

//go:embed home_live.css
var homeLiveCSS string

func filteredHome(query url.Values) bool {
	for _, key := range []string{"q", "page", "page_size", "search", "category", "category_id", "template"} {
		if query.Has(key) {
			return true
		}
	}
	return false
}

type HomeData struct {
	Config     map[string]interface{}        `json:"config"`
	Template   string                        `json:"template"`
	Categories []categorypresenter.Category  `json:"categories"`
	Products   []productpresenter.Product    `json:"products"`
	Pagination response.Pagination           `json:"pagination"`
	Banners    []contentpresenter.BannerResp `json:"banners"`
	Posts      []contentpresenter.PostResp   `json:"posts"`
}

var homeLive = template.Must(template.New("home-live").Parse(`
<div class="dj-live-home" lang="{{.Locale}}">
  <header class="dj-live-header"><a class="dj-live-brand" href="/">{{.Brand}}</a><nav><a href="/">{{.Home}}</a><a href="/products">{{.Browse}}</a><a href="/about">{{.About}}</a></nav><a class="dj-live-orders" href="/guest/orders">{{.Orders}}</a></header>
  <main class="dj-live-main">{{with .Banner}}<a class="dj-live-hero" href="{{.URL}}"{{if .NewTab}} target="_blank" rel="noopener noreferrer"{{end}}>{{if .Image}}<picture>{{if .MobileImage}}<source media="(max-width:767px)" srcset="{{.MobileImage}}">{{end}}<img src="{{.Image}}" alt=""{{if .Priority}} fetchpriority="high"{{end}}></picture>{{end}}<strong>{{.Name}}</strong>{{if .Subtitle}}<span>{{.Subtitle}}</span>{{end}}</a>{{end}}<div class="dj-live-catalog">
    <aside class="dj-live-aside"><form action="/products" method="get"><input name="q" type="search" aria-label="{{.Search}}" placeholder="{{.Search}}"><button type="submit">{{.Search}}</button></form><nav aria-label="{{.Browse}}"><a href="/products">{{.Heading}}</a>{{range .Categories}}<a href="{{.URL}}">{{.Name}}</a>{{end}}</nav></aside>
    <section class="dj-live-groups">{{range .Groups}}<section class="dj-live-group"><div class="dj-live-heading">{{with .Icon}}<img src="{{.}}" alt="">{{end}}<h2>{{.Name}}</h2></div><div class="dj-live-grid">{{range .Products}}<a class="dj-live-card{{if .Lead}} dj-live-lead{{end}}{{if .SoldOut}} dj-live-soldout{{end}}" data-live-product href="{{.URL}}" style="--h:{{.Hue}}"><span class="dj-live-art">{{$priority := .Priority}}{{with .Image}}<img src="{{.}}" alt=""{{if $priority}} fetchpriority="high" loading="eager"{{else}} loading="lazy"{{end}}>{{else}}<span>{{.Initial}}</span>{{end}}{{if .Badge}}<span class="dj-live-badge">{{.Badge}}</span>{{end}}</span><span class="dj-live-detail"><strong>{{.Name}}</strong>{{if .Description}}<span class="dj-live-description">{{.Description}}</span>{{end}}<small>{{.Delivery}} · {{.Stock}}</small><span class="dj-live-bottom"><span class="dj-live-price"><b>{{.Price}}</b> {{$.Currency}}</span><span class="dj-live-buy" aria-hidden="true">{{if .Lead}}{{$.Buy}}{{else}}+{{end}}</span></span></span></a>{{end}}</div></section>{{else}}<p>{{.Empty}}</p>{{end}}</section>
  </div></main>
</div>`))

var homeNoScript = template.Must(template.New("home-noscript").Parse(`<noscript><main lang="{{.Locale}}"><h1>{{.Brand}}</h1><nav><a href="/products">{{.Browse}}</a> <a href="/guest/orders">{{.Orders}}</a></nav><ul>{{range .Groups}}{{range .Products}}<li><a href="{{.URL}}">{{.Name}}</a> {{.Price}} {{$.Currency}} · {{.Stock}}</li>{{end}}{{end}}</ul></main></noscript>`))

type homeLink struct{ Name, URL, Image string }

type homeCard struct {
	homeLink
	Initial, Delivery, Stock, Price, Description, Badge string
	Hue                                                 int
	Lead, SoldOut, Priority                             bool
}

type homeGroup struct {
	Name, Icon string
	Products   []homeCard
}

type homeHero struct {
	homeLink
	Subtitle, MobileImage string
	NewTab, Priority      bool
}

type homeView struct {
	Locale, Brand, Browse, Orders, Heading, Empty, Currency, Home, About, Search, Buy string
	Categories                                                                        []homeLink
	Groups                                                                            []homeGroup
	Banner                                                                            *homeHero
}

func homeText(values jsonmap.JSON, locale, fallback string) string {
	for _, key := range []string{locale, i18n.LocaleZH, i18n.LocaleTW, i18n.LocaleEN} {
		if text, ok := values[key].(string); ok && strings.TrimSpace(text) != "" {
			return text
		}
	}
	return fallback
}

func homeSkeleton(index []byte, data *HomeData) []byte {
	parents := make(map[uint]uint, len(data.Categories))
	for _, category := range data.Categories {
		parents[category.ID] = category.ParentID
	}
	group := func(categoryID uint) uint {
		parentID := parents[categoryID]
		if _, exists := parents[parentID]; parentID != 0 && exists {
			return parentID
		}
		return categoryID
	}
	if len(data.Products) > 0 {
		firstGroup := group(data.Products[0].Category.ID)
		count := 0
		for _, product := range data.Products {
			if group(product.Category.ID) == firstGroup {
				count++
			}
		}
		if count >= 7 {
			index = bytes.Replace(index, []byte(`data-featured="false"`), []byte(`data-featured="true"`), 1)
		}
	}
	if data.Config["template_mode"] == "list" {
		index = bytes.Replace(index, []byte(`data-list="false"`), []byte(`data-list="true"`), 1)
	}
	if len(data.Banners) > 0 {
		index = bytes.Replace(index, []byte(`data-banner="false"`), []byte(`data-banner="true"`), 1)
	}
	return index
}

func renderHomePreview(c *gin.Context, index []byte, data *HomeData, assets []byte) []byte {
	locale := i18n.ResolveLocale(c)
	brandConfig, _ := data.Config["brand"].(map[string]interface{})
	brand, _ := brandConfig["site_name"].(string)
	if brand == "" {
		brand = i18n.T(locale, "storefront.home_title")
	}
	currency, _ := data.Config[constants.SettingFieldSiteCurrency].(string)
	if currency == "" {
		currency = constants.SiteCurrencyDefault
	}
	labels := map[string][5]string{
		i18n.LocaleZH: {"首页", "购买与取货", "搜索商品名称", "立即购买", "活动价"},
		i18n.LocaleTW: {"首頁", "購買與取貨", "搜尋商品名稱", "立即購買", "活動價"},
		i18n.LocaleEN: {"Home", "Buying and delivery", "Search products", "Buy Now", "Promo"},
	}[locale]
	view := homeView{
		Locale: locale, Brand: brand, Currency: currency,
		Browse: i18n.T(locale, "storefront.products"), Orders: i18n.T(locale, "storefront.guest_orders"),
		Heading: i18n.T(locale, "storefront.catalog_heading"), Empty: i18n.T(locale, "storefront.catalog_empty"),
		Home: labels[0], About: labels[1], Search: labels[2], Buy: labels[3],
	}
	if len(data.Banners) > 0 {
		banner := data.Banners[0]
		image := banner.Image
		if image == "" {
			image = banner.MobileImage
		}
		link := "/products"
		if banner.LinkType != "none" && strings.TrimSpace(banner.LinkValue) != "" {
			link = banner.LinkValue
		}
		view.Banner = &homeHero{homeLink: homeLink{Name: homeText(banner.Title, locale, brand), URL: link, Image: image}, Subtitle: homeText(banner.Subtitle, locale, ""), MobileImage: banner.MobileImage, NewTab: banner.OpenInNewTab, Priority: safePublicImage(image) != ""}
	}
	categories := make(map[uint]categorypresenter.Category, len(data.Categories))
	for _, category := range data.Categories {
		categories[category.ID] = category
		if category.ParentID == 0 && len(view.Categories) < 8 {
			view.Categories = append(view.Categories, homeLink{Name: homeText(category.Name, locale, category.Slug), URL: "/categories/" + url.PathEscape(category.Slug)})
		}
	}
	groupIndexes := make(map[uint]int)
	for _, product := range data.Products {
		category := product.Category
		if known, ok := categories[category.ID]; ok && known.ParentID != 0 {
			if parent, found := categories[known.ParentID]; found {
				category = parent
			}
		}
		groupIndex, ok := groupIndexes[category.ID]
		if !ok {
			groupIndex = len(view.Groups)
			groupIndexes[category.ID] = groupIndex
			view.Groups = append(view.Groups, homeGroup{Name: homeText(category.Name, locale, view.Heading), Icon: category.Icon})
		}
		delivery, stock := "storefront.manual", "storefront.in_stock"
		if product.FulfillmentType == constants.FulfillmentTypeAuto {
			delivery = "storefront.auto"
		}
		soldOut := product.IsSoldOut || product.StockStatus == "out_of_stock"
		if soldOut {
			stock = "storefront.sold_out"
		}
		price := product.PriceAmount
		badge := ""
		if soldOut {
			badge = i18n.T(locale, "storefront.sold_out")
		}
		if promo := product.PromotionPriceAmount; promo != nil && !promo.Decimal.IsNegative() && promo.Decimal.LessThan(price.Decimal) {
			price = *promo
			if !soldOut {
				badge = labels[4]
			}
		}
		name := homeText(product.Title, locale, product.Slug)
		initial, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
		link := homeLink{Name: name, URL: "/products/" + url.PathEscape(product.Slug)}
		if len(product.Images) > 0 {
			link.Image = product.Images[0]
		} else {
			link.Image = product.Category.Icon
		}
		if link.Image != "" && !strings.HasPrefix(link.Image, "/") && !strings.HasPrefix(link.Image, "http://") && !strings.HasPrefix(link.Image, "https://") {
			link.Image = "/" + link.Image
		}
		view.Groups[groupIndex].Products = append(view.Groups[groupIndex].Products, homeCard{
			homeLink: link, Initial: string(initial), Delivery: i18n.T(locale, delivery), Stock: i18n.T(locale, stock),
			Price: price.String(), Description: homeText(product.Description, locale, ""), Badge: badge, Hue: int((product.ID * 47) % 360), SoldOut: soldOut,
			Priority: groupIndex == 0 && len(view.Groups[groupIndex].Products) == 0 && view.Banner == nil && safePublicImage(link.Image) != "",
		})
	}
	for i := range view.Groups {
		if data.Config["template_mode"] != "list" && len(view.Groups[i].Products) >= 7 {
			view.Groups[i].Products[0].Lead = true
		}
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return bytes.Replace(index, []byte("<!-- dj-user-skeleton -->"), []byte(userSkeleton("catalog")), 1)
	}
	index = renderHomeSEO(index, data, locale)
	var rendered bytes.Buffer
	live := data.Template == constants.StorefrontTemplateClassic && (len(data.Banners) == 0 || len(data.Posts) == 0)
	if live {
		if err := homeLive.Execute(&rendered, view); err != nil {
			return bytes.Replace(index, []byte("<!-- dj-user-skeleton -->"), []byte(userSkeleton("catalog")), 1)
		}
		index = bytes.Replace(index, []byte("</head>"), []byte(`<style id="dj-home-live-css">`+homeLiveCSS+`</style></head>`), 1)
		index = bytes.Replace(index, []byte(`id="dj-user-boot" `), []byte(`id="dj-user-boot" data-live-home `), 1)
		role := fmt.Sprintf(` role="status" aria-live="polite" aria-label="%s"`, html.EscapeString(userBootLabels(locale)[0]))
		index = bytes.Replace(index, []byte(role), nil, 1)
		index = bytes.Replace(index, []byte("<!-- dj-user-skeleton -->"), rendered.Bytes(), 1)
		rendered.Reset()
	} else {
		if err := homeNoScript.Execute(&rendered, view); err != nil {
			return bytes.Replace(index, []byte("<!-- dj-user-skeleton -->"), []byte(userSkeleton("catalog")), 1)
		}
		index = bytes.Replace(index, []byte("<!-- dj-user-skeleton -->"), []byte(userSkeleton("catalog")), 1)
	}
	rendered.WriteString(`<script id="__DJ_HOME_BOOTSTRAP__" type="application/json">`)
	rendered.Write(payload)
	rendered.WriteString(`</script>`)
	if len(assets) > 0 {
		index = bytes.Replace(index, []byte("</head>"), assets, 1)
	}
	index = bytes.Replace(index, []byte(userNoscriptNavigation(locale)), nil, 1)
	index = homeSkeleton(index, data)
	return bytes.Replace(index, []byte(homePreviewSlot), rendered.Bytes(), 1)
}
