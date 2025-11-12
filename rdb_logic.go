package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

func makeCacheKey(userId, page, limit string) string {
	template := "notes:user:<<ID>>:page:<<PgNO>>:limit:<<Limit>>"
	template = strings.ReplaceAll(template, "<<ID>>", userId)
	template = strings.ReplaceAll(template, "<<PgNO>>", page)
	template = strings.ReplaceAll(template, "<<Limit>>", limit)

	return template

}

func getFromRedis(ctx context.Context, rdb *redis.Client, key string, out any) error {
	val, err := rdb.Get(ctx, key).Result()
	if err != nil {
		return err
	}
	err = json.Unmarshal([]byte(val), out)
	if err != nil {
		return err
	}
	return nil

}

func setToRedis(ctx context.Context, key string, val any, ttl time.Duration) error {
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	err = rdb.Set(ctx, key, data, ttl).Err()
	if err != nil {
		return err
	}
	return nil
}

func DeleteKeysByPatternClassic(ctx context.Context, pattern string) error {
	keys, err := rdb.Keys(ctx, pattern).Result()
	if err != nil {
		if err == redis.Nil {
			return nil
		}
		return err

	}
	if len(keys) == 0 {
		return nil
	}
	log.Printf("found %v keys", len(keys))
	// delete all data for spefic users
	err = rdb.Del(ctx, keys...).Err()
	if err != nil {
		return err
	}

	return nil

}

func DeleteKeysByPattern(ctx context.Context, rdb *redis.Client, pattern string) error {
	var cursor uint64

	for {
		keys, nextCursor, err := rdb.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("redis scan error: %v", err)
		}

		if len(keys) > 0 {
			if err := rdb.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("redis delete error: %v", err)
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return nil
}
