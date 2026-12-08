package main

import (
	"fmt"
	"net/http"
	"context"
	"log"
	"time"
	"dropzone/internal/database"
	"dropzone/internal/config"
	"dropzone/internal/handler"
)
func main() {
	cfg, err := config.Load()  
	if err != nil {
		log.Fatal("Erreur de chargement de configuration:", err)
	}
	fmt.Println("Connexion à la base de données...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
	db, err := database.Open(ctx,cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Erreur de connexion à la base de données:", err)
	}
	defer db.Close()
	fmt.Println("Connexion à la base de données réussie")

	orderHandler := handler.NewOrderHandler()
    mux := handler.NewRouter(orderHandler)
    log.Printf("Serveur lancé sur le port %s", cfg.Port)
    log.Fatal(http.ListenAndServe(":"+cfg.Port, mux))

}