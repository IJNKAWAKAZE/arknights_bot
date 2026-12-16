package player

import (
	"arknights_bot/config"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// pendingSelections 保存等待用户选择角色的命令，重启后丢失，用户重新发送命令即可。
type pendingSelections struct {
	mu    sync.Mutex
	items map[string]selection
}

type selection struct {
	run     func(uid string) error
	expires time.Time
}

var pending = pendingSelections{items: make(map[string]selection)}

// add 登记一次选择并返回编号。按钮消息会在 MsgDelDelay 后删除，编号比它稍晚失效。
func (p *pendingSelections) add(run func(uid string) error) string {
	key := make([]byte, 6)
	_, _ = rand.Read(key)
	id := hex.EncodeToString(key)
	now := time.Now()

	p.mu.Lock()
	defer p.mu.Unlock()
	for k, s := range p.items {
		if now.After(s.expires) {
			delete(p.items, k)
		}
	}
	p.items[id] = selection{run: run, expires: now.Add(time.Duration(config.MsgDelDelay*float64(time.Second)) + time.Minute)}
	return id
}

// take 取出一次选择，每个编号只能使用一次，避免重复点击重复执行
func (p *pendingSelections) take(id string) (func(uid string) error, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.items[id]
	if !ok {
		return nil, false
	}
	delete(p.items, id)
	return s.run, time.Now().Before(s.expires)
}
