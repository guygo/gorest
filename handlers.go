// --- handlers.go ---
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/minio/minio-go/v7"
	"gorm.io/gorm"
)

func AdminChangePassword(c *gin.Context, db *gorm.DB) {
	// AdminAuthCookieMiddleware should have set admin_id in context
	adminIDv, _ := c.Get("admin_id")
	adminID := adminIDv.(uint)

	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "bad request"})
		return
	}

	// Verify current password
	ap, err := GetLatestPasswordForAdmin(db, adminID)
	if err != nil {
		c.JSON(500, gin.H{"error": "no password"})
		return
	}
	if ok := CheckPasswordHash(body.Current, ap.PasswordHash); !ok {
		c.JSON(401, gin.H{"error": "invalid current password"})
		return
	}

	if err := SetAdminPassword(db, adminID, body.New); err != nil {
		c.JSON(500, gin.H{"error": "failed to set password"})
		return
	}
	c.JSON(200, gin.H{"message": "password changed"})
}

// Admin login — sets an HttpOnly cookie
func AdminLogin(c *gin.Context, db *gorm.DB) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.BindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request"})
		return
	}
	user, err := AuthenticateAdmin(db, body.Username, body.Password)
	if err != nil {
		Logger.Warn("admin login failed", "username", body.Username, "error", err)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	// token TTL — 7 days
	token, err := CreateToken(user.ID, 7*24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token failure"})
		return
	}
	// set cookie
	c.SetCookie("auth_token", token, int(7*24*time.Hour.Seconds()), "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

func AdminLogout(c *gin.Context) {
	// clear cookie by setting expiration in the past
	c.SetCookie("auth_token", "", -1, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

func AdminMe(c *gin.Context, db *gorm.DB) {
	// try cookie first — if present and valid, return basic admin info
	cookie, err := c.Cookie("auth_token")
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}
	id, err := ParseToken(cookie)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}
	var u AdminUser
	if err := db.First(&u, id).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": u.ID, "username": u.Username})
}

// GET /api/menu (public)
func GetMenu(c *gin.Context, db *gorm.DB) {
	var items []MenuItem
	db.Preload("Category").Preload("Dish").Find(&items)
	c.JSON(http.StatusOK, items)
}

// placeholder for deals
func GetDeals(c *gin.Context, db *gorm.DB) { c.JSON(http.StatusOK, []interface{}{}) }

// CreateOrder (same as before)
func CreateOrder(c *gin.Context, db *gorm.DB) {
	var req struct {
		Items map[string]int `json:"items"`
		// Address for delivery
		Address string `json:"address"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "bad payload"})
		return
	}
	// convert string keys to int
	items := make(map[int]int)
	for k, v := range req.Items {
		id, err := strconv.Atoi(k)
		if err != nil {
			continue
		}
		items[id] = v
	}
	type DishPrice struct {
		ID    int
		Price float64
		Name  string
	}

	var results []DishPrice

	err := db.Model(&Dish{}).Select("id,price,name").Scan(&results).Error
	Logger.Debugf("fetched dish prices: %+v", results)
	if err != nil {
		c.JSON(500, gin.H{"error": "db error"})
		return
	}

	dishPrice := make(map[int]DishPrice)

	for _, r := range results {
		dishPrice[r.ID] = r
	}

	sum := 0.0
	orderDishes := make([]OrderDish, len(items))
	i := 0
	for id, qty := range items {

		Logger.Infof("item %d qty %d", id, qty)
		orderDishes[i] = OrderDish{Name: dishPrice[id].Name, Price: dishPrice[id].Price, Quantity: qty}

		sum += dishPrice[id].Price * float64(qty)
		i++
	}
	b, err := json.Marshal(orderDishes)
	if err != nil {
		c.JSON(500, gin.H{"error": "failed to serialize order items"})
		return
	}
	rounded := math.Round(sum*100) / 100
	g, err := GeocodeNominatim(req.Address)
	var order Order
	if err != nil {
		Logger.Errorf("Geocoding error: %v", err)
		order = Order{
			Total:      rounded,
			Status:     "pending",
			Address:    req.Address,
			CreatedAt:  time.Now(),
			DishesJSON: string(b),
		}
	} else {
		order = Order{
			Total:      rounded,
			Status:     "pending",
			Address:    req.Address,
			CreatedAt:  time.Now(),
			DishesJSON: string(b),
			Lat:        g.Lat,
			Lng:        g.Lng,
		}
	}

	if err := db.Create(&order).Error; err != nil {
		c.JSON(500, gin.H{"error": "failed to create order"})
		return
	}

	c.JSON(201, order.OrderId)
}

// Revenue (admin)
func Revenue(c *gin.Context, db *gorm.DB) {
	from := c.Query("from")
	to := c.Query("to")
	var fromT, toT time.Time
	var err error
	if from == "" {
		fromT = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	} else {
		fromT, err = time.Parse("2006-01-02 15:04", from)
		if err != nil {
			c.JSON(400, gin.H{"error": "bad from"})
			return
		}
	}
	if to == "" {
		toT = time.Now()
	} else {
		toT, err = time.Parse("2006-01-02 15:04", to)
		if err != nil {
			c.JSON(400, gin.H{"error": "bad to"})
			return
		}
	}
	var totalCents float64
	db.Model(&Order{}).Where("created_at BETWEEN ? AND ?", fromT, toT).Select("sum(total)").Row().Scan(&totalCents)
	c.JSON(200, gin.H{"from": fromT, "to": toT, "total_cents": totalCents, "total": strconv.FormatFloat(totalCents, 'f', 2, 64)})
}

// Admin categories/menu handlers (list/create/update/delete)
func AdminListCategories(c *gin.Context, db *gorm.DB) {
	var cats []Category
	db.Find(&cats)
	c.JSON(200, cats)
}

func AdminCreateCategory(c *gin.Context, db *gorm.DB) {
	var cat Category
	if err := c.BindJSON(&cat); err != nil || cat.Name == "" {
		c.JSON(400, gin.H{"error": "invalid"})
		return
	}
	if err := db.Create(&cat).Error; err != nil {
		c.JSON(500, gin.H{"error": "failed"})
		return
	}
	c.JSON(201, cat)
}

func AdminUpdateCategory(c *gin.Context, db *gorm.DB) {
	id := c.Param("id")
	var cat Category
	if err := db.First(&cat, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var in Category
	if err := c.BindJSON(&in); err != nil || in.Name == "" {
		c.JSON(400, gin.H{"error": "invalid"})
		return
	}
	cat.Name = in.Name
	db.Save(&cat)
	c.JSON(200, cat)
}

func AdminDeleteCategory(c *gin.Context, db *gorm.DB) {
	id := c.Param("id")
	if err := db.Delete(&Category{}, id).Error; err != nil {
		c.JSON(500, gin.H{"error": "failed"})
		return
	}
	c.Status(204)
}

func AdminListMenuItems(c *gin.Context, db *gorm.DB) {
	var items []MenuItem
	db.Joins("Dish").Joins("Category").Find(&items)
	c.JSON(200, items)
}

func AdminGetMenuItem(c *gin.Context, db *gorm.DB) {
	id := c.Param("id")
	var item MenuItem
	if err := db.Joins("Category").Joins("Dish").First(&item, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, item)
}

func AdminCreateMenuItem(c *gin.Context, db *gorm.DB) {
	// Accepts a payload with menu item and dish info
	var req struct {
		Name       string `json:"name"`
		Active     bool   `json:"active"`
		CategoryID *uint  `json:"categoryID"`
		Dish       struct {
			Name        string  `json:"name"`
			Description string  `json:"description"`
			Price       float64 `json:"price"`
		} `json:"dish"`
	}
	if err := c.BindJSON(&req); err != nil || req.Name == "" || req.Dish.Name == "" {
		c.JSON(400, gin.H{"error": "invalid"})
		Logger.Warnf("failed to bind JSON %s", err.Error())
		return
	}

	// Create Dish first
	dish := Dish{
		Name:        req.Dish.Name,
		Description: req.Dish.Description,
		Price:       req.Dish.Price,
	}
	if err := db.Create(&dish).Error; err != nil {
		c.JSON(500, gin.H{"error": "failed to create dish"})
		return
	}

	// Create MenuItem linked to Dish
	menuItem := MenuItem{
		Name:       req.Name,
		Active:     req.Active,
		CategoryID: req.CategoryID,
		DishID:     &dish.ID,
	}
	if err := db.Create(&menuItem).Error; err != nil {
		c.JSON(500, gin.H{"error": "failed to create menu item"})
		return
	}

	// Return both menu item and dish id for frontend
	c.JSON(201, gin.H{
		"menuItem": menuItem,
		"dishID":   dish.ID,
	})
}
func DebugHandler(c *gin.Context) {
	// Read raw body
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot read body"})
		return
	}

	// Restore the body so Gin can bind it later if needed
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	// Print it
	Logger.Debug("Request JSON", "body", string(bodyBytes))

	// ... continue as usual
	var data map[string]any
	if err := c.ShouldBindJSON(&data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}

	c.JSON(http.StatusOK, data)
}
func AdminUpdateMenuItem(c *gin.Context, db *gorm.DB) {
	id := c.Param("id")
	var item MenuItem
	var dish Dish
	var err error
	errorp := &err

	defer func(err *error) {
		if *err != nil {

			Logger.Errorf("error occured %v", *errorp)
		}

	}(errorp)
	val, err := strconv.ParseUint(id, 10, 32)
	if err != nil {

		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	if err = db.First(&item, val).Error; err != nil {

		c.JSON(404, gin.H{"error": "not found"})
		return
	}

	if err = db.First(&dish, item.DishID).Error; err != nil {

		c.JSON(404, gin.H{"error": "dish not found"})
		return
	}
	var in MenuItem

	if err = c.BindJSON(&in); err != nil || in.Name == "" {
		c.JSON(400, gin.H{"error": "invalid"})
		Logger.Warnf("failed to bind JSON %s", err.Error())
		return
	}
	item.Name = in.Name
	item.Active = in.Active
	item.CategoryID = in.CategoryID

	dish.Name = in.Name
	dish.Description = in.Dish.Description
	dish.Price = in.Dish.Price
	db.Save(&item)
	db.Save(&dish)
	item.Dish = &dish
	item.DishID = &dish.ID

	c.JSON(200, gin.H{
		"menuItem": item,
		"dishID":   dish.ID,
	})

}

func AdminDeleteMenuItem(c *gin.Context, db *gorm.DB) {
	id := c.Param("id")
	var item *MenuItem
	if err := db.Preload("Dish").First(&item, id).Error; err != nil {
		Logger.Warnf("failed to find item to delete: %v", err)
	}
	if err := db.Delete(item).Error; err != nil {
		c.JSON(500, gin.H{"error": "failed"})
		return
	}
	if err := db.Delete(item.Dish).Error; err != nil {
		c.JSON(500, gin.H{"error": "failed"})
		return
	}

	go CleanupOrphanImages(db) // cleanup after deletion
	c.Status(204)
}

// UploadDishImage handles dish image uploads
func UploadDishImage(c *gin.Context, db *gorm.DB) {
	dishIDStr := c.PostForm("dish_id")
	if dishIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dish_id is required"})
		return
	}
	dishID, err := strconv.ParseUint(dishIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid dish_id"})
		return
	}

	fileHeader, err := c.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image file is required"})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "cannot open image file"})
		return
	}
	defer file.Close()

	bucket, object, reused, err := UploadImageDedupSmart(db, file, fileHeader)
	if err != nil {
		Logger.Error("upload failed", "error", err)
		c.JSON(500, gin.H{"error": "upload failed"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to upload image"})
		return
	}

	var dish Dish
	if err := db.First(&dish, dishID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "dish not found"})
		return
	}

	dish.ImageKey = &object

	if err := db.Save(&dish).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save dish image info"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "upload successful",
		"bucket":    bucket,
		"object":    object,
		"duplicate": reused,
	})
}

func GetImage(c *gin.Context) {
	fileName := c.Param("name")

	object, err := minioClient.GetObject(
		context.Background(),
		"dish-images",
		fileName,
		minio.GetObjectOptions{},
	)
	if err != nil {
		c.String(http.StatusInternalServerError, "Error fetching image")
		return
	}
	defer object.Close()

	c.Header("Content-Type", "image/png")
	io.Copy(c.Writer, object)
}
func GetCords(c *gin.Context) {
	address := c.Query("address")
	Logger.Infof("Geocoding address request: %s", address)
	g, err := GeocodeNominatim(address)
	if err != nil {
		Logger.Errorf("Geocoding error: %v", err)
		c.JSON(500, gin.H{"error": "geocoding failed"})
		return
	}

	c.JSON(200, gin.H{"lat": g.Lat, "lng": g.Lng})
}
func OrderCoords(c *gin.Context, db *gorm.DB) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}

	var order Order
	if err := db.First(&order, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "order not found"})
		return
	}

	// if already geocoded, return saved coords
	if order.Lat != 0 && order.Lng != 0 {
		c.JSON(200, gin.H{"lat": order.Lat, "lng": order.Lng, "address": order.Address})
		return
	}

	// geocode address
	g, err := GeocodeNominatim(order.Address)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	// save to DB
	order.Lat = g.Lat
	order.Lng = g.Lng
	db.Save(&order)

	c.JSON(200, gin.H{"lat": g.Lat, "lng": g.Lng, "address": order.Address})
}
