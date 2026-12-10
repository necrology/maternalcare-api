package repository

import (
	"time"

	"gorm.io/gorm"

	"maternalcare-api/internal/model"
)

// PatientRepository provides data access for patients.
type PatientRepository struct {
	db *gorm.DB
}

// NewPatientRepository constructs a PatientRepository.
func NewPatientRepository(db *gorm.DB) *PatientRepository {
	return &PatientRepository{db: db}
}

// Create saves a new patient record.
func (r *PatientRepository) Create(p *model.Patient) error {
	return r.db.Create(p).Error
}

// GetByID retrieves a patient by ID.
func (r *PatientRepository) GetByID(id int64) (*model.Patient, error) {
	var p model.Patient
	if err := r.db.First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// ListAll returns patients with pagination and an optional status filter.
func (r *PatientRepository) ListAll(page, limit int, status string) ([]model.Patient, int64, error) {
	var items []model.Patient
	var total int64

	q := r.db.Model(&model.Patient{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	offset := (page - 1) * limit
	if err := q.Order("created_at DESC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// Update persists all fields of an existing patient.
func (r *PatientRepository) Update(p *model.Patient) error {
	return r.db.Save(p).Error
}

// Delete removes a patient by ID (cascades to monitoring rows).
func (r *PatientRepository) Delete(id int64) error {
	return r.db.Delete(&model.Patient{}, id).Error
}

// CountByLMPMonth counts patients whose LMP falls inside the given month.
func (r *PatientRepository) CountByLMPMonth(year int, month time.Month) (int64, error) {
	start := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	var count int64
	err := r.db.Model(&model.Patient{}).
		Where("lmp_date >= ? AND lmp_date < ?", start, end).
		Count(&count).Error
	return count, err
}

// CountHighRisk returns the number of patients flagged hypertensive or diabetic.
func (r *PatientRepository) CountHighRisk() (int64, error) {
	var count int64
	err := r.db.Model(&model.Patient{}).
		Where("has_hypertension = ? OR has_diabetes = ?", true, true).
		Count(&count).Error
	return count, err
}
