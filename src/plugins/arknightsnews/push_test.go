package arknightsnews

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func item(id string, age time.Duration, pics int) string {
	var list []string
	for i := 0; i < pics; i++ {
		list = append(list, `{"url":"http://img/a.png","height":10,"width":10}`)
	}
	return fmt.Sprintf(`{"id_str":%q,"type":"DYNAMIC_TYPE_DRAW","modules":{"module_author":{"pub_ts":%d},"module_dynamic":{"major":{"opus":{"summary":{"text":"动态%s"},"pics":[%s]}}}}}`,
		id, time.Now().Add(-age).Unix(), id, strings.Join(list, ","))
}

// setup 返回假 Telegram 和可修改的动态列表
func setup(t *testing.T) (*testkit.Telegram, *[]string) {
	items := &[]string{}
	buvidCookie = ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"code":0,"data":{"items":[%s]}}`, strings.Join(*items, ","))
	}))
	t.Cleanup(srv.Close)
	for _, key := range []string{"api.bilibili_buvid", "api.bilibili_register_buvid", "api.bilibili_dynamic"} {
		viper.Set(key, srv.URL)
	}
	config.Reload()
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	testkit.NewDB(t, func(string, []any) ([]testkit.Row, error) {
		return []testkit.Row{{"group_number": int64(-1)}, {"group_number": int64(-2)}}, nil
	})
	old := getImage
	getImage = func(string) []byte { return []byte("png") }
	t.Cleanup(func() { getImage = old })
	return tg, items
}

// rejectRich 让假的 Telegram 拒绝富消息，这样会退回普通消息的发送方式
func rejectRich(tg *testkit.Telegram) {
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "sendRichMessage" {
			return testkit.Fail(400, "Bad Request: RICH_MESSAGE_INVALID")
		}
		return ""
	}
}

// 动态作为一条富消息发送：短文直接显示，图片拼在一起，最后带上原动态的链接
func TestRichMessage(t *testing.T) {
	d := Dynamic{ID: "9", Text: "新活动 <限时> 开启\n快来 & 参加"}
	files := []file{
		{name: "a.png", data: []byte("a")},
		{name: "b.mp4", data: []byte("b"), video: true},
		{name: "long.png", data: []byte("c"), tall: true},
	}
	html, media := richMessage(d, files)
	want := `<p>新活动 &lt;限时&gt; 开启<br>快来 &amp; 参加</p>` +
		`<tg-collage><img src="tg://photo?id=m0"/><video src="tg://video?id=m1"></video></tg-collage>` +
		`<tg-document src="tg://document?id=m2"></tg-document>` +
		`<p><a href="https://t.bilibili.com/9">查看原动态</a></p>`
	if html != want {
		t.Errorf("html:\n%s\n应为:\n%s", html, want)
	}
	if len(media) != 3 || media[0].ID != "m0" || media[2].ID != "m2" {
		t.Errorf("media: %+v", media)
	}

	// 只有一张图时不用拼贴；没有文字时不留空段落
	html, _ = richMessage(Dynamic{ID: "9"}, files[:1])
	if html != `<img src="tg://photo?id=m0"/><p><a href="https://t.bilibili.com/9">查看原动态</a></p>` {
		t.Errorf("单张图: %s", html)
	}
}

// 长文折叠起来，不刷屏
func TestRichMessageFoldsLongText(t *testing.T) {
	manyLines := strings.Repeat("一行\n", 10)
	longLine := strings.Repeat("字", 300)
	for name, text := range map[string]string{"行数多": manyLines, "字数多": longLine} {
		html, _ := richMessage(Dynamic{ID: "1", Text: text}, nil)
		if !strings.HasPrefix(html, "<blockquote expandable>") || strings.Contains(html, "<p>一行") {
			t.Errorf("%s 的动态应当折叠: %.80s", name, html)
		}
	}
	html, _ := richMessage(Dynamic{ID: "1", Text: "短短一句"}, nil)
	if strings.Contains(html, "blockquote") {
		t.Errorf("短文不应折叠: %s", html)
	}
}

// 富消息被拒绝时退回原来的发送方式，群里照样能收到
func TestFallsBackWhenRichRejected(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 1)}
	rejectRich(tg)
	BilibiliNews()
	photos := tg.Calls("sendPhoto")
	if len(photos) != 2 || photos[0].Form.Get("caption") != "动态1" {
		t.Errorf("应当退回普通图片消息: %v", tg.Calls(""))
	}
	tg.Reset()
	BilibiliNews()
	if len(tg.Calls("")) != 0 {
		t.Error("退回发送成功后不应再发")
	}
}

func TestPushesEveryNewDynamicInOrder(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("3", time.Second, 0), item("2", time.Minute, 1), item("1", 48*time.Hour, 0)}
	BilibiliNews()
	texts := tg.Texts()
	if strings.Contains(texts, "动态1") {
		t.Error("过旧的动态不应推送")
	}
	if i, j := strings.Index(texts, "动态2"), strings.Index(texts, "动态3"); i < 0 || j < i {
		t.Errorf("两条新动态都要按先后顺序推送:\n%s", texts)
	}
	tg.Reset()
	BilibiliNews()
	if n := len(tg.Calls("")); n != 0 {
		t.Errorf("不应重复推送，实际 %d 次请求", n)
	}
}

func TestRetryOnlyFailedGroup(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 0)}
	down := true
	tg.Reply = func(c testkit.Call) string {
		if down && c.Form.Get("chat_id") == "-2" {
			return testkit.Fail(502, "Bad Gateway")
		}
		return ""
	}
	BilibiliNews()
	tg.Reset()
	down = false
	BilibiliNews()
	if calls := tg.Calls("sendRichMessage"); len(calls) != 1 || calls[0].Form.Get("chat_id") != "-2" {
		t.Errorf("只应重发给失败的群: %v", calls)
	}
	tg.Reset()
	BilibiliNews()
	if len(tg.Calls("")) != 0 {
		t.Error("成功后不应再发")
	}
}

func TestImageDownloadFailure(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 2)}
	getImage = func(string) []byte { return nil }
	BilibiliNews()
	if len(tg.Calls("")) != 0 {
		t.Error("图片没下载到时应等下一轮")
	}
	for i := 0; i < maxAttempts; i++ {
		BilibiliNews()
	}
	sent := tg.Calls("sendRichMessage")
	if len(sent) != 2 {
		t.Fatalf("多次失败后应只发文字，实际 %d 条", len(sent))
	}
	if strings.Contains(sent[0].Form.Get("rich_message"), "tg://photo") {
		t.Errorf("没下载到的图片不应出现在消息里: %s", sent[0].Form.Get("rich_message"))
	}
}

func TestRejectedImagesFallBack(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 2)}
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "sendRichMessage" {
			return testkit.Fail(400, "Bad Request: RICH_MESSAGE_INVALID")
		}
		if c.Method == "sendMediaGroup" && strings.Contains(c.Form.Get("media"), `"photo"`) {
			return testkit.Fail(400, "Bad Request: PHOTO_INVALID_DIMENSIONS")
		}
		return ""
	}
	BilibiliNews()
	if !strings.Contains(tg.Texts(), `"document"`) {
		t.Errorf("应改为文件发送:\n%s", tg.Texts())
	}
}

func TestLargeAlbum(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 11)}
	rejectRich(tg)
	BilibiliNews()
	if n := len(tg.Calls("sendMediaGroup")); n != 4 {
		t.Errorf("11 张图、两个群应发 4 个相册，实际 %d", n)
	}
	for n, want := range map[int][]int{2: {2}, 10: {10}, 11: {9, 2}, 18: {10, 8}, 21: {10, 9, 2}} {
		if got := albums(n); !slices.Equal(got, want) {
			t.Errorf("albums(%d) = %v，期望 %v", n, got, want)
		}
	}
}

func TestClip(t *testing.T) {
	if got := clip("ab😀c", 4); got != "ab😀......" {
		t.Error(got)
	}
	if got := clip("ab😀", 4); got != "ab😀" {
		t.Error(got)
	}
}

// buvid 申请一次后反复使用；接口报错后下次重新申请
func TestBuvidIsReused(t *testing.T) {
	setup(t)
	requests := map[string]int{}
	code := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests[r.URL.Path]++
		switch r.URL.Path {
		case "/buvid":
			fmt.Fprint(w, `{"code":0,"data":{"b_3":"B3","b_4":"B4"}}`)
		case "/dynamic":
			if r.Header.Get("Cookie") != "buvid3=B3; buvid4=B4" {
				t.Errorf("Cookie = %q", r.Header.Get("Cookie"))
			}
			fmt.Fprintf(w, `{"code":%d,"data":{"items":[]}}`, code)
		default:
			fmt.Fprint(w, `{"code":0}`)
		}
	}))
	t.Cleanup(srv.Close)
	viper.Set("api.bilibili_buvid", srv.URL+"/buvid")
	viper.Set("api.bilibili_register_buvid", srv.URL+"/register")
	viper.Set("api.bilibili_dynamic", srv.URL+"/dynamic")
	config.Reload()
	check := func(step string, buvid, register, dynamic int) {
		t.Helper()
		if requests["/buvid"] != buvid || requests["/register"] != register || requests["/dynamic"] != dynamic {
			t.Errorf("%s: 请求次数 %v", step, requests)
		}
	}

	BilibiliNews()
	BilibiliNews()
	BilibiliNews()
	check("连续三次轮询", 1, 1, 3)

	code = -352 // 被风控
	BilibiliNews()
	code = 0
	BilibiliNews()
	check("报错后重新申请", 2, 2, 5)
}
