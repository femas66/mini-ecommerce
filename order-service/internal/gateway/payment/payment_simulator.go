package payment

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/femas66/order-service/internal/entity"
)

// SimulatorConfig configures simulated payment gateway generation & HMAC signing.
type SimulatorConfig struct {
	WebhookSecret    string
	ExpiryDuration   time.Duration
	SimulatorBaseURL string
}

// Simulator mimics a real Indonesian payment gateway (Midtrans/Xendit-style):
// VA numbers, QRIS EMVCo strings, e-wallet deep links, expiry, and HMAC-SHA512 webhooks.
type Simulator struct {
	cfg SimulatorConfig
}

// NewSimulator constructs a payment Simulator.
func NewSimulator(cfg SimulatorConfig) *Simulator {
	if cfg.ExpiryDuration <= 0 {
		cfg.ExpiryDuration = 15 * time.Minute
	}
	if cfg.WebhookSecret == "" {
		cfg.WebhookSecret = "sim-payment-gateway-secret-key"
	}
	return &Simulator{cfg: cfg}
}

// IssueCharge generates realistic simulated payment details for an order.
func (s *Simulator) IssueCharge(order *entity.Order, method, channel string) (*entity.Payment, error) {
	method = strings.ToLower(strings.TrimSpace(method))
	channel = strings.ToLower(strings.TrimSpace(channel))

	now := time.Now().UTC()
	txID := fmt.Sprintf("SIM-TX-%d-%s", now.Unix(), randomDigits(6))
	expiresAt := now.Add(s.cfg.ExpiryDuration)

	p := &entity.Payment{
		OrderID:      order.ID,
		UserID:       order.UserID,
		ExternalTxID: txID,
		Method:       method,
		Amount:       order.TotalAmount,
		Currency:     "IDR",
		Status:       entity.PaymentStatusPending,
		ExpiresAt:    expiresAt,
	}

	switch method {
	case entity.PaymentMethodVirtualAccount:
		if channel == "" {
			channel = "bca"
		}
		prefix := bankPrefix(channel)
		va := prefix + randomDigits(11)
		p.Channel = channel
		p.VirtualAccountNo = va
		p.Instructions = fmt.Sprintf(
			"Transfer Rp %d to %s Virtual Account %s before %s via ATM, Mobile Banking, or Internet Banking.",
			order.TotalAmount, strings.ToUpper(channel), va, expiresAt.Format(time.RFC3339),
		)

	case entity.PaymentMethodEWallet:
		if channel == "" {
			channel = "gopay"
		}
		p.Channel = channel
		base := strings.TrimRight(s.cfg.SimulatorBaseURL, "/")
		if base == "" {
			base = "http://localhost:8083/api/v1/payments/simulate"
		}
		p.PaymentURL = fmt.Sprintf("%s?channel=%s&tx=%s", base, channel, txID)
		p.Instructions = fmt.Sprintf(
			"Open %s app or simulator URL (%s) to authorize Rp %d before %s.",
			strings.ToUpper(channel), p.PaymentURL, order.TotalAmount, expiresAt.Format(time.RFC3339),
		)

	case entity.PaymentMethodQRIS:
		p.Channel = "qris"
		p.QRString = fmt.Sprintf(
			"00020101021226620014ID.CO.MINI.SIM01189360091400000000010210%s520454995303360540%d5802ID5914MINI-ECOMMERCE6007JAKARTA62200516%s6304ABCD",
			txID[len(txID)-6:], order.TotalAmount, order.OrderNumber,
		)
		p.Instructions = fmt.Sprintf(
			"Scan the QRIS code in any supported e-wallet/banking app to pay Rp %d before %s.",
			order.TotalAmount, expiresAt.Format(time.RFC3339),
		)

	default:
		return nil, fmt.Errorf("unsupported payment method: %s", method)
	}

	return p, nil
}

// ComputeSignature computes an HMAC-SHA512 webhook signature over external_tx_id|order_id|status|amount.
func (s *Simulator) ComputeSignature(externalTxID, orderID, status string, amount int64) string {
	payload := fmt.Sprintf("%s|%s|%s|%d", externalTxID, orderID, status, amount)
	mac := hmac.New(sha512.New, []byte(s.cfg.WebhookSecret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature validates a webhook signature in constant time.
func (s *Simulator) VerifySignature(externalTxID, orderID, status string, amount int64, signature string) bool {
	expected := s.ComputeSignature(externalTxID, orderID, status, amount)
	return hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(signature))), []byte(expected))
}

func bankPrefix(channel string) string {
	switch channel {
	case "bca":
		return "3901"
	case "bni":
		return "8808"
	case "bri":
		return "26215"
	case "mandiri":
		return "89022"
	default:
		return "8800"
	}
}

func randomDigits(n int) string {
	var b strings.Builder
	b.Grow(n)
	ten := big.NewInt(10)
	for i := 0; i < n; i++ {
		num, err := rand.Int(rand.Reader, ten)
		if err != nil {
			b.WriteByte('0')
			continue
		}
		b.WriteByte(byte('0' + num.Int64()))
	}
	return b.String()
}
