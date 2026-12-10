package service

import (
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"maternalcare-api/internal/model"
)

type AuthService struct {
	db         *gorm.DB
	jwtSecret  []byte
	expireHour int
}

func NewAuthService(db *gorm.DB, jwtSecret string, expireHour int) *AuthService {
	return &AuthService{
		db:         db,
		jwtSecret:  []byte(jwtSecret),
		expireHour: expireHour,
	}
}

// Register creates a new user with hashed password.
func (s *AuthService) Register(req model.RegisterRequest) (*model.User, error) {
	var existing model.User
	if err := s.db.Where("email = ?", req.Email).First(&existing).Error; err == nil {
		return nil, fmt.Errorf("email sudah terdaftar")
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("gagal meng-hash password: %w", err)
	}

	user := &model.User{
		Username:  req.Username,
		Email:     req.Email,
		Password:  string(hashed),
		FullName:  req.FullName,
		Role:      req.Role,
		IsActive:  true,
		CreatedAt: time.Now(),
	}

	if user.Role == "" {
		user.Role = "bidan"
	}

	if err := s.db.Create(user).Error; err != nil {
		return nil, fmt.Errorf("gagal menyimpan pengguna: %w", err)
	}

	return user, nil
}

// Login authenticates email/password and returns a JWT token.
func (s *AuthService) Login(email, password string) (*model.LoginResponse, error) {
	var user model.User
	if err := s.db.Where("email = ? AND is_active = ?", email, true).First(&user).Error; err != nil {
		return nil, fmt.Errorf("email atau password salah")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, fmt.Errorf("email atau password salah")
	}

	token, err := generateJWT(user.ID, user.Email, user.Role, s.jwtSecret, s.expireHour)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat token: %w", err)
	}

	return &model.LoginResponse{
		Token: token,
		User: model.UserInfo{
			ID:    user.ID,
			Name:  user.FullName,
			Email: user.Email,
			Role:  user.Role,
		},
	}, nil
}

// GetUserByID retrieves a user by their ID.
func (s *AuthService) GetUserByID(id int64) (*model.User, error) {
	var user model.User
	if err := s.db.First(&user, id).Error; err != nil {
		return nil, fmt.Errorf("pengguna tidak ditemukan")
	}
	return &user, nil
}

func init() {
	_ = time.Second // ensure time import is used for linting compatibility
}
