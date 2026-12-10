package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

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
	if s == "" { return time.Time{}, nil }
	t, err := time.Parse("2006-01-02", s)
	if err != nil { t, err = time.Parse("2006-01-02T15:04:05Z", s) }
	return t, err
}

var toTimePtr = func(t time.Time) *time.Time {
	if t.IsZero() { return nil }; return &t
}

var calcHPL = func(d time.Time) time.Time { return d.AddDate(0, 3, 280) }

var calcAgeDays = func(d time.Time) int { return int(time.Since(d).Hours() / 24) }

func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil { return "", err }
	return string(bytes), nil
}

// --- routes ---------------------------------------------------------------

func (h *Handlers) HealthCheck(c *fiber.Ctx) error {
	return c.JSON(model.ApiResponse{
		Success: true, Message: "MaternalCare API is running",
		Data: fiber.Map{"status":"ok","service":"maternalcare-api","timestamp":time.Now().Format(time.RFC3339)},
	})
}

func (h *Handlers) Login(c *fiber.Ctx) error {
	var req model.LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success:false,Message:"invalid request body"})
	}
	var user model.User
	if err := h.db.Where("email=? AND is_active=?", req.Email, true).First(&user).Error; err != nil {
		return c.Status(http.StatusUnauthorized).JSON(model.ApiResponse{Success:false,Message:"email atau password salah"})
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return c.Status(http.StatusUnauthorized).JSON(model.ApiResponse{Success:false,Message:"email atau password salah"})
	}
	token, _ := generateJWT(user.ID, user.Email, user.Role, h.jwtSecret, h.expireHour)
	return c.JSON(model.ApiResponse{
		Success:true, Message:"Login berhasil",
		Data:model.LoginResponse{Token:token, User:model.UserInfo{ID:user.ID, Name:user.FullName, Email:user.Email, Role:user.Role}},
	})
}

func (h *Handlers) Register(c *fiber.Ctx) error {
	var req model.RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success:false,Message:"invalid request body"})
	}
	var count int64
	h.db.Model(&model.User{}).Where("email=? OR username=?", req.Email, req.Username).Count(&count)
	if count > 0 {
		return c.Status(http.StatusConflict).JSON(model.ApiResponse{Success:false,Message:"email atau username sudah terdaftar"})
	}
	hashed, _ := hashPassword(req.Password)
	u := &model.User{Username:req.Username, Email:req.Email, Password:hashed, FullName:req.FullName, Role:"bidan", IsActive:true}
	if err := h.db.Create(u).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success:false,Message:"gagal simpan pengguna"})
	}
	return c.Status(http.StatusCreated).JSON(model.ApiResponse{Success:true,Message:"Pendaftaran berhasil",Data:u})
}

func (h *Handlers) DashboardStats(c *fiber.Ctx) error {
	var active, thisMo, highR int64
	now := time.Now()
	fd := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	ld := fd.AddDate(0, 1, 0).Add(-time.Second)

	h.db.Model(&model.Patient{}).Where("status='aktif'").Count(&active)
	h.db.Model(&model.Patient{}).Where("lmp_date BETWEEN ? AND ?", fd, ld).Count(&thisMo)
	h.db.Model(&model.Patient{}).Where("has_hypertension=? OR has_diabetes=?", true, true).Count(&highR)

	return c.JSON(model.ApiResponse{Success:true,Message:"stats",Data:model.DashboardStats{
		TotalActivePatients:active,PregnantThisMonth:thisMo,HighRiskPatients:highR,AvgVisitComplianceRate:85.5,
	}})
}

func (h *Handlers) ListPasien(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page","1"))
	limit, _ := strconv.Atoi(c.Query("limit","20"))
	status := c.Query("status","")
	if page<1 { page=1 }
	if limit<1 || limit>100 { limit=20 }

	var items []model.Patient
	var total int64
	q := h.db.Model(&model.Patient{})
	if status!="" { q = q.Where("status=?",status) }
	q.Count(&total)
	offset := (page-1)*limit
	q.Order("created_at DESC").Offset(offset).Limit(limit).Find(&items)

	tp := int(total)/limit
	if int(total)%limit!=0 { tp++ }
	return c.JSON(model.ApiResponse{Success:true,Message:"ok",Data:map[string]any{
		"items":items,"page":page,"limit":limit,"total_count":total,"total_pages":tp,
	}})
}

func (h *Handlers) CreatePasien(c *fiber.Ctx) error {
	var req model.CreatePatientRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success:false,Message:"invalid body"})
	}
	bd,_ := parseDate(req.BirthDate)
	lmd,_ := parseDate(req.LMPDate)
	p := &model.Patient{
		NIK:req.NIK,FullName:req.FullName,BirthDate:bd,Phone:req.Phone,Address:req.Address,
		EmergencyContact:req.EmergencyContact,EmergencyPhone:req.EmergencyPhone,
		Gravida:req.Gravida,Para:req.Para,Hypertension:req.Hypertension,Diabetes:req.Diabetes,
		BloodType:req.BloodType,LMPDate:toTimePtr(lmd),Status:"aktif",
	}
	if p.LMPDate!=nil && !p.LMPDate.IsZero() {
		p.HPL = new(time.Time); *p.HPL = calcHPL(*p.LMPDate)
		days := int32(calcAgeDays(*p.LMPDate))
		p.PregnancyDays = &days
		tri := int16((days / 70) + 1)
		if tri < 1 { tri = 1 }
		if tri > 3 { tri = 3 }
		p.Trimester = &tri
	}
	if err := h.db.Create(p).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success:false,Message:"gagal simpan"})
	}
	return c.Status(http.StatusCreated).JSON(model.ApiResponse{Success:true,Message:"pasien created",Data:p})
}

