package executor

import (
	"fmt"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestDevinExecutorGPT63AstraModelUID(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, tt := range []struct{ name, model, effort, want string }{
			{"default medium", "devin/gpt-6-3-astra", "", "medium"},
			{"low", "devin/gpt-6-3-astra", "low", "low"},
			{"medium", "devin/gpt-6-3-astra", "medium", "medium"},
			{"high", "devin/gpt-6-3-astra", "high", "high"},
			{"xhigh", "devin/gpt-6-3-astra", "xhigh", "xhigh"},
			{"max", "devin/gpt-6-3-astra", "max", "max"},
			{"unsupported none uses default", "devin/gpt-6-3-astra", "none", "medium"},
			{"suffix overrides body", "devin/gpt-6-3-astra(low)", "high", "low"},
			{"dotted name", "gpt-6.3-astra", "high", "high"},
		} {
			t.Run(fmt.Sprintf("stream=%t/%s", stream, tt.name), func(t *testing.T) {
				payload := []byte(fmt.Sprintf(`{"model":%q,"input":[{"role":"user","content":"OK"}],"reasoning":{"effort":%q}}`, tt.model, tt.effort))
				wire := executeDevinSchemaRequest(t, tt.model, payload, &config.Config{}, stream)
				want := "gpt-6-3-astra-" + tt.want
				if got := ojson.GetBytes(wire, "model").String(); got != want {
					t.Fatalf("upstream model = %q, want %q", got, want)
				}
			})
		}
	}
}
