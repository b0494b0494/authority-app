// Package authz is the boundary to the authorization engine.
package authz

import "context"

type Tuple struct {
	User     string
	Relation string
	Object   string
}

type Authorizer interface {
	Check(ctx context.Context, t Tuple) (bool, error)
	// HasDirect reports whether exactly this tuple is stored (no inheritance).
	HasDirect(ctx context.Context, t Tuple) (bool, error)
	// Direct returns the tuples stored on an object.
	Direct(ctx context.Context, object string) ([]Tuple, error)
	Write(ctx context.Context, writes, deletes []Tuple) error
}
