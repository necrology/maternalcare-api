package handler_test

// Tests for password management.
//
// The security-relevant properties are: only staff may reset someone else's
// password, the temporary password is returned once and stored only as a hash,
// and a password change requires the current password.

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"maternalcare-api/internal/handler"
	"maternalcare-api/internal/model"
)

func newPasswordApp(t *testing.T, db *gorm.DB, userID int64, role string) *fiber.App {
	t.Helper()
	h := handler.New(db, "test-secret", 24)
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	asUser := func(c *fiber.Ctx) error {
		c.Locals("userID", userID)
		c.Locals("email", "test@example.local")
		c.Locals("role", role)
		return c.Next()
	}
	app.Post("/pasien/:id/reset-password", asUser, h.ResetPatientPassword)
	app.Put("/auth/password", asUser, h.ChangeOwnPassword)
	return app
}

// seedPatientWithAccount creates a user + linked patient and returns both ids.
func seedPatientWithAccount(t *testing.T, db *gorm.DB, email, password string) (userID, patientID int64) {
	t.Helper()
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	u := model.User{Username: email, Email: email, Password: string(hashed), FullName: "Pasien Uji", Role: "pasien", IsActive: true}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	p := model.Patient{UserID: &u.ID, NIK: "32010101010199" + email[:2], FullName: "Pasien Uji", Status: "aktif"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("seed patient: %v", err)
	}
	return u.ID, p.ID
}

// bcryptMatches reports whether plaintext matches a bcrypt hash.
func bcryptMatches(hash, plaintext string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plaintext)) == nil
}

func TestResetPasswordRequiresStaff(t *testing.T) {
	db := newDB(t)
	_, patientID := seedPatientWithAccount(t, db, "aa@example.local", "Rahasia123")
	app := newPasswordApp(t, db, 999, "pasien")

	req := httptest.NewRequest("POST", "/pasien/"+itoa(patientID)+"/reset-password", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d, want 403 — a patient must not reset passwords", resp.StatusCode)
	}
}

func TestResetPasswordReturnsTemporaryPasswordOnce(t *testing.T) {
	db := newDB(t)
	userID, patientID := seedPatientWithAccount(t, db, "bb@example.local", "Rahasia123")
	app := newPasswordApp(t, db, 42, "bidan")

	req := httptest.NewRequest("POST", "/pasien/"+itoa(patientID)+"/reset-password", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body := decode(t, readBody(t, resp))
	data, _ := body["data"].(map[string]any)
	temp, _ := data["password"].(string)
	if len(temp) < 8 {
		t.Fatalf("temporary password too short: %q", temp)
	}

	// The new password must actually work for sign-in.
	var user model.User
	if err := db.First(&user, userID).Error; err != nil {
		t.Fatalf("load user: %v", err)
	}
	if !bcryptMatches(user.Password, temp) {
		t.Fatal("temporary password does not match the stored hash")
	}

	// And it must not be stored in readable form.
	if user.Password == temp {
		t.Fatal("password stored in plaintext")
	}

	// A second reset returns a different password; the old one is gone.
	req2 := httptest.NewRequest("POST", "/pasien/"+itoa(patientID)+"/reset-password", nil)
	resp2, err := app.Test(req2, -1)
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	body2 := decode(t, readBody(t, resp2))
	data2, _ := body2["data"].(map[string]any)
	temp2, _ := data2["password"].(string)
	if temp2 == temp {
		t.Fatal("second reset reused the same password")
	}
}

func TestResetPasswordWithoutLinkedAccount(t *testing.T) {
	db := newDB(t)
	// Patient with no user_id: midwife-registered, never signed up in the app.
	p := model.Patient{NIK: "3201010101019999", FullName: "Belum Punya Akun", Status: "aktif"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("seed patient: %v", err)
	}
	app := newPasswordApp(t, db, 42, "bidan")

	req := httptest.NewRequest("POST", "/pasien/"+itoa(p.ID)+"/reset-password", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 409 {
		t.Fatalf("status = %d, want 409 with an explanation", resp.StatusCode)
	}
}

func TestChangeOwnPasswordRequiresCurrentPassword(t *testing.T) {
	db := newDB(t)
	userID, _ := seedPatientWithAccount(t, db, "cc@example.local", "Rahasia123")
	app := newPasswordApp(t, db, userID, "pasien")

	body := map[string]any{"current_password": "salah", "new_password": "SandiBaru123"}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("PUT", "/auth/password", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 401 {
		t.Fatalf("status = %d, want 401 for a wrong current password", resp.StatusCode)
	}
}

func TestChangeOwnPasswordSucceedsWithCorrectCurrent(t *testing.T) {
	db := newDB(t)
	userID, _ := seedPatientWithAccount(t, db, "dd@example.local", "Rahasia123")
	app := newPasswordApp(t, db, userID, "pasien")

	body := map[string]any{"current_password": "Rahasia123", "new_password": "SandiBaru123"}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("PUT", "/auth/password", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var user model.User
	if err := db.First(&user, userID).Error; err != nil {
		t.Fatalf("load user: %v", err)
	}
	if !bcryptMatches(user.Password, "SandiBaru123") {
		t.Fatal("new password not stored")
	}
	if bcryptMatches(user.Password, "Rahasia123") {
		t.Fatal("old password still valid")
	}
}

func TestChangeOwnPasswordRejectsShortPassword(t *testing.T) {
	db := newDB(t)
	userID, _ := seedPatientWithAccount(t, db, "ee@example.local", "Rahasia123")
	app := newPasswordApp(t, db, userID, "pasien")

	body := map[string]any{"current_password": "Rahasia123", "new_password": "pendek"}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("PUT", "/auth/password", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 400 {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}
