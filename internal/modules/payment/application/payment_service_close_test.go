package application

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	alipayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/alipay"
	"github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/provider"
	procurementdomain "github.com/dujiao-next/internal/modules/procurement/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestAlipayOrderClosurePostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is required")
	}
	admin, err := gorm.Open(postgres.Open(dsn))
	require.NoError(t, err)
	adminSQL, err := admin.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminSQL.Close() })
	schema := fmt.Sprintf("order_closure_%d", time.Now().UnixNano())
	require.NoError(t, admin.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() { require.NoError(t, admin.Exec("DROP SCHEMA "+schema+" CASCADE").Error) })
	db, err := gorm.Open(postgres.Open(dsn + " search_path=" + schema))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&orderdomain.Order{}, &orderdomain.OrderItem{},
		&fulfillmentdomain.Fulfillment{}, &procurementdomain.Order{}, &cardsecretdomain.Secret{},
		&coupondomain.Coupon{}, &coupondomain.CouponUsage{}, &paymentdomain.Payment{}, &paymentdomain.PaymentChannel{}))

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			OrderNo      string   `json:"out_trade_no"`
			QueryOptions []string `json:"query_options"`
		}
		if err := json.Unmarshal([]byte(r.FormValue("biz_content")), &request); err != nil || request.OrderNo == "" {
			http.Error(w, "bad test request", http.StatusBadRequest)
			return
		}
		method := r.FormValue("method")
		if method == "alipay.trade.query" && (len(request.QueryOptions) != 1 || request.QueryOptions[0] != "fund_bill_list") {
			t.Errorf("query did not request the funds breakdown: %v", request.QueryOptions)
			http.Error(w, "missing test query option", http.StatusBadRequest)
			return
		}
		fields := map[string]string{"code": "10000", "out_trade_no": request.OrderNo, "trade_no": "2026113000001"}
		switch {
		case strings.Contains(request.OrderNo, "UNOPENED"):
			fields = map[string]string{"code": "40004", "sub_code": "ACQ.TRADE_NOT_EXIST"}
		case strings.Contains(request.OrderNo, "PAID") && method == "alipay.trade.close":
			fields = map[string]string{"code": "40004", "sub_code": "ACQ.TRADE_STATUS_ERROR"}
		case strings.Contains(request.OrderNo, "PAID"):
			fields["trade_status"] = "TRADE_SUCCESS"
			fields["total_amount"] = "1.00"
		}
		payload, _ := json.Marshal(fields)
		digest := sha256.Sum256(payload)
		signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		if err != nil {
			http.Error(w, "could not sign test response", http.StatusInternalServerError)
			return
		}
		field := strings.ReplaceAll(method, ".", "_") + "_response"
		_, _ = fmt.Fprintf(w, `{"%s":%s,"sign":%q}`, field, payload, base64.StdEncoding.EncodeToString(signature))
	}))
	defer mock.Close()

	channel := paymentdomain.PaymentChannel{Name: "Mock Alipay", ProviderType: constants.PaymentProviderOfficial,
		ChannelType: constants.PaymentChannelTypeAlipay, InteractionMode: constants.PaymentInteractionPage,
		ConfigJSON: jsonmap.JSON{"app_id": "2026000000000000", "gateway_url": mock.URL, "notify_url": "https://example.test/callback",
			"private_key":       string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
			"alipay_public_key": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))}}
	require.NoError(t, db.Create(&channel).Error)
	registry := provider.NewRegistry()
	registry.Register(constants.PaymentProviderOfficial, constants.PaymentChannelTypeAlipay, alipayadapter.NewAlipayAdapter())
	orderSvc := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: orderstore.New(db, "isolated-guest-credential-secret")})
	orderSvc.SetPaymentCloser(&PaymentService{paymentProviderRegistry: registry})

	now := time.Now()
	for _, scenario := range []struct {
		name     string
		deadline time.Time
		closed   bool
	}{
		{name: "CLOSE", deadline: now.Add(time.Minute), closed: true},
		{name: "UNOPENED", deadline: now.Add(time.Minute)},
		{name: "UNOPENED-EXPIRED", deadline: now.Add(-time.Minute), closed: true},
		{name: "PAID", deadline: now.Add(-time.Minute)},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			order := orderdomain.Order{OrderNo: scenario.name, Status: constants.OrderStatusPendingPayment,
				Currency: "CNY", ExpiresAt: &scenario.deadline}
			require.NoError(t, db.Create(&order).Error)
			for n := range 2 {
				payment := paymentdomain.Payment{OrderID: order.ID, ChannelID: channel.ID,
					ProviderType: channel.ProviderType, ChannelType: channel.ChannelType, Currency: "CNY",
					Status: constants.PaymentStatusPending, GatewayOrderNo: fmt.Sprintf("%s%d", scenario.name, n),
					GatewayExpiresAt: &scenario.deadline, PayURL: mock.URL}
				require.NoError(t, db.Create(&payment).Error)
			}
			var err error
			if now.After(scenario.deadline) {
				_, err = orderSvc.CancelExpiredOrder(order.ID)
			} else {
				_, err = orderSvc.UpdateOrderStatus(order.ID, constants.OrderStatusCanceled)
			}
			require.NoError(t, db.First(&order, order.ID).Error)
			var count int64
			require.NoError(t, db.Model(&paymentdomain.Payment{}).Where("order_id = ? AND gateway_closed_at IS NOT NULL", order.ID).Count(&count).Error)
			if scenario.closed {
				require.NoError(t, err)
				require.Equal(t, constants.OrderStatusCanceled, order.Status)
				require.EqualValues(t, 2, count)
			} else {
				require.ErrorIs(t, err, orderapp.ErrOrderPaymentClosurePending)
				require.Equal(t, constants.OrderStatusPendingPayment, order.Status)
				require.Zero(t, count)
			}
		})
	}
}
