package refund

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/shopspring/decimal"
)

var ErrRefundRequestConflict = errors.New("refund request reused with different details")

func refundRequest(id, kind string, amount decimal.Decimal, note string, refundFee bool) (*string, string) {
	if id == "" {
		return nil, ""
	}
	digest := sha256.Sum256(fmt.Appendf(nil, "%s\n%s\n%t\n%s", kind, amount.StringFixed(2), refundFee, note))
	return &id, hex.EncodeToString(digest[:])
}

func replayRefund(orders ordercontract.Store, orderID uint, id *string, hash string) (*orderdomain.OrderRefundRecord, error) {
	if id == nil {
		return nil, nil
	}
	record, err := orders.GetRefundRecordByRequestID(orderID, *id)
	if err != nil || record == nil {
		return nil, err
	}
	if record.RequestHash != hash {
		return nil, ErrRefundRequestConflict
	}
	record.Replayed = true
	return record, nil
}

// Lock the parent first so a full parent refund and a child refund use the same order.
func lockRefundOrder(orders ordercontract.Store, order *orderdomain.Order) (*orderdomain.Order, error) {
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if order.ParentID != nil {
		parent, err := orders.GetByIDForUpdate(*order.ParentID)
		if err != nil {
			return nil, err
		}
		if parent == nil {
			return nil, ErrOrderNotFound
		}
	}
	return orders.GetByIDForUpdate(order.ID)
}
