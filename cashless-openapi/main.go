package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"cashless-system/config"
	"cashless-system/database"
	"cashless-system/handlers"
	"cashless-system/routes"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load() // opcional: em produção as variáveis vêm do ambiente

	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Configuração: ", err)
	}
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Base de dados: ", err)
	}
	if err := database.Migrate(db); err != nil {
		log.Fatal("Migração: ", err)
	}
	created, err := handlers.EnsureAdmin(db, cfg)
	if err != nil {
		log.Fatal("Administrador inicial: ", err)
	}
	if created {
		log.Printf("Administrador %q criado; remova ADMIN_PASSWORD do ambiente", cfg.AdminUsername)
	}
	router, err := routes.New(db, cfg)
	if err != nil {
		log.Fatal("Rotas: ", err)
	}

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: http.MaxBytesHandler(router, 1<<20),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Printf("Servidor na porta %s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	// Ao parar, deixa terminar as operações em curso.
	<-ctx.Done()
	wait, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(wait); err != nil {
		log.Println("Paragem forçada:", err)
	}
}
