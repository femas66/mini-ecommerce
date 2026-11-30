package test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/order-service/internal/config"
	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/gateway/payment"
	"github.com/femas66/order-service/internal/gateway/product"
	"github.com/femas66/order-service/internal/model"
	"github.com/femas66/order-service/internal/repository"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupOrderTestApp(t *testing.T, liveProducts map[string]model.WebResponse[map[string]any]) (*fiber.App, *gorm.DB, *jwt.Manager, *payment.Simulator) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(
		&entity.Order{},
		&entity.OrderItem{},
		&entity.Payment{},
		&entity.ProductSnapshot{},
	); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	_ = db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_user_idempotency ON orders (user_id, idempotency_key) WHERE idempotency_key <> ''`).Error

	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	// Mock product-service HTTP API for live fallback lookups
	prodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/products/")
		if payload, ok := liveProducts[id]; ok {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(payload)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(prodSrv.Close)

	log := logger.New("order-service-test", "error", "test")
	validate := validator.New()
	jwtMgr, err := jwt.NewManager(jwt.Config{
		AccessSecret:  "test-access-secret",
		RefreshSecret: "test-refresh-secret",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		Issuer:        "test",
	})
	if err != nil {
		t.Fatalf("new jwt manager: %v", err)
	}

	prodGW, closeConn, err := product.NewProductGateway(prodSrv.URL, false, "", 2*time.Second, log)
	if err != nil {
		t.Fatalf("new product gateway: %v", err)
	}
	t.Cleanup(func() { _ = closeConn() })

	paymentCfg := config.PaymentConfig{
		WebhookSecret:       "test-webhook-secret",
		ExpiryDuration:      15 * time.Minute,
		SimulatorBaseURL:    "http://localhost:8083/api/v1/payments/simulate",
		AllowSimulatorRoute: true,
	}
	sim := payment.NewSimulator(payment.SimulatorConfig{
		WebhookSecret:    paymentCfg.WebhookSecret,
		ExpiryDuration:   paymentCfg.ExpiryDuration,
		SimulatorBaseURL: paymentCfg.SimulatorBaseURL,
	})

	app := config.NewFiberApp(config.HTTPConfig{}, log)
	config.Bootstrap(&config.BootstrapConfig{
		DB:               db,
		Redis:            redisClient,
		App:              app,
		Log:              log,
		Validate:         validate,
		JWTManager:       jwtMgr,
		ProductGateway:   prodGW,
		PaymentSimulator: sim,
		PaymentConfig:    paymentCfg,
	})

	return app, db, jwtMgr, sim
}

func doJSONRequest(t *testing.T, app *fiber.App, method, path string, body any, bearer string, headers ...map[string]string) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, h := range headers {
		for k, v := range h {
			req.Header.Set(k, v)
		}
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	return resp
}

func tokenForRole(t *testing.T, mgr *jwt.Manager, userID, email, role string) string {
	t.Helper()
	pair, err := mgr.GenerateTokenPair(userID, email, role)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	return pair.AccessToken
}

func TestHealthProbes(t *testing.T) {
	app, _, _, _ := setupOrderTestApp(t, nil)
	if r := doJSONRequest(t, app, http.MethodGet, "/healthz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", r.StatusCode)
	}
	if r := doJSONRequest(t, app, http.MethodGet, "/readyz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", r.StatusCode)
	}
}

func TestOrderCheckoutPaymentSimulationWebhookAndCompletion(t *testing.T) {
	liveProdID := uuid.NewString()
	snapProdID := uuid.NewString()
	sellerID := uuid.NewString()

	liveProducts := map[string]model.WebResponse[map[string]any]{
		liveProdID: {
			Data: map[string]any{
				"id":        liveProdID,
				"seller_id": sellerID,
				"name":      "Kopi Arabika Gayo",
				"price":     85000,
				"image_url": "/uploads/products/kopi.png",
			},
		},
	}

	app, db, jwtMgr, sim := setupOrderTestApp(t, liveProducts)

	// Seed a second product via local snapshot (simulating Kafka product.created)
	snapRepo := repository.NewProductSnapshotRepository(logger.New("test", "error", "test"))
	if err := snapRepo.Upsert(db, &entity.ProductSnapshot{
		ID:        snapProdID,
		SellerID:  sellerID,
		Name:      "Matcha Uji",
		Price:     120000,
		ImageURL:  "/uploads/products/matcha.webp",
		IsActive:  true,
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}

	buyer1ID := uuid.NewString()
	buyer1Token := tokenForRole(t, jwtMgr, buyer1ID, "buyer1@example.com", jwt.RoleMember)
	buyer2Token := tokenForRole(t, jwtMgr, uuid.NewString(), "buyer2@example.com", jwt.RoleMember)
	adminToken := tokenForRole(t, jwtMgr, uuid.NewString(), "seller@example.com", jwt.RoleAdmin)

	// 1. Unknown product returns 404
	notFoundResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders", map[string]any{
		"items":            []map[string]any{{"product_id": uuid.NewString(), "quantity": 1}},
		"shipping_address": "Jl. Sudirman No. 10, Jakarta",
	}, buyer1Token)
	if notFoundResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown product, got %d", notFoundResp.StatusCode)
	}

	// 2. Checkout with Virtual Account payment + Idempotency-Key
	checkoutBody := map[string]any{
		"items": []map[string]any{
			{"product_id": liveProdID, "quantity": 2}, // 170000
			{"product_id": snapProdID, "quantity": 1}, // 120000
		},
		"shipping_address": "Jl. Kemang Raya No. 25, Jakarta Selatan",
		"notes":            "Tolong bungkus rapi",
		"payment_method":   "virtual_account",
		"payment_channel":  "bca",
	}
	createResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders", checkoutBody, buyer1Token, map[string]string{
		"Idempotency-Key": "idem-checkout-1",
	})
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on checkout, got %d", createResp.StatusCode)
	}
	var orderBody model.WebResponse[model.OrderResponse]
	_ = json.NewDecoder(createResp.Body).Decode(&orderBody)
	if orderBody.Data.TotalAmount != 290000 || orderBody.Data.Status != entity.OrderStatusPendingPayment {
		t.Fatalf("unexpected order payload: %+v", orderBody.Data)
	}
	if orderBody.Data.Payment == nil || !strings.HasPrefix(orderBody.Data.Payment.VirtualAccountNo, "3901") {
		t.Fatalf("expected BCA VA payment charge, got %+v", orderBody.Data.Payment)
	}

	// Duplicate request with same Idempotency-Key returns same order ID
	idemResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders", checkoutBody, buyer1Token, map[string]string{
		"Idempotency-Key": "idem-checkout-1",
	})
	var idemBody model.WebResponse[model.OrderResponse]
	_ = json.NewDecoder(idemResp.Body).Decode(&idemBody)
	if idemBody.Data.ID != orderBody.Data.ID {
		t.Fatalf("expected idempotent order %s, got %s", orderBody.Data.ID, idemBody.Data.ID)
	}

	orderID := orderBody.Data.ID
	txID := orderBody.Data.Payment.ExternalTxID

	// 3. Another buyer cannot view this order (403 Forbidden)
	if r := doJSONRequest(t, app, http.MethodGet, "/api/v1/orders/"+orderID, nil, buyer2Token); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for other buyer viewing order, got %d", r.StatusCode)
	}

	// 4. Webhook rejects invalid HMAC signature (401)
	badSigResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/payments/webhook", map[string]any{
		"external_tx_id": txID,
		"order_id":       orderID,
		"status":         "paid",
		"amount":         290000,
		"signature":      "tampered-signature",
	}, "")
	if badSigResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid webhook signature, got %d", badSigResp.StatusCode)
	}

	// 5. Simulate failed payment first, then retry with QRIS
	failSig := sim.ComputeSignature(txID, orderID, "failed", 290000)
	failResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/payments/webhook", map[string]any{
		"external_tx_id": txID,
		"order_id":       orderID,
		"status":         "failed",
		"amount":         290000,
		"failure_reason": "insufficient balance",
		"signature":      failSig,
	}, "")
	if failResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on failed webhook, got %d", failResp.StatusCode)
	}

	// Retry payment using QRIS
	retryResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders/"+orderID+"/pay", map[string]any{
		"method": "qris",
	}, buyer1Token)
	if retryResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on retry payment with qris, got %d", retryResp.StatusCode)
	}
	var qrisPayment model.WebResponse[model.PaymentResponse]
	_ = json.NewDecoder(retryResp.Body).Decode(&qrisPayment)
	if !strings.HasPrefix(qrisPayment.Data.QRString, "000201") || qrisPayment.Data.Status != entity.PaymentStatusPending {
		t.Fatalf("expected valid pending QRIS payment, got %+v", qrisPayment.Data)
	}

	// 6. Settle QRIS payment via sandbox simulator endpoint
	simResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/payments/simulate", map[string]any{
		"order_id": orderID,
		"action":   "pay",
	}, buyer1Token)
	if simResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on payment simulate pay, got %d", simResp.StatusCode)
	}
	var settledPayment model.WebResponse[model.PaymentResponse]
	_ = json.NewDecoder(simResp.Body).Decode(&settledPayment)
	if settledPayment.Data.Status != entity.PaymentStatusPaid || settledPayment.Data.PaidAt == nil {
		t.Fatalf("expected paid status, got %+v", settledPayment.Data)
	}

	// Idempotent duplicate webhook delivery still succeeds cleanly
	paidSig := sim.ComputeSignature(qrisPayment.Data.ExternalTxID, orderID, "paid", 290000)
	dupWebhook := doJSONRequest(t, app, http.MethodPost, "/api/v1/payments/webhook", map[string]any{
		"external_tx_id": qrisPayment.Data.ExternalTxID,
		"order_id":       orderID,
		"status":         "paid",
		"amount":         290000,
		"signature":      paidSig,
	}, "")
	if dupWebhook.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on idempotent webhook replay, got %d", dupWebhook.StatusCode)
	}

	// 7. Admin moves paid order to processing, then buyer confirms completed
	procResp := doJSONRequest(t, app, http.MethodPatch, "/api/v1/admin/orders/"+orderID+"/status", map[string]any{
		"status": "processing",
	}, adminToken)
	if procResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 moving order to processing, got %d", procResp.StatusCode)
	}

	compResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders/"+orderID+"/complete", nil, buyer1Token)
	if compResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 completing order, got %d", compResp.StatusCode)
	}
	var completedOrder model.WebResponse[model.OrderResponse]
	_ = json.NewDecoder(compResp.Body).Decode(&completedOrder)
	if completedOrder.Data.Status != entity.OrderStatusCompleted || completedOrder.Data.CompletedAt == nil {
		t.Fatalf("expected completed order, got %+v", completedOrder.Data)
	}

	// 8. Purchase check confirms buyer1 bought liveProdID
	checkResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/orders/purchase-check?user_id="+buyer1ID+"&product_id="+liveProdID, nil, buyer1Token)
	if checkResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on purchase-check, got %d", checkResp.StatusCode)
	}
	var checkBody model.WebResponse[model.PurchaseCheckResponse]
	_ = json.NewDecoder(checkResp.Body).Decode(&checkBody)
	if !checkBody.Data.Purchased || checkBody.Data.OrderID != orderID {
		t.Fatalf("expected purchased=true for order %s, got %+v", orderID, checkBody.Data)
	}
}

func TestOrderCancelAndPaymentExpiry(t *testing.T) {
	prodID := uuid.NewString()
	app, db, jwtMgr, sim := setupOrderTestApp(t, nil)

	snapRepo := repository.NewProductSnapshotRepository(logger.New("test", "error", "test"))
	if err := snapRepo.Upsert(db, &entity.ProductSnapshot{
		ID:        prodID,
		SellerID:  uuid.NewString(),
		Name:      "Mouse Wireless",
		Price:     250000,
		IsActive:  true,
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}

	buyerToken := tokenForRole(t, jwtMgr, uuid.NewString(), "buyer@example.com", jwt.RoleMember)

	// 1. Create order without payment, then initiate e-wallet payment, then cancel order
	createResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders", map[string]any{
		"items":            []map[string]any{{"product_id": prodID, "quantity": 1}},
		"shipping_address": "Jl. Asia Afrika No. 8, Bandung",
		"payment_method":   "ewallet",
		"payment_channel":  "gopay",
	}, buyerToken)
	var ord model.WebResponse[model.OrderResponse]
	_ = json.NewDecoder(createResp.Body).Decode(&ord)
	if ord.Data.Payment == nil || ord.Data.Payment.PaymentURL == "" {
		t.Fatalf("expected ewallet payment URL, got %+v", ord.Data.Payment)
	}

	cancelResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders/"+ord.Data.ID+"/cancel", nil, buyerToken)
	if cancelResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on cancel, got %d", cancelResp.StatusCode)
	}
	var cancelled model.WebResponse[model.OrderResponse]
	_ = json.NewDecoder(cancelResp.Body).Decode(&cancelled)
	if cancelled.Data.Status != entity.OrderStatusCancelled || cancelled.Data.Payment.Status != entity.PaymentStatusCancelled {
		t.Fatalf("expected cancelled order & payment, got %+v", cancelled.Data)
	}

	// 2. Create another order and force payment expiry in DB -> paying via webhook returns 410 Gone
	createResp2 := doJSONRequest(t, app, http.MethodPost, "/api/v1/orders", map[string]any{
		"items":            []map[string]any{{"product_id": prodID, "quantity": 1}},
		"shipping_address": "Jl. Asia Afrika No. 8, Bandung",
		"payment_method":   "virtual_account",
		"payment_channel":  "bni",
	}, buyerToken)
	var ord2 model.WebResponse[model.OrderResponse]
	_ = json.NewDecoder(createResp2.Body).Decode(&ord2)

	db.Model(&entity.Payment{}).Where("id = ?", ord2.Data.Payment.ID).Update("expires_at", time.Now().UTC().Add(-1*time.Minute))

	paidSig := sim.ComputeSignature(ord2.Data.Payment.ExternalTxID, ord2.Data.ID, "paid", 250000)
	expiredWebhook := doJSONRequest(t, app, http.MethodPost, "/api/v1/payments/webhook", map[string]any{
		"external_tx_id": ord2.Data.Payment.ExternalTxID,
		"order_id":       ord2.Data.ID,
		"status":         "paid",
		"amount":         250000,
		"signature":      paidSig,
	}, "")
	if expiredWebhook.StatusCode != http.StatusGone {
		t.Fatalf("expected 410 Gone for expired payment webhook, got %d", expiredWebhook.StatusCode)
	}
}
