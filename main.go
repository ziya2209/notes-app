package main

import (
	"fmt"
	"notes/db"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var dbCon *gorm.DB

func main() {
	var err error
	dbCon, err = getDbConn()
	if err != nil {
		panic(err)
	}
	fmt.Println(dbCon)
	router := gin.Default()
	router.POST("/account", createAccount)
	router.POST("login", logIn)
	router.POST("/create-note",authMiddlerWare,CreateNotes)
	router.DELETE("/delete-note/:id",authMiddlerWare,DeleteNotes)
	router.PUT("/update-note/:id",authMiddlerWare,UpdatedNotes)
	router.PATCH("/update-partial/:id", authMiddlerWare,partialUpdate)
	router.GET("/read-note",authMiddlerWare,readNotes)

	err = router.Run(":8081")
	if err != nil {
		fmt.Println("your web server failed to run ")

	}

}

func getDbConn() (*gorm.DB, error) {
	db, err := db.DB()
	if err != nil {
		fmt.Println("faile to access db connection")
		panic(err)
	}
	return db, err
}




