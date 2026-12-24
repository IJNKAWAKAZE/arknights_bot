package gatekeeper

import (
	"arknights_bot/config"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"

	gonanoid "github.com/matoous/go-nanoid/v2"
)

// pendingKey 保存待验证用户，重启后据此继续计时，避免有人一直被禁言
const pendingKey = "gatekeeper:pending"

// pending 是一次进行中的验证
type pending struct {
	ID             string    `json:"id"` // 区分同一用户先后两次验证，旧的计时不会影响新的验证
	ChatID         int64     `json:"chatId"`
	UserID         int64     `json:"userId"`
	Name           string    `json:"name"`
	Challenge      challenge `json:"challenge"`
	Request        bool      `json:"request"`        // 入群申请验证（题目发在私聊）
	JoinMessageID  int64     `json:"joinMessageId"`  // 群内的入群提醒
	PhotoMessageID int64     `json:"photoMessageId"` // 验证题目
	TextOnly       bool      `json:"textOnly"`       // 题面图没发出来，题目是纯文字消息
}

// pendingSet 以内存为准，同时写一份到 Redis。Redis 出错只影响重启后的恢复。
type pendingSet struct {
	mu  sync.Mutex
	set map[string]pending
}

var verifySet = pendingSet{set: make(map[string]pending)}

// verifyKey 使用分隔符拼接，避免如 (12,345) 与 (123,45) 产生相同 key
func verifyKey(chatId, userId int64) string {
	return fmt.Sprintf("%d:%d", chatId, userId)
}

// add 登记一次验证并返回带 ID 的记录
func (s *pendingSet) add(p pending) pending {
	p.ID, _ = gonanoid.New(12)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.save(p)
	return p
}

// setPhoto 补上题目的消息 ID。验证已经结束时不做任何事。
func (s *pendingSet) setPhoto(p pending, messageId int64, textOnly bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if current, ok := s.set[verifyKey(p.ChatID, p.UserID)]; ok && current.ID == p.ID {
		current.PhotoMessageID, current.TextOnly = messageId, textOnly
		s.save(current)
	}
}

// click 记下一次作答，返回点击结果和最新的验证状态。
// 通过或失败时验证随之结束，和 take 一样只有第一个调用者能拿到。
func (s *pendingSet) click(chatId, userId int64, choice string) (pending, clickResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.set[verifyKey(chatId, userId)]
	if !ok {
		return pending{}, clickIgnored, false
	}
	result := p.Challenge.click(choice)
	if result == clickPassed || result == clickFailed {
		s.remove(p)
	} else {
		s.save(p)
	}
	return p, result, true
}

func (s *pendingSet) has(chatId, userId int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.set[verifyKey(chatId, userId)]
	return ok
}

// take 取出并结束验证，只有第一个调用者能拿到
func (s *pendingSet) take(chatId, userId int64) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.set[verifyKey(chatId, userId)]
	if ok {
		s.remove(p)
	}
	return p, ok
}

// takeIf 与 take 相同，但只结束指定的那一次验证
func (s *pendingSet) takeIf(chatId, userId int64, id string) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.set[verifyKey(chatId, userId)]
	if !ok || p.ID != id {
		return pending{}, false
	}
	s.remove(p)
	return p, true
}

func (s *pendingSet) save(p pending) {
	key := verifyKey(p.ChatID, p.UserID)
	s.set[key] = p
	data, err := json.Marshal(p)
	if err == nil {
		err = config.GoRedis.HSet(context.Background(), pendingKey, key, data).Err()
	}
	if err != nil {
		log.Println("保存验证状态失败:", err)
	}
}

func (s *pendingSet) remove(p pending) {
	key := verifyKey(p.ChatID, p.UserID)
	delete(s.set, key)
	if err := config.GoRedis.HDel(context.Background(), pendingKey, key).Err(); err != nil {
		log.Println("清除验证状态失败:", err)
	}
}

// load 读取上次运行留下的验证
func (s *pendingSet) load() ([]pending, error) {
	saved, err := config.GoRedis.HGetAll(context.Background(), pendingKey).Result()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []pending
	for key, data := range saved {
		var p pending
		if err := json.Unmarshal([]byte(data), &p); err != nil {
			log.Println("丢弃无效的验证状态:", key, err)
			config.GoRedis.HDel(context.Background(), pendingKey, key)
			continue
		}
		s.set[key] = p
		list = append(list, p)
	}
	return list, nil
}

// Restore 恢复重启前没有完成的验证，重新计算作答时间。应在开始接收消息前调用。
func Restore() {
	list, err := verifySet.load()
	if err != nil {
		log.Println("恢复入群验证失败:", err)
		return
	}
	for _, p := range list {
		startTimer(p)
	}
	if len(list) > 0 {
		log.Printf("已恢复 %d 个未完成的入群验证", len(list))
	}
}

// startTimer 超时未作答时结束验证
func startTimer(p pending) {
	verificationTasks.schedule(verifyTimeout, func() {
		current, ok := verifySet.takeIf(p.ChatID, p.UserID, p.ID)
		if !ok {
			return
		}
		if current.Request {
			requestExpired(current)
		} else {
			memberExpired(current)
		}
	})
}
