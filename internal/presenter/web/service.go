package web

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/oraksil/azumma/pkg/utils"
)

type Controller interface {
	Routes() []Route
}

type WebService struct {
	routes      *gin.Engine
	controllers []Controller
}

func getAllowOrigins() []string {
	origin := utils.GetStrEnv("CORS_ORIGIN", "http://localhost:3000")
	return []string{origin}
}

func NewWebService(config *SessionConfig) *WebService {
	routes := gin.Default()

	corsConfig := cors.DefaultConfig()
	corsConfig.AllowCredentials = true
	corsConfig.AllowOrigins = getAllowOrigins()
	routes.Use(cors.New(corsConfig))

	// cookie-based session
	store := cookie.NewStore(
		config.AuthKey,
		config.EncryptionKey,
	)

	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   config.MaxAge,
		Secure:   config.Secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	// Apply the same lifetime to the cryptographic codec.
	// Gin's Options method only updates HTTP cookie options.
	lifetimeStore, ok := store.(interface {
		MaxAge(int)
	})

	if !ok {
		panic("session store cannot enforce codec expiration")
	}

	lifetimeStore.MaxAge(config.MaxAge)

	routes.Use(sessions.Sessions("session", store))

	// static files
	routes.Static("/public", "./public")

	return &WebService{routes: routes, controllers: nil}
}

func (w *WebService) Run(port string) {
	if port == "" {
		port = os.Getenv("PORT")
	}

	if port == "" {
		port = "8000"
	}

	w.routes.Run(fmt.Sprintf(":%s", port))
}

func (w *WebService) AddController(ctrl Controller) {
	w.controllers = append(w.controllers, ctrl)
	for _, r := range ctrl.Routes() {
		splits := strings.Split(r.Spec, " ")
		w.routes.Handle(splits[0], splits[1], r.Handler)
	}
}
