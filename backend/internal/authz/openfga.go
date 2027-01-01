package authz

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	openfga "github.com/openfga/go-sdk"
	"github.com/openfga/go-sdk/client"
)

const (
	storeName = "auth_app_store"
	batchSize = 100 // OpenFGA's default limit of tuples per write
)

type FGA struct{ c *client.OpenFgaClient }

// NewFGA connects to OpenFGA, reusing the store if it exists, and writes the model.
func NewFGA(ctx context.Context, apiURL, modelPath string) (*FGA, error) {
	c, err := client.NewSdkClient(&client.ClientConfiguration{ApiUrl: apiURL})
	if err != nil {
		return nil, err
	}
	stores, err := c.ListStores(ctx).Execute()
	if err != nil {
		return nil, fmt.Errorf("list stores: %w", err)
	}
	storeID := ""
	for _, s := range stores.GetStores() {
		if s.GetName() == storeName {
			storeID = s.GetId()
			break
		}
	}
	if storeID == "" {
		created, err := c.CreateStore(ctx).Body(client.ClientCreateStoreRequest{Name: storeName}).Execute()
		if err != nil {
			return nil, fmt.Errorf("create store: %w", err)
		}
		storeID = created.GetId()
	}
	if err := c.SetStoreId(storeID); err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(modelPath)
	if err != nil {
		return nil, err
	}
	var model openfga.AuthorizationModel
	if err := json.Unmarshal(raw, &model); err != nil {
		return nil, err
	}
	written, err := c.WriteAuthorizationModel(ctx).Body(client.ClientWriteAuthorizationModelRequest{
		SchemaVersion:   model.SchemaVersion,
		TypeDefinitions: model.TypeDefinitions,
	}).Execute()
	if err != nil {
		return nil, fmt.Errorf("write model: %w", err)
	}
	if err := c.SetAuthorizationModelId(written.GetAuthorizationModelId()); err != nil {
		return nil, err
	}
	return &FGA{c: c}, nil
}

func (f *FGA) Check(ctx context.Context, t Tuple) (bool, error) {
	res, err := f.c.Check(ctx).Body(client.ClientCheckRequest{User: t.User, Relation: t.Relation, Object: t.Object}).Execute()
	if err != nil {
		return false, err
	}
	return res.GetAllowed(), nil
}

func (f *FGA) HasDirect(ctx context.Context, t Tuple) (bool, error) {
	tuples, err := f.Direct(ctx, t.Object)
	if err != nil {
		return false, err
	}
	for _, got := range tuples {
		if got == t {
			return true, nil
		}
	}
	return false, nil
}

func (f *FGA) Direct(ctx context.Context, object string) ([]Tuple, error) {
	var out []Tuple
	token := ""
	for {
		opts := client.ClientReadOptions{}
		if token != "" {
			opts.ContinuationToken = &token
		}
		res, err := f.c.Read(ctx).Body(client.ClientReadRequest{Object: &object}).Options(opts).Execute()
		if err != nil {
			return nil, err
		}
		for _, t := range res.GetTuples() {
			k := t.GetKey()
			out = append(out, Tuple{User: k.GetUser(), Relation: k.GetRelation(), Object: k.GetObject()})
		}
		if token = res.GetContinuationToken(); token == "" {
			return out, nil
		}
	}
}

func (f *FGA) Write(ctx context.Context, writes, deletes []Tuple) error {
	for len(writes) > 0 {
		n := min(len(writes), batchSize)
		body := client.ClientWriteRequest{}
		for _, t := range writes[:n] {
			body.Writes = append(body.Writes, client.ClientTupleKey{User: t.User, Relation: t.Relation, Object: t.Object})
		}
		if _, err := f.c.Write(ctx).Body(body).Execute(); err != nil {
			return err
		}
		writes = writes[n:]
	}
	for len(deletes) > 0 {
		n := min(len(deletes), batchSize)
		body := client.ClientWriteRequest{}
		for _, t := range deletes[:n] {
			body.Deletes = append(body.Deletes, client.ClientTupleKeyWithoutCondition{User: t.User, Relation: t.Relation, Object: t.Object})
		}
		if _, err := f.c.Write(ctx).Body(body).Execute(); err != nil {
			return err
		}
		deletes = deletes[n:]
	}
	return nil
}
