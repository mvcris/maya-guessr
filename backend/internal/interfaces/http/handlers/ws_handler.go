package handlers

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	gorillaWs "github.com/gorilla/websocket"
	"github.com/mvcris/maya-guessr/backend/internal/core/services"
	localws "github.com/mvcris/maya-guessr/backend/internal/infrastructure/websocket"
)

var upgrader = gorillaWs.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		// TODO: restrict origins in production
		return true
	},
}

type WsHandler struct {
	hub        *localws.Hub
	jwtService *services.JwtService
	router     *gin.Engine
}

func NewWsHandler(hub *localws.Hub, jwtService *services.JwtService, router *gin.Engine) *WsHandler {
	return &WsHandler{
		hub:        hub,
		jwtService: jwtService,
		router:     router,
	}
}

func (h *WsHandler) HandleWebSocket(c *gin.Context) {
	token := c.Query("token")
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
		return
	}

	claims, err := h.jwtService.ValidateAccessToken(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("ws: upgrade error: %v", err)
		return
	}

	client := localws.NewClient(h.hub, claims.UserId, conn)
	h.hub.RegisterClient(client)

	go client.WritePump()
	go client.ReadPump()
}

func (h *WsHandler) SetupRoutes() {
	h.router.GET("/ws", h.HandleWebSocket)
}
