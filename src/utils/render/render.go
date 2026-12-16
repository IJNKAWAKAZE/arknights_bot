// Package render 把数据套进模板并截图成图片。
//
// 调用方先准备好数据，再调用 Image；取数据时的错误由调用方直接处理，不需要经过网页。
package render

import (
	"arknights_bot/utils/media"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

// pagePath 是浏览器读取待截图页面的地址。
// 用查询参数而不是子路径，这样模板里的相对地址（assets/...）仍然从根目录解析。
const pagePath = "/render"

var (
	templates *template.Template

	pagesMu sync.Mutex
	pages   = make(map[string][]byte)
)

// Load 一次性加载全部模板，必须在启动 Web 服务和机器人之前调用。
// 加载后模板只读，可以安全地并发使用。
func Load(pattern string) error {
	t, err := template.ParseGlob(pattern)
	if err != nil {
		return err
	}
	templates = t
	return nil
}

// Templates 返回已加载的模板，供 Web 服务使用
func Templates() *template.Template {
	return templates
}

// Register 注册待截图页面的访问路由
func Register(r *gin.Engine) {
	r.GET(pagePath, func(c *gin.Context) {
		pagesMu.Lock()
		page, ok := pages[c.Query("id")]
		pagesMu.Unlock()
		if !ok {
			c.Status(http.StatusNotFound)
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", page)
	})
}

// Options 是截图选项
type Options struct {
	Scale  float64 // 缩放倍数，越大图片越清晰
	WaitMs float64 // 资源加载完成后额外等待的毫秒数，用于图表动画
}

// Image 用 data 渲染模板 name，返回 JPEG 截图
func Image(name string, data any, opts Options) ([]byte, error) {
	id, err := addPage(name, data)
	if err != nil {
		return nil, err
	}
	defer removePage(id)
	url := fmt.Sprintf("http://localhost:%s%s?id=%s", viper.GetString("http.port"), pagePath, id)
	return media.Screenshot(url, opts.WaitMs, opts.Scale)
}

// addPage 渲染页面并暂存，返回随机编号。页面只在截图期间存在，编号无法被猜到。
func addPage(name string, data any) (string, error) {
	if templates == nil {
		return "", errors.New("模板尚未加载")
	}
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("渲染模板 %s 失败: %w", name, err)
	}
	key := make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	id := hex.EncodeToString(key)
	pagesMu.Lock()
	pages[id] = buf.Bytes()
	pagesMu.Unlock()
	return id, nil
}

func removePage(id string) {
	pagesMu.Lock()
	delete(pages, id)
	pagesMu.Unlock()
}
