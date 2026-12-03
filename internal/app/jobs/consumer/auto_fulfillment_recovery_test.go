package consumer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/constants"
	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	fulfillmentapp "github.com/dujiao-next/internal/modules/fulfillment/application"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	fulfillmentstore "github.com/dujiao-next/internal/modules/fulfillment/infrastructure/gormstore"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	paymentapp "github.com/dujiao-next/internal/modules/payment/application"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	paymentstore "github.com/dujiao-next/internal/modules/payment/infrastructure/gormstore"
	"github.com/dujiao-next/internal/queue"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/hibiken/asynq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type failingFulfillmentQueue struct {
	paymentcontract.Queue
	orderIDs []uint
}

func (*failingFulfillmentQueue) Enabled() bool { return true }

func (q *failingFulfillmentQueue) EnqueueOrderAutoFulfill(id uint) error {
	q.orderIDs = append(q.orderIDs, id)
	return errors.New("Redis enqueue unavailable")
}

func TestAutoFulfillmentRecoversAfterPaidOrderEnqueueFails(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) {
		testAutoFulfillmentRecovery(t, sqlite.Open(filepath.Join(t.TempDir(), "orders.db")))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		dsn := os.Getenv("TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("TEST_POSTGRES_DSN is empty")
		}
		testAutoFulfillmentRecovery(t, postgres.Open(dsn))
	})
}

func testAutoFulfillmentRecovery(t *testing.T, dialector gorm.Dialector) {
	t.Helper()
	db, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if dialector.Name() == "postgres" {
		schema := fmt.Sprintf("auto_fulfillment_test_%d", time.Now().UnixNano())
		require.NoError(t, db.Exec("CREATE SCHEMA "+schema).Error)
		t.Cleanup(func() {
			if err := db.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
				t.Error(err)
			}
		})
		require.NoError(t, db.Exec("SET search_path TO "+schema).Error)
	}
	require.NoError(t, db.AutoMigrate(
		&orderdomain.Order{}, &orderdomain.OrderItem{}, &fulfillmentdomain.Fulfillment{},
		&cardsecretdomain.Secret{}, &cardsecretdomain.Batch{}, &paymentdomain.Payment{},
	))

	const (
		key       = "test-guest-credential-secret-with-32-bytes"
		productID = 11
		skuID     = 21
	)
	orders := orderstore.New(db, key)
	amount := money.FromDecimal(decimal.NewFromInt(10))
	order := orderdomain.Order{OrderNo: "RECOVER-PAID", Status: constants.OrderStatusPendingPayment, Currency: "USD", TotalAmount: amount}
	require.NoError(t, orders.Create(&order, []orderdomain.OrderItem{{
		ProductID: productID, SKUID: skuID, Quantity: 1, TitleJSON: jsonmap.JSON{"en-US": "Digital item"},
		FulfillmentType: constants.FulfillmentTypeAuto,
	}}))
	card := cardsecretdomain.Secret{ProductID: productID, SKUID: skuID, Secret: "TEST-KEY", Status: cardsecretdomain.StatusReserved, OrderID: &order.ID}
	require.NoError(t, db.Create(&card).Error)
	payment := paymentdomain.Payment{OrderID: order.ID, ChannelID: 1, Status: constants.PaymentStatusPending, Currency: "USD", Amount: amount}
	require.NoError(t, db.Create(&payment).Error)

	failedQueue := &failingFulfillmentQueue{}
	payments := paymentapp.NewPaymentService(paymentapp.PaymentServiceOptions{
		OrderStore: orders, PaymentStore: paymentstore.New(db, key), Queue: failedQueue,
	})
	result, err := payments.HandleCallback(paymentapp.PaymentCallbackInput{
		PaymentID: payment.ID, ChannelID: payment.ChannelID, OrderNo: order.OrderNo,
		Status: constants.PaymentStatusSuccess, Currency: payment.Currency, Amount: amount,
	})
	require.NoError(t, err)
	require.Equal(t, constants.PaymentStatusSuccess, result.Status)
	require.Equal(t, []uint{order.ID}, failedQueue.orderIDs)
	paid, err := orders.GetByID(order.ID)
	require.NoError(t, err)
	require.Equal(t, constants.OrderStatusPaid, paid.Status)
	require.Nil(t, paid.Fulfillment)
	ids, err := orders.ListPaidAutoFulfillmentIDs(t.Context(), 0, time.Now().UTC().Add(-time.Minute), 50)
	require.NoError(t, err)
	require.Empty(t, ids)
	require.NoError(t, db.Model(&orderdomain.Order{}).Where("id = ?", order.ID).Update("paid_at", time.Now().UTC().Add(-2*time.Minute)).Error)

	mux := asynq.NewServeMux()
	New(&container.Container{
		OrderStore:         orders,
		FulfillmentService: fulfillmentapp.New(fulfillmentapp.Options{OrderStore: orders, FulfillmentStore: fulfillmentstore.New(db)}),
	}).Register(mux)

	for range 2 {
		require.NoError(t, mux.ProcessTask(t.Context(), asynq.NewTask(queue.TaskOrderAutoFulfillmentRecovery, nil)))
	}
	finished, err := orders.GetByID(order.ID)
	require.NoError(t, err)
	require.Equal(t, constants.OrderStatusCompleted, finished.Status)
	require.NotNil(t, finished.Fulfillment)
	require.Equal(t, card.Secret, finished.Fulfillment.Payload)
	require.NoError(t, db.First(&card, card.ID).Error)
	require.Equal(t, cardsecretdomain.StatusUsed, card.Status)
	var deliveries int64
	require.NoError(t, db.Model(&fulfillmentdomain.Fulfillment{}).Where("order_id = ?", order.ID).Count(&deliveries).Error)
	require.EqualValues(t, 1, deliveries)
}
