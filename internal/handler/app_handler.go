package handler

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"maternalcare-api/internal/clinical"
	"maternalcare-api/internal/model"
)

// Handlers aggregates all HTTP endpoint logic backed by GORM DB.
type Handlers struct {
	db         *gorm.DB
	jwtSecret  []byte
	expireHour int
}

// New constructs Handlers with db + JWT credentials.
func New(db *gorm.DB, jwtSecret string, jwtExpireHours int) *Handlers {
	return &Handlers{
		db:         db,
		jwtSecret:  []byte(jwtSecret),
		expireHour: jwtExpireHours,
	}
}

// --- helpers ----------------------------------------------------------------

var parseDate = func(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05Z", s)
	}
	return t, err
}

var toTimePtr = func(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// calcHPL applies Naegele's rule: LMP + 280 days (40 weeks).
var calcHPL = func(d time.Time) time.Time { return d.AddDate(0, 0, 280) }

var calcAgeDays = func(d time.Time) int { return int(time.Since(d).Hours() / 24) }

func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// checkPassword reports whether plaintext matches a stored bcrypt hash.
func checkPassword(hash, plaintext string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plaintext)) == nil
}

// isStaff reports whether the role may manage every patient.
func isStaff(role string) bool {
	return role == "admin" || role == "dokter" || role == "bidan"
}

// generatedNIK builds a placeholder NIK for patients who register without one.
//
// The column is unique and at most 16 characters. A nanosecond timestamp could
// collide with a concurrent registration, so this uses random bytes instead and
// retries are left to the caller, which reports a conflict rather than silently
// creating a duplicate identity.
func generatedNIK() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Fall back to time only if the system RNG is unavailable.
		return "PX" + strconv.FormatInt(time.Now().UnixNano()%1e14, 10)
	}
	return "PX" + hex.EncodeToString(b[:]) // 2 + 12 = 14 characters
}

// isUniqueViolation reports whether err is a duplicate-key error. Both the
// Postgres driver used in production and the sqlite driver used in tests
// surface it this way; checking the message avoids a driver-specific import.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "unique failed")
}

