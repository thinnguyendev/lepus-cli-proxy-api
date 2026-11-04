package executor

import (
	"strings"
	"testing"
)

func TestOpenAIChatToCommandCode(t *testing.T) {
	payload := []byte(`{"model":"deepseek/deepseek-v4-pro","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hi"}],"max_tokens":16}`)
	out, err := openaiChatToCommandCode("deepseek/deepseek-v4-pro", payload)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, need := range []string{`"threadId":"`, `"permissionMode":"standard"`, `"workingDir"`, `"stream":true`, `"system":"sys"`, `"hi"`} {
		if !strings.Contains(s, need) {
			t.Fatalf("missing %s in %s", need, s)
		}
	}
}

func TestCommandCodeEventToOpenAIChunks(t *testing.T) {
	st := newCommandCodeStreamState("m")
	chunks := commandCodeEventToOpenAIChunks([]byte(`{"type":"text-delta","text":"hello"}`), st)
	if len(chunks) != 1 || !strings.Contains(string(chunks[0]), `"hello"`) {
		t.Fatalf("chunks=%v", chunks)
	}
	chunks = commandCodeEventToOpenAIChunks([]byte(`{"type":"finish","finishReason":"stop"}`), st)
	if len(chunks) != 1 || !strings.Contains(string(chunks[0]), `"finish_reason":"stop"`) {
		t.Fatalf("finish=%s", chunks)
	}
}

func TestIsCommandCodeProvider(t *testing.T) {
	if !isCommandCodeProvider("openai-compatibility-commandcode") {
		t.Fatal("expected commandcode provider")
	}
}
