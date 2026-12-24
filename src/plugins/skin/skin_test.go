package skin

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"arknights_bot/utils/search"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// setup 准备假的 Telegram、Redis 和 Telegraph，并加载一个有三张立绘的干员
func setup(t *testing.T) (tg *testkit.Telegram, telegraphCalls *int) {
	tg = testkit.NewTelegram(t)
	redis := testkit.NewRedis(t)
	redis.Set("operatorList", `[{"name":"能天使","skins":[{"url":"https://img/1.png?a=1&b=2"},{"url":"https://img/2.png"},{"name":"<夏日>","url":"https://img/s1.png"}]}]`)
	telegraphCalls = new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/telegraph" {
			*telegraphCalls++
			io.WriteString(w, `{"ok":true,"result":{"url":"https://telegra.ph/page"}}`)
			return
		}
		io.WriteString(w, `[]`)
	}))
	t.Cleanup(srv.Close)
	viper.Set("api.enemy", srv.URL)
	viper.Set("api.telegraph", srv.URL+"/telegraph")
	config.Reload()
	search.SetDataNeedUpdate()
	config.Arknights.Command("skin", SkinHandle)
	return tg, telegraphCalls
}

// 皮肤直接在聊天里以幻灯片显示，不再建 Telegraph 页面
func TestSkinSlideshow(t *testing.T) {
	tg, telegraphCalls := setup(t)
	testkit.Feed(t, testkit.GroupMessage(-100, 7, "/skin 能天使"))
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
	want := `<tg-slideshow><img src="https://img/1.png?a=1&amp;b=2"/><img src="https://img/2.png"/><img src="https://img/s1.png"/>` +
		`<figcaption>能天使的立绘和皮肤：&lt;夏日&gt;</figcaption></tg-slideshow>`
	if message.Html != want {
		t.Errorf("html:\n%s\n应为:\n%s", message.Html, want)
	}
	if !strings.Contains(sent[0].Form.Get("reply_parameters"), `"message_id":5`) {
		t.Errorf("应当回复查询的那条消息: %s", sent[0].Form.Get("reply_parameters"))
	}
	if *telegraphCalls != 0 {
		t.Error("富消息发送成功时不应当再建 Telegraph 页面")
	}
}

// 富消息被拒绝时退回 Telegraph 页面
func TestSkinFallsBackToTelegraph(t *testing.T) {
	tg, telegraphCalls := setup(t)
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "sendRichMessage" {
			return testkit.Fail(400, "Bad Request: WEBPAGE_MEDIA_EMPTY")
		}
		return ""
	}
	testkit.Feed(t, testkit.GroupMessage(-100, 7, "/skin 能天使"))
	if *telegraphCalls != 1 || !strings.Contains(tg.Texts(), "https://telegra.ph/page") {
		t.Errorf("应当回复 Telegraph 链接: %q", tg.Texts())
	}
}

func TestSkinNotFound(t *testing.T) {
	tg, _ := setup(t)
	testkit.Feed(t, testkit.GroupMessage(-100, 7, "/skin 不存在"))
	if !strings.Contains(tg.Texts(), "查无此人") || len(tg.Calls("sendRichMessage")) != 0 {
		t.Errorf("回复是 %q", tg.Texts())
	}
}
