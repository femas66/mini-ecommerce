package jwt_test

import (
	"testing"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/jwt"
)

func TestNewManagerValidation(t *testing.T) {
	if _, err := jwt.NewManager(jwt.Config{RefreshSecret: "refresh"}); err == nil {
		t.Fatal("expected error when access secret is empty")
	}
	if _, err := jwt.NewManager(jwt.Config{AccessSecret: "access"}); err == nil {
		t.Fatal("expected error when refresh secret is empty")
	}
}

func TestGenerateAndVerifyTokens(t *testing.T) {
	mgr, err := jwt.NewManager(jwt.Config{
		AccessSecret:  "test-access-secret",
		RefreshSecret: "test-refresh-secret",
		AccessTTL:     5 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		Issuer:        "test-issuer",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pair, err := mgr.GenerateTokenPair("user-123", "user@example.com", jwt.RoleMember)
	if err != nil {
		t.Fatalf("generate token pair failed: %v", err)
	}

	accessClaims, err := mgr.VerifyAccessToken(pair.AccessToken)
	if err != nil {
		t.Fatalf("verify access token failed: %v", err)
	}
	if accessClaims.UserID != "user-123" || accessClaims.Email != "user@example.com" || accessClaims.Role != jwt.RoleMember {
		t.Fatalf("unexpected access claims: %+v", accessClaims)
	}

	refreshClaims, err := mgr.VerifyRefreshToken(pair.RefreshToken)
	if err != nil {
		t.Fatalf("verify refresh token failed: %v", err)
	}
	if refreshClaims.ID != pair.RefreshJTI {
		t.Fatalf("expected JTI %s, got %s", pair.RefreshJTI, refreshClaims.ID)
	}

	if _, err := mgr.VerifyAccessToken(pair.RefreshToken); err == nil {
		t.Fatal("expected refresh token to fail access token verification")
	}
	if _, err := mgr.VerifyRefreshToken(pair.AccessToken); err == nil {
		t.Fatal("expected access token to fail refresh token verification")
	}
}

func TestIsValidRole(t *testing.T) {
	if !jwt.IsValidRole(jwt.RoleAdmin) {
		t.Fatal("expected admin role to be valid")
	}
	if !jwt.IsValidRole(jwt.RoleMember) {
		t.Fatal("expected member role to be valid")
	}
	if jwt.IsValidRole("guest") {
		t.Fatal("expected guest role to be invalid")
	}
}
