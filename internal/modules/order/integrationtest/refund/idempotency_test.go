package refund_test

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	. "github.com/dujiao-next/internal/modules/order/application/refund"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	procurementdomain "github.com/dujiao-next/internal/modules/procurement/domain"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestManualRefundRequestRetry(t *testing.T) {
	svc, db := setupOrderRefundServiceTest(t)
	now := time.Now()
	order := orderdomain.Order{
		OrderNo: "MANUAL-REFUND-REQUEST", Status: constants.OrderStatusCompleted,
		Currency: "CNY", TotalAmount: money.FromDecimal(decimal.NewFromInt(50)), PaidAt: &now,
	}
	require.NoError(t, db.Create(&order).Error)

	input := AdminManualRefundInput{
		OrderID: order.ID, Amount: money.FromDecimal(decimal.NewFromInt(10)),
		Remark: "partial refund", RequestID: "99dbf9b8190844f0846f194e59dcc19f",
	}
	_, first, err := svc.AdminManualRefund(input)
	require.NoError(t, err)
	updated, retry, err := svc.AdminManualRefund(input)
	require.NoError(t, err)
	require.Equal(t, first.ID, retry.ID)
	require.True(t, retry.Replayed)
	require.True(t, updated.RefundedAmount.Decimal.Equal(input.Amount.Decimal))
	var count int64
	require.NoError(t, db.Model(&orderdomain.OrderRefundRecord{}).Where("order_id = ?", order.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)

	input.Remark = "a different refund"
	_, _, err = svc.AdminManualRefund(input)
	require.ErrorIs(t, err, ErrRefundRequestConflict)
}

func TestWalletRefundConcurrentRequestPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is required")
	}
	admin, err := gorm.Open(postgres.Open(dsn))
	require.NoError(t, err)
	adminSQL, err := admin.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminSQL.Close() })
	schema := fmt.Sprintf("wallet_refund_%d", time.Now().UnixNano())
	require.NoError(t, admin.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() { require.NoError(t, admin.Exec("DROP SCHEMA "+schema+" CASCADE").Error) })
	db, err := gorm.Open(postgres.Open(dsn + " search_path=" + schema))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&userdomain.User{}, &orderdomain.Order{}, &orderdomain.OrderItem{},
		&orderdomain.OrderRefundRecord{}, &fulfillmentdomain.Fulfillment{}, &procurementdomain.Order{},
		&walletdomain.Account{}, &walletdomain.Transaction{}))
	createTestUser(t, db, 42)
	svc := New(orderstore.New(db, "test-guest-credential-secret-with-32-bytes"), nil, nil, nil, walletServiceForTest(db), nil)
	now := time.Now()
	order := orderdomain.Order{OrderNo: "PG-WALLET-REFUND", UserID: 42, Status: constants.OrderStatusCompleted,
		Currency: "CNY", TotalAmount: money.FromDecimal(decimal.NewFromInt(50)), PaidAt: &now}
	require.NoError(t, db.Create(&order).Error)

	const repeats = 8
	type result struct {
		recordID uint
		txnID    uint
		err      error
	}
	results := make(chan result, repeats)
	input := AdminRefundToWalletInput{OrderID: order.ID, Amount: money.FromDecimal(decimal.NewFromInt(5)),
		Remark: "wallet refund", RequestID: "90acb40d923a4c48bba0e5922d445b43"}
	var wg sync.WaitGroup
	for range repeats {
		wg.Go(func() {
			_, txn, record, err := svc.AdminRefundToWallet(input)
			if err != nil {
				results <- result{err: err}
				return
			}
			results <- result{recordID: record.ID, txnID: txn.ID}
		})
	}
	wg.Wait()
	close(results)
	first := <-results
	require.NoError(t, first.err)
	require.NotZero(t, first.recordID)
	require.NotZero(t, first.txnID)
	for got := range results {
		require.NoError(t, got.err)
		require.Equal(t, first, got)
	}
	require.NoError(t, db.First(&order, order.ID).Error)
	require.True(t, order.RefundedAmount.Decimal.Equal(input.Amount.Decimal))
	var account walletdomain.Account
	require.NoError(t, db.Where("user_id = ?", order.UserID).First(&account).Error)
	require.True(t, account.Balance.Decimal.Equal(input.Amount.Decimal))
}
