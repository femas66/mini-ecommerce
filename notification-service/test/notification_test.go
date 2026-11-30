package test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	authv1 "github.com/femas66/mini-ecommerce/pkg/proto/auth/v1"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/notification-service/internal/config"
	"github.com/femas66/notification-service/internal/entity"
	"github.com/femas66/notification-service/internal/gateway/auth"
	"github.com/femas66/notification-service/internal/model"
	"github.com/femas66/notification-service/internal/usecase"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type stubAuthClient struct {
	users map[string]*authv1.GetUserByIDResponse
}

func (s *stubAuthClient) ValidateToken(context.Context, *authv1.ValidateTokenRequest, ...grpc.CallOption) (*authv1.ValidateTokenResponse, error) {
	return &authv1.ValidateTokenResponse{Valid: false}, nil
}

func (s *stubAuthClient) GetUserByID(_ context.Context, in *authv1.GetUserByIDRequest, _ ...grpc.CallOption) (*authv1.GetUserByIDResponse, error) {
	if u, ok := s.users[in.GetUserId()]; ok {
		return u, nil
	}
	return &authv1.GetUserByIDResponse{}, nil
}

func setupNotificationTestApp(t *testing.T) (*fiber.App, *jwt.Manager, *usecase.NotificationUseCase, *stubAuthClient) {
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

	if err := db.AutoMigrate(&entity.Notification{}, &entity.UserContact{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	_ = db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_source_event_channel ON notifications (source_event_id, channel) WHERE source_event_id <> '' AND deleted_at IS NULL`).Error

	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	log := logger.New("notification-service-test", "error", "test")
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

	authStub := &stubAuthClient{users: make(map[string]*authv1.GetUserByIDResponse)}
	authGW := &auth.AuthGateway{
		Client:  authStub,
		Timeout: 2 * time.Second,
		Log:     log,
	}

	app := config.NewFiberApp(config.HTTPConfig{}, log)
	bootCfg := &config.BootstrapConfig{
		DB:          db,
		Redis:       redisClient,
		App:         app,
		Log:         log,
		Validate:    validator.New(),
		JWTManager:  jwtMgr,
		AuthGateway: authGW,
		RedisConfig: config.RedisConfig{CacheTTL: 5 * time.Minute},
	}

	config.Bootstrap(bootCfg)
	uc := config.BuildUseCase(bootCfg)

	return app, jwtMgr, uc, authStub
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
	app, _, _, _ := setupNotificationTestApp(t)
	if r := doJSONRequest(t, app, http.MethodGet, "/healthz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", r.StatusCode)
	}
	if r := doJSONRequest(t, app, http.MethodGet, "/readyz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", r.StatusCode)
	}
}

func TestNotificationInboxAdminDispatchAndRBAC(t *testing.T) {
	app, jwtMgr, uc, authStub := setupNotificationTestApp(t)

	buyer1ID := uuid.NewString()
	buyer1Token := tokenForRole(t, jwtMgr, buyer1ID, "buyer1@example.com", jwt.RoleMember)
	buyer2ID := uuid.NewString()
	buyer2Token := tokenForRole(t, jwtMgr, buyer2ID, "buyer2@example.com", jwt.RoleMember)
	adminToken := tokenForRole(t, jwtMgr, uuid.NewString(), "admin@example.com", jwt.RoleAdmin)

	// Register buyer1 contact via auth-service gRPC stub
	authStub.users[buyer1ID] = &authv1.GetUserByIDResponse{
		Id:       buyer1ID,
		Email:    "buyer1@example.com",
		Name:     "Buyer One",
		Role:     jwt.RoleMember,
		IsActive: true,
	}

	// 1. Member cannot access admin notification endpoints
	if r := doJSONRequest(t, app, http.MethodPost, "/api/v1/admin/notifications", map[string]any{
		"user_id": buyer1ID,
		"channel": "in_app",
		"title":   "Promo",
		"message": "Diskon 50%",
	}, buyer1Token); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member sending admin notification, got %d", r.StatusCode)
	}

	// 2. Admin sends in_app and email notifications to buyer1 (email resolved via AuthGateway gRPC)
	sendInApp := doJSONRequest(t, app, http.MethodPost, "/api/v1/admin/notifications", map[string]any{
		"user_id": buyer1ID,
		"channel": "in_app",
		"title":   "Flash Sale",
		"message": "Promo akhir tahun dimulai sekarang!",
	}, adminToken)
	if sendInApp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on send in_app notification, got %d", sendInApp.StatusCode)
	}
	var sentInAppBody model.WebResponse[model.NotificationResponse]
	_ = json.NewDecoder(sendInApp.Body).Decode(&sentInAppBody)

	sendEmail := doJSONRequest(t, app, http.MethodPost, "/api/v1/admin/notifications", map[string]any{
		"user_id": buyer1ID,
		"channel": "email",
		"title":   "Voucher Spesial",
		"message": "Gunakan kode MINI50 untuk potongan harga.",
	}, adminToken)
	if sendEmail.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on send email notification, got %d", sendEmail.StatusCode)
	}
	var sentEmailBody model.WebResponse[model.NotificationResponse]
	_ = json.NewDecoder(sendEmail.Body).Decode(&sentEmailBody)
	if sentEmailBody.Data.RecipientEmail != "buyer1@example.com" || sentEmailBody.Data.Status != entity.StatusSent {
		t.Fatalf("expected resolved email buyer1@example.com and status sent, got %+v", sentEmailBody.Data)
	}

	// Simulate an order.completed Kafka event reaching UseCase
	if err := uc.ProcessOrderEvent(context.Background(), &model.OrderEvent{
		EventID:     "evt-ord-comp-1",
		EventType:   model.EventTypeOrderCompleted,
		OrderID:     uuid.NewString(),
		OrderNumber: "ORD-20261201-XYZ999",
		UserID:      buyer1ID,
		Status:      "completed",
		TotalAmount: 150000,
		OccurredAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("process order completed event: %v", err)
	}

	// 3. Buyer1 checks unread count (should be 2 in_app: Flash Sale + Order Completed)
	unreadResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/notifications/unread-count", nil, buyer1Token)
	if unreadResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on unread-count, got %d", unreadResp.StatusCode)
	}
	var unreadBody model.WebResponse[model.UnreadCountResponse]
	_ = json.NewDecoder(unreadResp.Body).Decode(&unreadBody)
	if unreadBody.Data.UnreadCount != 2 {
		t.Fatalf("expected unread_count=2, got %d", unreadBody.Data.UnreadCount)
	}

	// 4. Buyer2 cannot mark buyer1's notification as read (403 Forbidden)
	if r := doJSONRequest(t, app, http.MethodPatch, "/api/v1/notifications/"+sentInAppBody.Data.ID+"/read", nil, buyer2Token); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for buyer2 marking buyer1 notification read, got %d", r.StatusCode)
	}

	// 5. Buyer1 marks one notification read -> unread count drops to 1
	markResp := doJSONRequest(t, app, http.MethodPatch, "/api/v1/notifications/"+sentInAppBody.Data.ID+"/read", nil, buyer1Token)
	if markResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 marking read, got %d", markResp.StatusCode)
	}

	unreadResp2 := doJSONRequest(t, app, http.MethodGet, "/api/v1/notifications/unread-count", nil, buyer1Token)
	var unreadBody2 model.WebResponse[model.UnreadCountResponse]
	_ = json.NewDecoder(unreadResp2.Body).Decode(&unreadBody2)
	if unreadBody2.Data.UnreadCount != 1 {
		t.Fatalf("expected unread_count=1 after mark read, got %d", unreadBody2.Data.UnreadCount)
	}

	// 6. Buyer1 marks all read -> unread count drops to 0
	markAllResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/notifications/read-all", nil, buyer1Token)
	if markAllResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 marking all read, got %d", markAllResp.StatusCode)
	}
	unreadResp3 := doJSONRequest(t, app, http.MethodGet, "/api/v1/notifications/unread-count", nil, buyer1Token)
	var unreadBody3 model.WebResponse[model.UnreadCountResponse]
	_ = json.NewDecoder(unreadResp3.Body).Decode(&unreadBody3)
	if unreadBody3.Data.UnreadCount != 0 {
		t.Fatalf("expected unread_count=0 after read-all, got %d", unreadBody3.Data.UnreadCount)
	}

	// 7. Admin lists all notifications
	adminListResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/notifications?page=1&size=10", nil, adminToken)
	if adminListResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on admin list notifications, got %d", adminListResp.StatusCode)
	}
	var adminListBody model.WebResponse[[]model.NotificationResponse]
	_ = json.NewDecoder(adminListResp.Body).Decode(&adminListBody)
	if adminListBody.Paging == nil || adminListBody.Paging.TotalItem != 4 {
		t.Fatalf("expected 4 total notifications, got paging=%+v", adminListBody.Paging)
	}

	// 8. Buyer1 deletes a notification
	delResp := doJSONRequest(t, app, http.MethodDelete, "/api/v1/notifications/"+sentInAppBody.Data.ID, nil, buyer1Token)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting notification, got %d", delResp.StatusCode)
	}
}
