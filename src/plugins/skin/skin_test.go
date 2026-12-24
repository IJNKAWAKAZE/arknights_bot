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

// setup 准备假的 Telegram 和 Redis，并加载一个有三张立绘的干员
func setup(t *testing.T) *testkit.Telegram {
	tg := testkit.NewTelegram(t)
	redis := testkit.NewRedis(t)
	redis.Set("operatorList", `[{"name":"能天使","skins":[{"url":"https://img/1.png?a=1&b=2"},{"url":"https://img/2.png"},{"name":"<夏日>","url":"https://img/s1.png"}]}]`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[]`)
	}))
	t.Cleanup(srv.Close)
	viper.Set("api.enemy", srv.URL)
	config.Reload()
	search.SetDataNeedUpdate()
	config.Arknights.Command("skin", SkinHandle)
	return tg
}

// 皮肤直接在聊天里以幻灯片显示
func TestSkinSlideshow(t *testing.T) {
	tg := setup(t)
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
	if len(tg.Calls("sendMediaGroup")) != 0 {
		t.Error("富消息发送成功时不应当再发相册")
	}
}

// 富消息被拒绝时改用相册
func TestSkinFallsBackToAlbum(t *testing.T) {
	tg := setup(t)
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "sendRichMessage" {
			return testkit.Fail(400, "Bad Request: WEBPAGE_MEDIA_EMPTY")
		}
		return ""
	}
	testkit.Feed(t, testkit.GroupMessage(-100, 7, "/skin 能天使"))
	albums := tg.Calls("sendMediaGroup")
	if len(albums) != 1 {
		t.Fatalf("应当发一个相册: %v", tg.Calls(""))
	}
	media := albums[0].Form.Get("media")
	for _, want := range []string{"https://img/1.png?a=1\\u0026b=2", "https://img/2.png", "https://img/s1.png", "能天使的立绘和皮肤：\\u003c夏日\\u003e"} {
		if !strings.Contains(media, want) {
			t.Errorf("相册里缺少 %s: %s", want, media)
		}
	}
}

func TestSkinNotFound(t *testing.T) {
	tg := setup(t)
	testkit.Feed(t, testkit.GroupMessage(-100, 7, "/skin 不存在"))
	if !strings.Contains(tg.Texts(), "查无此人") || len(tg.Calls("sendRichMessage")) != 0 {
		t.Errorf("回复是 %q", tg.Texts())
	}
}
