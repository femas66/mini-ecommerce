package test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	orderv1 "github.com/femas66/mini-ecommerce/pkg/proto/order/v1"
	"github.com/femas66/mini-ecommerce/pkg/upload"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/product-service/internal/config"
	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/gateway/order"
	"github.com/femas66/product-service/internal/gateway/storage"
	"github.com/femas66/product-service/internal/model"
	"github.com/femas66/product-service/internal/repository"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type stubOrderClient struct {
	purchases map[string]bool
}

func (s *stubOrderClient) HasUserPurchasedProduct(_ context.Context, in *orderv1.HasUserPurchasedProductRequest, _ ...grpc.CallOption) (*orderv1.HasUserPurchasedProductResponse, error) {
	key := in.GetUserId() + ":" + in.GetProductId()
	if s.purchases[key] {
		return &orderv1.HasUserPurchasedProductResponse{
			Purchased:   true,
			OrderId:     "grpc-order-99",
			PurchasedAt: timestamppb.Now(),
		}, nil
	}
	return &orderv1.HasUserPurchasedProductResponse{Purchased: false}, nil
}

func setupProductTestApp(t *testing.T) (*fiber.App, *gorm.DB, *jwt.Manager, *storage.ImageStorage, *stubOrderClient) {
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

	if err := db.AutoMigrate(&entity.Product{}, &entity.Review{}, &entity.PurchaseRecord{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	_ = db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_reviews_product_user_active ON reviews (product_id, user_id) WHERE deleted_at IS NULL`).Error
	_ = db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_records_unique ON purchase_records (user_id, product_id, order_id)`).Error

	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	log := logger.New("product-service-test", "error", "test")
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

	uploadDir := t.TempDir()
	imgStorage, err := storage.NewImageStorage(uploadDir, "/uploads/products")
	if err != nil {
		t.Fatalf("new image storage: %v", err)
	}

	orderStub := &stubOrderClient{purchases: make(map[string]bool)}
	orderGW := &order.OrderGateway{
		Client:  orderStub,
		Timeout: 2 * time.Second,
		Log:     log,
	}

	uploadCfg := config.UploadConfig{
		Dir:          uploadDir,
		PublicPrefix: "/uploads/products",
		MaxSizeBytes: upload.DefaultMaxImageSize,
	}
	app := config.NewFiberApp(config.HTTPConfig{}, uploadCfg, log)

	config.Bootstrap(&config.BootstrapConfig{
		DB:           db,
		Redis:        redisClient,
		App:          app,
		Log:          log,
		Validate:     validate,
		JWTManager:   jwtMgr,
		ImageStorage: imgStorage,
		OrderGateway: orderGW,
		UploadConfig: uploadCfg,
		RedisConfig:  config.RedisConfig{CacheTTL: 5 * time.Minute},
	})

	return app, db, jwtMgr, imgStorage, orderStub
}

func makePNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 10, G: 200, B: 50, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeJPEGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 200, G: 50, B: 10, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func makeWebPBytes() []byte {
	raw, _ := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	return raw
}

func doMultipartRequest(
	t *testing.T,
	app *fiber.App,
	method, path string,
	fields map[string]string,
	fileField, filename string,
	fileBytes []byte,
	bearer string,
) *http.Response {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	for k, v := range fields {
		if err := writer.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if fileField != "" && filename != "" {
		part, err := writer.CreateFormFile(fileField, filename)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := io.Copy(part, bytes.NewReader(fileBytes)); err != nil {
			t.Fatalf("copy file bytes: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	return resp
}

func doJSONRequest(t *testing.T, app *fiber.App, method, path string, body any, bearer string) *http.Response {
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
	app, _, _, _, _ := setupProductTestApp(t)
	if r := doJSONRequest(t, app, http.MethodGet, "/healthz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", r.StatusCode)
	}
	if r := doJSONRequest(t, app, http.MethodGet, "/readyz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", r.StatusCode)
	}
}

func TestProductCRUDAndSecureImageUpload(t *testing.T) {
	app, _, jwtMgr, imgStorage, _ := setupProductTestApp(t)

	adminToken := tokenForRole(t, jwtMgr, uuid.NewString(), "seller@example.com", jwt.RoleAdmin)
	memberToken := tokenForRole(t, jwtMgr, uuid.NewString(), "buyer@example.com", jwt.RoleMember)

	// 1. RBAC: unauthenticated and member cannot create product
	unauthResp := doMultipartRequest(t, app, http.MethodPost, "/api/v1/products", map[string]string{
		"name": "Sepatu", "description": "Sepatu lari", "price": "150000",
	}, "image", "shoe.png", makePNGBytes(t), "")
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated create, got %d", unauthResp.StatusCode)
	}

	forbiddenResp := doMultipartRequest(t, app, http.MethodPost, "/api/v1/products", map[string]string{
		"name": "Sepatu", "description": "Sepatu lari", "price": "150000",
	}, "image", "shoe.png", makePNGBytes(t), memberToken)
	if forbiddenResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member create, got %d", forbiddenResp.StatusCode)
	}

	// 2. Reject malicious file upload disguised as .png
	evilResp := doMultipartRequest(t, app, http.MethodPost, "/api/v1/products", map[string]string{
		"name": "Sepatu", "description": "Sepatu lari", "price": "150000",
	}, "image", "../../evil.png", []byte("<?php system($_GET['x']); ?>"), adminToken)
	if evilResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for disguised php upload, got %d", evilResp.StatusCode)
	}

	// 3. Reject SVG upload
	svgResp := doMultipartRequest(t, app, http.MethodPost, "/api/v1/products", map[string]string{
		"name": "Sepatu", "description": "Sepatu lari", "price": "150000",
	}, "image", "xss.svg", []byte(`<svg onload="alert(1)"></svg>`), adminToken)
	if svgResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for svg upload, got %d", svgResp.StatusCode)
	}

	// 4. Create product with PNG, JPEG, and WebP
	createPNG := doMultipartRequest(t, app, http.MethodPost, "/api/v1/products", map[string]string{
		"name":        "Kopi Arabika Gayo",
		"description": "Kopi bubuk single origin Aceh Gayo 250g",
		"price":       "85000",
	}, "image", "kopi.png", makePNGBytes(t), adminToken)
	if createPNG.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on create png product, got %d", createPNG.StatusCode)
	}
	var createdPNG model.WebResponse[model.ProductResponse]
	_ = json.NewDecoder(createPNG.Body).Decode(&createdPNG)
	if !strings.HasPrefix(createdPNG.Data.ImageURL, "/uploads/products/") || !strings.HasSuffix(createdPNG.Data.ImageURL, ".png") {
		t.Fatalf("unexpected image url: %s", createdPNG.Data.ImageURL)
	}

	// Static file serving includes X-Content-Type-Options: nosniff
	imgResp := doJSONRequest(t, app, http.MethodGet, createdPNG.Data.ImageURL, nil, "")
	if imgResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 serving uploaded image, got %d", imgResp.StatusCode)
	}
	if imgResp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff header, got %q", imgResp.Header.Get("X-Content-Type-Options"))
	}

	// WebP & JPEG uploads succeed
	createWebP := doMultipartRequest(t, app, http.MethodPost, "/api/v1/products", map[string]string{
		"name":        "Teh Hijau Matcha",
		"description": "Matcha bubuk premium Jepang 100g",
		"price":       "120000",
	}, "image", "matcha.webp", makeWebPBytes(), adminToken)
	if createWebP.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on create webp product, got %d", createWebP.StatusCode)
	}

	// 5. Public list + search + price filter
	listResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/products?search=kopi&min_price=50000&max_price=100000", nil, "")
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on list products, got %d", listResp.StatusCode)
	}
	var listBody model.WebResponse[[]model.ProductResponse]
	_ = json.NewDecoder(listResp.Body).Decode(&listBody)
	if listBody.Paging == nil || listBody.Paging.TotalItem != 1 {
		t.Fatalf("expected 1 filtered product, got paging=%+v", listBody.Paging)
	}

	// 6. Get product by ID
	getResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/products/"+createdPNG.Data.ID, nil, "")
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on get product, got %d", getResp.StatusCode)
	}

	// 7. Update product image via multipart (replaces old file on disk)
	oldFilename := filepath.Base(createdPNG.Data.ImageURL)
	updResp := doMultipartRequest(t, app, http.MethodPut, "/api/v1/products/"+createdPNG.Data.ID, map[string]string{
		"name":  "Kopi Arabika Gayo Reserve",
		"price": "95000",
	}, "image", "kopi-baru.jpeg", makeJPEGBytes(t), adminToken)
	if updResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on update product, got %d", updResp.StatusCode)
	}
	var updated model.WebResponse[model.ProductResponse]
	_ = json.NewDecoder(updResp.Body).Decode(&updated)
	if updated.Data.Name != "Kopi Arabika Gayo Reserve" || updated.Data.Price != 95000 || !strings.HasSuffix(updated.Data.ImageURL, ".jpg") {
		t.Fatalf("unexpected updated product: %+v", updated.Data)
	}
	if _, err := os.Stat(filepath.Join(imgStorage.Dir(), oldFilename)); !os.IsNotExist(err) {
		t.Fatalf("expected old image %s to be deleted after replacement", oldFilename)
	}

	// 8. Delete product removes record & image file
	newFilename := filepath.Base(updated.Data.ImageURL)
	delResp := doJSONRequest(t, app, http.MethodDelete, "/api/v1/products/"+createdPNG.Data.ID, nil, adminToken)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on delete product, got %d", delResp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(imgStorage.Dir(), newFilename)); !os.IsNotExist(err) {
		t.Fatalf("expected image %s to be removed on product delete", newFilename)
	}
	if getAfterDel := doJSONRequest(t, app, http.MethodGet, "/api/v1/products/"+createdPNG.Data.ID, nil, ""); getAfterDel.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", getAfterDel.StatusCode)
	}
}

