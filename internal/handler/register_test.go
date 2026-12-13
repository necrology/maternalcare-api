package handler_test

// Tests for patient registration.
//
// Registration touches two tables (users + patients). The interesting cases are
// the failure paths: a duplicate email must not leave a half-created patient,
// and a generated NIK must be usable when the client supplies none.

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"maternalcare-api/internal/handler"
	"maternalcare-api/internal/model"
)

func newRegisterApp(t *testing.T, db *gorm.DB) *fiber.App {
	t.Helper()
	h := handler.New(db, "test-secret", 24)
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Post("/auth/register", h.Register)
	return app
}

func postRegister(t *testing.T, app *fiber.App, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest("POST", "/auth/register", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	out := decode(t, readBody(t, resp))
	return resp.StatusCode, out
}

func TestRegisterCreatesLinkedPatient(t *testing.T) {
	db := newDB(t)
	app := newRegisterApp(t, db)

	status, out := postRegister(t, app, map[string]any{
		"email":     "baru@example.local",
		"password":  "rahasia123",
		"full_name": "Ibu Baru",
		"role":      "pasien",
		"lmp_date":  "2026-05-01",
	})
	if status != 201 {
		t.Fatalf("status = %d, want 201 (body=%v)", status, out)
	}

	var user model.User
	if err := db.Where("email = ?", "baru@example.local").First(&user).Error; err != nil {
		t.Fatalf("user not created: %v", err)
	}
	if user.Role != "pasien" {
		t.Fatalf("role = %q, want pasien", user.Role)
	}

	var patient model.Patient
	if err := db.Where("user_id = ?", user.ID).First(&patient).Error; err != nil {
		t.Fatalf("patient not linked to user: %v", err)
	}
	if patient.FullName != "Ibu Baru" {
		t.Fatalf("patient name = %q", patient.FullName)
	}
	if patient.NIK == "" {
		t.Fatal("patient has no NIK")
	}
}

func TestRegisterDoesNotStorePlaintextPassword(t *testing.T) {
	db := newDB(t)
	app := newRegisterApp(t, db)

	const password = "rahasia123"
	if status, out := postRegister(t, app, map[string]any{
		"email": "hash@example.local", "password": password,
		"full_name": "Uji Hash", "role": "pasien",
	}); status != 201 {
		t.Fatalf("status = %d (body=%v)", status, out)
	}

	var user model.User
	if err := db.Where("email = ?", "hash@example.local").First(&user).Error; err != nil {
		t.Fatalf("user not created: %v", err)
	}
	if user.Password == password {
		t.Fatal("password stored in plaintext")
	}
	if !strings.HasPrefix(user.Password, "$2") {
		t.Fatalf("password is not a bcrypt hash: %q", user.Password)
	}
}

func TestDuplicateEmailIsRejectedWithoutSideEffects(t *testing.T) {
	db := newDB(t)
	app := newRegisterApp(t, db)

	body := map[string]any{
		"email": "dobel@example.local", "password": "rahasia123",
		"full_name": "Pertama", "role": "pasien",
	}
	if status, out := postRegister(t, app, body); status != 201 {
		t.Fatalf("first registration status = %d (body=%v)", status, out)
	}

	// Same email, different name: must conflict.
	body["full_name"] = "Kedua"
	status, out := postRegister(t, app, body)
	if status != 409 {
		t.Fatalf("duplicate status = %d, want 409 (body=%v)", status, out)
	}

	var users int64
	db.Model(&model.User{}).Where("email = ?", "dobel@example.local").Count(&users)
	if users != 1 {
		t.Fatalf("users with duplicate email = %d, want 1", users)
	}
	var patients int64
	db.Model(&model.Patient{}).Where("full_name IN ?", []string{"Pertama", "Kedua"}).Count(&patients)
	if patients != 1 {
		t.Fatalf("patients = %d, want 1 — the rejected registration left a row behind", patients)
	}
}

func TestRegisterWithoutNIKGeneratesOne(t *testing.T) {
	db := newDB(t)
	app := newRegisterApp(t, db)

	// Two registrations with no NIK must not collide on the unique column.
	for _, email := range []string{"tanpanik1@example.local", "tanpanik2@example.local"} {
		if status, out := postRegister(t, app, map[string]any{
			"email": email, "password": "rahasia123", "full_name": email, "role": "pasien",
		}); status != 201 {
			t.Fatalf("%s status = %d (body=%v)", email, status, out)
		}
	}

	var patients []model.Patient
	db.Find(&patients)
	if len(patients) != 2 {
		t.Fatalf("patients = %d, want 2", len(patients))
	}
	seen := map[string]bool{}
	for _, p := range patients {
		if p.NIK == "" {
			t.Fatal("empty NIK")
		}
		if len(p.NIK) > 16 {
			t.Fatalf("NIK %q exceeds the 16-char column", p.NIK)
		}
		if seen[p.NIK] {
			t.Fatalf("duplicate generated NIK %q", p.NIK)
		}
		seen[p.NIK] = true
	}
}

func TestStaffRegistrationDoesNotCreatePatient(t *testing.T) {
	db := newDB(t)
	app := newRegisterApp(t, db)

	if status, out := postRegister(t, app, map[string]any{
		"email": "bidan@example.local", "password": "rahasia123",
		"full_name": "Bidan Uji", "role": "bidan",
	}); status != 201 {
		t.Fatalf("status = %d (body=%v)", status, out)
	}

	var patients int64
	db.Model(&model.Patient{}).Count(&patients)
	if patients != 0 {
		t.Fatalf("patients = %d, want 0 for a staff account", patients)
	}
}
