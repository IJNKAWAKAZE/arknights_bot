// Package testkit 提供测试用的假 Telegram、假数据库和内存 Redis。
// 只被 _test.go 引用，不会编译进正式程序。
package testkit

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
	"net/url"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Call 是机器人发出的一次 Telegram 请求
type Call struct {
	Method string
	Form   url.Values
}

// Telegram 是假的 Telegram 服务端，记录收到的请求
type Telegram struct {
	mu    sync.Mutex
	calls []Call
	next  int64
	// Reply 可以改写某个请求的应答，返回空串时使用默认应答
	Reply func(Call) string
}

// NewTelegram 启动假服务端，并把 config.Arknights 指向它
func NewTelegram(t testing.TB) *Telegram {
	tg := &Telegram{next: 1000}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			_ = r.ParseMultipartForm(32 << 20)
		} else {
			_ = r.ParseForm()
		}
		_, _ = io.WriteString(w, tg.answer(Call{Method: path.Base(r.URL.Path), Form: r.Form}))
	}))
	t.Cleanup(srv.Close)
	api, err := tgbotapi.NewBotAPIWithAPIEndpoint("token", srv.URL+"/bot%s/%s")
	if err != nil {
		t.Fatal(err)
	}
	config.Arknights = api.AddHandle()
	tg.Reset()
	return tg
}

func (tg *Telegram) answer(call Call) string {
	tg.mu.Lock()
	defer tg.mu.Unlock()
	tg.calls = append(tg.calls, call)
	if tg.Reply != nil {
		if reply := tg.Reply(call); reply != "" {
			return reply
		}
	}
	message := func() string {
		tg.next++
		return fmt.Sprintf(`{"message_id":%d,"date":0,"chat":{"id":%s,"type":"supergroup"}}`, tg.next, call.Form.Get("chat_id"))
	}
	result := "true"
	switch call.Method {
	case "getMe":
		result = `{"id":1,"is_bot":true,"first_name":"T","username":"test_bot"}`
	case "sendMessage", "sendPhoto", "sendDocument", "sendVideo", "sendPoll", "sendVoice", "sendRichMessage":
		result = message()
	case "sendMediaGroup":
		result = "[" + message() + "]"
	case "getChat":
		result = fmt.Sprintf(`{"id":%s,"type":"supergroup","title":"测试群"}`, call.Form.Get("chat_id"))
	}
	return `{"ok":true,"result":` + result + `}`
}

// Fail 生成 Telegram 的错误应答
func Fail(code int, description string) string {
	return fmt.Sprintf(`{"ok":false,"error_code":%d,"description":%q}`, code, description)
}

// Calls 返回指定方法的请求，method 为空时返回全部
func (tg *Telegram) Calls(method string) []Call {
	tg.mu.Lock()
	defer tg.mu.Unlock()
	var calls []Call
	for _, call := range tg.calls {
		if method == "" || call.Method == method {
			calls = append(calls, call)
		}
	}
	return calls
}

// Texts 返回所有发送过的文本、图片说明和富消息内容
func (tg *Telegram) Texts() string {
	var texts []string
	for _, call := range tg.Calls("") {
		for _, key := range []string{"text", "caption", "media", "rich_message"} {
			if v := call.Form.Get(key); v != "" {
				texts = append(texts, v)
			}
		}
	}
	return strings.Join(texts, "\n")
}

// Reset 清空记录
func (tg *Telegram) Reset() {
	tg.mu.Lock()
	tg.calls = nil
	tg.mu.Unlock()
}

// NewRedis 启动内存 Redis，并把 config.GoRedis 指向它
func NewRedis(t testing.TB) *miniredis.Miniredis {
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	config.GoRedis = redis.NewClient(&redis.Options{Addr: server.Addr()})
	return server
}

// Row 是一行查询结果：列名 → 值
type Row map[string]any

// DB 是假数据库，Query 按语句返回数据，写入语句记录在 Execs
type DB struct {
	mu    sync.Mutex
	Query func(query string, args []any) ([]Row, error)
	Exec  func(query string, args []any) error
	execs []string
}

