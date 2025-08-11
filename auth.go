
// --- auth.go ---
package main

import (
	"errors"
	
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

var jwtSecret = []byte("replace-with-secure-secret")

func init() {
	if s := os.Getenv("JWT_SECRET"); s != "" {
		jwtSecret = []byte(s)
	}
}

func CreateToken(adminID uint, ttl time.Duration) (string, error) {
	claims := jwt.MapClaims{
		"admin_id": adminID,
		"exp":      time.Now().Add(ttl).Unix(),
	}

t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString(jwtSecret)
}

func ParseToken(tokenStr string) (uint, error) {
	tok, err := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
		return jwtSecret, nil
	})
	if err != nil || !tok.Valid {
		return 0, errors.New("invalid token")
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return 0, errors.New("bad claims")
	}
	if idf, ok := claims["admin_id"].(float64); ok {
		return uint(idf), nil
	}
	return 0, errors.New("bad claims")
}



func SetAdminPassword(db *gorm.DB, adminID uint, plain string) error {
	h, err := HashPassword(plain)
	if err != nil {
		return err
	}
	ap := AuthPassword{AdminID: adminID, PasswordHash: h}
	return db.Create(&ap).Error
}

// GetLatestPasswordForAdmin returns the latest password record for an admin.
func GetLatestPasswordForAdmin(db *gorm.DB, adminID uint) (*AuthPassword, error) {
	var ap AuthPassword
	if err := db.Where("admin_id = ?", adminID).Order("created_at desc").First(&ap).Error; err != nil {
		return nil, err
	}
	return &ap, nil
}

// AuthenticateAdmin verifies username/password using the AuthPassword table.
// Returns the AdminUser on success or error.
func AuthenticateAdmin(db *gorm.DB, username, plain string) (*AdminUser, error) {
	var u AdminUser
	if err := db.Where("username = ?", username).First(&u).Error; err != nil {
		return nil, err // not found
	}

	ap, err := GetLatestPasswordForAdmin(db, u.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("no password set for user")
		}
		return nil, err
	}

	if ok := CheckPasswordHash(plain,ap.PasswordHash); !ok {
		return nil, errors.New("invalid credentials")
	}
	return &u, nil
}