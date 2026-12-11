package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"dropzone/internal/config"
	"dropzone/internal/database"
	"dropzone/internal/handler"
	"dropzone/internal/repository"
	"dropzone/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Erreur de chargement de configuration:", err)
	}

	fmt.Println("Connexion à la base de données...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Erreur de connexion à la base de données:", err)
	}
	defer db.Close()
	fmt.Println("Connexion à la base de données réussie")

	// Injection de dépendances : db → repo → service → handler → router
	userRepo := repository.NewPostgresUserRepo(db)
	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	authHandler := handler.NewAuthHandler(authService)

	orderHandler := handler.NewOrderHandler()
	mux := handler.NewRouter(authHandler, orderHandler)

	log.Printf("Serveur lancé sur le port %s", cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, mux))
}
