package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dujiao-next/internal/constants"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
)

// CloseUnpaidAlipay confirms gateway closure while the caller holds the root
// order lock. The lock prevents another attempt from being returned to a buyer.
func (s *PaymentService) CloseUnpaidAlipay(tx ordercontract.Transaction, orderIDs []uint, contactGateway bool) error {
	attempts, err := tx.ListAlipayCloseAttempts(orderIDs)
	if err != nil || len(attempts) == 0 {
		return err
	}
	if !contactGateway {
		return ErrPaymentGatewayRequestFailed
	}
	if s.paymentProviderRegistry == nil {
		return ErrPaymentProviderNotSupported
	}
	provider, ok := s.paymentProviderRegistry.Lookup(constants.PaymentProviderOfficial, constants.PaymentChannelTypeAlipay)
	if !ok {
		return ErrPaymentProviderNotSupported
	}
	closer, ok := provider.(paymentcontract.GatewayCloser)
	if !ok {
		return ErrPaymentProviderNotSupported
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for _, attempt := range attempts {
		if attempt.Status == constants.PaymentStatusSuccess {
			if attempt.ExceptionCode == constants.PaymentExceptionUnderpaidSucceeded {
				ref := fmt.Sprintf("payment:%d:underpaid_credit", attempt.ID)
				credit, err := tx.Wallets().Wallets().GetTransactionByReference(ref)
				if err != nil {
					return err
				}
				if credit != nil && credit.Type == constants.WalletTxnTypeOrderUnderpaidCredit {
					continue
				}
			}
			return paymentcontract.ErrGatewayTradePaid
		}
		orderNo := attempt.GatewayOrderNo
		if orderNo == "" {
			orderNo = attempt.LocalOrderNo
		}
		err := closer.ClosePayment(ctx, attempt.ChannelConfig, orderNo)
		if err != nil && !(errors.Is(err, paymentcontract.ErrGatewayTradeNotFound) && alipayAttemptCannotBeOpened(attempt, time.Now())) {
			return fmt.Errorf("close Alipay payment %d: %w", attempt.ID, err)
		}
		if err := tx.ConfirmAlipayAttemptClosed(attempt.ID, time.Now()); err != nil {
			return err
		}
	}
	return nil
}

func alipayAttemptCannotBeOpened(attempt ordercontract.AlipayCloseAttempt, now time.Time) bool {
	if attempt.PayURL == "" && attempt.QRCode == "" {
		// Allow an in-flight Precreate request to finish before deciding no code was issued.
		return !attempt.CreatedAt.IsZero() && now.Sub(attempt.CreatedAt) >= time.Minute
	}
	return attempt.GatewayExpiresAt != nil && !now.Before(*attempt.GatewayExpiresAt)
}
