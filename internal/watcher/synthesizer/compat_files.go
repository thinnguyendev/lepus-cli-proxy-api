package synthesizer

import (
	"strconv"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher/diff"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

// FileManagedOpenAICompatName returns the canonical openai-compatibility
// name for providers whose API keys live in auth JSON files instead of
// config.yaml api-key-entries.
func FileManagedOpenAICompatName(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "commandcode", "command-code", "command_code":
		return "commandcode"
	case "opencode-free", "opencode", "opencode_free":
		return "opencode-free"
	default:
		return ""
	}
}

func metadataString(metadata map[string]any, keys ...string) string {
	if metadata == nil {
		return ""
	}
	for _, key := range keys {
		raw, ok := metadata[key]
		if !ok || raw == nil {
			continue
		}
		if s, isStr := raw.(string); isStr {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func applyFileManagedOpenAICompat(a *coreauth.Auth, metadata map[string]any, cfg *config.Config) {
	if a == nil {
		return
	}
	name := FileManagedOpenAICompatName(a.Provider)
	if name == "" {
		name = FileManagedOpenAICompatName(metadataString(metadata, "type"))
	}
	if name == "" {
		return
	}
	providerKey := util.OpenAICompatibleProviderKey(name)
	a.Provider = name
	if FileManagedOpenAICompatName(a.Label) != "" || strings.TrimSpace(a.Label) == "" {
		switch name {
		case "commandcode":
			a.Label = "Command Code"
		case "opencode-free":
			a.Label = "OpenCode Free"
		default:
			a.Label = name
		}
	}
	if a.Attributes == nil {
		a.Attributes = make(map[string]string)
	}
	a.Attributes["compat_name"] = name
	a.Attributes["provider_key"] = providerKey

	if apiKey := metadataString(metadata, "api_key", "api-key"); apiKey != "" {
		a.Attributes["api_key"] = apiKey
	}

	var compat *config.OpenAICompatibility
	if cfg != nil {
		for i := range cfg.OpenAICompatibility {
			entry := &cfg.OpenAICompatibility[i]
			if strings.EqualFold(strings.TrimSpace(entry.Name), name) {
				compat = entry
				a.Attributes["config_index"] = strconv.Itoa(i)
				break
			}
		}
	}

	baseURL := metadataString(metadata, "base_url", "base-url")
	if baseURL == "" && compat != nil {
		baseURL = strings.TrimSpace(compat.BaseURL)
	}
	if baseURL != "" {
		a.Attributes["base_url"] = baseURL
	}

	if strings.TrimSpace(a.Prefix) == "" && compat != nil {
		a.Prefix = strings.TrimSpace(compat.Prefix)
	}

	if compat != nil {
		if hash := diff.ComputeOpenAICompatModelsHash(compat.Models); hash != "" {
			a.Attributes["models_hash"] = hash
		}
		for headerName, headerValue := range compat.Headers {
			key := strings.TrimSpace(headerName)
			val := strings.TrimSpace(headerValue)
			if key == "" || val == "" {
				continue
			}
			attrKey := "header:" + key
			if strings.TrimSpace(a.Attributes[attrKey]) == "" {
				a.Attributes[attrKey] = val
			}
		}
	}
}
