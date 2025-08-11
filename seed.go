// --- seed.go ---
package main

import (
	"gorm.io/gorm"
)

func SeedAdminUser(db *gorm.DB) {
	const defaultUsername = "admin"
	const defaultPassword = "admin" // change in production or read from env

	var count int64
	db.Model(&AdminUser{}).Where("username = ?", defaultUsername).Count(&count)
	if count > 0 {
		Logger.Info("admin user already exists, skipping seed")
		return
	}

	admin := AdminUser{
		Username: defaultUsername,
	}
	if err := db.Create(&admin).Error; err != nil {
		Logger.Fatal("failed to seed admin user", "error", err)
	}

	// set password (hashed)
	if err := SetAdminPassword(db, admin.ID, defaultPassword); err != nil {
		Logger.Fatal("failed to set admin password", "error", err)
	}
	Logger.Info("seeded default admin user", "username", defaultUsername)
}
