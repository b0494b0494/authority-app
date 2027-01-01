package agent_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"authority-app/backend/internal/agent"
	"authority-app/backend/internal/testkit"
)

// The real client against a fake API: checks what goes over the wire without a key or cost.
func TestClaudeRequestShape(t *testing.T) {
	var bodies []map[string]any
	var betas string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		bodies = append(bodies, body)
		betas = r.Header.Get("anthropic-beta")
		content, stop := `[{"type":"thinking","thinking":"","signature":"sig"},{"type":"tool_use","id":"toolu_1","name":"list_resources","input":{}}]`, "tool_use"
		if len(bodies) > 1 {
			content, stop = `[{"type":"text","text":"nothing there"}]`, "end_turn"
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-6","content":`+content+
			`,"stop_reason":"`+stop+`","usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
	t.Setenv("ANTHROPIC_API_KEY", "test-key")

	w := testkit.New(t)
	res, err := agent.New(agent.NewClaude("claude-opus-5-6"), agent.Tools{Resources: w.Resources, Permissions: w.Permissions}).
		Run(context.Background(), w.User(t, "alice"), "what do I have?")
	if err != nil || res.Reply != "nothing there" || len(bodies) != 2 {
		t.Fatalf("res %+v, err %v, requests %d", res, err, len(bodies))
	}
	if bodies[0]["fallbacks"] != "default" || !strings.Contains(betas, "server-side-fallback-2026-07-01") {
		t.Errorf("fallbacks %v, betas %q", bodies[0]["fallbacks"], betas)
	}
	second, _ := json.Marshal(bodies[1]["messages"])
	// History is replayed unchanged, including thinking, followed by the tool result.
	for _, want := range []string{`"signature":"sig"`, `"tool_use_id":"toolu_1"`, `"total":0`} {
		if !strings.Contains(strings.ReplaceAll(string(second), `\"`, `"`), want) {
			t.Errorf("second request lacks %s: %s", want, second)
		}
	}
}
