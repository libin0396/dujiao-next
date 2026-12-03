package producthttp

import (
	"errors"
	"testing"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	promotioncontract "github.com/dujiao-next/internal/modules/promotion/contract"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type stubResellerDisplayPricer struct {
	result *reseller.DisplayPriceResult
	err    error
}

func (s stubResellerDisplayPricer) LoadDisplayPricingBatch(tenant reseller.TenantContext, products []productdomain.Product) (*reseller.DisplayPricingBatch, error) {
	return &reseller.DisplayPricingBatch{Tenant: tenant}, nil
}

func (s stubResellerDisplayPricer) ResolveDisplayPrices(tenant reseller.TenantContext, product *productdomain.Product, batch *reseller.DisplayPricingBatch) (*reseller.DisplayPriceResult, error) {
	return s.result, s.err
}

func TestDecoratePublicProductDisplayPricePrefersFirstActiveSKU(t *testing.T) {
	h := &PublicHandler{}
	product := &productdomain.Product{
		ID:          1,
		PriceAmount: money.FromDecimal(decimal.RequireFromString("59.90")),
		SKUs: []productdomain.ProductSKU{
			{
				ID:          11,
				IsActive:    true,
				SortOrder:   100,
				PriceAmount: money.FromDecimal(decimal.RequireFromString("89.90")),
			},
			{
				ID:          12,
				IsActive:    true,
				SortOrder:   10,
				PriceAmount: money.FromDecimal(decimal.RequireFromString("49.90")),
			},
		},
	}

	item, err := h.decoratePublicProduct(product, nil)
	if err != nil {
		t.Fatalf("decoratePublicProduct failed: %v", err)
	}
	expected := decimal.RequireFromString("89.90")
	if !item.PriceAmount.Decimal.Equal(expected) {
		t.Fatalf("expected display price %s, got: %s", expected.String(), item.PriceAmount.String())
	}
}

func TestDecoratePublicProductForTenantUsesResellerPricesAndHidesMainDiscounts(t *testing.T) {
	product := &productdomain.Product{
		ID:          1,
		Slug:        "reseller-display",
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		WholesalePrices: productdomain.WholesalePriceTiers{
			{MinQuantity: 5, UnitPrice: money.FromDecimal(decimal.NewFromInt(80))},
		},
		SKUs: []productdomain.ProductSKU{
			{
				ID:          11,
				ProductID:   1,
				SKUCode:     "VISIBLE",
				IsActive:    true,
				SortOrder:   100,
				PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
			},
			{
				ID:          12,
				ProductID:   1,
				SKUCode:     "HIDDEN",
				IsActive:    true,
				SortOrder:   10,
				PriceAmount: money.FromDecimal(decimal.NewFromInt(90)),
			},
		},
	}
	h := &PublicHandler{pricer: stubResellerDisplayPricer{result: &reseller.DisplayPriceResult{
		Visible:      true,
		ProductID:    1,
		DisplaySKUID: 11,
		DisplayPrice: money.FromDecimal(decimal.NewFromInt(130)),
		SKUPrices: map[uint]money.Amount{
			11: money.FromDecimal(decimal.NewFromInt(130)),
		},
		HiddenSKUIDs: map[uint]bool{12: true},
	}}}
	tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")

	item, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
	if err != nil {
		t.Fatalf("decoratePublicProductForTenant failed: %v", err)
	}
	if !item.PriceAmount.Decimal.Equal(decimal.NewFromInt(130)) {
		t.Fatalf("expected reseller product price 130, got %s", item.PriceAmount.String())
	}
	if len(item.SKUs) != 1 || item.SKUs[0].ID != 11 {
		t.Fatalf("expected only visible sku 11, got %+v", item.SKUs)
	}
	if !item.SKUs[0].PriceAmount.Decimal.Equal(decimal.NewFromInt(130)) {
		t.Fatalf("expected reseller sku price 130, got %s", item.SKUs[0].PriceAmount.String())
	}
	if item.PromotionPriceAmount != nil || item.PromotionID != nil || len(item.PromotionRules) > 0 {
		t.Fatalf("reseller display must not expose main promotion fields: %+v", item)
	}
	if len(item.WholesalePrices) > 0 {
		t.Fatalf("reseller display must not expose main wholesale prices: %+v", item.WholesalePrices)
	}
}

func TestDecoratePublicProductForTenantHiddenProduct(t *testing.T) {
	h := &PublicHandler{pricer: stubResellerDisplayPricer{result: &reseller.DisplayPriceResult{Visible: false}}}
	tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")
	product := &productdomain.Product{
		ID:          1,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		SKUs: []productdomain.ProductSKU{
			{ID: 11, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))},
		},
	}

	_, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
	if !errors.Is(err, productcontract.ErrResellerProductNotListed) {
		t.Fatalf("expected ErrResellerProductNotListed, got %v", err)
	}
}

func TestDecoratePublicProductForTenantAllHiddenSKUsReturnsNotListed(t *testing.T) {
	h := &PublicHandler{pricer: stubResellerDisplayPricer{result: &reseller.DisplayPriceResult{
		Visible:      true,
		DisplayPrice: money.FromDecimal(decimal.NewFromInt(100)),
		HiddenSKUIDs: map[uint]bool{11: true, 12: true},
	}}}
	tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")
	product := &productdomain.Product{
		ID:          1,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		SKUs: []productdomain.ProductSKU{
			{ID: 11, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))},
			{ID: 12, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(120))},
		},
	}

	_, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
	if !errors.Is(err, productcontract.ErrResellerProductNotListed) {
		t.Fatalf("expected ErrResellerProductNotListed, got %v", err)
	}
}

