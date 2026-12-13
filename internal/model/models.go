package model

import "time"

// ===================== USER =====================

type User struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Username   string    `json:"username" gorm:"column:username;uniqueIndex;size:100;not null"`
	Email      string    `json:"email" gorm:"column:email;uniqueIndex;size:255;not null"`
	Password   string    `json:"-" gorm:"column:password_hash;size:255;not null"`
	FullName   string    `json:"full_name" gorm:"column:full_name;size:150;not null"`
	Role       string    `json:"role" gorm:"column:role;size:30;default:bidan"`
	IsActive   bool      `json:"is_active" gorm:"column:is_active;default:true"`
	CreatedAt  time.Time `json:"created_at" gorm:"column:created_at"`
}

func (User) TableName() string { return "users" }

// ===================== PATIENT =====================

type Patient struct {
	ID               int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID           *int64     `json:"user_id,omitempty" gorm:"column:user_id;index"`
	NIK              string     `json:"nik" gorm:"column:nik;uniqueIndex;size:16;not null"`
	FullName         string     `json:"full_name" gorm:"column:full_name;size:150;not null"`
	BirthDate        *time.Time `json:"birth_date,omitempty" gorm:"column:birth_date"`
	Phone            string     `json:"phone" gorm:"column:phone;size:20"`
	Address          string     `json:"address" gorm:"column:address;size:500"`
	EmergencyContact string     `json:"emergency_contact" gorm:"column:emergency_contact;size:150"`
	EmergencyPhone   string     `json:"emergency_phone" gorm:"column:emergency_phone;size:20"`
	Gravida          int16      `json:"gravida" gorm:"column:gravida"`
	Para             int16      `json:"para" gorm:"column:para"`
	Hypertension     bool       `json:"has_hypertension" gorm:"column:has_hypertension"`
	Diabetes         bool       `json:"has_diabetes" gorm:"column:has_diabetes"`
	BloodType        string     `json:"blood_type" gorm:"column:blood_type;size:5"`
	LMPDate          *time.Time `json:"lmp_date,omitempty" gorm:"column:lmp_date"`
	HPL              *time.Time `json:"hpl,omitempty" gorm:"column:hpl"`
	Trimester        *int16     `json:"trimester,omitempty" gorm:"column:trimester"`
	PregnancyDays    *int32     `json:"pregnancy_days,omitempty" gorm:"column:pregnancy_days"`
	Status           string     `json:"status" gorm:"column:status;default:aktif;size:30"`
	CreatedAt        time.Time  `json:"created_at" gorm:"column:created_at"`
	UpdatedAt        time.Time  `json:"updated_at" gorm:"column:updated_at"`
}

func (Patient) TableName() string { return "patients" }

// ===================== MONITORING ANC =====================

type MonitoringANC struct {
	ID               int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	PatientID        int64      `json:"patient_id" gorm:"index;not null"`
	VisitDate        time.Time  `json:"visit_date" gorm:"column:visit_date"`
	GestationalWeek  int16      `json:"gestational_week" gorm:"column:gestational_week"`
	UterineHeight    *float32   `json:"uterine_height" gorm:"column:uterine_height"`
	BloodPressureSyst   *int16  `json:"bp_systolic" gorm:"column:bp_systolic"`
	BloodPressureDiast *int16   `json:"bp_diastolic" gorm:"column:bp_diastolic"`
	HeartRate        *int16     `json:"heart_rate" gorm:"column:heart_rate"`
	Temperature      *float32   `json:"temperature" gorm:"column:temperature"`
	RespiratoryRate  *int16     `json:"respiratory_rate" gorm:"column:respiratory_rate"`
	SpO2             *int16     `json:"spo2" gorm:"column:spo2"`
	DJJ              *int16     `json:"djj" gorm:"column:djj"`
	RBU              string     `json:"rbu" gorm:"column:rbu;size:10"`
	HbLevel          *float32   `json:"hb_level" gorm:"column:hb_level"`
	VaccinationTT    bool       `json:"vaccination_tt" gorm:"column:vaccination_tt"`
	TetanusToxoidDone bool      `json:"tetanus_toxoid_done" gorm:"column:tetanus_toxoid_done"`
	Fever            bool       `json:"fever" gorm:"column:fever"`
	Headache         bool       `json:"headache" gorm:"column:headache"`
	Edema            bool       `json:"edema" gorm:"column:edema"`
	Symptoms         string     `json:"symptoms" gorm:"column:symptoms;type:text"`
	Complications    string     `json:"complications" gorm:"column:complications;size:500"`
	Recommendation   string     `json:"recommendation" gorm:"column:recommendation;size:500"`
	Notes            string     `json:"notes" gorm:"column:notes;type:text"`
	CreatedBy        *int64     `json:"created_by" gorm:"column:created_by"`
	CreatedAt        time.Time  `json:"created_at" gorm:"column:created_at"`
}

func (MonitoringANC) TableName() string { return "monitoring_ancs" }

// MonitoringView decorates a monitoring record with the server-computed
// obstetric triage result so both clients consume the same clinical logic.
type MonitoringView struct {
	MonitoringANC
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
	MAP     float64  `json:"map"`
}

// ===================== REQUEST DTOs =====================

type RegisterRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`

	// Optional patient fields, used when Role == "pasien".
	NIK              string `json:"nik"`
	BirthDate        string `json:"birth_date"`
	Phone            string `json:"phone"`
	Address          string `json:"address"`
	EmergencyContact string `json:"emergency_contact"`
	EmergencyPhone   string `json:"emergency_phone"`
	Gravida          int16  `json:"gravida"`
	Para             int16  `json:"para"`
	BloodType        string `json:"blood_type"`
	LMPDate          string `json:"lmp_date"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token string   `json:"token"`
	User  UserInfo `json:"user"`
}

type UserInfo struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	IsActive  bool   `json:"is_active"`
	PatientID *int64 `json:"patient_id,omitempty"`
}

type CreatePatientRequest struct {
	NIK                string `json:"nik"`
	FullName           string `json:"full_name"`
	BirthDate          string `json:"birth_date"`
	Phone              string `json:"phone"`
	Address            string `json:"address"`
	EmergencyContact   string `json:"emergency_contact"`
	EmergencyPhone     string `json:"emergency_phone"`
	Gravida            int16  `json:"gravida"`
	Para               int16  `json:"para"`
	Hypertension       bool   `json:"has_hypertension"`
	Diabetes           bool   `json:"has_diabetes"`
	BloodType          string `json:"blood_type"`
	LMPDate            string `json:"lmp_date"`
}

type UpdatePatientRequest struct {
	NIK                *string `json:"nik"`
	FullName           *string `json:"full_name"`
	BirthDate          *string `json:"birth_date"`
	Phone              *string `json:"phone"`
	Address            *string `json:"address"`
	EmergencyContact   *string `json:"emergency_contact"`
	EmergencyPhone     *string `json:"emergency_phone"`
	Gravida            *int16  `json:"gravida"`
	Para               *int16  `json:"para"`
	Hypertension       *bool   `json:"has_hypertension"`
	Diabetes           *bool   `json:"has_diabetes"`
	BloodType          *string `json:"blood_type"`
	LMPDate            *string `json:"lmp_date"`
}

type CreateANCVisitRequest struct {
	PatientID         int64   `json:"patient_id"`
	VisitDate         string  `json:"visit_date"`
	GestationalWeek   int16   `json:"gestational_week"`
	UterineHeight     float32 `json:"uterine_height"`
	BloodPressureSyst   *int16 `json:"bp_systolic"`
	BloodPressureDiast *int16 `json:"bp_diastolic"`
	HeartRate         *int16  `json:"heart_rate"`
	Temperature       *float32 `json:"temperature"`
	RespiratoryRate   *int16  `json:"respiratory_rate"`
	SpO2              *int16  `json:"spo2"`
	DJJ               *int16  `json:"djj"`
	RBU               string  `json:"rbu"`
	HbLevel           float32 `json:"hb_level"`
	VaccinationTT     bool    `json:"vaccination_tt"`
	TetanusToxoidDone bool    `json:"tetanus_toxoid_done"`
	Fever             bool    `json:"fever"`
	Headache          bool    `json:"headache"`
	Edema             bool    `json:"edema"`
	Symptoms          string  `json:"symptoms"`
	Complications     string  `json:"complications"`
	Recommendation    string  `json:"recommendation"`
	Notes             string  `json:"notes"`
}

type UpdateANCVisitRequest struct {
	VisitDate         *string  `json:"visit_date"`
	GestationalWeek   *int16   `json:"gestational_week"`
	UterineHeight     *float32 `json:"uterine_height"`
	BloodPressureSyst   *int16 `json:"bp_systolic"`
	BloodPressureDiast *int16 `json:"bp_diastolic"`
	HeartRate         *int16   `json:"heart_rate"`
	Temperature       *float32 `json:"temperature"`
	RespiratoryRate   *int16   `json:"respiratory_rate"`
	SpO2              *int16   `json:"spo2"`
	DJJ               *int16   `json:"djj"`
	RBU               *string  `json:"rbu"`
	HbLevel           *float32 `json:"hb_level"`
	VaccinationTT     *bool    `json:"vaccination_tt"`
	TetanusToxoidDone *bool    `json:"tetanus_toxoid_done"`
	Fever             *bool    `json:"fever"`
	Headache          *bool    `json:"headache"`
	Edema             *bool    `json:"edema"`
	Symptoms          *string  `json:"symptoms"`
	Complications     *string  `json:"complications"`
	Recommendation    *string  `json:"recommendation"`
	Notes             *string  `json:"notes"`
}

// ===================== RESPONSE WRAPPERS =====================

type ApiResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
}

type PaginatedResult struct {
	Items      any     `json:"items"`
	Page       int     `json:"page"`
	Limit      int     `json:"limit"`
	TotalCount int64   `json:"total_count"`
	TotalPages int     `json:"total_pages"`
}

type DashboardStats struct {
	TotalActivePatients    int64   `json:"total_active_patients"`
	PregnantThisMonth      int64   `json:"pregnant_this_month"`
	HighRiskPatients       int64   `json:"high_risk_patients"`
	PendingReferrals       int64   `json:"pending_referrals"`
	AvgVisitComplianceRate float64 `json:"avg_visit_compliance_rate"`
}
