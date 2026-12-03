package refund_test

import (
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	fulfillmentapp "github.com/dujiao-next/internal/modules/fulfillment/application"
	fulfillmentstore "github.com/dujiao-next/internal/modules/fulfillment/infrastructure/gormstore"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	refundapp "github.com/dujiao-next/internal/modules/order/application/refund"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

func TestParentPartialRefundAllowsOtherChildManualFulfillment(t *testing.T) {
	refunds, db := setupOrderRefundServiceTest(t)
	now := time.Now()
	parent := &orderdomain.Order{
		OrderNo: "PARTIAL-THEN-FULFILL", Status: constants.OrderStatusPartiallyDelivered,
		Currency: "CNY", OriginalAmount: money.FromDecimal(decimal.NewFromInt(100)),
		TotalAmount: money.FromDecimal(decimal.NewFromInt(100)), PaidAt: &now,
	}
	if err := db.Create(parent).Error; err != nil {
		t.Fatal(err)
	}
	manual := createOrderRefundTestChildWithFulfillmentType(t, db, parent, "PARTIAL-THEN-FULFILL-1",
		constants.OrderStatusPaid, decimal.NewFromInt(60), constants.FulfillmentTypeManual, false)
	auto := createOrderRefundTestChildWithFulfillmentType(t, db, parent, "PARTIAL-THEN-FULFILL-2",
		constants.OrderStatusCompleted, decimal.NewFromInt(40), constants.FulfillmentTypeAuto, true)
	if _, _, err := refunds.AdminManualRefund(refundapp.AdminManualRefundInput{
		OrderID: parent.ID, Amount: money.FromDecimal(decimal.NewFromInt(20)),
	}); err != nil {
		t.Fatal(err)
	}
	orders := orderstore.New(db, "test-guest-credential-secret-with-32-bytes")
	fulfillments := fulfillmentapp.New(fulfillmentapp.Options{
		OrderStore: orders, FulfillmentStore: fulfillmentstore.New(db),
	})
	if _, err := fulfillments.CreateManual(fulfillmentapp.CreateManualInput{
		OrderID: manual.ID, AdminID: 1, Payload: "test delivery",
	}); err != nil {
		t.Fatalf("manual fulfillment after partial refund: %v", err)
	}
	assertOrderRefundOrderStatus(t, db, manual.ID, "manual child", constants.OrderStatusDelivered)
	assertOrderRefundOrderStatus(t, db, auto.ID, "auto child", constants.OrderStatusCompleted)
	shop := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: orders})
	refreshed, err := shop.GetOrderForAdmin(parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.Status != constants.OrderStatusPartiallyRefunded {
		t.Fatalf("parent status after lazy refresh = %q, want partially_refunded", refreshed.Status)
	}
}

func TestChildRefundAllowsSiblingAutoFulfillment(t *testing.T) {
	refunds, db := setupOrderRefundServiceTest(t)
	if err := db.AutoMigrate(&cardsecretdomain.Secret{}, &cardsecretdomain.Batch{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	parent := &orderdomain.Order{
		OrderNo: "CHILD-REFUND-SIBLING", Status: constants.OrderStatusPartiallyDelivered,
		Currency: "CNY", OriginalAmount: money.FromDecimal(decimal.NewFromInt(100)),
		TotalAmount: money.FromDecimal(decimal.NewFromInt(100)), PaidAt: &now,
	}
	if err := db.Create(parent).Error; err != nil {
		t.Fatal(err)
	}
	refunded := createOrderRefundTestChildWithFulfillmentType(t, db, parent, "CHILD-REFUND-SIBLING-1",
		constants.OrderStatusDelivered, decimal.NewFromInt(40), constants.FulfillmentTypeManual, true)
	auto := createOrderRefundTestChildWithFulfillmentType(t, db, parent, "CHILD-REFUND-SIBLING-2",
		constants.OrderStatusPaid, decimal.NewFromInt(60), constants.FulfillmentTypeAuto, false)
	card := cardsecretdomain.Secret{
		ProductID: auto.ID + 2000, SKUID: 1, Secret: "TEST-AUTO-CARD", Status: cardsecretdomain.StatusAvailable,
	}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := refunds.AdminManualRefund(refundapp.AdminManualRefundInput{
		OrderID: refunded.ID, Amount: money.FromDecimal(decimal.NewFromInt(40)),
	}); err != nil {
		t.Fatal(err)
	}
	orders := orderstore.New(db, "test-guest-credential-secret-with-32-bytes")
	fulfillments := fulfillmentapp.New(fulfillmentapp.Options{
		OrderStore: orders, FulfillmentStore: fulfillmentstore.New(db),
	})
	delivered, err := fulfillments.CreateAuto(auto.ID)
	if err != nil {
		t.Fatalf("automatic fulfillment after sibling refund: %v", err)
	}
	if delivered.Payload != "TEST-AUTO-CARD" {
		t.Fatalf("unexpected delivery payload %q", delivered.Payload)
	}
	assertOrderRefundOrderStatus(t, db, refunded.ID, "refunded child", constants.OrderStatusRefunded)
	assertOrderRefundOrderStatus(t, db, auto.ID, "automatic child", constants.OrderStatusCompleted)
	shop := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: orders})
	refreshed, err := shop.GetOrderForAdmin(parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.Status != constants.OrderStatusPartiallyRefunded {
		t.Fatalf("parent status after lazy refresh = %q, want partially_refunded", refreshed.Status)
	}
}
