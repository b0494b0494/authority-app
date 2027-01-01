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

// A local model must get neither the user's Anthropic credentials nor hosted-only fields.
func TestOllamaRequestShape(t *testing.T) {
	var headers http.Header
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"m","type":"message","role":"assistant","model":"qwen3:1.7b","content":[{"type":"text","text":"hi"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_API_KEY", "must-not-leak")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "must-not-leak-either")
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")

	env := map[string]string{"AGENT_PROVIDER": "ollama", "OLLAMA_URL": srv.URL, "ANTHROPIC_API_KEY": "must-not-leak"}
	cfg, err := agent.FromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	w := testkit.New(t)
	res, err := agent.New(cfg.Model, agent.Tools{Resources: w.Resources, Permissions: w.Permissions}).
		Run(context.Background(), w.User(t, "alice"), "hello")
	if err != nil || res.Reply != "hi" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	for name, values := range headers {
		if strings.Contains(strings.Join(values, " "), "must-not-leak") {
			t.Errorf("credential sent in %s", name)
		}
	}
	if headers.Get("Anthropic-Beta") != "" {
		t.Errorf("sent beta headers: %v", headers.Get("Anthropic-Beta"))
	}
	for _, field := range []string{"fallbacks", "output_config", "cache_control"} {
		if _, ok := body[field]; ok {
			t.Errorf("sent %s", field)
		}
	}
	if v, ok := body["temperature"]; !ok || v != float64(0) {
		t.Errorf("temperature %v", v)
	}
	if body["model"] != "qwen3:1.7b" {
		t.Errorf("model %v", body["model"])
	}
}

func TestFromEnv(t *testing.T) {
	for _, c := range []struct {
		env            map[string]string
		enabled, fails bool
	}{
		{env: map[string]string{}},
		{env: map[string]string{"ANTHROPIC_API_KEY": "k"}, enabled: true},
		{env: map[string]string{"AGENT_PROVIDER": "ollama"}, enabled: true},
		{env: map[string]string{"AGENT_PROVIDER": "ollama", "AGENT_MODEL": "gemma4:31b-cloud"}, fails: true},
		{env: map[string]string{"AGENT_PROVIDER": "other"}, fails: true},
	} {
		cfg, err := agent.FromEnv(func(k string) string { return c.env[k] })
		if (err != nil) != c.fails || (cfg.Model != nil) != c.enabled {
			t.Errorf("%v: enabled %v, err %v", c.env, cfg.Model != nil, err)
		}
	}
}
