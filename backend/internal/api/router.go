// Package api is the HTTP layer.
package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"authority-app/backend/internal/agent"
	"authority-app/backend/internal/apperr"
	"authority-app/backend/internal/models"
	"authority-app/backend/internal/service"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

type Deps struct {
	Auth        *service.Auth
	Resources   *service.Resources
	Permissions *service.Permissions
	Agent       *agent.Agent // nil when no model is configured
	// AgentTimeout bounds one assistant request.
	AgentTimeout time.Duration
	Origin       string
}

func fail(c *gin.Context, err error) {
	status, msg := apperr.Public(err)
	if status == 500 {
		log.Printf("%s %s: %v", c.Request.Method, c.FullPath(), err)
	}
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func currentUser(c *gin.Context) *models.User { return c.MustGet("user").(*models.User) }

func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	_ = r.SetTrustedProxies(nil)
	r.Use(cors.New(cors.Config{
		AllowOrigins: []string{d.Origin},
		AllowMethods: []string{"GET", "POST"},
		AllowHeaders: []string{"Origin", "Content-Type", "Authorization"},
		MaxAge:       12 * time.Hour,
	}))
	r.Use(func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxUploadBytes+(1<<20))
	})

	type credentials struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	r.POST("/register", func(c *gin.Context) {
		var in credentials
		if err := c.ShouldBindJSON(&in); err != nil {
			fail(c, apperr.New(400, "username and password are required"))
			return
		}
		if err := d.Auth.Register(in.Username, in.Password); err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"message": "User registered successfully"})
	})
	r.POST("/login", func(c *gin.Context) {
		var in credentials
		if err := c.ShouldBindJSON(&in); err != nil {
			fail(c, apperr.New(400, "username and password are required"))
			return
		}
		token, err := d.Auth.Login(in.Username, in.Password)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"token": token})
	})
	r.GET("/ping", func(c *gin.Context) { c.JSON(200, gin.H{"message": "pong"}) })

	auth := r.Group("/", func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			fail(c, apperr.New(401, "bearer token required"))
			return
		}
		user, err := d.Auth.Authenticate(token)
		if err != nil {
			fail(c, err)
			return
		}
		c.Set("user", user)
	})

	auth.POST("/upload", func(c *gin.Context) {
		header, err := c.FormFile("file")
		if err != nil {
			fail(c, apperr.New(400, "failed to get file (the limit is 10 MB)"))
			return
		}
		f, err := header.Open()
		if err != nil {
			fail(c, err)
			return
		}
		defer f.Close()
		created, err := d.Resources.Upload(c.Request.Context(), currentUser(c), header.Filename, f, header.Size)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"message": "Uploaded. You own the new directory.", "resources": created})
	})
	auth.GET("/resources", func(c *gin.Context) {
		out, err := d.Resources.Visible(c.Request.Context(), currentUser(c))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"resources": out})
	})
	auth.GET("/resources/:id/permissions", func(c *gin.Context) {
		out, err := d.Permissions.Grants(c.Request.Context(), currentUser(c), c.Param("id"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"grants": out})
	})
	auth.GET("/proposals", func(c *gin.Context) {
		out, err := d.Permissions.Pending(c.Request.Context(), currentUser(c))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, gin.H{"proposals": out})
	})
	decide := func(approve bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			if err := d.Permissions.Decide(c.Request.Context(), currentUser(c), c.Param("id"), approve); err != nil {
				fail(c, err)
				return
			}
			c.JSON(200, gin.H{"message": "ok"})
		}
	}
	auth.POST("/proposals/:id/approve", decide(true))
	auth.POST("/proposals/:id/reject", decide(false))

	// One agent run per user at a time, so a loop in the client cannot multiply model costs.
	var running sync.Map
	auth.POST("/agent", func(c *gin.Context) {
		if d.Agent == nil {
			fail(c, apperr.New(503, "the assistant is not configured (set ANTHROPIC_API_KEY or AGENT_PROVIDER=ollama)"))
			return
		}
		var in struct {
			Message string `json:"message" binding:"required"`
		}
		if err := c.ShouldBindJSON(&in); err != nil || len(in.Message) > agent.MaxMessageBytes {
			fail(c, apperr.New(400, "message is required and must be at most 2000 bytes"))
			return
		}
		user := currentUser(c)
		if _, busy := running.LoadOrStore(user.ID, true); busy {
			fail(c, apperr.New(429, "the assistant is still working on your previous request"))
			return
		}
		defer running.Delete(user.ID)
		ctx, cancel := context.WithTimeout(c.Request.Context(), d.AgentTimeout)
		defer cancel()
		res, err := d.Agent.Run(ctx, user, in.Message)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				err = apperr.New(504, "the assistant timed out")
			}
			fail(c, err)
			return
		}
		c.JSON(200, res)
	})
	return r
}
