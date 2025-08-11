package main

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SetupRoutes registers API routes (uses DB global)
func SetupRoutes(r *gin.Engine, db *gorm.DB) {
	api := r.Group("/api")
	{
		api.GET("/coords", func(c *gin.Context) { GetCords(c) })
		api.GET("/orderd/:id/coords", func(c *gin.Context) { OrderCoords(c, db) })
		api.GET("/menu", func(c *gin.Context) { GetMenu(c, db) })
		api.GET("/deals", func(c *gin.Context) { GetDeals(c, db) })
		api.POST("/orders", func(c *gin.Context) { CreateOrder(c, db) })
		api.GET("/images/:name", GetImage)
		api.GET("/order/:id/coords", func(c *gin.Context) { OrderCoords(c, db) })
		// auth helpers
		api.POST("/admin/login", func(c *gin.Context) { AdminLogin(c, db) })
		api.POST("/admin/logout", func(c *gin.Context) { AdminLogout(c) })
		api.GET("/admin/me", func(c *gin.Context) { AdminMe(c, db) })

		admin := api.Group("/admin")
		admin.Use(AdminAuthCookieMiddleware())
		{
			admin.GET("/revenue", func(c *gin.Context) { Revenue(c, db) })
			admin.POST("/change-password", func(c *gin.Context) { AdminChangePassword(c, db) })
			// categories
			admin.GET("/categories", func(c *gin.Context) { AdminListCategories(c, db) })
			admin.POST("/categories", func(c *gin.Context) { AdminCreateCategory(c, db) })
			admin.PUT("/categories/:id", func(c *gin.Context) { AdminUpdateCategory(c, db) })
			admin.DELETE("/categories/:id", func(c *gin.Context) { AdminDeleteCategory(c, db) })
			// menu items
			admin.GET("/menu", func(c *gin.Context) { AdminListMenuItems(c, db) })
			admin.GET("/menu/:id", func(c *gin.Context) { AdminGetMenuItem(c, db) })
			admin.POST("/menu", func(c *gin.Context) { AdminCreateMenuItem(c, db) })
			admin.PUT("/menu/:id", func(c *gin.Context) { AdminUpdateMenuItem(c, db) })
			admin.DELETE("/menu/:id", func(c *gin.Context) { AdminDeleteMenuItem(c, db) })
			admin.POST("/menu/:id/upload-image", func(c *gin.Context) { UploadDishImage(c, db) })
		}
	}
}