func TestDecoratePublicProductForTenantInvalidDisplayPricingIsHidden(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "below base", err: reseller.ErrPriceBelowBase},
		{name: "markup exceeds max", err: reseller.ErrMarkupExceeded},
		{name: "unknown pricing mode", err: reseller.ErrPricingModeInvalid},
		{name: "already not listed", err: productcontract.ErrResellerProductNotListed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &PublicHandler{pricer: stubResellerDisplayPricer{err: tt.err}}
			tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")
			product := &productdomain.Product{
				ID:          1,
				PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
				SKUs: []productdomain.ProductSKU{
					{ID: 11, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))},
				},
			}
			_, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
			if !errors.Is(err, productcontract.ErrResellerProductNotListed) {
				t.Fatalf("expected ErrResellerProductNotListed, got %v", err)
			}
		})
	}
}

type promotionDecoratorProbe struct {
	rules       []promotiondomain.Promotion
	rulesErr    error
	applyErr    error
	ruleCalls   int
	applyPrices []money.Amount
}

func (p *promotionDecoratorProbe) GetProductPromotions(productID uint) ([]promotiondomain.Promotion, error) {
	p.ruleCalls++
	return p.rules, p.rulesErr
}

func (p *promotionDecoratorProbe) ApplyPromotion(product *productdomain.Product, quantity int) (*promotiondomain.Promotion, money.Amount, error) {
	p.applyPrices = append(p.applyPrices, product.PriceAmount)
	if p.applyErr != nil {
		return nil, money.Amount{}, p.applyErr
	}
	if len(p.rules) == 0 {
		return nil, product.PriceAmount, nil
	}
	return &p.rules[0], money.FromDecimal(product.PriceAmount.Decimal.Sub(decimal.NewFromInt(10))), nil
}

func TestDecoratePublicProductPromotionQueries(t *testing.T) {
	price := func(value int64) money.Amount { return money.FromDecimal(decimal.NewFromInt(value)) }
	product := &productdomain.Product{
		ID: 1, PriceAmount: price(100),
		SKUs: []productdomain.ProductSKU{
			{ID: 11, IsActive: true, PriceAmount: price(100)},
			{ID: 12, IsActive: true, PriceAmount: price(80)},
			{ID: 13, IsActive: false, PriceAmount: price(70)},
		},
	}
	promotion := promotiondomain.Promotion{ID: 7, Name: " Sale ", Type: " fixed ", Value: price(10)}
	lookupErr := errors.New("promotion lookup failed")
	applyErr := errors.New("promotion apply failed")

	for _, test := range []struct {
		name         string
		probe        promotionDecoratorProbe
		wantApply    int
		wantDiscount bool
		wantErr      error
	}{
		{name: "no active promotion", probe: promotionDecoratorProbe{}, wantApply: 0},
		{name: "active promotion", probe: promotionDecoratorProbe{rules: []promotiondomain.Promotion{promotion}}, wantApply: 2, wantDiscount: true},
		{name: "lookup failure falls back", probe: promotionDecoratorProbe{rulesErr: lookupErr}, wantApply: 2},
		{name: "apply error propagates", probe: promotionDecoratorProbe{rules: []promotiondomain.Promotion{promotion}, applyErr: applyErr}, wantApply: 1, wantErr: applyErr},
		{name: "invalid rule is ignored", probe: promotionDecoratorProbe{rules: []promotiondomain.Promotion{promotion}, applyErr: promotioncontract.ErrInvalid}, wantApply: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := &PublicHandler{}
			item, err := handler.decoratePublicProduct(product, &test.probe)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
			if test.probe.ruleCalls != 1 || len(test.probe.applyPrices) != test.wantApply {
				t.Fatalf("promotion calls: lookup=%d apply=%d, want lookup=1 apply=%d", test.probe.ruleCalls, len(test.probe.applyPrices), test.wantApply)
			}
			if test.wantErr != nil {
				return
			}
			if len(item.SKUs) != 3 || !item.PriceAmount.Decimal.Equal(price(100).Decimal) {
				t.Fatalf("unexpected product or SKUs: %+v", item)
			}
			if test.wantDiscount {
				if len(item.PromotionRules) != 1 || item.PromotionRules[0].Name != "Sale" || item.PromotionID == nil || *item.PromotionID != 7 || item.PromotionName != "Sale" || item.PromotionType != "fixed" || item.PromotionPriceAmount == nil || !item.PromotionPriceAmount.Decimal.Equal(price(90).Decimal) {
					t.Fatalf("unexpected product promotion: %+v", item)
				}
				if item.SKUs[0].PromotionPriceAmount == nil || !item.SKUs[0].PromotionPriceAmount.Decimal.Equal(price(90).Decimal) || item.SKUs[1].PromotionPriceAmount == nil || !item.SKUs[1].PromotionPriceAmount.Decimal.Equal(price(70).Decimal) || item.SKUs[2].PromotionPriceAmount != nil {
					t.Fatalf("unexpected SKU promotions: %+v", item.SKUs)
				}
			} else if item.PromotionID != nil || item.PromotionPriceAmount != nil || item.SKUs[0].PromotionPriceAmount != nil || item.SKUs[1].PromotionPriceAmount != nil {
				t.Fatalf("unexpected discount: %+v", item)
			}
		})
	}
}