// patientOfUser resolves the patient record owned by a pasien account.
func (h *Handlers) patientOfUser(userID int64) (*model.Patient, error) {
	var p model.Patient
	if err := h.db.Where("user_id = ?", userID).First(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// triageVitals builds the clinical input from a monitoring record.
func triageVitals(m *model.MonitoringANC, week int) clinical.Vitals {
	v := clinical.Vitals{
		GestationalWeek: week,
		Symptoms:        clinical.SplitSymptoms(m.Symptoms),
	}
	if m.BloodPressureSyst != nil {
		v.Systolic = int(*m.BloodPressureSyst)
	}
	if m.BloodPressureDiast != nil {
		v.Diastolic = int(*m.BloodPressureDiast)
	}
	if m.HeartRate != nil {
		v.HeartRate = int(*m.HeartRate)
	}
	if m.Temperature != nil {
		v.Temperature = float64(*m.Temperature)
	}
	if m.RespiratoryRate != nil {
		v.RespiratoryRate = int(*m.RespiratoryRate)
	}
	if m.SpO2 != nil {
		v.SpO2 = int(*m.SpO2)
	}
	if m.DJJ != nil {
		v.DJJ = int(*m.DJJ)
	}
	if m.HbLevel != nil {
		v.Hb = float64(*m.HbLevel)
		v.HasHb = true
	}
	return v
}

// decorate adds the server-side triage result to a monitoring record.
func decorate(m model.MonitoringANC, patient *model.Patient) model.MonitoringView {
	week := int(m.GestationalWeek)
	if week == 0 && patient != nil && patient.LMPDate != nil {
		week = calcAgeDays(*patient.LMPDate) / 7
	}
	res := clinical.Evaluate(triageVitals(&m, week))
	return model.MonitoringView{
		MonitoringANC: m,
		Status:        res.Status,
		Reasons:       res.Reasons,
		MAP:           res.MAP,
	}
}

// refreshPregnancy derives HPL, gestational age and trimester from the LMP.
func refreshPregnancy(p *model.Patient) {
	if p.LMPDate == nil || p.LMPDate.IsZero() {
		return
	}
	hpl := calcHPL(*p.LMPDate)
	p.HPL = &hpl
	days := int32(calcAgeDays(*p.LMPDate))
	if days < 0 {
		days = 0
	}
	p.PregnancyDays = &days
	tri := int16(days/70) + 1 // 0–13 w, 14–26 w, 27+ w
	if tri < 1 {
		tri = 1
	}
	if tri > 3 {
		tri = 3
	}
	p.Trimester = &tri
}

// refreshPatients recalculates the derived pregnancy fields for every record
// before responding. pregnancy_days / trimester / hpl are stored columns, so
// a record seeded months ago would otherwise report a stale gestational age.
func refreshPatients(list []model.Patient) {
	for i := range list {
		refreshPregnancy(&list[i])
	}
}

// userInfoFor builds the login/me payload, resolving patient_id for pasien accounts.
func (h *Handlers) userInfoFor(user *model.User) model.UserInfo {
	info := model.UserInfo{
		ID:       user.ID,
		Name:     user.FullName,
		Email:    user.Email,
		Role:     user.Role,
		IsActive: user.IsActive,
	}
	if user.Role == "pasien" {
		if p, err := h.patientOfUser(user.ID); err == nil {
			info.PatientID = &p.ID
		}
	}
	return info
}

// --- auth ---------------------------------------------------------------

func (h *Handlers) HealthCheck(c *fiber.Ctx) error {
	return c.JSON(model.ApiResponse{
		Success: true, Message: "MaternalCare API is running",
		Data: fiber.Map{"status": "ok", "service": "maternalcare-api", "timestamp": time.Now().Format(time.RFC3339)},
	})
}

func (h *Handlers) Login(c *fiber.Ctx) error {
	var req model.LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "invalid request body"})
	}
	var user model.User
	if err := h.db.Where("email=? AND is_active=?", req.Email, true).First(&user).Error; err != nil {
		return c.Status(http.StatusUnauthorized).JSON(model.ApiResponse{Success: false, Message: "email atau password salah"})
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return c.Status(http.StatusUnauthorized).JSON(model.ApiResponse{Success: false, Message: "email atau password salah"})
	}
	token, _ := generateJWT(user.ID, user.Email, user.Role, h.jwtSecret, h.expireHour)
	return c.JSON(model.ApiResponse{
		Success: true, Message: "Login berhasil",
		Data: model.LoginResponse{Token: token, User: h.userInfoFor(&user)},
	})
}

