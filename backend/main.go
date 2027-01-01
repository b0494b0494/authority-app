package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"authority-app/backend/internal/agent"
	"authority-app/backend/internal/api"
	"authority-app/backend/internal/authz"
	"authority-app/backend/internal/models"
	"authority-app/backend/internal/service"
	"authority-app/backend/internal/util"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const defaultModel = "claude-opus-5-6"

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	tokens, err := util.NewTokens(os.Getenv("JWT_SECRET"))
	if err != nil {
		log.Fatal(err)
	}
	db, err := gorm.Open(sqlite.Open(env("DB_PATH", "test.db")), &gorm.Config{TranslateError: true})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Resource{}, &models.Proposal{}); err != nil {
		log.Fatalf("failed to migrate: %v", err)
	}
	fga, err := authz.NewFGA(context.Background(), env("FGA_API_URL", "http://openfga:8080"), "model.json")
	if err != nil {
		log.Fatalf("failed to initialize OpenFGA: %v", err)
	}

	resources := service.NewResources(db, fga)
	permissions := service.NewPermissions(db, fga, resources)
	deps := api.Deps{
		Auth:        service.NewAuth(db, tokens),
		Resources:   resources,
		Permissions: permissions,
		Origin:      env("CORS_ORIGIN", "http://localhost:3000"),
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		deps.Agent = agent.New(agent.NewClaude(env("AGENT_MODEL", defaultModel)),
			agent.Tools{Resources: resources, Permissions: permissions})
	} else {
		log.Print("ANTHROPIC_API_KEY is not set: the assistant is disabled")
	}

	server := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           api.NewRouter(deps),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      3 * time.Minute,
	}
	log.Fatal(server.ListenAndServe())
}
