package handler_test

// Tests for the access-control rules that decide who may read a patient's data.
//
// These exercise the real middleware and handlers against an injected identity,
// so a regression in the role gate fails here rather than only showing up as a
// privacy leak in production.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"maternalcare-api/internal/handler"
	"maternalcare-api/internal/model"
)

// newApp builds a Fiber app whose routes run behind a middleware that injects a
// fixed identity, bypassing JWT while still exercising the handler's own role
// checks (which read ctx.Locals via CurrentUser).
func newApp(t *testing.T, db *gorm.DB, userID int64, role string) *fiber.App {
	t.Helper()
	h := handler.New(db, "test-secret", 24)
	app := fiber.New(fiber.Config{DisableStartupMessage: true})

	asUser := func(c *fiber.Ctx) error {
		c.Locals("userID", userID)
		c.Locals("email", "test@example.local")
		c.Locals("role", role)
		return c.Next()
	}

	app.Get("/pasien", asUser, h.ListPasien)
	app.Get("/pasien/:id", asUser, h.GetPasien)
	app.Get("/pasien/:id/monitoring", asUser, h.GetMonitoringANC)
	app.Get("/monitoring/overview", asUser, h.MonitoringOverview)
	return app
}

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	// A unique DSN per test: the shared-cache in-memory form would otherwise
	// keep rows alive between tests and trip the NIK unique index.
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.Patient{}, &model.MonitoringANC{}, &model.User{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// seedTwoPatients creates one patient owned by a pasien account (userID 10) and
// a second, unrelated patient (userID 20) that must stay invisible to them.
func seedTwoPatients(t *testing.T, db *gorm.DB) (mine int64, theirs int64) {
	t.Helper()
	lmp := time.Now().AddDate(0, 0, -203)
	ownerA, ownerB := int64(10), int64(20)

	a := model.Patient{
		UserID: &ownerA, NIK: "3201010101010001", FullName: "Pasien Sendiri",
		LMPDate: &lmp, Gravida: 2, Para: 1, Status: "aktif",
	}
	b := model.Patient{
		UserID: &ownerB, NIK: "3201010101010002", FullName: "Pasien Lain",
		LMPDate: &lmp, Gravida: 1, Para: 0, Status: "aktif",
	}
	if err := db.Create(&a).Error; err != nil {
		t.Fatalf("seed a: %v", err)
	}
	if err := db.Create(&b).Error; err != nil {
		t.Fatalf("seed b: %v", err)
	}
	return a.ID, b.ID
}

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode response: %v (body=%s)", err, body)
	}
	return out
}

func TestPatientOnlySeesOwnRecord(t *testing.T) {
	db := newDB(t)
	mine, theirs := seedTwoPatients(t, db)
	app := newApp(t, db, 10, "pasien")

	resp, err := app.Test(httptest.NewRequest("GET", "/pasien?limit=100", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body := decode(t, readBody(t, resp))
	data, _ := body["data"].(map[string]any)
	items, _ := data["items"].([]any)

	if len(items) != 1 {
		t.Fatalf("patient saw %d records, want exactly 1", len(items))
	}
	got := items[0].(map[string]any)
	if int64(got["id"].(float64)) != mine {
		t.Fatalf("patient saw record id %v, want their own %d", got["id"], mine)
	}
	for _, it := range items {
		if int64(it.(map[string]any)["id"].(float64)) == theirs {
			t.Fatal("patient can see another patient's record")
		}
	}
}

func TestPatientCannotReadAnotherPatientsMonitoring(t *testing.T) {
	db := newDB(t)
	_, theirs := seedTwoPatients(t, db)
	app := newApp(t, db, 10, "pasien")

	resp, err := app.Test(httptest.NewRequest("GET", "/pasien/"+itoa(theirs)+"/monitoring", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d, want 403 (akses ditolak)", resp.StatusCode)
	}
}

func TestPatientCannotReadAnotherPatientsDetail(t *testing.T) {
	db := newDB(t)
	_, theirs := seedTwoPatients(t, db)
	app := newApp(t, db, 10, "pasien")

	resp, err := app.Test(httptest.NewRequest("GET", "/pasien/"+itoa(theirs), nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
}

func TestPatientCannotOpenMonitoringOverview(t *testing.T) {
	db := newDB(t)
	seedTwoPatients(t, db)
	app := newApp(t, db, 10, "pasien")

	resp, err := app.Test(httptest.NewRequest("GET", "/monitoring/overview", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d, want 403 — overview is staff-only", resp.StatusCode)
	}
}

func TestStaffSeesEveryPatient(t *testing.T) {
	db := newDB(t)
	seedTwoPatients(t, db)

	for _, role := range []string{"bidan", "dokter", "admin"} {
		app := newApp(t, db, 99, role)
		resp, err := app.Test(httptest.NewRequest("GET", "/pasien?limit=100", nil), -1)
		if err != nil {
			t.Fatalf("%s request: %v", role, err)
		}
		body := decode(t, readBody(t, resp))
		data, _ := body["data"].(map[string]any)
		items, _ := data["items"].([]any)
		if len(items) != 2 {
			t.Fatalf("%s saw %d patients, want 2", role, len(items))
		}
	}
}

func TestStaffCanReadAnyPatientsMonitoring(t *testing.T) {
	db := newDB(t)
	_, theirs := seedTwoPatients(t, db)
	app := newApp(t, db, 99, "bidan")

	resp, err := app.Test(httptest.NewRequest("GET", "/pasien/"+itoa(theirs)+"/monitoring", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("bidan status = %d, want 200", resp.StatusCode)
	}
}

func TestUnauthenticatedRequestIsRejected(t *testing.T) {
	db := newDB(t)
	h := handler.New(db, "test-secret", 24)
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/pasien", h.RequireAuth, h.ListPasien)

	for _, header := range []string{"", "Bearer ", "Bearer not-a-jwt"} {
		req := httptest.NewRequest("GET", "/pasien", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		if resp.StatusCode != 401 {
			t.Fatalf("Authorization=%q status = %d, want 401", header, resp.StatusCode)
		}
	}
}

// itoa avoids importing strconv in every test body.
func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := v < 0
	if neg {
		v = -v
	}
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// readBody drains an HTTP response body; app.Test returns a net/http response.
func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return out
}
