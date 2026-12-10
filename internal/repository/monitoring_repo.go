package repository

import (
	"gorm.io/gorm"

	"maternalcare-api/internal/model"
)

// MonitoringRepository provides data access for ANC visits.
type MonitoringRepository struct {
	db *gorm.DB
}

// NewMonitoringRepository constructs a MonitoringRepository.
func NewMonitoringRepository(db *gorm.DB) *MonitoringRepository {
	return &MonitoringRepository{db: db}
}

// Create saves a new ANC visit.
func (r *MonitoringRepository) Create(m *model.MonitoringANC) error {
	return r.db.Create(m).Error
}

// GetByID retrieves a single ANC visit.
func (r *MonitoringRepository) GetByID(id int64) (*model.MonitoringANC, error) {
	var m model.MonitoringANC
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// ListByPatientID returns a patient's ANC visits, newest first.
func (r *MonitoringRepository) ListByPatientID(patientID int64) ([]model.MonitoringANC, error) {
	var items []model.MonitoringANC
	err := r.db.Where("patient_id = ?", patientID).
		Order("visit_date DESC").
		Find(&items).Error
	return items, err
}

// Update persists changes to an ANC visit.
func (r *MonitoringRepository) Update(m *model.MonitoringANC) error {
	return r.db.Save(m).Error
}

// Delete removes an ANC visit by ID.
func (r *MonitoringRepository) Delete(id int64) error {
	return r.db.Delete(&model.MonitoringANC{}, id).Error
}