// Register creates a staff account by default. Sending role "pasien" creates a
// patient account linked to a new patient record (the Android app flow).
func (h *Handlers) Register(c *fiber.Ctx) error {
	var req model.RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "invalid request body"})
	}
	role := "bidan"
	if req.Role == "pasien" {
		role = "pasien"
	}

	// Check email uniqueness, and username only when one was supplied: legacy
	// rows may carry an empty username, and `username=''` must not make every
	// registration look like a duplicate.
	var count int64
	q := h.db.Model(&model.User{}).Where("email=?", req.Email)
	if req.Username != "" {
		q = q.Or("username=?", req.Username)
	}
	q.Count(&count)
	if count > 0 {
		return c.Status(http.StatusConflict).JSON(model.ApiResponse{Success: false, Message: "email atau username sudah terdaftar"})
	}

	// The username column is NOT NULL with a unique constraint; derive one
	// from the email local-part when the client (patient app) omits it.
	username := req.Username
	if username == "" {
		username = strings.SplitN(req.Email, "@", 2)[0]
	}

	hashed, _ := hashPassword(req.Password)
	user := &model.User{Username: username, Email: req.Email, Password: hashed, FullName: req.FullName, Role: role, IsActive: true}

	// Create the account and its patient record in one transaction. Doing the
	// two inserts separately meant a failure on the patient insert left a
	// usable account with no patient behind it, and the compensating delete
	// could itself fail.
	tx := h.db.Begin()
	if tx.Error != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal memulai transaksi"})
	}
	if err := tx.Create(user).Error; err != nil {
		tx.Rollback()
		// A unique-constraint race is a duplicate registration, not a fault.
		if isUniqueViolation(err) {
			return c.Status(http.StatusConflict).JSON(model.ApiResponse{Success: false, Message: "email atau username sudah terdaftar"})
		}
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal simpan pengguna"})
	}

	if role == "pasien" {
		nik := req.NIK
		if nik == "" {
			nik = generatedNIK()
		}
		bd, _ := parseDate(req.BirthDate)
		lmd, _ := parseDate(req.LMPDate)
		patient := &model.Patient{
			UserID: &user.ID, NIK: nik, FullName: req.FullName, BirthDate: toTimePtr(bd),
			Phone: req.Phone, Address: req.Address,
			EmergencyContact: req.EmergencyContact, EmergencyPhone: req.EmergencyPhone,
			Gravida: req.Gravida, Para: req.Para, BloodType: req.BloodType,
			LMPDate: toTimePtr(lmd), Status: "aktif",
		}
		refreshPregnancy(patient)
		if err := tx.Create(patient).Error; err != nil {
			tx.Rollback()
			if isUniqueViolation(err) {
				return c.Status(http.StatusConflict).JSON(model.ApiResponse{Success: false, Message: "NIK sudah terdaftar"})
			}
			return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal simpan data pasien"})
		}
	}

	if err := tx.Commit().Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal menyimpan pendaftaran"})
	}

	return c.Status(http.StatusCreated).JSON(model.ApiResponse{Success: true, Message: "Pendaftaran berhasil", Data: h.userInfoFor(user)})
}

// --- dashboard ---------------------------------------------------------

func (h *Handlers) DashboardStats(c *fiber.Ctx) error {
	var active, thisMo, highR int64
	now := time.Now()
	fd := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	ld := fd.AddDate(0, 1, 0).Add(-time.Second)

	h.db.Model(&model.Patient{}).Where("status='aktif'").Count(&active)
	h.db.Model(&model.Patient{}).Where("lmp_date BETWEEN ? AND ?", fd, ld).Count(&thisMo)
	h.db.Model(&model.Patient{}).Where("has_hypertension=? OR has_diabetes=?", true, true).Count(&highR)

	return c.JSON(model.ApiResponse{Success: true, Message: "stats", Data: model.DashboardStats{
		TotalActivePatients: active, PregnantThisMonth: thisMo, HighRiskPatients: highR, AvgVisitComplianceRate: 85.5,
	}})
}

// --- patients ----------------------------------------------------------

func (h *Handlers) ListPasien(c *fiber.Ctx) error {
	// Patient accounts only ever see their own record.
	if _, _, role := CurrentUser(c); role == "pasien" {
		userID, _, _ := CurrentUser(c)
		p, err := h.patientOfUser(userID)
		if err != nil {
			return c.JSON(model.ApiResponse{Success: true, Message: "ok", Data: map[string]any{
				"items": []model.Patient{}, "page": 1, "limit": 1, "total_count": 0, "total_pages": 0,
			}})
		}
		refreshPregnancy(p)
		return c.JSON(model.ApiResponse{Success: true, Message: "ok", Data: map[string]any{
			"items": []model.Patient{*p}, "page": 1, "limit": 1, "total_count": 1, "total_pages": 1,
		}})
	}

	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	status := c.Query("status", "")
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var items []model.Patient
	var total int64
	q := h.db.Model(&model.Patient{})
	if status != "" {
		q = q.Where("status=?", status)
	}
	q.Count(&total)
	offset := (page - 1) * limit
	q.Order("created_at DESC").Offset(offset).Limit(limit).Find(&items)
	refreshPatients(items)

	tp := int(total) / limit
	if int(total)%limit != 0 {
		tp++
	}
	return c.JSON(model.ApiResponse{Success: true, Message: "ok", Data: map[string]any{
		"items": items, "page": page, "limit": limit, "total_count": total, "total_pages": tp,
	}})
}

