package ui

import (
	"context"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ai"
	"github.com/metal3d/xoboard/internal/ui/widgets"
)

// assistantSettingsPanel is the Assistant tab of the Settings dialog.
type assistantSettingsPanel struct {
	root          fyne.CanvasObject
	enabled       *widget.Check
	provider      *widget.Select
	baseURL       *widget.Entry
	apiKey        *widget.Entry
	model         *widget.Entry
	systemPrompt  *widget.Entry
	contextWindow *widget.Slider
	maxTokens     *widget.Slider
	cancel        func()
}

func (a *App) newAssistantSettingsPanel() *assistantSettingsPanel {
	p := &assistantSettingsPanel{}
	stored := a.assistantStoredConfig()

	p.enabled = widget.NewCheck(tr("Enable the AI assistant"), nil)
	p.enabled.SetChecked(stored.Enabled)

	currentProvider := stored.Provider
	var scheduleProbe func()
	p.provider = widget.NewSelect(
		[]string{assistantProviderLabel(ai.ProviderOllama), assistantProviderLabel(ai.ProviderOpenAI)},
		nil,
	)
	p.baseURL = widget.NewEntry()
	p.baseURL.SetText(stored.BaseURL)
	p.baseURL.SetPlaceHolder(ai.DefaultBaseURL(currentProvider))
	baseHint := mutedLabel(tr("Ollama: http://localhost:11434 · OpenAI-compatible: any server exposing /v1/chat/completions."))
	baseHint.Wrapping = fyne.TextWrapWord
	p.provider.OnChanged = func(label string) {
		next := ai.ProviderOllama
		if label == assistantProviderLabel(ai.ProviderOpenAI) {
			next = ai.ProviderOpenAI
		}
		oldBase := strings.TrimRight(strings.TrimSpace(p.baseURL.Text), "/")
		if oldBase == "" || oldBase == strings.TrimRight(ai.DefaultBaseURL(currentProvider), "/") {
			p.baseURL.SetText(ai.DefaultBaseURL(next))
		}
		currentProvider = next
		p.baseURL.SetPlaceHolder(ai.DefaultBaseURL(next))
		if scheduleProbe != nil {
			scheduleProbe()
		}
	}
	p.provider.SetSelected(assistantProviderLabel(stored.Provider))

	p.apiKey = widget.NewPasswordEntry()
	p.apiKey.SetText(stored.APIKey)
	p.apiKey.SetPlaceHolder(tr("API key (optional for local Ollama)"))
	keyHint := mutedLabel(trf("Stored in local preferences; %s overrides it when set.", assistantAPIKeyEnv))
	keyHint.Wrapping = fyne.TextWrapWord

	p.model = widget.NewEntry()
	p.model.SetText(stored.Model)
	p.model.SetPlaceHolder(tr("Model name, for example llama3.2:3b or gpt-4o-mini"))
	modelsSelect := widget.NewSelect(nil, func(value string) {
		if value != "" {
			p.model.SetText(value)
		}
	})
	modelsSelect.Hide()
	fetchStatus := mutedLabel("")
	fetchStatus.Wrapping = fyne.TextWrapWord
	fetchModels := widget.NewButtonWithIcon(tr("Fetch models"), theme.ViewRefreshIcon(), nil)

	p.systemPrompt = widget.NewMultiLineEntry()
	p.systemPrompt.Wrapping = fyne.TextWrapWord
	p.systemPrompt.SetMinRowsVisible(7)
	p.systemPrompt.SetText(stored.SystemPrompt)

	tokenCountLabel := func(value int) string {
		return trf("%d tokens", value)
	}
	p.contextWindow = widget.NewSlider(ai.MinContextWindow, ai.MaxContextWindow)
	p.contextWindow.Step = 2048
	p.contextWindow.SetValue(float64(stored.ContextWindow))
	windowValue := widget.NewLabel(tokenCountLabel(stored.ContextWindow))
	p.contextWindow.OnChanged = func(value float64) {
		windowValue.SetText(tokenCountLabel(int(value)))
	}
	p.maxTokens = widget.NewSlider(ai.MinMaxTokens, ai.MaxMaxTokens)
	p.maxTokens.Step = 128
	p.maxTokens.SetValue(float64(stored.MaxTokens))
	maxValue := widget.NewLabel(tokenCountLabel(stored.MaxTokens))
	p.maxTokens.OnChanged = func(value float64) {
		maxValue.SetText(tokenCountLabel(int(value)))
	}
	privacyHint := mutedLabel(tr("The conversation is ephemeral and kept in memory only. All tools are read-only; the assistant never changes Xen Orchestra."))
	privacyHint.Wrapping = fyne.TextWrapWord

	setContextWindow := func(value int) {
		value = min(max(value, ai.MinContextWindow), ai.MaxContextWindow)
		p.contextWindow.SetValue(float64(value))
		windowValue.SetText(tokenCountLabel(value))
	}
	modelContexts := map[string]int{}
	applyContextForModel := func(name string) {
		if contextWindow, ok := modelContexts[strings.TrimSpace(name)]; ok && contextWindow > 0 {
			setContextWindow(contextWindow)
		}
	}
	p.model.OnChanged = func(text string) {
		applyContextForModel(text)
	}

	var probeTimer *time.Timer
	var probeGen int
	runProbe := func(auto bool) {
		provider := ai.ProviderOllama
		if currentProvider == ai.ProviderOpenAI {
			provider = ai.ProviderOpenAI
		}
		probe := ai.Config{
			Provider: provider,
			BaseURL:  strings.TrimSpace(p.baseURL.Text),
			APIKey:   strings.TrimSpace(p.apiKey.Text),
		}
		client, err := ai.NewProvider(probe)
		if err != nil {
			if !auto {
				fetchStatus.SetText(trf("Failed: %s", err))
			}
			return
		}
		if auto {
			fetchStatus.SetText(tr("Checking endpoint…"))
		} else {
			fetchStatus.SetText(tr("Fetching models…"))
		}
		probeGen++
		gen := probeGen
		go func(gen int) {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			var infos []ai.ModelInfo
			var fetchErr error
			if describer, ok := client.(ai.ModelDescriber); ok {
				infos, fetchErr = describer.ModelInfos(ctx)
			} else {
				var names []string
				names, fetchErr = client.Models(ctx)
				for _, name := range names {
					infos = append(infos, ai.ModelInfo{Name: name})
				}
			}
			fyne.Do(func() {
				if gen != probeGen {
					return
				}
				if fetchErr != nil {
					modelsSelect.Hide()
					fetchStatus.SetText(trf("Failed: %s", truncateInline(fetchErr.Error(), 240)))
					return
				}
				if len(infos) == 0 {
					modelsSelect.Hide()
					fetchStatus.SetText(tr("The server listed no models."))
					return
				}
				names := make([]string, 0, len(infos))
				clear(modelContexts)
				for _, info := range infos {
					names = append(names, info.Name)
					if info.ContextWindow > 0 {
						modelContexts[info.Name] = info.ContextWindow
					}
				}
				fetchStatus.SetText(trf("%d model(s) available — pick one or type a name", len(names)))
				modelsSelect.SetOptions(names)
				modelsSelect.ClearSelected()
				current := strings.TrimSpace(p.model.Text)
				matched := false
				for _, model := range names {
					if model == current {
						matched = true
						modelsSelect.SetSelected(current)
						break
					}
				}
				if matched {
					applyContextForModel(current)
				} else if current == "" {
					// Prefill the first discovered model when the field is empty.
					p.model.SetText(names[0])
					modelsSelect.SetSelected(names[0])
					applyContextForModel(names[0])
				}
				modelsSelect.Show()
			})
		}(gen)
	}
	scheduleProbe = func() {
		if probeTimer != nil {
			probeTimer.Stop()
		}
		probeTimer = time.AfterFunc(800*time.Millisecond, func() {
			fyne.Do(func() {
				if strings.TrimSpace(p.baseURL.Text) == "" {
					return
				}
				runProbe(true)
			})
		})
	}
	fetchModels.OnTapped = func() { runProbe(false) }
	p.baseURL.OnChanged = func(string) { scheduleProbe() }
	p.baseURL.OnSubmitted = func(string) { runProbe(false) }
	p.apiKey.OnChanged = func(string) { scheduleProbe() }
	p.apiKey.OnSubmitted = func(string) { runProbe(false) }
	p.cancel = func() {
		if probeTimer != nil {
			probeTimer.Stop()
		}
	}

	box := container.NewVBox(
		p.enabled,
		widgets.SectionTitle(tr("Connection")),
		widget.NewForm(
			widget.NewFormItem(tr("Provider"), p.provider),
			widget.NewFormItem(tr("Base URL"), p.baseURL),
			widget.NewFormItem(tr("API key"), p.apiKey),
			widget.NewFormItem(tr("Model"), p.model),
		),
		container.NewHBox(fetchModels),
		modelsSelect,
		fetchStatus,
		baseHint,
		keyHint,
		widgets.Hairline(),
		widgets.SectionTitle(tr("Behaviour")),
		widget.NewForm(
			widget.NewFormItem(tr("System prompt"), p.systemPrompt),
			widget.NewFormItem(tr("Context window"), container.NewBorder(nil, nil, nil, windowValue, p.contextWindow)),
			widget.NewFormItem(tr("Max response"), container.NewBorder(nil, nil, nil, maxValue, p.maxTokens)),
		),
		privacyHint,
	)
	scroll := container.NewVScroll(container.New(layout.NewCustomPaddedLayout(10, 12, 14, 14), box))
	p.root = widgets.NewWheelScroll(scroll).Widget()
	return p
}

