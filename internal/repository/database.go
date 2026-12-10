package repository

import (
	"fmt"
	"log"

	"github.com/robfig/cron"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"maternalcare-api/internal/config"
	"maternalcare-api/internal/model"
)

// ConnectPostgres opens a connection to PostgreSQL using GORM.
func ConnectPostgres(cfg *config.Config) (*gorm.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=Asia/Jakarta",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode,
	)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql db: %w", err)
	}
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)

	log.Println("✅ Connected to PostgreSQL")
	return db, nil
}

// AutoMigrate runs schema migrations for all known models.
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.User{},
		&model.Patient{},
		&model.MonitoringANC{},
	)
}

// Close wraps the underlying *sql.DB Close.
func Close(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// NewCronScheduler creates a Fiber cron instance with default jobs.
func NewCronScheduler(db *gorm.DB) *cron.Cron {
	c := cron.New()

	// Daily backup reminder at 08:00
	c.AddFunc("@daily", func() {
		log.Println("[cron] Running daily health check…")
		sqldb, _ := db.DB()
		if sqldb != nil {
			if err := sqldb.Ping(); err != nil {
				log.Printf("[cron] Database ping failed: %v", err)
			}
		}
	})

	go c.Start()
	return c
}
