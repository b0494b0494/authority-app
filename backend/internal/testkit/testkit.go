// Package testkit builds the app's services on an in-memory database and authorizer.
package testkit

import (
	"archive/zip"
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"authority-app/backend/internal/authz"
	"authority-app/backend/internal/models"
	"authority-app/backend/internal/service"
	"authority-app/backend/internal/util"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const Password = "test-password-123"

type World struct {
	DB          *gorm.DB
	FGA         *authz.Memory
	Auth        *service.Auth
	Resources   *service.Resources
	Permissions *service.Permissions
}

func New(t *testing.T) *World {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "t.db")),
		&gorm.Config{TranslateError: true, Logger: logger.Discard})
	must(t, err)
	must(t, db.AutoMigrate(&models.User{}, &models.Resource{}, &models.Proposal{}))
	tokens, err := util.NewTokens("test-secret-test-secret-test-secret")
	must(t, err)
	fga := authz.NewMemory()
	resources := service.NewResources(db, fga)
	return &World{DB: db, FGA: fga, Auth: service.NewAuth(db, tokens), Resources: resources,
		Permissions: service.NewPermissions(db, fga, resources)}
}

func (w *World) User(t *testing.T, name string) *models.User {
	t.Helper()
	must(t, w.Auth.Register(name, Password))
	u, err := w.Auth.User(name)
	must(t, err)
	return u
}

// Zip builds an archive with the given entry names.
func Zip(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		_, err := zw.Create(n)
		must(t, err)
	}
	must(t, zw.Close())
	return buf.Bytes()
}

// Upload uploads a zip and returns its resources keyed by path.
func (w *World) Upload(t *testing.T, u *models.User, filename string, entries ...string) map[string]models.Resource {
	t.Helper()
	data := Zip(t, entries...)
	created, err := w.Resources.Upload(context.Background(), u, filename, bytes.NewReader(data), int64(len(data)))
	must(t, err)
	out := map[string]models.Resource{}
	for _, r := range created {
		out[r.Path] = r
	}
	return out
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
