package alipay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
)

func TestTradeOperationsVerifySignedResponses(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privatePEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)}))
	publicPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&privateKey.PublicKey)}))
	response := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q", r.Method)
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		params := map[string]string{}
		for key, values := range r.Form {
			params[key] = values[0]
		}
		method := params["method"]
		if method != "alipay.trade.close" && method != "alipay.trade.query" {
			t.Errorf("unexpected gateway method %q", method)
		}
		signature, err := base64.StdEncoding.DecodeString(params["sign"])
		if err != nil {
			t.Error(err)
		} else {
			digest := sha256.Sum256([]byte(buildSignContent(params)))
			if err := rsa.VerifyPKCS1v15(&privateKey.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
				t.Errorf("invalid gateway request signature: %v", err)
			}
		}
		var biz struct {
			OutTradeNo   string   `json:"out_trade_no"`
			QueryOptions []string `json:"query_options"`
		}
		if err := json.Unmarshal([]byte(r.PostForm.Get("biz_content")), &biz); err != nil || biz.OutTradeNo != "TEST-123" {
			t.Errorf("invalid request business number: %+v, %v", biz, err)
		}
		if method == "alipay.trade.query" {
			if len(biz.QueryOptions) != 1 || biz.QueryOptions[0] != "fund_bill_list" {
				t.Errorf("trade query options = %v, want [fund_bill_list]", biz.QueryOptions)
			}
		} else if len(biz.QueryOptions) != 0 {
			t.Errorf("trade close sent query options: %v", biz.QueryOptions)
		}
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	cfg := Config{AppID: "2026000000000000", PrivateKey: privatePEM, AlipayPublicKey: publicPEM, GatewayURL: server.URL, SignType: "RSA2"}
	makeResponse := func(method, body string) string {
		t.Helper()
		sign, signErr := signContent(body, privatePEM, "RSA2")
		if signErr != nil {
			t.Fatal(signErr)
		}
		return fmt.Sprintf(`{"%s":%s,"sign":%q}`, method, body, sign)
	}

	response = makeResponse("alipay_trade_close_response", `{ "code":"10000", "out_trade_no":"TEST-123", "trade_no":"TRADE-1" }`)
	if err := Close(context.Background(), cfg, "TEST-123"); err != nil {
		t.Fatalf("verified close failed: %v", err)
	}
	response = makeResponse("alipay_trade_query_response", `{
	  "code":"10000", "out_trade_no":"TEST-123", "trade_no":"TRADE-1", "trade_status":"TRADE_SUCCESS",
	  "total_amount":"1.00", "buyer_pay_amount":"1.00", "receipt_amount":"1.00",
	  "fund_bill_list":[{"fund_channel":"ALIPAYACCOUNT","amount":"1.00"}]
	}`)
	query, err := QueryTrade(context.Background(), cfg, "TEST-123")
	if err != nil || query.Status != "TRADE_SUCCESS" || query.TradeNo != "TRADE-1" || query.Amount != "1.00" {
		t.Fatalf("unexpected verified query: %+v, %v", query, err)
	}
	if query.BuyerPayAmount != "1.00" || query.ReceiptAmount != "1.00" ||
		len(query.FundBillList) != 1 || query.FundBillList[0] != (TradeFundBill{FundChannel: "ALIPAYACCOUNT", Amount: "1.00"}) {
		t.Fatalf("unexpected verified fund details: %+v", query)
	}
	response = makeResponse("alipay_trade_close_response", `{"code":"40004","sub_code":"ACQ.TRADE_NOT_EXIST"}`)
	if err := Close(context.Background(), cfg, "TEST-123"); !errors.Is(err, ErrTradeNotFound) {
		t.Fatalf("expected signed not-found, got %v", err)
	}
	response = makeResponse("alipay_trade_query_response", `{"code":"40004","sub_code":"ACQ.TRADE_NOT_EXIST"}`)
	if _, err := QueryTrade(context.Background(), cfg, "TEST-123"); !errors.Is(err, ErrTradeNotFound) {
		t.Fatalf("expected signed not-found, got %v", err)
	}

	for name, body := range map[string]string{
		"mismatched order":     `{"code":"10000","out_trade_no":"OTHER","trade_no":"TRADE-1"}`,
		"missing trade number": `{"code":"10000","out_trade_no":"TEST-123"}`,
		"business failure":     `{"code":"40004","sub_code":"ACQ.REASON_TRADE_STATUS_INVALID"}`,
	} {
		t.Run(name, func(t *testing.T) {
			response = makeResponse("alipay_trade_close_response", body)
			if err := Close(context.Background(), cfg, "TEST-123"); err == nil || errors.Is(err, ErrTradeNotFound) {
				t.Fatalf("unexpected close result: %v", err)
			}
		})
	}
	response = makeResponse("alipay_trade_close_response", `{"code":"40004","sub_code":"ACQ.TRADE_NOT_EXIST"}`)
	response = strings.Replace(response, "TRADE_NOT_EXIST", "TRADE_HAS_CLOSE", 1)
	if err := Close(context.Background(), cfg, "TEST-123"); !errors.Is(err, ErrSignatureInvalid) {
		t.Fatalf("expected invalid signature, got %v", err)
	}
	response = makeResponse("alipay_trade_query_response", `{"code":"10000","out_trade_no":"OTHER","trade_no":"TRADE-1","trade_status":"TRADE_SUCCESS"}`)
	if _, err := QueryTrade(context.Background(), cfg, "TEST-123"); err == nil {
		t.Fatal("query for a different order must fail")
	}
	response = `{"alipay_trade_query_response":{"code":"40004","sub_code":"ACQ.TRADE_NOT_EXIST"}}`
	if _, err := QueryTrade(context.Background(), cfg, "TEST-123"); err == nil || errors.Is(err, ErrTradeNotFound) {
		t.Fatalf("unsigned not-found must fail authentication, got %v", err)
	}
	response = strings.Repeat("x", 1<<20+1)
	if err := Close(context.Background(), cfg, "TEST-123"); err == nil {
		t.Fatal("oversized response must fail")
	}
}

func TestAbsoluteExpiryForAlipayModes(t *testing.T) {
	expiry := time.Date(2026, 11, 30, 8, 2, 3, 0, time.UTC)
	for _, mode := range []string{constants.PaymentInteractionPage, constants.PaymentInteractionWAP, constants.PaymentInteractionQR} {
		t.Run(mode, func(t *testing.T) {
			biz, err := buildBizContent(mode, CreateInput{OrderNo: "TEST-123", Amount: "1.00", ExpiresAt: &expiry})
			if err != nil {
				t.Fatal(err)
			}
			if biz["time_expire"] != "2026-11-30 16:02:03" {
				t.Fatalf("unexpected time_expire %v", biz["time_expire"])
			}
		})
	}
}
