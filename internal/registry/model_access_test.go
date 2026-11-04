package registry

import "testing"

func TestModelAccessVisibilitySelectionAndRestore(t *testing.T) {
	r := newTestModelRegistry()
	r.RegisterClient("one", "provider-a", []*ModelInfo{{ID: "shared"}, {ID: "only-a"}})
	r.RegisterClient("two", "provider-b", []*ModelInfo{{ID: "shared"}})
	for _, format := range []string{"openai", "claude", "gemini"} {
		r.GetAvailableModels(format)
	}
	r.SetModelAccess(ModelAccessConfig{DisabledProviders: []string{"PROVIDER-A"}})
	if r.ClientSupportsModel("one", "shared") || !r.ClientSupportsModel("two", "shared") {
		t.Fatal("provider selection ignored policy")
	}
	if got := r.GetModelProviders("shared"); len(got) != 1 || got[0] != "provider-b" {
		t.Fatalf("shared providers: %v", got)
	}
	for _, format := range []string{"openai", "claude", "gemini"} {
		if got := r.GetAvailableModels(format); len(got) != 1 {
			t.Fatalf("%s: expected shared model only, got %v", format, got)
		}
	}
	if len(r.GetAvailableModelInfos()) != 1 {
		t.Fatal("metadata catalog ignored policy")
	}
	if len(r.ModelAccessCatalog()["provider-a"]) != 2 {
		t.Fatal("management must retain disabled models")
	}
	r.SetModelAccess(ModelAccessConfig{DisabledModels: []string{" SHARED "}})
	if r.AccessAllowed("provider-b", "shared(high)") || r.ClientSupportsModel("two", "shared") || len(r.GetModelProviders("shared")) != 0 {
		t.Fatal("disabled model still accessible")
	}
	if len(r.GetAvailableModels("openai")) != 1 {
		t.Fatal("model block affected unrelated model")
	}
	r.SetModelAccess(ModelAccessConfig{})
	if len(r.GetAvailableModels("openai")) != 2 || !r.ClientSupportsModel("one", "shared") {
		t.Fatal("re-enable did not restore registrations/cache")
	}
}
