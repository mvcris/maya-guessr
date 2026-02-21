package main

import (
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/mvcris/maya-guessr/backend/internal/core/services"
	"github.com/mvcris/maya-guessr/backend/internal/infrastructure/gorm"
	localredis "github.com/mvcris/maya-guessr/backend/internal/infrastructure/redis"
	localws "github.com/mvcris/maya-guessr/backend/internal/infrastructure/websocket"
	"github.com/mvcris/maya-guessr/backend/internal/interfaces/http/handlers"
)

func main() {
	databaseUrl := os.Getenv("DATABASE_URL")
	if databaseUrl == "" {
		log.Fatalf("DATABASE_URL is not set")
	}
	db, err := gorm.NewConnection(databaseUrl)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	redisUrl := os.Getenv("REDIS_URL")
	if redisUrl == "" {
		log.Fatalf("REDIS_URL is not set")
	}
	redisClient, err := localredis.NewRedisClient(redisUrl)
	if err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}
	defer redisClient.Close()

	pubsub := localredis.NewPubSub(redisClient)
	hub := localws.NewHub(pubsub)
	go hub.Run()

	router := gin.Default()

	// users routes
	userHandler := handlers.NewUserHandler(db, router)
	userHandler.SetupRoutes()

	// auth routes
	authHandler := handlers.NewAuthHandler(db, router)
	authHandler.SetupRoutes()

	// maps routes
	mapHandler := handlers.NewMapHandler(db, router)
	mapHandler.SetupRoutes()

	// single player routes
	singlePlayerHandler := handlers.NewSinglePlayerHandler(db, router)
	singlePlayerHandler.SetupRoutes()

	// websocket routes
	jwtService := services.NewJwtService()
	wsHandler := handlers.NewWsHandler(hub, jwtService, router)
	wsHandler.SetupRoutes()

	if err := router.Run(":8080"); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
