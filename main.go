package main

import (
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	InitLogger()

	InitMinio("localhost:9000", "admin", "password1!", false)

	// Gin
	r := gin.New()
	r.Use(GinRecovery())
	r.Use(GinRequestLogger())

	// DB
	db := InitDB(getDSN())
	defer CloseDB()

	MigrateDB(db)
	SeedAdminUser(db)

	// serve frontend static under /static to avoid conflicts with /api
	r.Static("/restify", "./frontend")
	// optional root redirect to static index
	r.GET("/", func(c *gin.Context) { c.Redirect(302, "/static/index.html") })

	// API routes
	SetupRoutes(r, db)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	Logger.Info("starting server", "port", port)
	fmt.Println("http://localhost:8080/restify")
	if err := r.Run(":" + port); err != nil {
		Logger.Fatal("server failed", err)
	}

}
