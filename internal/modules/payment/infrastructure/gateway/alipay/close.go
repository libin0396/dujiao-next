package alipay

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrTradeNotFound = errors.New("alipay trade not found")

type TradeStatus struct {
	Status         string
	TradeNo        string
	Amount         string
	BuyerPayAmount string
	ReceiptAmount  string
	FundBillList   []TradeFundBill
}

type TradeFundBill struct {
	FundChannel string `json:"fund_channel"`
	Amount      string `json:"amount"`
	RealAmount  string `json:"real_amount"`
}

// Close closes an unpaid trade after verifying the provider response.
func Close(ctx context.Context, cfg Config, outTradeNo string) error {
	result, err := requestTrade(ctx, cfg, "alipay.trade.close", outTradeNo)
	if err != nil {
		return err
	}
	if result.OutTradeNo != strings.TrimSpace(outTradeNo) || result.TradeNo == "" {
		return fmt.Errorf("%w: close response trade mismatch", ErrResponseInvalid)
	}
	return nil
}

// QueryTrade reads the trade state from an authenticated provider response.
func QueryTrade(ctx context.Context, cfg Config, outTradeNo string) (TradeStatus, error) {
	result, err := requestTrade(ctx, cfg, "alipay.trade.query", outTradeNo, "fund_bill_list")
	if err != nil {
		return TradeStatus{}, err
	}
	if result.OutTradeNo != strings.TrimSpace(outTradeNo) || result.TradeNo == "" || result.TradeStatus == "" {
		return TradeStatus{}, fmt.Errorf("%w: query response trade mismatch", ErrResponseInvalid)
	}
	return TradeStatus{
		Status:         result.TradeStatus,
		TradeNo:        result.TradeNo,
		Amount:         result.TotalAmount,
		BuyerPayAmount: result.BuyerPayAmount,
		ReceiptAmount:  result.ReceiptAmount,
		FundBillList:   result.FundBillList,
	}, nil
}

type tradeResponse struct {
	Code           string          `json:"code"`
	SubCode        string          `json:"sub_code"`
	OutTradeNo     string          `json:"out_trade_no"`
	TradeNo        string          `json:"trade_no"`
	TradeStatus    string          `json:"trade_status"`
	TotalAmount    string          `json:"total_amount"`
	BuyerPayAmount string          `json:"buyer_pay_amount"`
	ReceiptAmount  string          `json:"receipt_amount"`
	FundBillList   []TradeFundBill `json:"fund_bill_list"`
}

func requestTrade(ctx context.Context, cfg Config, method, outTradeNo string, queryOptions ...string) (tradeResponse, error) {
	cfg.Normalize()
	outTradeNo = strings.TrimSpace(outTradeNo)
	if outTradeNo == "" || cfg.AppID == "" || cfg.PrivateKey == "" || cfg.AlipayPublicKey == "" || cfg.GatewayURL == "" {
		return tradeResponse{}, fmt.Errorf("%w: missing trade request configuration", ErrConfigInvalid)
	}
	if cfg.SignType != alipaySignTypeRSA2 && cfg.SignType != alipaySignTypeRSA {
		return tradeResponse{}, fmt.Errorf("%w: sign_type is invalid", ErrConfigInvalid)
	}
	biz, err := json.Marshal(struct {
		OutTradeNo   string   `json:"out_trade_no"`
		QueryOptions []string `json:"query_options,omitempty"`
	}{OutTradeNo: outTradeNo, QueryOptions: queryOptions})
	if err != nil {
		return tradeResponse{}, fmt.Errorf("%w: encode trade request", ErrConfigInvalid)
	}
	params := map[string]string{
		"app_id": cfg.AppID, "method": method, "format": alipayReqFormatJSON,
		"charset": alipayReqCharset, "sign_type": cfg.SignType,
		"timestamp": time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02 15:04:05"),
		"version":   alipayReqVersion, "biz_content": string(biz),
	}
	if cfg.AppCertSN != "" {
		params["app_cert_sn"] = cfg.AppCertSN
	}
	if cfg.AlipayRootCertSN != "" {
		params["alipay_root_cert_sn"] = cfg.AlipayRootCertSN
	}
	params["sign"], err = signContent(buildSignContent(params), cfg.PrivateKey, cfg.SignType)
	if err != nil {
		return tradeResponse{}, err
	}
	body, err := postGateway(ctx, cfg.GatewayURL, params)
	if err != nil {
		return tradeResponse{}, err
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return tradeResponse{}, fmt.Errorf("%w: decode trade response", ErrResponseInvalid)
	}
	responseBody := envelope[strings.ReplaceAll(method, ".", "_")+"_response"]
	var signature string
	if len(responseBody) == 0 || json.Unmarshal(envelope["sign"], &signature) != nil {
		return tradeResponse{}, fmt.Errorf("%w: missing trade response or signature", ErrSignatureInvalid)
	}
	publicKey, err := parsePublicKey(cfg.AlipayPublicKey)
	if err != nil {
		return tradeResponse{}, err
	}
	signBytes, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return tradeResponse{}, fmt.Errorf("%w: invalid trade response signature", ErrSignatureInvalid)
	}
	var hash crypto.Hash
	var digest []byte
	if cfg.SignType == alipaySignTypeRSA {
		sum := sha1.Sum(responseBody)
		hash, digest = crypto.SHA1, sum[:]
	} else {
		sum := sha256.Sum256(responseBody)
		hash, digest = crypto.SHA256, sum[:]
	}
	if err := rsa.VerifyPKCS1v15(publicKey, hash, digest, signBytes); err != nil {
		return tradeResponse{}, fmt.Errorf("%w: verify trade response failed", ErrSignatureInvalid)
	}
	var result tradeResponse
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return tradeResponse{}, fmt.Errorf("%w: invalid trade response", ErrResponseInvalid)
	}
	if result.Code != alipayRespCodeSuccess {
		if result.SubCode == "ACQ.TRADE_NOT_EXIST" {
			return tradeResponse{}, ErrTradeNotFound
		}
		return tradeResponse{}, fmt.Errorf("%w: trade operation rejected", ErrResponseInvalid)
	}
	return result, nil
}
