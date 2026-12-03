package orderwiring

import (
	"errors"
	"testing"

	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordertransport "github.com/dujiao-next/internal/modules/order/transport/http"
)

func TestGuestCheckoutOnlyRejectsStorefrontMemberCheckout(t *testing.T) {
	orders := orderapp.NewOrderService(orderapp.OrderServiceOptions{})
	input := ordertransport.CreateOrderInput{UserID: 1}
	preview := orderPreviewAdapter{orders: orders, guestCheckoutOnly: true}
	create := orderCreateAdapter{orders: orders, guestCheckoutOnly: true}
	if _, err := preview.PreviewOrder(input); !errors.Is(err, ordertransport.ErrMemberCheckoutDisabled) {
		t.Errorf("member preview returned %v", err)
	}
	if _, err := create.CreateOrder(input); !errors.Is(err, ordertransport.ErrMemberCheckoutDisabled) {
		t.Errorf("member checkout returned %v", err)
	}
}