func (h *Handlers) CreatePasien(c *fiber.Ctx) error {
	if _, _, role := CurrentUser(c); !isStaff(role) {
		return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "hanya tenaga kesehatan yang dapat menambah pasien"})
	}
	var req model.CreatePatientRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "invalid body"})
	}
	bd, _ := parseDate(req.BirthDate)
	lmd, _ := parseDate(req.LMPDate)
	p := &model.Patient{
		NIK: req.NIK, FullName: req.FullName, BirthDate: toTimePtr(bd), Phone: req.Phone, Address: req.Address,
		EmergencyContact: req.EmergencyContact, EmergencyPhone: req.EmergencyPhone,
		Gravida: req.Gravida, Para: req.Para, Hypertension: req.Hypertension, Diabetes: req.Diabetes,
		BloodType: req.BloodType, LMPDate: toTimePtr(lmd), Status: "aktif",
	}
	refreshPregnancy(p)
	if err := h.db.Create(p).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal simpan"})
	}
	return c.Status(http.StatusCreated).JSON(model.ApiResponse{Success: true, Message: "pasien created", Data: p})
}

func (h *Handlers) UpdatePasien(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, _, role := CurrentUser(c); !isStaff(role) {
		// A patient may only edit their own record.
		userID, _, _ := CurrentUser(c)
		own, err := h.patientOfUser(userID)
		if err != nil || own.ID != id {
			return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "akses ditolak"})
		}
	}
	var p model.Patient
	if err := h.db.First(&p, id).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "not found"})
	}
	var req model.UpdatePatientRequest
	c.BodyParser(&req)
	if v := req.NIK; v != nil {
		p.NIK = *v
	}
	if v := req.FullName; v != nil {
		p.FullName = *v
	}
	if v := req.BirthDate; v != nil && *v != "" {
		bd, _ := parseDate(*v)
		p.BirthDate = toTimePtr(bd)
	}
	if v := req.Phone; v != nil {
		p.Phone = *v
	}
	if v := req.Address; v != nil {
		p.Address = *v
	}
	if v := req.EmergencyContact; v != nil {
		p.EmergencyContact = *v
	}
	if v := req.EmergencyPhone; v != nil {
		p.EmergencyPhone = *v
	}
	if v := req.Gravida; v != nil {
		p.Gravida = *v
	}
	if v := req.Para; v != nil {
		p.Para = *v
	}
	if v := req.Hypertension; v != nil {
		p.Hypertension = *v
	}
	if v := req.Diabetes; v != nil {
		p.Diabetes = *v
	}
	if v := req.BloodType; v != nil {
		p.BloodType = *v
	}
	if v := req.LMPDate; v != nil && *v != "" {
		d, _ := parseDate(*v)
		p.LMPDate = toTimePtr(d)
		refreshPregnancy(&p)
	}
	if err := h.db.Save(&p).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal update"})
	}
	return c.JSON(model.ApiResponse{Success: true, Message: "updated", Data: p})
}

func (h *Handlers) DeletePasien(c *fiber.Ctx) error {
	if _, _, role := CurrentUser(c); !isStaff(role) {
		return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "akses ditolak"})
	}
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var p model.Patient
	if err := h.db.First(&p, id).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "not found"})
	}
	if err := h.db.Delete(&p, id).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal hapus"})
	}
	return c.JSON(model.ApiResponse{Success: true, Message: "deleted", Data: nil})
}

// --- monitoring --------------------------------------------------------

// canAccessPatient enforces per-role patient scoping.
func (h *Handlers) canAccessPatient(c *fiber.Ctx, patientID int64) bool {
	_, _, role := CurrentUser(c)
	if isStaff(role) {
		return true
	}
	userID, _, _ := CurrentUser(c)
	p, err := h.patientOfUser(userID)
	return err == nil && p.ID == patientID
}

