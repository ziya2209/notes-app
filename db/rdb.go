package db

import (
	"context"
	"log"

	"github.com/redis/go-redis/v9"
)

func InitRedis() *redis.Client {
	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		DB:       0,
		Password: "",
	})
	err := rdb.Ping(context.Background()).Err()
	if err != nil {
		log.Fatal("failed to connect to redis", err)
	}
	return rdb

}
