package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dropzone/internal/config"
	"dropzone/internal/database"
	"dropzone/internal/handler"
	"dropzone/internal/repository"
	"dropzone/internal/service"
	"dropzone/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Erreur de chargement de configuration:", err)
	}

	fmt.Println("Connexion à la base de données...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	appCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	dropRepo := repository.NewPostgresDropRepo(db)
	dropService := service.NewDropService(dropRepo)
	dropHandler := handler.NewDropHandler(dropService)

	paymentCh := make(chan int64, 100)
	orderRepo := repository.NewPostgresOrderRepo(db)
	orderService := service.NewOrderService(orderRepo, paymentCh)
	orderHandler := handler.NewOrderHandler(orderService)

	paymentPool := worker.NewPaymentPool(orderRepo, paymentCh, cfg.PaymentWorkers)
	paymentPool.Start()
	worker.StartExpirationWorker(appCtx, orderRepo, cfg.ReservationTTL, 2*time.Second)

	mux := handler.NewRouter(authHandler, dropHandler, orderHandler, authService)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: mux,
	}

	go func() {
		log.Printf("Serveur lancé sur le port %s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("erreur serveur HTTP : %v", err)
		}
	}()

	<-appCtx.Done()
	log.Println("Arrêt en cours...")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("erreur arrêt HTTP : %v", err)
	}

	close(paymentCh)
	paymentPool.Wait()
	log.Println("Serveur arrêté proprement.")
}
