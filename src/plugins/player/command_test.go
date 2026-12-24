package player

import (
	"arknights_bot/config"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const owner, stranger = int64(7), int64(8)

// fakeDB 只认识绑定相关的几条查询：用户 7 绑定了 uids 里的角色
type fakeDB struct {
	uids   []string
	server string   // 角色所属账号的服务器
	global []string // 这些角色属于国际服账号，不受 server 影响
	fail   bool
}

func (d *fakeDB) Connect(context.Context) (driver.Conn, error) { return d, nil }
func (d *fakeDB) Driver() driver.Driver                        { return nil }
func (d *fakeDB) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("unsupported") }
func (d *fakeDB) Close() error                                 { return nil }
func (d *fakeDB) Begin() (driver.Tx, error)                    { return nil, errors.New("unsupported") }
func (d *fakeDB) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if d.fail {
		return nil, errors.New("db down")
	}
	r := &fakeRows{cols: []string{"user_number", "uid", "player_name", "server_name"}}
	if len(args) == 0 || args[0].Value != owner {
		return r, nil
	}
	if strings.Contains(query, "from user_player where") {
		for _, uid := range d.uids {
			r.rows = append(r.rows, []driver.Value{owner, uid, "角色" + uid, "官服"})
		}
	} else if len(d.uids) > 0 {
		server := d.server
		if len(args) > 1 && slices.Contains(d.global, args[1].Value.(string)) {
			server = "国际服"
		}
		r.rows = append(r.rows, []driver.Value{owner, "", "", server})
	}
	return r, nil
}

type fakeRows struct {
	cols []string
	rows [][]driver.Value
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if len(r.rows) == 0 {
		return io.EOF
	}
	copy(dest, r.rows[0])
	r.rows = r.rows[1:]
	return nil
}

type harness struct {
	t     *testing.T
	b     *tgbotapi.Bot
	mu    sync.Mutex
	calls []string // "方法 文本 键盘"
	runs  []string // 执行过的 uid:参数
}

func newHarness(t *testing.T, db *fakeDB, cmd command) *harness {
	h := &harness{t: t}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		method := path.Base(r.URL.Path)
		h.mu.Lock()
		h.calls = append(h.calls, method+" "+r.PostForm.Get("text")+" "+r.PostForm.Get("reply_markup"))
		h.mu.Unlock()
		result := "true"
		switch method {
		case "getMe":
			result = `{"id":1,"is_bot":true,"first_name":"T","username":"test_bot"}`
		case "sendMessage":
			result = `{"message_id":99,"date":0,"chat":{"id":7,"type":"private"}}`
		}
		fmt.Fprintf(w, `{"ok":true,"result":%s}`, result)
	}))
	t.Cleanup(srv.Close)
	api, err := tgbotapi.NewBotAPIWithAPIEndpoint("token", srv.URL+"/bot%s/%s")
	if err != nil {
		t.Fatal(err)
	}
	h.b = api.AddHandle()
	h.b.OnDenied = func(c *tgbotapi.Context, _ tgbotapi.Denial) { _ = c.Alert("denied") }

	gdb, err := gorm.Open(mysql.New(mysql.Config{Conn: sql.OpenDB(db), SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	config.Arknights, config.DBEngine = h.b, gdb
	// 删除队列写入失败只记日志，不影响流程
	config.GoRedis = redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})

	if cmd.run == nil {
		cmd.run = func(q *query) error { h.runs = append(h.runs, q.UID+":"+q.Args); return nil }
	}
	h.b.Command("test", cmd.handle)
	h.b.Callback("player", SelectPlayer)
	h.b.Wait(ImportGachaWait, ImportGachaFile)
	return h
}

// feed 处理一条更新，返回期间机器人发出的请求
func (h *harness) feed(update string) string {
	h.t.Helper()
	var u tgbotapi.Update
	if err := json.Unmarshal([]byte(update), &u); err != nil {
		h.t.Fatal(err)
	}
	h.mu.Lock()
	h.calls = nil
	h.mu.Unlock()
	ch := make(chan tgbotapi.Update, 1)
	ch <- u
	close(ch)
	if err := h.b.Serve(context.Background(), ch); err != nil {
		h.t.Fatal(err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.calls, "\n")
}

func message(text string) string {
	entities := ""
	if strings.HasPrefix(text, "/") {
		cmd, _, _ := strings.Cut(text, " ")
		entities = fmt.Sprintf(`,"entities":[{"type":"bot_command","offset":0,"length":%d}]`, len(cmd))
	}
	return fmt.Sprintf(`{"message":{"message_id":5,"date":%d,"chat":{"id":7,"type":"private"},"from":{"id":7,"first_name":"U"},"text":%q%s}}`, time.Now().Unix()+1, text, entities)
}

func click(from int64, data string) string {
	return fmt.Sprintf(`{"callback_query":{"id":"1","from":{"id":%d,"first_name":"U"},"data":%q,"message":{"message_id":99,"chat":{"id":7,"type":"private"}}}}`, from, data)
}

func (h *harness) wantRuns(want ...string) {
	h.t.Helper()
	if strings.Join(h.runs, "|") != strings.Join(want, "|") {
		h.t.Errorf("执行记录 %v，期望 %v", h.runs, want)
	}
}

func contains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("缺少 %q，实际请求:\n%s", want, got)
	}
}

