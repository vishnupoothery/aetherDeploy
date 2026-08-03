// Package health implements the HealthChecker port with HTTP probes.
package health

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

// HTTPChecker probes a URL with retries and timeouts.
type HTTPChecker struct {
	Client *http.Client
}

// NewHTTPChecker creates a checker with sane defaults.
func NewHTTPChecker() *HTTPChecker {
	return &HTTPChecker{Client: &http.Client{Timeout: 5 * time.Second}}
}

// Name implements domain.HealthChecker.
func (c *HTTPChecker) Name() string { return "http" }

// Check probes http://127.0.0.1:<port><path> two seconds apart until healthy.
func (c *HTTPChecker) Check(ctx context.Context, spec domain.HealthCheckSpec) error {
	path := spec.Path
	port := spec.Port
	timeout := spec.Timeout
	retries := spec.Retries
	if path == "" {
		path = "/"
	}
	if port <= 0 {
		port = 8080
	}
	if timeout <= 0 {
		timeout = 5
	}
	if retries <= 0 {
		retries = 10
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
	var lastErr error
	for attempt := 1; attempt <= retries; attempt++ {
		reqCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			cancel()
			return err
		}
		resp, err := c.Client.Do(req)
		cancel()
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 500 {
				return nil
			}
			lastErr = fmt.Errorf("unexpected status %d", resp.StatusCode)
		} else {
			lastErr = err
		}
		select {
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if lastErr != nil {
		return fmt.Errorf("health check failed after %d attempts: %w", retries, lastErr)
	}
	return nil
}