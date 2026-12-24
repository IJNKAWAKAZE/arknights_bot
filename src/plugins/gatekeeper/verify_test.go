package gatekeeper

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"arknights_bot/utils/model"
	"arknights_bot/utils/search"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

const chat, user = int64(-1001234), int64(7)

func setup(t *testing.T, group testkit.Row) *testkit.Telegram {
	t.Helper()
	// 审计日志写在当前目录
	wd, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	testkit.NewDB(t, func(string, []any) ([]testkit.Row, error) {
		if group == nil {
			return nil, nil
		}
		return []testkit.Row{group}, nil
	})
	pic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("png")) }))
	t.Cleanup(pic.Close)
	var operators []model.Operator
	for i := 0; i < optionCount+3; i++ {
		op := model.Operator{Name: fmt.Sprintf("干员%d", i), Skins: []model.Skin{{Url: pic.URL}}}
		if i == 0 {
			op.Skins = nil // 没有立绘的干员不能让抽题卡死
		}
		operators = append(operators, op)
	}
	data, _ := json.Marshal(operators)
	config.GoRedis.Set(context.Background(), "operatorList", data, 0)
	search.SetDataNeedUpdate()

	verifySet.set = make(map[string]pending)
	verificationTasks = &delayedTasks{cancel: make(chan struct{}), done: make(chan struct{})}
	t.Cleanup(func() { _ = Stop(context.Background()) })
	verifyTimeout, retryAfter = time.Hour, time.Hour
	return tg
}

func join() *tgbotapi.Context {
	var u tgbotapi.Update
	_ = json.Unmarshal([]byte(fmt.Sprintf(`{"message":{"message_id":5,"chat":{"id":%d,"type":"supergroup"},"from":{"id":7,"first_name":"U"},"new_chat_members":[{"id":7,"first_name":"U"}]}}`, chat)), &u)
	return config.Arknights.NewContext(u)
}

func answer(name string) *tgbotapi.Context {
	var u tgbotapi.Update
	_ = json.Unmarshal([]byte(fmt.Sprintf(`{"callback_query":{"id":"1","from":{"id":7,"first_name":"U"},"data":"verify,7,%s,5","message":{"message_id":50,"chat":{"id":%d,"type":"supergroup"}}}}`, name, chat)), &u)
	return config.Arknights.NewContext(u)
}

func savedCount(t *testing.T) int64 {
	t.Helper()
	n, err := config.GoRedis.HLen(context.Background(), pendingKey).Result()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等待超时：", what)
}

func TestCorrectAnswer(t *testing.T) {
	tg := setup(t, testkit.Row{"id": "g", "welcome": "", "reg": int64(3)})
	if err := NewMemberHandle(join()); err != nil {
		t.Fatal(err)
	}
	if len(tg.Calls("sendPhoto")) != 1 || savedCount(t) != 1 {
		t.Fatalf("应发出题目并登记: %v", tg.Calls(""))
	}
	p := verifySet.set[verifyKey(chat, user)]
	if err := CallBackData(answer(p.Answer)); err != nil {
		t.Fatal(err)
	}
	if n := len(tg.Calls("restrictChatMember")); n != 2 {
		t.Errorf("应先禁言再恢复，实际 %d 次", n)
	}
	if len(tg.Calls("banChatMember")) != 0 || savedCount(t) != 0 {
		t.Error("答对不应移出，且应清除登记")
	}
	if !strings.Contains(tg.Texts(), "https://t.me/c/1234/3") {
		t.Errorf("缺少群规链接: %s", tg.Texts())
	}
}

func TestWrongAnswerIsTemporary(t *testing.T) {
	tg := setup(t, nil)
	_ = NewMemberHandle(join())
	if err := CallBackData(answer("不对")); err != nil {
		t.Fatal(err)
	}
	bans := tg.Calls("banChatMember")
	if len(bans) != 1 || bans[0].Form.Get("until_date") == "" || bans[0].Form.Get("until_date") == "0" {
		t.Fatalf("答错应为限时移出: %v", bans)
	}
}

// 重启后未完成的验证要继续计时，不能让用户一直被禁言
func TestRestoreAfterRestart(t *testing.T) {
	tg := setup(t, nil)
	_ = NewMemberHandle(join())
	verifySet.set = make(map[string]pending) // 模拟重启，内存清空
	verifyTimeout, retryAfter = 10*time.Millisecond, 10*time.Millisecond
	tg.Reset()
	Restore()
	waitFor(t, "超时移出并解封", func() bool {
		return len(tg.Calls("banChatMember")) == 1 && len(tg.Calls("unbanChatMember")) == 1
	})
	if n := len(tg.Calls("deleteMessage")); n != 2 {
		t.Errorf("应删除入群提醒和题目，实际 %d", n)
	}
	if savedCount(t) != 0 {
		t.Error("登记没有清除")
	}
}

// 上一次验证的计时不能结束同一用户新的验证
func TestOldTimerIgnoresNewVerification(t *testing.T) {
	setup(t, nil)
	first := verifySet.add(pending{ChatID: chat, UserID: user})
	verifySet.take(chat, user)
	verifySet.add(pending{ChatID: chat, UserID: user})
	if _, ok := verifySet.takeIf(chat, user, first.ID); ok {
		t.Error("旧的计时结束了新的验证")
	}
}

func TestTooFewOperators(t *testing.T) {
	tg := setup(t, nil)
	config.GoRedis.Set(context.Background(), "operatorList", "[]", 0)
	search.SetDataNeedUpdate()
	if err := NewMemberHandle(join()); err != nil {
		t.Fatal(err)
	}
	if len(tg.Calls("restrictChatMember")) != 0 || verifySet.has(chat, user) {
		t.Error("没有题目时不应禁言，也不应留下登记")
	}
}

func TestWelcomeWithSymbols(t *testing.T) {
	tg := setup(t, testkit.Row{"id": "g", "welcome": "你好.", "reg": int64(-1)})
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "sendMessage" && !strings.Contains(c.Form.Get("text"), `你好\.`) {
			return testkit.Fail(400, "Bad Request: can't parse entities")
		}
		return ""
	}
	if err := sendWelcome(&tgbotapi.Chat{ID: chat}, &tgbotapi.User{ID: user, FirstName: "U"}); err != nil {
		t.Fatal(err)
	}
	if len(tg.Calls("sendMessage")) != 2 {
		t.Error("应先按格式发送，失败后按原文重发")
	}
}
