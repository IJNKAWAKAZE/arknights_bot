package media

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arknights_bot/config"

	"github.com/spf13/viper"
)

func TestOCR(t *testing.T) {
	status, reply := http.StatusOK, `{"ParsedResults":[{"ParsedText":"近卫干员\n治疗"}],"IsErroredOnProcessing":false}`
	var key, form string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("Apikey")
		raw, _ := io.ReadAll(r.Body)
		form = string(raw)
		w.WriteHeader(status)
		io.WriteString(w, reply)
	}))
	defer srv.Close()
	old := ocrAddr
	ocrAddr = srv.URL
	t.Cleanup(func() {
		ocrAddr = old
		viper.Set("ocr.key", "")
		config.Reload()
	})

	// 没有配置 key 时用公共演示 key
	text, err := OCR(strings.NewReader("图片内容"), "chs", "2")
	if err != nil || text != "近卫干员\n治疗" {
		t.Errorf("text = %q, err = %v", text, err)
	}
	if key != "helloworld" || !strings.Contains(form, "图片内容") || !strings.Contains(form, "chs") {
		t.Errorf("key = %q, 请求内容: %s", key, form)
	}

	viper.Set("ocr.key", "my-key")
	config.Reload()
	if _, err := OCR(strings.NewReader("x"), "chs", "2"); err != nil || key != "my-key" {
		t.Errorf("key = %q, err = %v", key, err)
	}

	// 被限流
	status, reply = http.StatusTooManyRequests, `{"error":"E584: Rate limit reached","retryAfter":120}`
	if _, err := OCR(strings.NewReader("x"), "chs", "2"); !errors.Is(err, ErrOCRBusy) {
		t.Errorf("限流时 err = %v", err)
	}

	// 识别出错
	status, reply = http.StatusOK, `{"IsErroredOnProcessing":true,"ErrorMessage":["E301: Unable to process"]}`
	if _, err := OCR(strings.NewReader("x"), "chs", "2"); err == nil || errors.Is(err, ErrOCRBusy) || !strings.Contains(err.Error(), "E301") {
		t.Errorf("识别出错时 err = %v", err)
	}
}
