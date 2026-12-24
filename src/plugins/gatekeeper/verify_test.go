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
	for i := 0; i < deployCount+3; i++ {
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

// solve 按正确的顺序点完整道题
func solve(t *testing.T) {
	t.Helper()
	p := verifySet.set[verifyKey(chat, user)]
	for _, d := range p.Challenge.Deploys {
		for _, choice := range []string{tileChoice(d.Tile), d.Facing} {
			if err := CallBackData(answer(choice)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// wrongTile 返回一个不是当前答案的格子
func wrongTile() string {
	p := verifySet.set[verifyKey(chat, user)]
	return tileChoice((p.Challenge.Deploys[p.Challenge.Done].Tile + 1) % (fieldRows * fieldCols))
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
	// 测试里没有浏览器，题面图出不来，发的是文字题面
	sent := tg.Calls("sendMessage")
	if len(sent) != 1 || savedCount(t) != 1 {
		t.Fatalf("应发出题目并登记: %v", tg.Calls(""))
	}
	if text := sent[0].Form.Get("text"); !strings.Contains(text, "部署演练") || !strings.Contains(text, "1️⃣") || !strings.Contains(text, "朝向") {
		t.Errorf("题目内容: %s", text)
	}
	var keyboard tgbotapi.InlineKeyboardMarkup
	if err := json.Unmarshal([]byte(sent[0].Form.Get("reply_markup")), &keyboard); err != nil {
		t.Fatal(err)
	}
	if len(keyboard.InlineKeyboard) != fieldRows+1 || len(keyboard.InlineKeyboard[0]) != fieldCols {
		t.Errorf("按钮应是 %d 行格子加一行管理员按钮: %+v", fieldRows, keyboard.InlineKeyboard)
	}

	solve(t)
	// 最后一下直接通过，前面每点对一下更新一次进度
	if n := len(tg.Calls("editMessageText")); n != deployCount*2-1 {
		t.Errorf("更新进度 %d 次，应为 %d 次", n, deployCount*2-1)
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

// 点对格子后按钮换成四个方向
func TestButtonsSwitchToFacings(t *testing.T) {
	tg := setup(t, nil)
	_ = NewMemberHandle(join())
	p := verifySet.set[verifyKey(chat, user)]
	_ = CallBackData(answer(tileChoice(p.Challenge.Deploys[0].Tile)))
	edits := tg.Calls("editMessageText")
	if len(edits) != 1 {
		t.Fatalf("应更新一次题目: %v", tg.Calls(""))
	}
	markup := edits[0].Form.Get("reply_markup")
	for _, want := range []string{"⬆️", "⬇️", "⬅️", "➡️", "✅放行"} {
		if !strings.Contains(markup, want) {
			t.Errorf("按钮里缺少 %s: %s", want, markup)
		}
	}
	if !strings.Contains(edits[0].Form.Get("text"), "请点第 1 位干员的朝向") {
		t.Errorf("进度说明: %s", edits[0].Form.Get("text"))
	}
	// 这时再点格子（比如网络慢时多点了一下）不算错
	_ = CallBackData(answer(tileChoice(0)))
	if p := verifySet.set[verifyKey(chat, user)]; p.Challenge.Mistakes != 0 || !p.Challenge.TileChosen {
		t.Errorf("多点的一下不应影响进度: %+v", p.Challenge)
	}
}

// 点错从头再来，错误次数用完才限时移出
func TestWrongAnswerIsTemporary(t *testing.T) {
	tg := setup(t, nil)
	_ = NewMemberHandle(join())
	p := verifySet.set[verifyKey(chat, user)]
	_ = CallBackData(answer(tileChoice(p.Challenge.Deploys[0].Tile)))
	_ = CallBackData(answer(p.Challenge.Deploys[0].Facing))

	for i := 0; i < maxMistakes; i++ {
		if err := CallBackData(answer(wrongTile())); err != nil {
			t.Fatal(err)
		}
	}
	if p := verifySet.set[verifyKey(chat, user)]; p.Challenge.Done != 0 || p.Challenge.Mistakes != maxMistakes {
		t.Errorf("点错后应从头开始: %+v", p.Challenge)
	}
	if len(tg.Calls("banChatMember")) != 0 {
		t.Fatal("还有机会时不应移出")
	}

	_ = CallBackData(answer(wrongTile()))
	bans := tg.Calls("banChatMember")
	if len(bans) != 1 || bans[0].Form.Get("until_date") == "" || bans[0].Form.Get("until_date") == "0" {
		t.Fatalf("验证失败应为限时移出: %v", bans)
	}
	if savedCount(t) != 0 {
		t.Error("登记没有清除")
	}
}

// 入群申请模式：题目发在私聊，做完批准申请
func TestJoinRequest(t *testing.T) {
	tg := setup(t, testkit.Row{"id": "g", "request_mode": int64(1)})
	var u tgbotapi.Update
	_ = json.Unmarshal([]byte(fmt.Sprintf(`{"chat_join_request":{"chat":{"id":%d,"type":"supergroup"},"from":{"id":7,"first_name":"U"},"user_chat_id":7,"date":1}}`, chat)), &u)
	if err := JoinRequestHandle(config.Arknights.NewContext(u)); err != nil {
		t.Fatal(err)
	}
	sent := tg.Calls("sendMessage")
	if len(sent) != 1 || sent[0].Form.Get("chat_id") != "7" {
		t.Fatalf("题目应发到申请人的私聊: %v", tg.Calls(""))
	}
	click := func(choice string) {
		var u tgbotapi.Update
		_ = json.Unmarshal([]byte(fmt.Sprintf(`{"callback_query":{"id":"1","from":{"id":7,"first_name":"U"},"data":"request,7,%d,%s","message":{"message_id":50,"chat":{"id":7,"type":"private"}}}}`, chat, choice)), &u)
		if err := RequestCallBackData(config.Arknights.NewContext(u)); err != nil {
			t.Fatal(err)
		}
	}
	p := verifySet.set[verifyKey(chat, user)]
	for _, d := range p.Challenge.Deploys {
		click(tileChoice(d.Tile))
		click(d.Facing)
	}
	if len(tg.Calls("approveChatJoinRequest")) != 1 || len(tg.Calls("declineChatJoinRequest")) != 0 || savedCount(t) != 0 {
		t.Errorf("做完应批准申请: %v", tg.Calls(""))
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