// NewDB 把 config.DBEngine 指向假数据库
func NewDB(t testing.TB, query func(query string, args []any) ([]Row, error)) *DB {
	db := &DB{Query: query}
	gdb, err := gorm.Open(mysql.New(mysql.Config{Conn: sql.OpenDB(connector{db}), SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	config.DBEngine = gdb
	return db
}

// Execs 返回执行过的写入语句，参数附在语句后面
func (d *DB) Execs() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return strings.Join(d.execs, "\n")
}

type connector struct{ db *DB }

func (c connector) Connect(context.Context) (driver.Conn, error) { return conn{c.db}, nil }
func (c connector) Driver() driver.Driver                        { return nil }

type conn struct{ db *DB }

func (conn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unsupported") }
func (conn) Close() error                        { return nil }
func (conn) Begin() (driver.Tx, error)           { return tx{}, nil }

type tx struct{}

func (tx) Commit() error   { return nil }
func (tx) Rollback() error { return nil }

func values(args []driver.NamedValue) []any {
	list := make([]any, len(args))
	for i, arg := range args {
		list[i] = arg.Value
	}
	return list
}

func (c conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.db.mu.Lock()
	defer c.db.mu.Unlock()
	if c.db.Exec != nil {
		if err := c.db.Exec(query, values(args)); err != nil {
			return nil, err
		}
	}
	c.db.execs = append(c.db.execs, fmt.Sprint(query, " ", values(args)))
	return driver.RowsAffected(1), nil
}

func (c conn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	var found []Row
	if c.db.Query != nil {
		var err error
		if found, err = c.db.Query(query, values(args)); err != nil {
			return nil, err
		}
	}
	r := &rows{}
	if len(found) > 0 {
		for col := range found[0] {
			r.cols = append(r.cols, col)
		}
	}
	for _, row := range found {
		line := make([]driver.Value, len(r.cols))
		for i, col := range r.cols {
			line[i] = row[col]
		}
		r.rows = append(r.rows, line)
	}
	return r, nil
}

type rows struct {
	cols []string
	rows [][]driver.Value
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if len(r.rows) == 0 {
		return io.EOF
	}
	copy(dest, r.rows[0])
	r.rows = r.rows[1:]
	return nil
}

// Feed 让机器人依次处理若干条更新（JSON），等待处理完成后返回
func Feed(t testing.TB, updates ...string) {
	t.Helper()
	ch := make(chan tgbotapi.Update, len(updates))
	for _, raw := range updates {
		var u tgbotapi.Update
		if err := json.Unmarshal([]byte(raw), &u); err != nil {
			t.Fatal(err)
		}
		ch <- u
	}
	close(ch)
	if err := config.Arknights.Serve(context.Background(), ch); err != nil {
		t.Fatal(err)
	}
}

// PrivateMessage 生成一条私聊消息
func PrivateMessage(user int64, text string) string {
	return Message(user, user, "private", text)
}

// GroupMessage 生成一条群消息
func GroupMessage(chat, user int64, text string) string {
	return Message(chat, user, "supergroup", text)
}

// Message 生成一条消息，以 / 开头时带上命令标记
func Message(chat, user int64, chatType, text string) string {
	entities := ""
	if strings.HasPrefix(text, "/") {
		cmd, _, _ := strings.Cut(text, " ")
		entities = fmt.Sprintf(`,"entities":[{"type":"bot_command","offset":0,"length":%d}]`, len(cmd))
	}
	return fmt.Sprintf(`{"message":{"message_id":5,"date":%d,"chat":{"id":%d,"type":%q,"title":"测试群"},"from":{"id":%d,"first_name":"U"},"text":%q%s}}`,
		time.Now().Unix()+1, chat, chatType, user, text, entities)
}

// Click 生成一次按钮点击
func Click(chat, user int64, data string) string {
	return fmt.Sprintf(`{"callback_query":{"id":"1","from":{"id":%d,"first_name":"U"},"data":%q,"message":{"message_id":99,"chat":{"id":%d,"type":"private"}}}}`, user, data, chat)
}
