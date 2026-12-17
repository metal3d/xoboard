package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
)

// NewProvider builds the client for the configured provider.
func NewProvider(cfg Config) (Provider, error) {
	cfg = cfg.Normalize()
	client := newHTTPClient()
	switch cfg.Provider {
	case ProviderOpenAI:
		return &openAIProvider{baseURL: cfg.BaseURL, apiKey: cfg.APIKey, client: client}, nil
	case ProviderOllama:
		return &ollamaProvider{baseURL: ollamaBaseURL(cfg.BaseURL), apiKey: cfg.APIKey, client: client}, nil
	default:
		return nil, errors.New(i18n.Tf("unsupported provider %q", cfg.Provider))
	}
}

func newHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 5 * time.Minute,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          8,
	}
	return &http.Client{Transport: transport}
}

func ollamaBaseURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	for _, suffix := range []string{"/api", "/v1"} {
		if strings.HasSuffix(base, suffix) {
			base = strings.TrimSuffix(base, suffix)
			break
		}
	}
	if base == "" {
		base = DefaultOllamaURL
	}
	return base
}

func openAIBaseURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	base = strings.TrimSuffix(base, "/chat/completions")
	if base == "" {
		base = DefaultOpenAIURL
	}
	return base
}

// providerHTTPError extracts a readable message from a failed response.
func providerHTTPError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	message := strings.TrimSpace(string(body))
	var parsed struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != nil {
		switch value := parsed.Error.(type) {
		case string:
			if value != "" {
				message = value
			}
		case map[string]any:
			if text, ok := value["message"].(string); ok && text != "" {
				message = text
			}
		}
	}
	if message == "" {
		message = resp.Status
	}
	if len(message) > 500 {
		message = message[:500] + "…"
	}
	return errors.New(i18n.Tf("provider returned HTTP %d: %s", resp.StatusCode, message))
}

func ensureContext(ctx context.Context) error {
	if ctx == nil {
		return errors.New(i18n.T("missing context"))
	}
	return ctx.Err()
}
