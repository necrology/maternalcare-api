package handler

import (
	"net/http"

	"github.com/gofiber/fiber/v2"

	"maternalcare-api/internal/model"
)

// Me returns the profile of the authenticated user.
func (h *Handlers) Me(c *fiber.Ctx) error {
	userID, _, _ := CurrentUser(c)
	var user model.User
	if err := h.db.First(&user, userID).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "pengguna tidak ditemukan"})
	}
	return c.JSON(model.ApiResponse{
		Success: true,
		Message: "ok",
		Data: fiber.Map{
			"id":        user.ID,
			"username":  user.Username,
			"email":     user.Email,
			"full_name": user.FullName,
			"role":      user.Role,
			"is_active": user.IsActive,
		},
	})
}

// GetPasien returns one patient by id.
func (h *Handlers) GetPasien(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(model.ApiResponse{Success: false, Message: "id tidak valid"})
	}
	// Staff may read any patient; a pasien account only their own record.
	// Without this gate any signed-in patient could enumerate ids and read
	// every other patient's identity and medical history.
	if !h.canAccessPatient(c, int64(id)) {
		return c.Status(http.StatusForbidden).JSON(model.ApiResponse{Success: false, Message: "akses ditolak"})
	}
	var p model.Patient
	if err := h.db.First(&p, id).Error; err != nil {
		return c.Status(http.StatusNotFound).JSON(model.ApiResponse{Success: false, Message: "pasien tidak ditemukan"})
	}
	refreshPregnancy(&p)
	return c.JSON(model.ApiResponse{Success: true, Message: "ok", Data: p})
}
