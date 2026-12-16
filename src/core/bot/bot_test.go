package bot

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"strings"
	"testing"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// 没有权限时不能执行命令，并且要有提示
func TestDenied(t *testing.T) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	role := "member"
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "getChatMember" {
			return `{"ok":true,"result":{"status":"` + role + `","user":{"id":7,"first_name":"U"}}}`
		}
		return ""
	}
	b := config.Arknights
	b.OnDenied = denied
	runs := 0
	run := func(*tgbotapi.Context) error { runs++; return nil }
	b.Group(tgbotapi.AdminOnly(tgbotapi.AdminCanRestrictMembers)).Command("lottery", run)
	b.Group(tgbotapi.OwnerOnly()).Command("kill", run)

	for _, command := range []string{"/lottery", "/kill"} {
		tg.Reset()
		testkit.Feed(t, testkit.GroupMessage(-1, 7, command))
		if runs != 0 || !strings.Contains(tg.Texts(), "无使用权限") {
			t.Errorf("%s 执行了 %d 次，提示 %q", command, runs, tg.Texts())
		}
	}
	role = "creator"
	b.SetOwnerID(7)
	testkit.Feed(t, testkit.GroupMessage(-1, 7, "/lottery"), testkit.GroupMessage(-1, 7, "/kill"))
	if runs != 2 {
		t.Errorf("有权限时应执行两次，实际 %d", runs)
	}
}
