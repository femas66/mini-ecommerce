package jwt

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	// RoleAdmin represents the admin / seller role.
	RoleAdmin = "admin"
	// RoleMember represents the member / buyer role.
	RoleMember = "member"

	// TokenTypeAccess identifies short-lived access tokens.
	TokenTypeAccess = "access"
	// TokenTypeRefresh identifies refresh tokens.
	TokenTypeRefresh = "refresh"
)

// IsValidRole checks whether a role is one of the two supported system roles.
func IsValidRole(role string) bool {
	return role == RoleAdmin || role == RoleMember
}

// Claims holds custom JWT claims shared across microservices.
type Claims struct {
	UserID    string `json:"user_id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	TokenType string `json:"token_type"`
	jwt.RegisteredClaims
}

// TokenPair represents an access/refresh JWT pair and metadata.
type TokenPair struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	TokenType        string `json:"token_type"`
	ExpiresIn        int64  `json:"expires_in"`
	RefreshJTI       string `json:"-"`
	RefreshExpiresAt time.Time `json:"-"`
}

// Config configures JWT signing and verification.
type Config struct {
	AccessSecret  string
	RefreshSecret string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	Issuer        string
}

// Manager issues and verifies access and refresh JWTs.
type Manager struct {
	cfg Config
}

// NewManager initializes a JWT Manager with sensible defaults when TTLs or issuer are omitted.
func NewManager(cfg Config) (*Manager, error) {
	if cfg.AccessSecret == "" {
		return nil, errors.New("access secret is required")
	}
	if cfg.RefreshSecret == "" {
		return nil, errors.New("refresh secret is required")
	}
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = 15 * time.Minute
	}
	if cfg.RefreshTTL <= 0 {
		cfg.RefreshTTL = 7 * 24 * time.Hour
	}
	if cfg.Issuer == "" {
		cfg.Issuer = "mini-ecommerce-auth"
	}
	return &Manager{cfg: cfg}, nil
}

// GenerateTokenPair generates both an access token and a refresh token for a user.
func (m *Manager) GenerateTokenPair(userID, email, role string) (*TokenPair, error) {
	now := time.Now().UTC()
	accessExp := now.Add(m.cfg.AccessTTL)
	refreshExp := now.Add(m.cfg.RefreshTTL)

	accessToken, _, err := m.signToken(userID, email, role, TokenTypeAccess, m.cfg.AccessSecret, now, accessExp)
	if err != nil {
		return nil, fmt.Errorf("sign access token: %w", err)
	}

	refreshToken, refreshJTI, err := m.signToken(userID, email, role, TokenTypeRefresh, m.cfg.RefreshSecret, now, refreshExp)
	if err != nil {
		return nil, fmt.Errorf("sign refresh token: %w", err)
	}

	return &TokenPair{
		AccessToken:      accessToken,
		RefreshToken:     refreshToken,
		TokenType:        "Bearer",
		ExpiresIn:        int64(m.cfg.AccessTTL.Seconds()),
		RefreshJTI:       refreshJTI,
		RefreshExpiresAt: refreshExp,
	}, nil
}

// VerifyAccessToken validates an access token string and returns its claims.
func (m *Manager) VerifyAccessToken(tokenStr string) (*Claims, error) {
	return m.verifyToken(tokenStr, m.cfg.AccessSecret, TokenTypeAccess)
}

// VerifyRefreshToken validates a refresh token string and returns its claims.
func (m *Manager) VerifyRefreshToken(tokenStr string) (*Claims, error) {
	return m.verifyToken(tokenStr, m.cfg.RefreshSecret, TokenTypeRefresh)
}

// RefreshTTL returns the configured refresh token TTL.
func (m *Manager) RefreshTTL() time.Duration {
	return m.cfg.RefreshTTL
}

func (m *Manager) signToken(
	userID, email, role, tokenType, secret string,
	issuedAt, expiresAt time.Time,
) (string, string, error) {
	jti := uuid.NewString()
	claims := Claims{
		UserID:    userID,
		Email:     email,
		Role:      role,
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			Subject:   userID,
			Issuer:    m.cfg.Issuer,
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(secret))
	if err != nil {
		return "", "", err
	}
	return signed, jti, nil
}

func (m *Manager) verifyToken(tokenStr, secret, expectedType string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token claims")
	}

	if claims.TokenType != expectedType {
		return nil, fmt.Errorf("invalid token type: expected %s, got %s", expectedType, claims.TokenType)
	}

	return claims, nil
}
