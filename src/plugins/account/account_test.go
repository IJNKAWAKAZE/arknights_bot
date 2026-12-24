package account

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const user = int64(7)

// token 输错后直接重发应当有效，并且沿用原来选择的服务器
func TestRetryTokenAfterFailure(t *testing.T) {
	tg := testkit.NewTelegram(t)
	testkit.NewDB(t, func(query string, _ []any) ([]testkit.Row, error) {
		return []testkit.Row{{"id": "a1", "user_number": user, "skland_id": "sk"}}, nil
	})
	config.Arknights.Wait(WaitResetToken, ResetToken)
	var servers []string
	login = func(token string, server skland.Server) (skland.Credentials, error) {
		servers = append(servers, token+"@"+string(server))
		if token != "good" {
			return skland.Credentials{}, errors.New("bad token")
		}
		return skland.Credentials{Server: server, UserID: "sk", HypergryphToken: token}, nil
	}
	t.Cleanup(func() { login = skland.Login })

	config.Arknights.SetWaitMessage(user, WaitResetToken, "国际服")
	testkit.Feed(t, testkit.PrivateMessage(user, "bad"))
	testkit.Feed(t, testkit.PrivateMessage(user, `{"code":0,"data":{"content":"good"}}`))
	if got := strings.Join(servers, " "); got != "bad@国际服 good@国际服" {
		t.Errorf("登录参数: %s", got)
	}
	if !strings.Contains(tg.Texts(), "重设token成功") {
		t.Errorf("重发后应成功: %s", tg.Texts())
	}
	// 成功后不再等待
	testkit.Feed(t, testkit.PrivateMessage(user, "闲聊"))
	if len(servers) != 2 {
		t.Error("成功后仍在等待 token")
	}
}

// 角色换绑到另一个森空岛账号时，账号 ID 要一起更新；并且可以连续绑定多个角色
func TestRebindUpdatesAccount(t *testing.T) {
	tg := testkit.NewTelegram(t)
	db := testkit.NewDB(t, func(query string, args []any) ([]testkit.Row, error) {
		if strings.Contains(query, "user_account") {
			return []testkit.Row{{"id": "new-account", "user_number": user}}, nil
		}
		if args[1] == "100" {
			return []testkit.Row{{"id": "p1", "account_id": "old-account", "uid": "100", "user_number": user}}, nil
		}
		return nil, nil
	})
	config.Arknights.Callback("bind", ChoosePlayer)
	setBindSession(user, "sk2", []*skland.Player{
		{Uid: "100", NickName: "甲", ChannelName: "官服"}, {Uid: "200", NickName: "乙", ChannelName: "官服"}})
	testkit.Feed(t, testkit.Click(user, user, "bind,100"))
	if !strings.Contains(db.Execs(), "new-account") || strings.Contains(db.Execs(), "old-account") {
		t.Errorf("账号没有更新: %s", db.Execs())
	}
	testkit.Feed(t, testkit.Click(user, user, "bind,200"))
	if !strings.Contains(tg.Texts(), "角色绑定成功") {
		t.Errorf("第二个角色应能绑定: %s", tg.Texts())
	}
	testkit.Feed(t, testkit.Click(user, user, "bind,300"))
	if !strings.Contains(tg.Texts(), "已过期") {
		t.Error("不在列表里的角色应提示过期")
	}
}

func TestUnbindDeletesUnusedCredentials(t *testing.T) {
	for _, tc := range []struct {
		name string
		left []string // 解绑后剩余角色所属的账号
		want string
		not  string
	}{
		{"最后一个角色", nil, "delete from user_account where user_number = ? [7]", "and id ="},
		{"账号还有其他角色", []string{"a1"}, "delete from user_player", "delete from user_account"},
		{"账号不再使用", []string{"a2"}, "delete from user_account where user_number = ? and id = ? [7 a1]", "\ndelete from user_account where user_number = ? ["},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testkit.NewTelegram(t)
			db := testkit.NewDB(t, func(query string, _ []any) ([]testkit.Row, error) {
				if strings.Contains(query, "and uid = ?") {
					return []testkit.Row{{"account_id": "a1"}}, nil
				}
				var rows []testkit.Row
				for _, id := range tc.left {
					rows = append(rows, testkit.Row{"account_id": id})
				}
				return rows, nil
			})
			config.Arknights.Callback("unbind", UnbindPlayer)
			testkit.Feed(t, testkit.Click(user, user, "unbind,100"))
			if got := db.Execs(); !strings.Contains(got, tc.want) || strings.Contains(got, tc.not) {
				t.Errorf("执行的语句:\n%s", got)
			}
		})
	}
}

// 选完服务器后发获取 token 的说明：只展开选中的服务器；富消息被拒绝时发原来的文字说明
func TestTokenGuide(t *testing.T) {
	tg := testkit.NewTelegram(t)
	config.Arknights.Callback("chooseServer", ChooseServer)
	testkit.Feed(t, testkit.Click(user, user, "chooseServer,国际服,setToken"))
	sent := tg.Calls("sendRichMessage")
	if len(sent) != 1 {
		t.Fatalf("应当发一条富消息: %v", tg.Calls(""))
	}
	var message struct {
		Html string `json:"html"`
	}
	if err := json.Unmarshal([]byte(sent[0].Form.Get("rich_message")), &message); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message.Html, "<details open><summary>国际服</summary>") || !strings.Contains(message.Html, "<details><summary>国服</summary>") {
		t.Errorf("应当只展开国际服: %s", message.Html)
	}
	if !strings.Contains(sent[0].Form.Get("reply_markup"), "web-api.skport.com") {
		t.Errorf("按钮: %s", sent[0].Form.Get("reply_markup"))
	}
	if !config.Arknights.HasWaitMessage(user) {
		t.Error("应当开始等待用户发送 token")
	}

	tg.Reset()
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "sendRichMessage" {
			return testkit.Fail(400, "Bad Request")
		}
		return ""
	}
	testkit.Feed(t, testkit.Click(user, user, "chooseServer,国服,setToken"))
	if texts := tg.Calls("sendMessage"); len(texts) != 1 || !strings.Contains(texts[0].Form.Get("text"), "如何获取 Token") {
		t.Errorf("富消息被拒绝时应当发原来的说明: %v", tg.Calls(""))
	}
}

func TestCredentials(t *testing.T) {
	got := credentials(model.UserAccount{
		ServerName: "国际服", SklandId: "sk", HypergryphToken: "hg", SklandCred: "cred", SklandToken: "token",
	})
	want := skland.Credentials{Server: skland.Global, UserID: "sk", HypergryphToken: "hg", Cred: "cred", Token: "token"}
	if got != want {
		t.Errorf("凭据: %+v", got)
	}
}
