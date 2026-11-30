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
	"github.com/femas66/auth-service/internal/config"
	"github.com/femas66/auth-service/internal/entity"
	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/auth-service/internal/repository"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/mini-ecommerce/pkg/response"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupTestApp(t *testing.T) (*fiber.App, *gorm.DB, *repository.UserRepository) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&entity.User{}); err != nil {
		t.Fatalf("auto migrate users: %v", err)
	}

	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	log := logger.New("auth-service-test", "error", "test")
	validate := validator.New()
	jwtMgr, err := jwt.NewManager(jwt.Config{
		AccessSecret:  "test-access-secret-key",
		RefreshSecret: "test-refresh-secret-key",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		Issuer:        "test",
	})
	if err != nil {
		t.Fatalf("new jwt manager: %v", err)
	}

	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			return response.HandleError(c, err)
		},
	})

	config.Bootstrap(&config.BootstrapConfig{
		DB:         db,
		Redis:      redisClient,
		App:        app,
		Log:        log,
		Validate:   validate,
		JWTManager: jwtMgr,
	})

	return app, db, repository.NewUserRepository(log)
}

func doJSONRequest(t *testing.T, app *fiber.App, method, path string, body any, bearer string) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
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

func seedAdminUser(t *testing.T, db *gorm.DB, repo *repository.UserRepository, email, password string) *entity.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	u := &entity.User{
		ID:           uuid.New(),
		Email:        email,
		Name:         "Admin User",
		PasswordHash: string(hash),
		Role:         jwt.RoleAdmin,
		IsActive:     true,
	}
	if err := repo.Create(db.WithContext(context.Background()), u); err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	return u
}

func TestHealthProbes(t *testing.T) {
	app, _, _ := setupTestApp(t)

	if r := doJSONRequest(t, app, http.MethodGet, "/healthz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", r.StatusCode)
	}
	if r := doJSONRequest(t, app, http.MethodGet, "/readyz", nil, ""); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", r.StatusCode)
	}
}

func TestAuthLifecycleRegisterLoginRefreshLogoutMe(t *testing.T) {
	app, _, _ := setupTestApp(t)

	// 1. Register member
	resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "Buyer@Example.com",
		"name":     "Buyer One",
		"password": "password123",
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d", resp.StatusCode)
	}

	var regBody model.WebResponse[model.AuthResponse]
	if err := json.NewDecoder(resp.Body).Decode(&regBody); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	if regBody.Data.User.Role != jwt.RoleMember || regBody.Data.User.Email != "buyer@example.com" {
		t.Fatalf("unexpected register payload: %+v", regBody)
	}

	// 2. Duplicate register returns 409
	dupResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "buyer@example.com",
		"name":     "Duplicate",
		"password": "password123",
	}, "")
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate email, got %d", dupResp.StatusCode)
	}

	// 3. Invalid login password returns 401
	badLoginResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "buyer@example.com",
		"password": "wrongpassword",
	}, "")
	if badLoginResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad login, got %d", badLoginResp.StatusCode)
	}

	// 4. Valid login returns 200 and token pair
	loginResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "buyer@example.com",
		"password": "password123",
	}, "")
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d", loginResp.StatusCode)
	}
	var loginBody model.WebResponse[model.AuthResponse]
	if err := json.NewDecoder(loginResp.Body).Decode(&loginBody); err != nil {
		t.Fatalf("decode login: %v", err)
	}

	// 5. Access /me with access token
	meResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/auth/me", nil, loginBody.Data.AccessToken)
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /me, got %d", meResp.StatusCode)
	}

	// 6. Refresh token rotates token pair
	refreshResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginBody.Data.RefreshToken,
	}, "")
	if refreshResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on refresh, got %d", refreshResp.StatusCode)
	}
	var refreshBody model.WebResponse[model.AuthResponse]
	if err := json.NewDecoder(refreshResp.Body).Decode(&refreshBody); err != nil {
		t.Fatalf("decode refresh: %v", err)
	}
	if refreshBody.Data.RefreshToken == loginBody.Data.RefreshToken {
		t.Fatal("expected refresh token rotation to issue a new refresh token")
	}

	// 7. Reusing old refresh token fails with 401
	replayResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginBody.Data.RefreshToken,
	}, "")
	if replayResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when reusing rotated refresh token, got %d", replayResp.StatusCode)
	}

	// 8. Logout revokes current refresh token
	logoutResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/logout", map[string]string{
		"refresh_token": refreshBody.Data.RefreshToken,
	}, refreshBody.Data.AccessToken)
	if logoutResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", logoutResp.StatusCode)
	}

	afterLogoutRefresh := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": refreshBody.Data.RefreshToken,
	}, "")
	if afterLogoutRefresh.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", afterLogoutRefresh.StatusCode)
	}
}

