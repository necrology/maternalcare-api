package handler

// Password management.
//
// The system never stores a readable password, so a patient who forgets theirs
// cannot have it "shown" to them. Instead a midwife resets it: the server
// generates a one-time temporary password, returns it to the caller exactly
// once, and stores only its bcrypt hash. After the response is rendered there
// is no way to recover that string again.

import (
	"crypto/rand"
	"math/big"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"

	"maternalcare-api/internal/model"
)

// temporaryPasswordAlphabet avoids look-alike characters (0/O, 1/l/I) because
// these passwords get read aloud or written on paper.
const temporaryPasswordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// generateTemporaryPassword returns a random password of the requested length.
func generateTemporaryPassword(length int) (string, error) {
	if length < 8 {
		length = 8
	}
	max := big.NewInt(int64(len(temporaryPasswordAlphabet)))
	var sb strings.Builder
	sb.Grow(length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(temporaryPasswordAlphabet[n.Int64()])
	}
	return sb.String(), nil
}

// ResetPatientPassword lets staff issue a new temporary password for the
// account linked to a patient. It is deliberately restricted to staff: a
// patient changing their own password is a different flow that requires the
// current password to be supplied.
func (h *Handlers) ResetPatientPassword(c *fiber.Ctx) error {
	if _, _, role := CurrentUser(c); !isStaff(role) {
		return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "akses ditolak"})
	}

	pid, err := c.ParamsInt("id")
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "id tidak valid"})
	}

	var patient model.Patient
	if err := h.db.First(&patient, pid).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "pasien tidak ditemukan"})
	}
	if patient.UserID == nil {
		return c.Status(http.StatusConflict).JSON(model.ApiResponse{
			Success: false,
			Message: "pasien ini belum memiliki akun aplikasi; minta pasien mendaftar lewat aplikasi Android terlebih dahulu",
		})
	}

	var user model.User
	if err := h.db.First(&user, *patient.UserID).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "akun pasien tidak ditemukan"})
	}

	temp, err := generateTemporaryPassword(10)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal membuat sandi"})
	}
	hashed, err := hashPassword(temp)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal menyimpan sandi"})
	}

	if err := h.db.Model(&model.User{}).
		Where("id = ?", user.ID).
		Update("password_hash", hashed).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal menyimpan sandi"})
	}

	// Returned exactly once. Only the hash is persisted, so this value cannot
	// be retrieved again by any later request.
	return c.JSON(model.ApiResponse{
		Success: true,
		Message: "Sandi sementara dibuat. Catat sekarang — tidak akan ditampilkan lagi.",
		Data: fiber.Map{
			"patient_id":   patient.ID,
			"patient_name": patient.FullName,
			"email":        user.Email,
			"password":     temp,
		},
	})
}

// ChangeOwnPassword lets a signed-in user replace their own password, proving
// they know the current one. This is the counterpart to the staff reset and
// is what lets a patient replace a temporary password after using it.
func (h *Handlers) ChangeOwnPassword(c *fiber.Ctx) error {
	userID, _, _ := CurrentUser(c)

	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "invalid body"})
	}
	if len(req.NewPassword) < 8 {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "sandi baru minimal 8 karakter"})
	}

	var user model.User
	if err := h.db.First(&user, userID).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "pengguna tidak ditemukan"})
	}
	if !checkPassword(user.Password, req.CurrentPassword) {
		return c.Status(http.StatusUnauthorized).JSON(model.ApiResponse{Success: false, Message: "sandi saat ini salah"})
	}

	hashed, err := hashPassword(req.NewPassword)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal menyimpan sandi"})
	}
	if err := h.db.Model(&model.User{}).Where("id = ?", user.ID).
		Update("password_hash", hashed).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(model.ApiResponse{Success: false, Message: "gagal menyimpan sandi"})
	}

	return c.JSON(model.ApiResponse{Success: true, Message: "Sandi berhasil diubah"})
}
