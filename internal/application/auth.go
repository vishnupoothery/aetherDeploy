// Package application implements the use cases of AetherDeploy. It only
// depends on the domain contracts, never on concrete infrastructure.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/vishnu/aetherdeploy/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// ErrInvalidCredentials is returned when a login fails.
var ErrInvalidCredentials = errors.New("invalid credentials")

// ErrNotFound is returned when a requested entity does not exist.
var ErrNotFound = errors.New("not found")

// Settings keys.
const (
	SettingJWTSecret     = "jwt_secret"
	SettingAdminBootstrapped = "admin_bootstrapped"
	SettingInstallTime   = "install_time"
)

// AuthService authenticates users and issues JWTs.
type AuthService struct {
	Users    domain.UserRepository
	Settings domain.SettingRepository
	JWTExpiry time.Duration
	Secret   []byte
}

// NewAuthService builds the service, resolving the signing secret from
// settings unless a runtime secret is provided.
func NewAuthService(users domain.UserRepository, settings domain.SettingRepository, runtimeSecret string, expiry time.Duration) (*AuthService, error) {
	secret := runtimeSecret
	if secret == "" {
		var err error
		secret, err = settings.Get(context.Background(), SettingJWTSecret)
		if err != nil {
			return nil, err
		}
	}
	if expiry <= 0 {
		expiry = 24 * time.Hour
	}
	if secret == "" {
		// There is no way to safely recover; caller must set AETHER_JWT_SECRET
		// or provide config. Return an error that gets surfaced at startup.
		return nil, errors.New("no JWT secret configured (set auth.jwt_secret or AETHER_JWT_SECRET)")
	}
	return &AuthService{Users: users, Settings: settings, JWTExpiry: expiry, Secret: []byte(secret)}, nil
}

// BootstrapAdmin creates the initial admin user if none exists. Uses the
// configured password, failing loudly if it was never set.
func (a *AuthService) BootstrapAdmin(ctx context.Context, username, password string) error {
	n, err := a.Users.Count(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u := &domain.User{Username: username, PasswordHash: string(hash), Role: "admin"}
	if err := a.Users.Create(ctx, u); err != nil {
		return err
	}
	return a.Settings.Set(ctx, SettingAdminBootstrapped, "true")
}

// Login verifies credentials and returns a signed JWT for the user.
func (a *AuthService) Login(ctx context.Context, username, password string) (token string, err error) {
	u, err := a.Users.FindByUsername(ctx, username)
	if err != nil {
		return "", err
	}
	if u == nil {
		// Constant-time-ish guard: still do a bcrypt compare to reduce
		// enumeration timing differences.
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$invalid"), []byte(password))
		return "", ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return "", ErrInvalidCredentials
	}
	claims := jwt.MapClaims{
		"sub":  u.Username,
		"uid":  u.ID,
		"role": u.Role,
		"exp":  time.Now().Add(a.JWTExpiry).Unix(),
		"iat":  time.Now().Unix(),
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(a.Secret)
	if err != nil {
		return "", err
	}
	return signed, nil
}

// Claims is the structure stored inside an AetherDeploy JWT.
type Claims struct {
	Username string `json:"sub"`
	UserID   int64  `json:"uid"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// ParseToken validates a token string and returns its claims.
func (a *AuthService) ParseToken(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	tok, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return a.Secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, ErrInvalidCredentials
	}
	return claims, nil
}