func (h *Handlers) GetMonitoringANC(c *fiber.Ctx) error {
	pid, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if !h.canAccessPatient(c, pid) {
		return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "akses ditolak"})
	}
	var patient model.Patient
	if err := h.db.First(&patient, pid).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "pasien tidak ditemukan"})
	}
	var recs []model.MonitoringANC
	if err := h.db.Where("patient_id=?", pid).Order("visit_date DESC, id DESC").Find(&recs).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal ambil"})
	}
	views := make([]model.MonitoringView, 0, len(recs))
	for _, r := range recs {
		views = append(views, decorate(r, &patient))
	}
	return c.JSON(model.ApiResponse{Success: true, Message: "ok", Data: views})
}

// MonitoringOverview returns every patient's latest measurement with its
// triage result — one request instead of the N+1 per-patient fetches the
// dashboard previously needed.
func (h *Handlers) MonitoringOverview(c *fiber.Ctx) error {
	if _, _, role := CurrentUser(c); !isStaff(role) {
		return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "akses ditolak"})
	}

	var patients []model.Patient
	if err := h.db.Where("status = ?", "aktif").Order("created_at DESC").Find(&patients).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal memuat pasien"})
	}

	type overviewRow struct {
		Patient  model.Patient         `json:"patient"`
		Latest   *model.MonitoringView `json:"latest"`
		Status   string                `json:"status"`
		VisitCnt int64                 `json:"visit_count"`
	}

	rows := make([]overviewRow, 0, len(patients))
	for i := range patients {
		p := patients[i]
		var recent []model.MonitoringANC
		h.db.Where("patient_id=?", p.ID).Order("visit_date DESC, id DESC").Limit(1).Find(&recent)

		row := overviewRow{Patient: p, Status: "Hijau"}
		h.db.Model(&model.MonitoringANC{}).Where("patient_id=?", p.ID).Count(&row.VisitCnt)
		if len(recent) > 0 {
			v := decorate(recent[0], &p)
			row.Latest = &v
			row.Status = v.Status
		} else {
			row.Status = ""
		}
		rows = append(rows, row)
	}

	// Red first, then yellow, then green.
	prio := map[string]int{"Merah": 1, "Kuning": 2, "Hijau": 3, "": 4}
	sort.SliceStable(rows, func(a, b int) bool {
		return prio[rows[a].Status] < prio[rows[b].Status]
	})

	return c.JSON(model.ApiResponse{Success: true, Message: "ok", Data: rows})
}

func (h *Handlers) CreateMonitoringANC(c *fiber.Ctx) error {
	pid, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if !h.canAccessPatient(c, pid) {
		return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "akses ditolak"})
	}
	var req model.CreateANCVisitRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "invalid body"})
	}

	var patient model.Patient
	if err := h.db.First(&patient, pid).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "pasien tidak ditemukan"})
	}

	vd, _ := parseDate(req.VisitDate)
	if vd.IsZero() {
		vd = time.Now()
	}
	week := req.GestationalWeek
	if week == 0 && patient.LMPDate != nil {
		week = int16(calcAgeDays(*patient.LMPDate) / 7)
	}

	userID, _, _ := CurrentUser(c)
	r := &model.MonitoringANC{
		PatientID: pid, VisitDate: vd, GestationalWeek: week,
		BloodPressureSyst: req.BloodPressureSyst, BloodPressureDiast: req.BloodPressureDiast, RBU: req.RBU,
		HeartRate: req.HeartRate, Temperature: req.Temperature, RespiratoryRate: req.RespiratoryRate,
		SpO2: req.SpO2, DJJ: req.DJJ, Symptoms: req.Symptoms, Notes: req.Notes,
		Fever: req.Fever, Headache: req.Headache, Edema: req.Edema, VaccinationTT: req.VaccinationTT,
		TetanusToxoidDone: req.TetanusToxoidDone, Complications: req.Complications, Recommendation: req.Recommendation,
		CreatedBy: &userID,
	}
	if req.UterineHeight != 0 {
		r.UterineHeight = &req.UterineHeight
	}
	if req.HbLevel != 0 {
		r.HbLevel = &req.HbLevel
	}
	if err := h.db.Create(r).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal simpan: " + err.Error()})
	}
	return c.Status(http.StatusCreated).JSON(model.ApiResponse{Success: true, Message: "saved", Data: decorate(*r, &patient)})
}
