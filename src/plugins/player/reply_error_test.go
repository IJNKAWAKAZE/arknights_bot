package player

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestLoadErrorText(t *testing.T) {
	netErr := fmt.Errorf("[skland] %w", &url.Error{Op: "Get", URL: "https://example.com/info?uid=12345", Err: errors.New("timeout")})
	if got := loadErrorText(netErr); strings.Contains(got, "12345") || strings.Contains(got, "example.com") {
		t.Errorf("错误提示泄露了请求地址: %s", got)
	}
	if got := loadErrorText(errors.New("token已失效请重新登录！")); got != "token已失效请重新登录！" {
		t.Errorf("业务错误应原样提示，得到 %q", got)
	}
}