func TestAdminUserManagementCRUDAndRBAC(t *testing.T) {
	app, db, repo := setupTestApp(t)
	admin := seedAdminUser(t, db, repo, "admin@example.com", "adminpass123")

	// Register a normal member to test RBAC rejection
	memberReg := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "member@example.com",
		"name":     "Member",
		"password": "password123",
	}, "")
	var memberAuth model.WebResponse[model.AuthResponse]
	_ = json.NewDecoder(memberReg.Body).Decode(&memberAuth)

	// Member cannot access admin endpoints
	if r := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/users", nil, memberAuth.Data.AccessToken); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member accessing admin users, got %d", r.StatusCode)
	}
	// Unauthenticated request returns 401
	if r := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/users", nil, ""); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated admin request, got %d", r.StatusCode)
	}

	// Admin logs in
	adminLogin := doJSONRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    admin.Email,
		"password": "adminpass123",
	}, "")
	if adminLogin.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for admin login, got %d", adminLogin.StatusCode)
	}
	var adminAuth model.WebResponse[model.AuthResponse]
	_ = json.NewDecoder(adminLogin.Body).Decode(&adminAuth)
	adminToken := adminAuth.Data.AccessToken

	// Admin creates a seller (admin) and rejects invalid role
	if badRole := doJSONRequest(t, app, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"email":    "badrole@example.com",
		"name":     "Bad Role",
		"password": "password123",
		"role":     "superadmin",
	}, adminToken); badRole.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid role, got %d", badRole.StatusCode)
	}

	createResp := doJSONRequest(t, app, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"email":    "seller2@example.com",
		"name":     "Seller Two",
		"password": "password123",
		"role":     jwt.RoleAdmin,
	}, adminToken)
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on admin create user, got %d", createResp.StatusCode)
	}
	var createdBody model.WebResponse[model.UserResponse]
	_ = json.NewDecoder(createResp.Body).Decode(&createdBody)
	createdID := createdBody.Data.ID

	// List users with role filter
	listResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/users?page=1&size=10&role=admin", nil, adminToken)
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on list users, got %d", listResp.StatusCode)
	}
	var listBody model.WebResponse[[]model.UserResponse]
	_ = json.NewDecoder(listResp.Body).Decode(&listBody)
	if listBody.Paging == nil || listBody.Paging.TotalItem != 2 {
		t.Fatalf("expected 2 admin users in list, got paging=%+v", listBody.Paging)
	}

	// Get user by ID
	getResp := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/users/"+createdID, nil, adminToken)
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on get user by id, got %d", getResp.StatusCode)
	}

	// Update user (change role to member & deactivate)
	inactive := false
	newRole := jwt.RoleMember
	updateResp := doJSONRequest(t, app, http.MethodPut, "/api/v1/admin/users/"+createdID, map[string]any{
		"name":      "Seller Two Updated",
		"role":      newRole,
		"is_active": inactive,
	}, adminToken)
	if updateResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on update user, got %d", updateResp.StatusCode)
	}
	var updatedBody model.WebResponse[model.UserResponse]
	_ = json.NewDecoder(updateResp.Body).Decode(&updatedBody)
	if updatedBody.Data.Role != jwt.RoleMember || updatedBody.Data.IsActive {
		t.Fatalf("expected updated role=member and is_active=false, got %+v", updatedBody.Data)
	}

	// Admin cannot delete themselves
	selfDel := doJSONRequest(t, app, http.MethodDelete, "/api/v1/admin/users/"+admin.ID.String(), nil, adminToken)
	if selfDel.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on self delete, got %d", selfDel.StatusCode)
	}

	// Admin deletes target user
	delResp := doJSONRequest(t, app, http.MethodDelete, "/api/v1/admin/users/"+createdID, nil, adminToken)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on delete user, got %d", delResp.StatusCode)
	}
	if getDeleted := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/users/"+createdID, nil, adminToken); getDeleted.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted user, got %d", getDeleted.StatusCode)
	}
}
