package main

import (
	"time"

	"gorm.io/gorm"
)

type AdminUser struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Username  string    `gorm:"uniqueIndex;size:200" json:"userName"`
	CreatedAt time.Time `json:"createdAt"`
}

// note: keep tags compatible with GORM
type Category struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"uniqueIndex;size:200" json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Dish represents a detailed dish entity, including image path from MinIO
type Dish struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	ImageKey    *string   `json:"imagePath" gorm:"size:420"` // Path to image in MinIO
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Price       float64   `json:"price"`
	OrderId     *uint     `json:"orderId"` // for eager loading
}
type Deal struct {
	ID uint `gorm:"primaryKey" json:"id"`

	Coupon   string  `json:"coupon"`
	Discount float64 `json:"discount"`
}
type MenuItem struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Active     bool      `json:"active"`
	Name       string    `json:"name"`
	CategoryID *uint     `json:"categoryID"`
	Category   *Category `gorm:"foreignKey:CategoryID" json:"category"`
	DishID     *uint     `json:"dishID"`
	Dish       *Dish     `gorm:"foreignKey:DishID" json:"dish"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
type OrderDish struct {
	Name     string  `json:"name"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
}

type Order struct {
	OrderId    uint      `gorm:"primaryKey" json:"id"`
	Total      float64   `json:"total"`
	Status     string    `json:"status"`
	Address    string    `json:"address"`
	Lat        float64   `json:"lat"`
	Lng        float64   `json:"lng"`
	CreatedAt  time.Time `json:"createdAt"`
	DishesJSON string    `gorm:"type:json" json:"dishes"` // store serialized JSON
}
type ImageAsset struct {
	ID          uint   `gorm:"primaryKey"`
	ObjectKey   string `gorm:"uniqueIndex;size:255"` // e.g., "<sha256>.jpg"
	Bucket      string `gorm:"size:120"`
	SHA256Hex   string `gorm:"size:64;uniqueIndex"`
	DHash       string `gorm:"size:16;index"` // perceptual hash
	ContentType string `gorm:"size:60"`
	Width       int
	Height      int
	CreatedAt   time.Time
}
type AuthPassword struct {
	ID           uint   `gorm:"primaryKey"`
	AdminID      uint   `gorm:"index;not null"`    // FK to AdminUser.ID
	PasswordHash string `gorm:"size:255;not null"` // bcrypt hash
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func MigrateDB(db *gorm.DB) {
	db.AutoMigrate(&Category{}, &Order{}, &Dish{},
		&MenuItem{}, &AdminUser{}, &ImageAsset{},
		&AuthPassword{}, &Deal{})
}
