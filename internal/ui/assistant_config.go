package ui

import (
	"os"
	"strconv"
	"strings"

	"github.com/metal3d/xoboard/internal/ai"
)

const (
	prefAssistantEnabled       = "assistant.enabled"
	prefAssistantProvider      = "assistant.provider"
	prefAssistantBaseURL       = "assistant.baseURL"
	prefAssistantModel         = "assistant.model"
	prefAssistantAPIKey        = "assistant.apiKey"
	prefAssistantSystemPrompt  = "assistant.systemPrompt"
	prefAssistantContextWindow = "assistant.contextWindow"
	prefAssistantMaxTokens     = "assistant.maxTokens"

	assistantAPIKeyEnv = "XOBOARD_AI_API_KEY"
)

// assistantStoredConfig loads the configuration saved in Fyne preferences,
// without applying the environment override. The settings dialog edits this
// form so an environment-provided API key is never copied into the prefs file.
func (a *App) assistantStoredConfig() ai.Config {
	cfg := ai.DefaultConfig()
	if a.fyneApp == nil {
		return cfg.Normalize()
	}
	prefs := a.fyneApp.Preferences()
	cfg.Enabled = prefs.BoolWithFallback(prefAssistantEnabled, false)
	cfg.Provider = prefs.StringWithFallback(prefAssistantProvider, ai.ProviderOllama)
	cfg.BaseURL = prefs.StringWithFallback(prefAssistantBaseURL, "")
	cfg.Model = prefs.StringWithFallback(prefAssistantModel, "")
	cfg.APIKey = prefs.StringWithFallback(prefAssistantAPIKey, "")
	cfg.SystemPrompt = prefs.StringWithFallback(prefAssistantSystemPrompt, ai.DefaultSystemPrompt)
	cfg.ContextWindow = prefs.IntWithFallback(prefAssistantContextWindow, ai.DefaultContextWindow)
	cfg.MaxTokens = prefs.IntWithFallback(prefAssistantMaxTokens, ai.DefaultMaxTokens)
	return cfg.Normalize()
}

// assistantConfig is the effective configuration used for requests: the
// stored settings with the API key overridden from the environment when set.
func (a *App) assistantConfig() ai.Config {
	cfg := a.assistantStoredConfig()
	if key := strings.TrimSpace(os.Getenv(assistantAPIKeyEnv)); key != "" {
		cfg.APIKey = key
	}
	return cfg.Normalize()
}

func (a *App) saveAssistantConfig(cfg ai.Config) {
	if a.fyneApp == nil {
		return
	}
	cfg = cfg.Normalize()
	prefs := a.fyneApp.Preferences()
	prefs.SetBool(prefAssistantEnabled, cfg.Enabled)
	prefs.SetString(prefAssistantProvider, cfg.Provider)
	prefs.SetString(prefAssistantBaseURL, cfg.BaseURL)
	prefs.SetString(prefAssistantModel, cfg.Model)
	prefs.SetString(prefAssistantAPIKey, cfg.APIKey)
	prefs.SetString(prefAssistantSystemPrompt, cfg.SystemPrompt)
	prefs.SetInt(prefAssistantContextWindow, cfg.ContextWindow)
	prefs.SetInt(prefAssistantMaxTokens, cfg.MaxTokens)
}

func assistantProviderLabel(provider string) string {
	if provider == ai.ProviderOpenAI {
		return tr("OpenAI-compatible")
	}
	return "Ollama"
}

func formatTokenCount(value int) string {
	if value >= 1000 {
		whole := value / 1000
		rest := value % 1000
		if rest == 0 {
			return strconv.Itoa(whole) + "k"
		}
		return strconv.Itoa(whole) + "." + strconv.Itoa(rest/100) + "k"
	}
	return strconv.Itoa(value)
}