func TestSinglePlayerRunsDirectly(t *testing.T) {
	h := newHarness(t, &fakeDB{uids: []string{"100"}, server: "官服"}, command{})
	h.feed(message("/test 5,6"))
	h.wantRuns("100:5,6")
}

func TestChoosePlayer(t *testing.T) {
	h := newHarness(t, &fakeDB{uids: []string{"100", "200"}, server: "官服"}, command{prompt: "选一个"})
	sent := h.feed(message("/test all"))
	contains(t, sent, "选一个")
	h.wantRuns()

	var kb tgbotapi.InlineKeyboardMarkup
	if err := json.Unmarshal([]byte(sent[strings.Index(sent, "{"):]), &kb); err != nil {
		t.Fatal(err)
	}
	if len(kb.InlineKeyboard) != 2 {
		t.Fatalf("应有两个按钮: %+v", kb)
	}
	data := *kb.InlineKeyboard[1][0].CallbackData
	if len(data) > 64 {
		t.Errorf("回调数据超过 64 字节: %s", data)
	}

	// 别人点击被拒绝，并且不能让按钮失效
	contains(t, h.feed(click(stranger, data)), "denied")
	h.wantRuns()
	h.feed(click(owner, data))
	h.wantRuns("200:all")
	// 重复点击不会重复执行
	contains(t, h.feed(click(owner, data)), "选择已失效")
	h.wantRuns("200:all")
}

func TestCommandTips(t *testing.T) {
	check := func(args string) string {
		if args == "bad" {
			return "参数错误"
		}
		return ""
	}
	for _, tc := range []struct {
		name, text, want string
		db               *fakeDB
	}{
		{"参数错误", "/test bad", "参数错误", &fakeDB{uids: []string{"1"}}},
		{"未绑定", "/test", "未查询到绑定账号", &fakeDB{}},
		{"国际服", "/test", "国际服暂不支持此功能（原因）", &fakeDB{uids: []string{"1"}, server: "国际服"}},
		{"数据库故障", "/test", "数据库操作失败", &fakeDB{fail: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.db, command{cnOnly: "原因", check: check})
			contains(t, h.feed(message(tc.text)), tc.want)
			h.wantRuns()
		})
	}
}

// 只支持国服的命令不让用户选国际服的角色；只剩一个国服角色时直接执行
func TestCNOnlySkipsGlobalPlayers(t *testing.T) {
	db := &fakeDB{uids: []string{"100", "200", "300"}, server: "国服", global: []string{"200"}}
	h := newHarness(t, db, command{cnOnly: "原因"})
	sent := h.feed(message("/test"))
	if !strings.Contains(sent, "角色100") || !strings.Contains(sent, "角色300") || strings.Contains(sent, "角色200") {
		t.Errorf("可选的角色不对:\n%s", sent)
	}

	db.global = []string{"200", "300"}
	h = newHarness(t, db, command{cnOnly: "原因"})
	h.feed(message("/test"))
	h.wantRuns("100:")

	// 国服和国际服都能用的命令照常列出全部角色
	h = newHarness(t, db, command{})
	sent = h.feed(message("/test"))
	if !strings.Contains(sent, "角色200") {
		t.Errorf("应当列出国际服角色:\n%s", sent)
	}
}

func TestPanicIsReported(t *testing.T) {
	h := newHarness(t, &fakeDB{uids: []string{"1"}}, command{run: func(*query) error { panic("boom") }})
	contains(t, h.feed(message("/test")), "处理失败")
}

func TestImportGachaKeepsWaitingAfterWrongFile(t *testing.T) {
	h := newHarness(t, &fakeDB{uids: []string{"100"}}, command{run: askGachaFile})
	contains(t, h.feed(message("/test")), "导出的json文件")
	// 连续两次发错，两次都要有提示，说明等待状态没有丢
	contains(t, h.feed(message("不是文件")), "导入文件格式错误")
	contains(t, h.feed(message("还不是文件")), "导入文件格式错误")
}
