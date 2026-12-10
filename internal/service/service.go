package service

import (
	"fmt"

	"gorm.io/gorm"

	"maternalcare-api/internal/config"
	"maternalcare-api/internal/model"
	"maternalcare-api/internal/repository"
)

// Service bundles the data-access layer with the auth service.
// It is an optional convenience wrapper; main wires pieces directly.
type Service struct {
	DB             *gorm.DB
	UserRepo       *repository.UserRepository
	PatientRepo    *repository.PatientRepository
	MonitoringRepo *repository.MonitoringRepository
	AuthService    *AuthService
}

// New opens a database connection from cfg and builds the bundle.
func New(cfg *config.Config) (*Service, error) {
	db, err := repository.ConnectPostgres(cfg)
	if err != nil {
		return nil, fmt.Errorf("service: %w", err)
	}
	return FromDB(db, cfg), nil
}

// FromDB builds the bundle around an existing connection.
func FromDB(db *gorm.DB, cfg *config.Config) *Service {
	return &Service{
		DB:             db,
		UserRepo:       repository.NewUserRepository(db),
		PatientRepo:    repository.NewPatientRepository(db),
		MonitoringRepo: repository.NewMonitoringRepository(db),
		AuthService:    NewAuthService(db, cfg.JWTSecret, cfg.JWTExpireHours),
	}
}

// GetDB returns the underlying *gorm.DB.
func (s *Service) GetDB() *gorm.DB {
	return s.DB
}

// DashboardStatsData holds aggregated dashboard statistics.
type DashboardStatsData struct {
	TotalActivePatients    int64   `json:"total_active_patients"`
	PregnantThisMonth      int64   `json:"pregnant_this_month"`
	HighRiskPatients       int64   `json:"high_risk_patients"`
	PendingReferrals       int64   `json:"pending_referrals"`
	AvgVisitComplianceRate float64 `json:"avg_visit_compliance_rate"`
}

// GetDashboardStats aggregates the dashboard counters.
func (s *Service) GetDashboardStats(year int, month int) (*DashboardStatsData, error) {
	data := &DashboardStatsData{}

	var active int64
	if err := s.DB.Model(&model.Patient{}).Where("status = ?", "aktif").Count(&active).Error; err != nil {
		return nil, err
	}
	data.TotalActivePatients = active

	highRisk, err := s.PatientRepo.CountHighRisk()
	if err != nil {
		return nil, err
	}
	data.HighRiskPatients = highRisk

	return data, nil
}
