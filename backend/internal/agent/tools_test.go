package agent

import (
	"context"
	"strings"
	"testing"

	"authority-app/backend/internal/testkit"
)

func TestToolResultsUsePathsNotIDs(t *testing.T) {
	ctx := context.Background()
	w := testkit.New(t)
	alice := w.User(t, "alice")
	w.User(t, "bob")
	tools := Tools{Resources: w.Resources, Permissions: w.Permissions}
	call := func(name, input string) string {
		t.Helper()
		out, isErr := tools.call(ctx, alice, "let bob read docs", name, []byte(input), &Result{})
		if isErr {
			t.Fatalf("%s %s: %s", name, input, out)
		}
		return out
	}

	w.Upload(t, alice, "docs.zip", "a.txt")
	want := `{"resources":[{"type":"directory","path":"docs"},{"type":"file","path":"docs/a.txt"}],"total":2}`
	if got := call("list_resources", `{}`); got != want {
		t.Errorf("unique paths: got %s, want %s", got, want)
	}

	got := call("propose_change", `{"action":"grant","username":"bob","relation":"reader","resource_id":"docs","reason":"x"}`)
	if want := `{"status":"waiting for the user's approval"}`; got != want {
		t.Errorf("proposal: got %s, want %s", got, want)
	}

	// A second upload of the same name makes "docs" and "docs/a.txt" ambiguous.
	second := w.Upload(t, alice, "docs.zip", "a.txt", "b.txt")
	got = call("list_resources", `{}`)
	for _, path := range []string{"docs", "docs/a.txt"} {
		if !strings.Contains(got, `"path":"`+path+`","id":"`+second[path].ID+`"`) {
			t.Errorf("shared path %s lacks its id: %s", path, got)
		}
	}
	if n := strings.Count(got, `"id":`); n != 4 {
		t.Errorf("want ids only on the 4 shared entries, got %d: %s", n, got)
	}
	call("get_permissions", `{"resource_id":"`+second["docs"].ID+`"}`)
}

func TestNames(t *testing.T) {
	for _, c := range []struct {
		request, path string
		want          bool
	}{
		{"bob にも見せてあげて", "handbook/public", false},
		{"bob に handbook の public フォルダを読めるようにして", "handbook/public", true},
		{"Let bob read the Guide", "handbook/public/guide.md", true},
		{"Let bob read handbook", "handbook/hr/salaries.csv", false},
		{"Let bob read a file", "docs/a.txt", false},
		{"Let bob read a.txt", "docs/a.txt", true},
		{"bob に給料を見せて", "hr/給料.csv", true},
		{"share \u304c with bob", "docs/\u304b\u3099", true}, // composed and decomposed forms
		{"bob にも見せて", "docs/.env", false},
	} {
		if got := names(c.request, c.path); got != c.want {
			t.Errorf("names(%q, %q) = %v, want %v", c.request, c.path, got, c.want)
		}
	}
}
