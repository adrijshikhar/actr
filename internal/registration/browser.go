package registration

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/adrijshikhar/actr/internal/platform"
)

var ErrHeadlessEnvironment = platform.ErrHeadlessEnvironment

func validateBrowserURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", fmt.Errorf("target URL is empty")
	}
	if strings.ContainsAny(trimmed, "\"'\t\r\n`^<>|& ") {
		return "", fmt.Errorf("invalid browser target URL: contains illegal characters")
	}
	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid browser target URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("invalid browser target URL: scheme must be http or https, got %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("invalid browser target URL: host must not be empty")
	}
	return trimmed, nil
}

func defaultOSBrowserLauncher(targetURL string) error {
	validatedURL, err := validateBrowserURL(targetURL)
	if err != nil {
		return err
	}

	cmd, err := platform.BrowserCommand(context.Background(), validatedURL)
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

// OpenBrowser attempts to open targetURL in the system's default browser.
// If browserLauncher is nil, defaultOSBrowserLauncher is used.
func OpenBrowser(targetURL string, browserLauncher func(url string) error) error {
	validatedURL, err := validateBrowserURL(targetURL)
	if err != nil {
		return err
	}

	if browserLauncher == nil {
		browserLauncher = defaultOSBrowserLauncher
	}
	return browserLauncher(validatedURL)
}
