package db

import (
	"fmt"
	"log"
	"notes/models"
	"os"
	"sync"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	instance *gorm.DB
	once     sync.Once
)

func DB() (*gorm.DB, error) {
	var err error
	initiateDB := func() {
		maxtries := 5
		retry := time.Second * 5
		err := godotenv.Load()
		if err != nil {
			log.Fatal("Error loading .env file")
		}
		newLogger := logger.New(
			log.New(os.Stdout, "\r\n", log.LstdFlags), // Log to console
			logger.Config{
				SlowThreshold:             time.Second, // Log queries slower than 1s
				LogLevel:                  logger.Info, // Log level
				IgnoreRecordNotFoundError: true,        // Skip RecordNotFound
				Colorful:                  true,        // Pretty output
			},
		)
		dns := fmt.Sprintf(
			"host=%s user=%s password=%s dbname=%s port=%s",
			os.Getenv("DB_HOST"),
			os.Getenv("DB_USER"),
			os.Getenv("DB_PASSWORD"),
			os.Getenv("DB_NAME"),
			os.Getenv("DB_PORT"),
		)
		log.Printf("postgress server address:%q", dns)
		for i := 1; i <= maxtries; i++ {
			instance, err = gorm.Open(postgres.Open(dns), &gorm.Config{ 
				Logger: newLogger,
			})
			if err != nil {
				log.Printf("failed to connection (attempt %d/%d): %v %v \n", i, maxtries, err, instance)
				if i < maxtries-1 {
					time.Sleep(retry)
				}
			}
		}
		if err != nil {
			log.Printf("failed to connect to database after %d attempts: %v\n", maxtries, err)
		}
		err = instance.AutoMigrate(&models.User{}, &models.Note{})
		if err != nil {
			log.Printf("failed to migrate database: %v\n", err)
			return
		}

	}
	once.Do(initiateDB)

	return instance, err
}