func TestReviewsRequireVerifiedPurchaseAndUpdateProductStats(t *testing.T) {
	app, db, jwtMgr, _, orderStub := setupProductTestApp(t)

	adminToken := tokenForRole(t, jwtMgr, uuid.NewString(), "seller@example.com", jwt.RoleAdmin)
	buyer1ID := uuid.NewString()
	buyer1Token := tokenForRole(t, jwtMgr, buyer1ID, "buyer1@example.com", jwt.RoleMember)
	buyer2ID := uuid.NewString()
	buyer2Token := tokenForRole(t, jwtMgr, buyer2ID, "buyer2@example.com", jwt.RoleMember)
	unverifiedBuyerToken := tokenForRole(t, jwtMgr, uuid.NewString(), "windowshopper@example.com", jwt.RoleMember)

	// Create product
	createResp := doMultipartRequest(t, app, http.MethodPost, "/api/v1/products", map[string]string{
		"name":        "Keyboard Mechanical",
		"description": "Keyboard 75% hot-swappable",
		"price":       "650000",
	}, "image", "kb.png", makePNGBytes(t), adminToken)
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", createResp.StatusCode)
	}
	var prodBody model.WebResponse[model.ProductResponse]
	_ = json.NewDecoder(createResp.Body).Decode(&prodBody)
	productID := prodBody.Data.ID

	// 1. Unverified buyer cannot review (403 Forbidden)
	unverifiedResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/products/"+productID+"/reviews", map[string]any{
		"rating":      5,
		"description": "Belum beli tapi mau review",
	}, unverifiedBuyerToken)
	if unverifiedResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for buyer without purchase, got %d", unverifiedResp.StatusCode)
	}

	// 2. Buyer 1 has verified purchase synced from Kafka (purchase_records table)
	purchaseRepo := repository.NewPurchaseRecordRepository(logger.New("test", "error", "test"))
	if err := purchaseRepo.Upsert(db, &entity.PurchaseRecord{
		ID:          uuid.New(),
		UserID:      uuid.MustParse(buyer1ID),
		ProductID:   uuid.MustParse(productID),
		OrderID:     "order-kafka-1",
		PurchasedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed purchase record: %v", err)
	}

	// Invalid rating rejected
	badRating := doJSONRequest(t, app, http.MethodPost, "/api/v1/products/"+productID+"/reviews", map[string]any{
		"rating":      6,
		"description": "Rating terlalu tinggi",
	}, buyer1Token)
	if badRating.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid rating, got %d", badRating.StatusCode)
	}

	rev1Resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/products/"+productID+"/reviews", map[string]any{
		"rating":      5,
		"description": "Switch sangat empuk dan build quality mantap!",
	}, buyer1Token)
	if rev1Resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on verified review, got %d", rev1Resp.StatusCode)
	}
	var rev1Body model.WebResponse[model.ReviewResponse]
	_ = json.NewDecoder(rev1Resp.Body).Decode(&rev1Body)
	if rev1Body.Data.Rating != 5 || rev1Body.Data.ReviewedAt.IsZero() {
		t.Fatalf("unexpected review payload: %+v", rev1Body.Data)
	}

	// Duplicate review by same user rejected
	dupRev := doJSONRequest(t, app, http.MethodPost, "/api/v1/products/"+productID+"/reviews", map[string]any{
		"rating":      4,
		"description": "Review kedua",
	}, buyer1Token)
	if dupRev.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate review, got %d", dupRev.StatusCode)
	}

	// 3. Buyer 2 verified via order-service gRPC fallback
	orderStub.purchases[buyer2ID+":"+productID] = true
	rev2Resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/products/"+productID+"/reviews", map[string]any{
		"rating":      3,
		"description": "Cukup bagus, pengiriman agak lama",
	}, buyer2Token)
	if rev2Resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on gRPC-verified review, got %d", rev2Resp.StatusCode)
	}

	// Verify product stats recalculated (avg (5+3)/2 = 4.0, count = 2)
	prodDetailResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/products/"+productID, nil, "")
	var prodDetail model.WebResponse[model.ProductResponse]
	_ = json.NewDecoder(prodDetailResp.Body).Decode(&prodDetail)
	if prodDetail.Data.ReviewCount != 2 || prodDetail.Data.AverageRating != 4.0 {
		t.Fatalf("expected review_count=2 and average_rating=4.0, got count=%d avg=%v", prodDetail.Data.ReviewCount, prodDetail.Data.AverageRating)
	}

	// 4. List reviews
	listRevResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/products/"+productID+"/reviews?page=1&size=10", nil, "")
	if listRevResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on list reviews, got %d", listRevResp.StatusCode)
	}
	var listRevBody model.WebResponse[[]model.ReviewResponse]
	_ = json.NewDecoder(listRevResp.Body).Decode(&listRevBody)
	if len(listRevBody.Data) != 2 {
		t.Fatalf("expected 2 reviews, got %d", len(listRevBody.Data))
	}

	// 5. Non-owner cannot update review; owner can update
	otherUpdate := doJSONRequest(t, app, http.MethodPut, "/api/v1/products/"+productID+"/reviews/"+rev1Body.Data.ID, map[string]any{
		"rating": 1,
	}, buyer2Token)
	if otherUpdate.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when non-owner updates review, got %d", otherUpdate.StatusCode)
	}

	ownerUpdate := doJSONRequest(t, app, http.MethodPut, "/api/v1/products/"+productID+"/reviews/"+rev1Body.Data.ID, map[string]any{
		"rating":      4,
		"description": "Updated: masih sangat bagus setelah dipakai seminggu",
	}, buyer1Token)
	if ownerUpdate.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on owner update review, got %d", ownerUpdate.StatusCode)
	}

	// Delete review 1 and confirm product stats recalculate to 3.0 / 1 review
	delRev := doJSONRequest(t, app, http.MethodDelete, "/api/v1/products/"+productID+"/reviews/"+rev1Body.Data.ID, nil, buyer1Token)
	if delRev.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on delete review, got %d", delRev.StatusCode)
	}

	prodAfterDelResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/products/"+productID, nil, "")
	var prodAfterDel model.WebResponse[model.ProductResponse]
	_ = json.NewDecoder(prodAfterDelResp.Body).Decode(&prodAfterDel)
	if prodAfterDel.Data.ReviewCount != 1 || prodAfterDel.Data.AverageRating != 3.0 {
		t.Fatalf("expected review_count=1 and average_rating=3.0 after delete, got count=%d avg=%v", prodAfterDel.Data.ReviewCount, prodAfterDel.Data.AverageRating)
	}
}
