package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"authority-app/backend/internal/api"
	"authority-app/backend/internal/testkit"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestAuthRejectsBadHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := testkit.New(t)
	w.User(t, "alice")
	r := api.NewRouter(api.Deps{Auth: w.Auth, Resources: w.Resources, Permissions: w.Permissions, Origin: "http://localhost:3000"})

	forged, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "alice", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte("my_secret_key"))
	if err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{"", "x", "Bearer", "Bearer ", "Bearer junk", "Bearer " + forged} {
		req := httptest.NewRequest(http.MethodGet, "/resources", nil)
		req.Header.Set("Authorization", header)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "panic") {
			t.Errorf("header %q: status %d", header, rec.Code)
		}
	}
}
