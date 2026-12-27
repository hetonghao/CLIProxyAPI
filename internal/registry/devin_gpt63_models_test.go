package registry

import (
	"reflect"
	"testing"
)

func TestDevinCatalogListsGPT63Astra(t *testing.T) {
	for _, lookupID := range []string{"devin/gpt-6-3-astra", "gpt-6-3-astra"} {
		model := LookupDevinModel(lookupID)
		if model == nil {
			t.Fatalf("%s missing from Devin catalog", lookupID)
		}
		if model.ContextLength != 1050000 || model.InputTokenLimit != 1050000 ||
			model.MaxCompletionTokens != 128000 || model.OutputTokenLimit != 128000 ||
			model.OwnedBy != "openai" || model.Type != "devin" ||
			!reflect.DeepEqual(model.SupportedInputModalities, []string{"text", "image"}) ||
			!reflect.DeepEqual(model.SupportedOutputModalities, []string{"text"}) ||
			model.Thinking == nil || !reflect.DeepEqual(model.Thinking.Levels, []string{"low", "medium", "high", "xhigh", "max"}) {
			t.Fatalf("unexpected GPT-6.3 Astra metadata: %+v", model)
		}
	}
}
