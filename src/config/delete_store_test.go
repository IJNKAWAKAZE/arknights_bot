package config

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

func TestRedisDeleteStore(t *testing.T) {
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	GoRedis = redis.NewClient(&redis.Options{Addr: server.Addr()})

	store := redisDeleteStore{}
	now := time.Now()
	store.Add(tgbotapi.ScheduledDelete{ChatID: 1, MessageID: 10, At: now.Add(-time.Second)})
	store.Add(tgbotapi.ScheduledDelete{ChatID: 1, MessageID: 11, At: now.Add(time.Hour), Attempts: 2})
	// 升级前留在队列里的任务是旧格式，也要能取出来
	GoRedis.ZAdd(context.Background(), deleteQueueKey, &redis.Z{
		Score:  float64(now.Add(-time.Minute).UnixMilli()),
		Member: `{"chatId":2,"messageId":20,"createTime":"2026-12-01T00:00:00Z","delTime":5}`,
	})

	due, err := store.PopDue(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 2 || due[0].MessageID != 20 || due[1].MessageID != 10 {
		t.Fatalf("到期任务 = %+v", due)
	}
	// 取出后不会再取到
	if again, _ := store.PopDue(now); len(again) != 0 {
		t.Fatalf("重复取出 = %+v", again)
	}
	// 没到期的留在队列里，失败次数也保留
	later, _ := store.PopDue(now.Add(2 * time.Hour))
	if len(later) != 1 || later[0].MessageID != 11 || later[0].Attempts != 2 {
		t.Fatalf("未到期任务 = %+v", later)
	}
}