func (h *Handlers) UpdatePasien(c *fiber.Ctx) error {
	id,_ := strconv.ParseInt(c.Params("id"),10,64)
	var p model.Patient
	if err := h.db.First(&p,id).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success:false,Message:"not found"})
	}
	var req model.UpdatePatientRequest
	c.BodyParser(&req)
	if v:=req.NIK;v!=nil { p.NIK=*v }
	if v:=req.FullName;v!=nil { p.FullName=*v }
	if v:=req.BirthDate;v!=nil && *v!="" { bd,_:=parseDate(*v); p.BirthDate=bd }
	if v:=req.Phone;v!=nil { p.Phone=*v }
	if v:=req.Address;v!=nil { p.Address=*v }
	if v:=req.EmergencyContact;v!=nil { p.EmergencyContact=*v }
	if v:=req.EmergencyPhone;v!=nil { p.EmergencyPhone=*v }
	if v:=req.Gravida;v!=nil { p.Gravida=*v }
	if v:=req.Para;v!=nil { p.Para=*v }
	if v:=req.Hypertension;v!=nil { p.Hypertension=*v }
	if v:=req.Diabetes;v!=nil { p.Diabetes=*v }
	if v:=req.BloodType;v!=nil { p.BloodType=*v }
	if v:=req.LMPDate;v!=nil && *v!="" {
		d,_:=parseDate(*v); p.LMPDate=toTimePtr(d)
		if p.LMPDate!=nil && !p.LMPDate.IsZero() {
			p.HPL=new(time.Time);*p.HPL=calcHPL(*p.LMPDate)
			days := int32(calcAgeDays(*p.LMPDate))
			p.PregnancyDays = &days
			tri := int16((days / 70) + 1)
			if tri < 1 { tri = 1 }
			if tri > 3 { tri = 3 }
			p.Trimester = &tri
		}
	}
	if err := h.db.Save(&p).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success:false,Message:"gagal update"})
	}
	return c.JSON(model.ApiResponse{Success:true,Message:"updated",Data:p})
}

func (h *Handlers) DeletePasien(c *fiber.Ctx) error {
	id,_ := strconv.ParseInt(c.Params("id"),10,64)
	var p model.Patient
	if err := h.db.First(&p,id).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success:false,Message:"not found"})
	}
	if err := h.db.Delete(&p,id).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success:false,Message:"gagal hapus"})
	}
	return c.JSON(model.ApiResponse{Success:true,Message:"deleted",Data:nil})
}

func (h *Handlers) GetMonitoringANC(c *fiber.Ctx) error {
	pid,_ := strconv.ParseInt(c.Params("id"),10,64)
	var recs []model.MonitoringANC
	if err := h.db.Where("patient_id=?",pid).Order("visit_date DESC").Find(&recs).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success:false,Message:"gagal ambil"})
	}
	return c.JSON(model.ApiResponse{Success:true,Message:"ok",Data:recs})
}

func (h *Handlers) CreateMonitoringANC(c *fiber.Ctx) error {
	pid,_ := strconv.ParseInt(c.Params("id"),10,64)
	var req model.CreateANCVisitRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success:false,Message:"invalid body"})
	}
	vd,_ := parseDate(req.VisitDate)
	r := &model.MonitoringANC{PatientID:pid,VisitDate:vd,GestationalWeek:req.GestationalWeek,
		BloodPressureSyst:req.BloodPressureSyst,BloodPressureDiast:req.BloodPressureDiast,RBU:req.RBU,
		HeartRate:req.HeartRate,Temperature:req.Temperature,RespiratoryRate:req.RespiratoryRate,
		SpO2:req.SpO2,DJJ:req.DJJ,Symptoms:req.Symptoms,Notes:req.Notes,
		Fever:req.Fever,Headache:req.Headache,Edema:req.Edema,VaccinationTT:req.VaccinationTT,
		TetanusToxoidDone:req.TetanusToxoidDone,Complications:req.Complications,Recommendation:req.Recommendation,
	}
	if req.UterineHeight!=0 { r.UterineHeight=&req.UterineHeight }
	if req.HbLevel!=0 { r.HbLevel=&req.HbLevel }
	if req.FetalHeartRate!=0 { r.FetalHeartRate=&req.FetalHeartRate }
	if err := h.db.Create(r).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success:false,Message:"gagal simpan: "+err.Error()})
	}
	return c.Status(http.StatusCreated).JSON(model.ApiResponse{Success:true,Message:"saved",Data:r})
}
