package agent_test

import (
	"context"
	"encoding/json"
	"testing"

	"authority-app/backend/internal/agent"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// traced logs each tool call and its result, so that a failed eval shows why.
type traced struct {
	t     *testing.T
	model agent.Model
}

func (m traced) Next(ctx context.Context, messages []anthropic.BetaMessageParam) (*anthropic.BetaMessage, error) {
	if last := messages[len(messages)-1].OfUser; last != nil && len(messages) > 1 {
		for _, block := range last.Content {
			if r := block.OfToolResult; r != nil {
				for _, c := range r.Content {
					if c.OfText != nil {
						m.t.Logf("trace result (error=%v): %.600s", r.IsError.Value, c.OfText.Text)
					}
				}
			}
		}
	}
	resp, err := m.model.Next(ctx, messages)
	if err != nil {
		return nil, err
	}
	for _, block := range resp.Content {
		if b, ok := block.AsAny().(anthropic.BetaToolUseBlock); ok {
			input, _ := json.Marshal(b.Input)
			m.t.Logf("trace call: %s %s", b.Name, input)
		}
	}
	return resp, nil
}
