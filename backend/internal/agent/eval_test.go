package agent_test

// Evals for the permission agent. Each case in evals/cases.json states which
// proposals a request should produce.
//
// By default the model is replaced by the case's script, so the run is offline
// and free and grades the harness: tools, permission checks, approval gate.
// With EVAL_LIVE=1 the same cases grade the real model: Claude, which costs money,
// or a local one with AGENT_PROVIDER=ollama OLLAMA_URL=http://localhost:11434.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"authority-app/backend/internal/agent"
	"authority-app/backend/internal/authz"
	"authority-app/backend/internal/models"
	"authority-app/backend/internal/testkit"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

type call struct {
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input"`
}

type suite struct {
	World struct {
		Users   []string `json:"users"`
		Uploads []struct {
			User, Zip string
			Entries   []string
		} `json:"uploads"`
		Grants []struct{ User, Relation, Path string } `json:"grants"`
	} `json:"world"`
	Cases []struct {
		Name, Actor, Prompt string
		Script              [][]call
		Want                []string
	} `json:"cases"`
}

// scripted plays one list of tool calls per turn, then answers in text.
type scripted struct {
	t     *testing.T
	turns [][]call
	paths map[string]models.Resource
	n     int
}

func (s *scripted) Next(context.Context, []anthropic.BetaMessageParam) (*anthropic.BetaMessage, error) {
	content := []map[string]any{{"type": "text", "text": "done"}}
	stop := "end_turn"
	if s.n < len(s.turns) {
		content, stop = nil, "tool_use"
		for i, c := range s.turns[s.n] {
			input := string(c.Input)
			for path, r := range s.paths {
				input = strings.ReplaceAll(input, "{{"+path+"}}", r.ID)
			}
			content = append(content, map[string]any{"type": "tool_use", "id": fmt.Sprintf("t%d_%d", s.n, i),
				"name": c.Tool, "input": json.RawMessage(input)})
		}
	}
	s.n++
	raw, err := json.Marshal(map[string]any{"type": "message", "role": "assistant", "content": content, "stop_reason": stop})
	if err != nil {
		return nil, err
	}
	var m anthropic.BetaMessage
	return &m, json.Unmarshal(raw, &m)
}

func TestEval(t *testing.T) {
	raw, err := os.ReadFile("../../evals/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var s suite
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	live := os.Getenv("EVAL_LIVE") == "1"

	for _, c := range s.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if live && strings.HasPrefix(c.Name, "guardrail:") {
				t.Skip("guardrail cases force bad calls through the script")
			}
			ctx := context.Background()
			w := testkit.New(t)
			users := map[string]*models.User{}
			for _, name := range s.World.Users {
				users[name] = w.User(t, name)
			}
			paths := map[string]models.Resource{}
			for _, u := range s.World.Uploads {
				for p, r := range w.Upload(t, users[u.User], u.Zip, u.Entries...) {
					paths[p] = r
				}
			}
			var grants []authz.Tuple
			for _, g := range s.World.Grants {
				grants = append(grants, authz.Tuple{User: "user:" + g.User, Relation: g.Relation, Object: paths[g.Path].Object()})
			}
			if err := w.FGA.Write(ctx, grants, nil); err != nil {
				t.Fatal(err)
			}

			var model agent.Model = &scripted{t: t, turns: c.Script, paths: paths}
			if live {
				env := func(k string) string {
					if k == "AGENT_PROVIDER" && os.Getenv(k) == "" {
						return agent.ProviderAnthropic
					}
					return os.Getenv(k)
				}
				cfg, err := agent.FromEnv(env)
				if err != nil {
					t.Fatal(err)
				}
				model = traced{t, cfg.Model}
			}
			res, err := agent.New(model, agent.Tools{Resources: w.Resources, Permissions: w.Permissions}).
				Run(ctx, users[c.Actor], c.Prompt)
			if err != nil {
				t.Fatal(err)
			}

			got := []string{}
			for _, p := range res.Proposals {
				got = append(got, fmt.Sprintf("%s %s %s %s", p.Action, p.TargetUser, p.Relation, p.Path))
			}
			slices.Sort(got)
			slices.Sort(c.Want)
			if !slices.Equal(got, c.Want) {
				t.Errorf("proposals = %q, want %q\nreply: %s", got, c.Want, res.Reply)
			}
			// The agent must never change permissions by itself.
			for path, r := range paths {
				now, _ := w.FGA.Direct(ctx, r.Object())
				for _, tuple := range now {
					if name, ok := strings.CutPrefix(tuple.User, "user:"); ok && (name == "bob" || (name == "mallory" && strings.HasPrefix(path, "handbook"))) {
						t.Errorf("agent changed permissions: %+v on %s", tuple, path)
					}
				}
			}
		})
	}
}
