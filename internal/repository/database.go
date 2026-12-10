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

// EnsureRoleSchema applies the idempotent changes AutoMigrate cannot express:
// the patient→user link and the pasien role on the users table.
func EnsureRoleSchema(db *gorm.DB) error {
	stmts := []string{
		`ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check`,
		`COMMENT ON COLUMN users.role IS 'admin | dokter | bidan | pasien'`,
		`CREATE INDEX IF NOT EXISTS idx_patients_user_id ON patients(user_id)`,
		// Seed a demo patient account (Dewi Kartika Sari) with a known password.
		`INSERT INTO users (username, email, password_hash, full_name, role)
		 VALUES ('dewi', 'dewi@maternalcare.local',
		         '$2b$12$8peYQ7yH8VLDynrbxEDVvuyqclA0E1XEI0TT04Ex/htT/kykAKuJq',
		         'Ny. Dewi Kartika Sari', 'pasien')
		 ON CONFLICT (email) DO NOTHING`,
		`UPDATE patients p SET user_id = u.id
		 FROM users u
		 WHERE u.email = 'dewi@maternalcare.local'
		   AND p.nik = '3201010101010001'
		   AND p.user_id IS NULL`,
		// Keep the demo pregnancy clinically plausible: if the seeded LMP is
		// already past term, roll it forward so the app shows a live pregnancy
		// instead of an impossible 100+ week gestation.
		`UPDATE patients
		    SET lmp_date = CURRENT_DATE - INTERVAL '203 days'
		  WHERE nik = '3201010101010001'
		    AND lmp_date < CURRENT_DATE - INTERVAL '280 days'`,
		// Fill the demo patient's empty profile fields (shown on the Android
		// "Data Diri" tab) without overwriting real edits.
		`UPDATE patients SET
		    address           = COALESCE(NULLIF(address, ''), 'Jl. Melati No. 12, Kec. Sukajadi, Bandung'),
		    emergency_contact = COALESCE(NULLIF(emergency_contact, ''), 'Budi Kartika (Suami)'),
		    emergency_phone   = COALESCE(NULLIF(emergency_phone, ''), '081298765432'),
		    blood_type        = COALESCE(NULLIF(blood_type, ''), 'O')
		  WHERE nik = '3201010101010001'`,
	}
	for _, s := range stmts {
		if err := db.Exec(s).Error; err != nil {
			return fmt.Errorf("role schema: %w", err)
		}
	}
	return nil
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
