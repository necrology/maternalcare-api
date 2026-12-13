package main

import (
	"log"

	"maternalcare-api/internal/config"
	"maternalcare-api/internal/handler"
	"maternalcare-api/internal/repository"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	fiberSwagger "github.com/gofiber/swagger"
)

// @title MaternalCare API
// @version 1.0
// @description API Sistem Informasi Kesehatan Ibu dan Anak (MaternalCare)
// @host localhost:8080
// @BasePath /
func main() {
	cfg := config.Load()

	db, err := repository.ConnectPostgres(cfg)
	if err != nil {
		log.Fatalf("Failed to connect database: %v", err)
	}
	defer func() { sqlDB, _ := db.DB(); if sqlDB!=nil { sqlDB.Close() } }()

	// Idempotent schema upkeep: add new columns/links for the patient-app
	// role model without needing a manual psql run on deploy.
	if err := repository.AutoMigrate(db); err != nil {
		log.Printf("⚠️  AutoMigrate: %v", err)
	}
	if err := repository.EnsureRoleSchema(db); err != nil {
		log.Printf("⚠️  EnsureRoleSchema: %v", err)
	}

	h := handler.New(db, cfg.JWTSecret, cfg.JWTExpireHours)

	app := fiber.New(fiber.Config{
		Prefork:        cfg.Prefork,
		ReadTimeout:    cfg.ReadTimeout,
		WriteTimeout:   cfg.WriteTimeout,
		ServerHeader:   "MaternalCare-API",
	})

	// Middleware
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOriginsFunc: func(origin string) bool { return true },
		AllowMethods:     "GET,POST,PUT,DELETE,PATCH,OPTIONS",
		AllowHeaders:     "Origin,Content-Type,Accept,Authorization",
		AllowCredentials: true,
	}))

	// Swagger docs
	docURL := "/docs/*"
	app.Get(docURL, func(c *fiber.Ctx) error {
		return fiberSwagger.New(fiberSwagger.Config{URL: "/swagger/doc.json"})(c)
	})

	// Health check
	app.Get("/health", h.HealthCheck)

	// Routes
	api := app.Group("/api/v1")

	// Public: authentication endpoints
	api.Post("/auth/login", h.Login)
	api.Post("/auth/register", h.Register)

	// Protected: everything below requires a valid Bearer token
	api.Use(h.RequireAuth)
	api.Get("/auth/me", h.Me)
	// Self-service password change (requires the current password).
	api.Put("/auth/password", h.ChangeOwnPassword)
	api.Get("/dashboard/stats", h.DashboardStats)
	api.Get("/monitoring/overview", h.MonitoringOverview)
	api.Get("/pasien", h.ListPasien)
	api.Post("/pasien", h.CreatePasien)
	api.Get("/pasien/:id", h.GetPasien)
	api.Put("/pasien/:id", h.UpdatePasien)
	api.Delete("/pasien/:id", h.DeletePasien)
	// Staff-only: issue a one-time temporary password for a patient account.
	api.Post("/pasien/:id/reset-password", h.ResetPatientPassword)
	api.Get("/pasien/:id/monitoring", h.GetMonitoringANC)
	api.Post("/pasien/:id/monitoring", h.CreateMonitoringANC)

	addr := ":" + cfg.ServerPort
	log.Printf("🏥 MaternalCare API starting on http://%s%s", cfg.ServerHost, addr)
	log.Printf("📖 Swagger docs at http://%s%sv2/index.html", cfg.ServerHost, docURL)
	log.Printf("💚 Health check at http://%s/health", cfg.ServerHost)

	if err := app.Listen(addr); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
