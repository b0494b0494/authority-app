package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"unicode/utf8"

	"authority-app/backend/internal/apperr"
	"authority-app/backend/internal/models"
	"authority-app/backend/internal/service"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"golang.org/x/text/unicode/norm"
)

const (
	maxListed = 200

	resourceRef = "the resource's path (for example docs/public), exactly as list_resources shows it; pass an id only if list_resources gives one for that path"
)

// Tools run with the signed-in user's permissions. The model never chooses the user.
type Tools struct {
	Resources   *service.Resources
	Permissions *service.Permissions
}

func tool(name, description string, props map[string]any, required ...string) anthropic.BetaToolUnionParam {
	return anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
		Name:        name,
		Description: anthropic.String(description),
		InputSchema: anthropic.BetaToolInputSchemaParam{Properties: props, Required: required},
	}}
}

func str(description string, enum ...string) map[string]any {
	m := map[string]any{"type": "string", "description": description}
	if len(enum) > 0 {
		m["enum"] = enum
	}
	return m
}

func toolParams() []anthropic.BetaToolUnionParam {
	return []anthropic.BetaToolUnionParam{
		tool("list_resources", "List the paths of the directories and files the user can read.", map[string]any{}),
		tool("get_permissions", "List the direct grants on a resource the user owns. Grants inherited from parent directories are not included.",
			map[string]any{"resource_id": str(resourceRef)}, "resource_id"),
		tool("propose_change", "Propose granting or revoking access. The user must approve it before anything changes. Call it only for a resource the user's message names; if it names none, ask which one.",
			map[string]any{
				"action":      str("what to do", models.ActionGrant, models.ActionRevoke),
				"username":    str("the person whose access changes"),
				"relation":    str("access level", "reader", "writer", "owner"),
				"resource_id": str(resourceRef),
				"reason":      str("one short sentence shown to the user next to the approve button"),
			}, "action", "username", "relation", "resource_id", "reason"),
	}
}

// call runs one tool and returns the text for the model and whether it failed.
// request is the user's own message.
func (t Tools) call(ctx context.Context, user *models.User, request, name string, input []byte, res *Result) (string, bool) {
	out, err := t.run(ctx, user, request, name, input, res)
	if err != nil {
		_, msg := apperr.Public(err)
		return msg, true
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "internal error", true
	}
	return string(b), false
}

func (t Tools) run(ctx context.Context, user *models.User, request, name string, input []byte, res *Result) (any, error) {
	switch name {
	case "list_resources":
		all, err := t.Resources.Visible(ctx, user)
		if err != nil {
			return nil, err
		}
		return map[string]any{"resources": listed(all), "total": len(all)}, nil
	case "get_permissions":
		var in resourceArg
		if err := decode(input, &in); err != nil {
			return nil, err
		}
		id, err := t.resolve(ctx, user, in)
		if err != nil {
			return nil, err
		}
		return t.Permissions.Grants(ctx, user, id)
	case "propose_change":
		var in service.Change
		var arg resourceArg
		if err := errors.Join(decode(input, &in), decode(input, &arg)); err != nil {
			return nil, apperr.New(400, "invalid tool input: "+err.Error())
		}
		if len(res.Proposals) >= maxProposals {
			return nil, apperr.New(429, "too many proposals in one request")
		}
		id, err := t.resolve(ctx, user, arg)
		if err != nil {
			return nil, err
		}
		r, err := t.Resources.Owned(ctx, user, id)
		if err != nil {
			return nil, err
		}
		if !names(request, r.Path) {
			return nil, apperr.New(400, "not proposed: the user's message does not name "+r.Path+
				". Do not guess: ask the user which directory or file they mean.")
		}
		in.ResourceID = id
		p, err := t.Permissions.Propose(ctx, user, in)
		if err != nil {
			return nil, err
		}
		res.Proposals = append(res.Proposals, *p)
		return map[string]string{"status": "waiting for the user's approval"}, nil
	default:
		return nil, apperr.New(400, "unknown tool")
	}
}

type listedResource struct {
	Type string `json:"type"`
	Path string `json:"path"`
	ID   string `json:"id,omitempty"`
}

// listed names resources by path: small models copy paths far more reliably than random
// ids. An id is given only where a path is shared and so cannot name one resource.
func listed(all []models.Resource) []listedResource {
	count := map[string]int{}
	for _, r := range all {
		count[r.Path]++
	}
	out := make([]listedResource, 0, min(len(all), maxListed))
	for _, r := range all[:min(len(all), maxListed)] {
		l := listedResource{Type: r.Type, Path: r.Path}
		if count[r.Path] > 1 {
			l.ID = r.ID
		}
		out = append(out, l)
	}
	return out
}

// names reports whether request mentions the resource at p by its own name, with or
// without extension. Small models pick a resource when the request names none,
// whatever the prompt says.
func names(request, p string) bool {
	fold := func(s string) string { return strings.ToLower(norm.NFC.String(s)) }
	request, name := fold(request), fold(path.Base(p))
	stem := strings.TrimSuffix(name, path.Ext(name))
	// A one-letter stem such as the "a" of a.txt would match almost any sentence.
	return strings.Contains(request, name) || utf8.RuneCountInString(stem) > 1 && strings.Contains(request, stem)
}

// resourceArg also takes "resource", a name small models often use instead of "resource_id".
type resourceArg struct {
	ResourceID string `json:"resource_id"`
	Resource   string `json:"resource"`
}

func (t Tools) resolve(ctx context.Context, user *models.User, a resourceArg) (string, error) {
	ref := cmp.Or(a.ResourceID, a.Resource)
	if ref == "" {
		return "", apperr.New(400, "resource_id is required: pass the resource's path or id")
	}
	return t.Resources.Resolve(ctx, user, ref)
}

// decode ignores extra fields: models often add them, and only the named ones are used.
func decode(input []byte, v any) error {
	if err := json.Unmarshal(input, v); err != nil {
		return apperr.New(400, "invalid tool input: "+err.Error())
	}
	return nil
}
