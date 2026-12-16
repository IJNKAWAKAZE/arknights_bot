package render

import (
	"arknights_bot/plugins/skland"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

func get(r http.Handler, url string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
	return w
}

// 并发渲染不同模板时，每个请求都必须拿到自己的页面
func TestConcurrentPagesDoNotMix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	for _, name := range []string{"A", "B"} {
		if err := os.WriteFile(filepath.Join(dir, name+".tmpl"), []byte(name+":{{.}}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Load(filepath.Join(dir, "*.tmpl")); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.SetHTMLTemplate(Templates())
	Register(r)
	for _, name := range []string{"A", "B"} {
		r.GET("/"+name, func(c *gin.Context) { c.HTML(http.StatusOK, name+".tmpl", c.Query("n")) })
	}

	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := string("AB"[i%2])
			want := fmt.Sprintf("%s:%d", name, i)
			if got := get(r, fmt.Sprintf("/%s?n=%d", name, i)).Body.String(); got != want {
				t.Errorf("网页路由返回 %q，期望 %q", got, want)
			}
			id, err := addPage(name+".tmpl", i)
			if err != nil {
				t.Error(err)
				return
			}
			if got := get(r, "/render?id="+id).Body.String(); got != want {
				t.Errorf("截图页返回 %q，期望 %q", got, want)
			}
			removePage(id)
			if code := get(r, "/render?id="+id).Code; code != http.StatusNotFound {
				t.Errorf("截图结束后页面仍可访问: %d", code)
			}
		}()
	}
	wg.Wait()
	if len(pages) != 0 {
		t.Errorf("残留 %d 个页面", len(pages))
	}
}

func TestProjectTemplates(t *testing.T) {
	const dir = "../../../template/"
	if err := Load(dir + "*.tmpl"); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(dir + "*.tmpl")
	if len(files) == 0 {
		t.Fatal("没有找到模板")
	}
	for _, f := range files {
		if Templates().Lookup(filepath.Base(f)) == nil {
			t.Errorf("模板 %s 未加载", f)
		}
	}

	state := &skland.PlayerStatistic{PlayerName: "测试<b>"}
	state.Ap.Current, state.Ap.Max = 12, 135
	id, err := addPage("State.tmpl", state)
	if err != nil {
		t.Fatal(err)
	}
	defer removePage(id)
	html := string(pages[id])
	for _, want := range []string{"Dr 测试&lt;b&gt;", "12/135", `id="main"`} {
		if !strings.Contains(html, want) {
			t.Errorf("状态页缺少 %q", want)
		}
	}
	if _, err := addPage("NotExist.tmpl", nil); err == nil {
		t.Error("模板不存在时应返回错误")
	}
}