// apply stores the assistant settings from the form.
func (p *assistantSettingsPanel) apply(a *App) {
	if p == nil || a == nil {
		return
	}
	provider := ai.ProviderOllama
	if p.provider.Selected == assistantProviderLabel(ai.ProviderOpenAI) {
		provider = ai.ProviderOpenAI
	}
	cfg := ai.Config{
		Enabled:       p.enabled.Checked,
		Provider:      provider,
		BaseURL:       strings.TrimSpace(p.baseURL.Text),
		APIKey:        strings.TrimSpace(p.apiKey.Text),
		Model:         strings.TrimSpace(p.model.Text),
		SystemPrompt:  p.systemPrompt.Text,
		ContextWindow: int(p.contextWindow.Value),
		MaxTokens:     int(p.maxTokens.Value),
	}.Normalize()
	a.saveAssistantConfig(cfg)
	if !cfg.Enabled && a.assistant != nil {
		a.assistant.Cancel()
		if a.onAssistant {
			a.closeAssistant()
		}
	}
	if a.assistant != nil {
		a.assistant.RefreshConfig()
	}
}

// applyAssistantSettings saves the Assistant tab and opens the assistant dock
// when the settings dialog was requested by selecting Assistant while it was
// not configured yet.
func (a *App) applyAssistantSettings(panel *assistantSettingsPanel, openAssistant bool) {
	if panel != nil {
		panel.apply(a)
	}
	if openAssistant && a.assistantConfig().Configured() {
		a.selectAssistant()
	}
}
