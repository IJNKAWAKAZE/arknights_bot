package config

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// deleteQueueKey 是保存延迟删除任务的有序集合，分数是到期时间（毫秒）。
// 任务存在 Redis 里，重启后到期的消息仍然会被删除。
const deleteQueueKey = "msgObjects:due"

// redisDeleteStore 把机器人的延迟删除任务存进 Redis，到期后由 SDK 取出执行。
type redisDeleteStore struct{}

type deleteTask struct {
	ChatId    int64 `json:"chatId"`
	MessageId int64 `json:"messageId"`
	Attempts  int   `json:"attempts,omitempty"`
}

func (redisDeleteStore) Add(task tgbotapi.ScheduledDelete) error {
	member, err := json.Marshal(deleteTask{ChatId: task.ChatID, MessageId: task.MessageID, Attempts: task.Attempts})
	if err != nil {
		return err
	}
	return GoRedis.ZAdd(context.Background(), deleteQueueKey, &redis.Z{
		Score:  float64(task.At.UnixMilli()),
		Member: string(member),
	}).Err()
}

// popDueScript 取出并删除已到期的任务，一次最多 100 条，返回 [任务, 到期时间, 任务, 到期时间...]
var popDueScript = redis.NewScript(`
local items = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'WITHSCORES', 'LIMIT', 0, 100)
for i = 1, #items, 2 do
	redis.call('ZREM', KEYS[1], items[i])
end
return items`)

func (redisDeleteStore) PopDue(now time.Time) ([]tgbotapi.ScheduledDelete, error) {
	items, err := popDueScript.Run(context.Background(), GoRedis, []string{deleteQueueKey}, now.UnixMilli()).StringSlice()
	if err != nil {
		return nil, err
	}
	var due []tgbotapi.ScheduledDelete
	for i := 0; i+1 < len(items); i += 2 {
		var task deleteTask
		if json.Unmarshal([]byte(items[i]), &task) != nil {
			continue
		}
		at, _ := strconv.ParseInt(items[i+1], 10, 64)
		due = append(due, tgbotapi.ScheduledDelete{
			ChatID: task.ChatId, MessageID: task.MessageId, At: time.UnixMilli(at), Attempts: task.Attempts,
		})
	}
	return due, nil
}
