package executor

import "testing"

func TestOpenAICompatIgnorableStreamData(t *testing.T) {
	if !openAICompatIgnorableStreamData([]byte("null")) {
		t.Fatal("null keepalive must be skipped")
	}
	if !openAICompatIgnorableStreamData([]byte(" undefined ")) {
		t.Fatal("undefined must be skipped")
	}
	if openAICompatIgnorableStreamData([]byte("[DONE]")) {
		t.Fatal("[DONE] must not be skipped")
	}
	if openAICompatIgnorableStreamData([]byte(`{"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[]}`)) {
		t.Fatal("chunk object must not be skipped")
	}
	if !openAICompatIgnorableStreamChunk([]byte("data: null\n\n")) {
		t.Fatal("data: null chunk must be skipped")
	}
}
