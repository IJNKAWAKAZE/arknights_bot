package config

import (
	"context"
	"github.com/go-redis/redis/v8"
	"log"
)

var GoRedis *redis.Client

func Redis() error {
	rdb := redis.NewClient(&redis.Options{
		Addr:     Get().Redis.Addr,
		Password: Get().Redis.Pwd,
		DB:       Get().Redis.DB,
		PoolSize: Get().Redis.PoolSize,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return err
	}
	GoRedis = rdb
	log.Println("redis连接成功")
	return nil
}
