package application

import (
	"context"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

// SettingsService exposes runtime settings (install info, version).
type SettingsService struct {
	Settings domain.SettingRepository
	Version  string
}

// NewSettingsService builds the service.
func NewSettingsService(s domain.SettingRepository, version string) *SettingsService {
	return &SettingsService{Settings: s, Version: version}
}

// Information is the payload returned by GET /api/settings.
type Information struct {
	Version        string `json:"version"`
	InstallTime    string `json:"install_time,omitempty"`
	JWTIssued      bool   `json:"jwt_configured,omitempty"`
	AdminBootstrapped bool `json:"admin_bootstrapped,omitempty"`
}

// Info returns metadata the frontend needs at runtime.
func (s *SettingsService) Info(ctx context.Context) (*Information, error) {
	installTime, _ := s.Settings.Get(ctx, SettingInstallTime)
	bootstrapped, _ := s.Settings.Get(ctx, SettingAdminBootstrapped)
	_, jwtErr := s.Settings.Get(ctx, SettingJWTSecret)
	return &Information{
		Version:           s.Version,
		InstallTime:       installTime,
		JWTIssued:         jwtErr == nil,
		AdminBootstrapped: bootstrapped == "true",
	}, nil
}