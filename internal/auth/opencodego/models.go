package opencodego

// Snapshot of https://opencode.ai/inference/go/v1/models (2026-12-21).
// Only publish models whose inference protocols are supported here.
type Model struct {
	ID, Name, API   string
	Context, Output int
	Vision          bool
}

var Models = []Model{
	{"deepseek-v4.1-flash", "DeepSeek V4.1 Flash 1214", "chat-completions", 1000000, 384000, true},
	{"deepseek-v4-pro", "DeepSeek V4 Pro", "chat-completions", 1000000, 384000, false},
	{"glm-5.3", "GLM-5.3", "chat-completions", 1000000, 131072, false},
	{"grok-4.7", "Grok 4.7", "responses", 500000, 500000, true},
	{"glm-5.3-flash", "GLM-5.3-Flash", "chat-completions", 1000000, 131072, true},
	{"gpt-5.6-luna", "GPT-5.6 Luna", "responses", 1050000, 128000, true},
	{"gpt-6-luna", "GPT-6 Luna", "responses", 1050000, 128000, true},
	{"claude-haiku-5-5", "Claude Haiku 5.5", "messages", 1000000, 128000, true},
	{"kimi-k3", "Kimi K3", "chat-completions", 1048576, 1048576, true},
	{"mimo-v2.6-flash", "MiMo-V2.6-Flash", "chat-completions", 1048576, 131072, true},
	{"mimo-v2.6-pro", "MiMo-V2.6-Pro", "chat-completions", 1048576, 131072, true},
	{"minimax-m3", "MiniMax-M3", "messages", 1000000, 131072, true},
	{"minimax-m3.1-flash", "MiniMax M3.1 Flash", "chat-completions", 1000000, 524288, true},
	{"qwen3.8-max", "Qwen3.8 Max", "messages", 1000000, 131072, true},
	{"qwen3.8-flash", "Qwen3.8 Flash", "messages", 1000000, 131072, true},
	{"qwen3.7-plus", "Qwen3.7 Plus", "messages", 1000000, 65536, true},
	{"kimi-k3.1-pro", "Kimi K3.1 Pro", "chat-completions", 1048576, 1048576, true},
	{"iceman-contributor-free", "Iceman Contributor Free", "chat-completions", 1048576, 131072, false},
	{"hy4", "Hy4", "chat-completions", 1048576, 65536, true},
	{"qwen4-max", "Qwen4 Max", "messages", 1000000, 262144, true},
	{"longcat-2.5", "LongCat-2.5", "chat-completions", 1000000, 262144, true},
	{"step-5", "Step 5", "chat-completions", 1000000, 65536, true},
	{"hy4-flash", "Hy4 flash", "chat-completions", 1048576, 65536, true},
	{"beam-contributor", "Beam Contributor", "chat-completions", 1048576, 131072, false},
	{"glm-5.4", "GLM-5.4", "chat-completions", 1000000, 131072, true},
	{"minimax-m4", "MiniMax M4", "chat-completions", 1000000, 262144, true},
	{"subq-savant-1.4-free", "SubQ Savant 1.4 Free", "responses", 4194304, 4194304, true},
	{"muse-ember-1.1", "Muse Ember 1.1", "responses", 1048576, 270000, true},
	{"deepseek-v4.1-flash-fast", "DeepSeek V4.1 Flash 1214 Fast", "chat-completions", 1000000, 384000, true},
	{"glm-5.3-fast", "GLM-5.3 Fast", "chat-completions", 1000000, 131072, false},
	{"kimi-k3.1-pro-fast", "Kimi K3.1 Pro Fast", "chat-completions", 1048576, 1048576, true},
}

const BaseURL = "https://opencode.ai/inference/go/openai/v1"

func Route(id string) (string, string) {
	for _, m := range Models {
		if m.ID == id {
			switch m.API {
			case "messages":
				return "claude", "https://opencode.ai/inference/go/anthropic/v1/messages"
			case "responses":
				return "openai-response", BaseURL + "/responses"
			}
			break
		}
	}
	return "openai", BaseURL + "/chat/completions"
}
