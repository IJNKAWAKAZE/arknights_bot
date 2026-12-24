package skland

import (
	"errors"
	"fmt"
)

// 扫码登录（仅国服）：生成二维码 → 轮询状态 → 用户确认后换取鹰角 token

// 扫码登录状态码
const (
	ScanStatusConfirmed = 0   // 已确认，可以换取 token
	ScanStatusWaiting   = 100 // 未扫码
	ScanStatusScanned   = 101 // 已扫码，待手机端确认
	ScanStatusExpired   = 102 // 二维码已过期
)

// ScanApp 可通过扫码登录的 App
type ScanApp struct {
	AppCode string `json:"appCode"`
	Name    string `json:"name"`
	IconUrl string `json:"iconUrl"`
}

// ScanLoginData 扫码登录二维码
type ScanLoginData struct {
	ScanId            string    `json:"scanId"`
	ScanUrl           string    `json:"scanUrl"`
	EnableScanAppList []ScanApp `json:"enableScanAppList"`
}

// GenScanLogin 生成扫码登录二维码
func GenScanLogin() (*ScanLoginData, error) {
	data, err := hgData(hgRequest(request{method: "POST", url: hypergryphAddr + "/general/v1/gen_scan/login"}))
	if err != nil {
		return nil, fmt.Errorf("生成二维码失败: %w", err)
	}
	if data.Get("scanId").String() == "" {
		return nil, errors.New("生成二维码失败: 未返回 scanId")
	}
	login := &ScanLoginData{
		ScanId:  data.Get("scanId").String(),
		ScanUrl: data.Get("scanUrl").String(),
	}
	for _, app := range data.Get("enableScanAppList").Array() {
		login.EnableScanAppList = append(login.EnableScanAppList, ScanApp{
			AppCode: app.Get("appCode").String(),
			Name:    app.Get("name").String(),
			IconUrl: app.Get("iconUrl").String(),
		})
	}
	return login, nil
}

// GetScanStatus 查询扫码状态，返回状态码；已确认时同时返回 scanCode
func GetScanStatus(scanId string) (status int, scanCode string, err error) {
	// 这个接口用 status 表示扫码进度，不为 0 不代表出错，所以不用 hgData
	result, _, err := hgRequest(request{
		method: "GET",
		url:    hypergryphAddr + "/general/v1/scan_status",
		query:  map[string]string{"scanId": scanId},
	})
	if err != nil {
		return -1, "", fmt.Errorf("查询扫码状态失败: %w", err)
	}
	status = int(result.Get("status").Int())
	if status == ScanStatusConfirmed {
		scanCode = result.Get("data.scanCode").String()
	}
	return status, scanCode, nil
}

// TokenByScanCode 用扫码得到的 scanCode 换取鹰角账号 token
func TokenByScanCode(scanCode string) (string, error) {
	if scanCode == "" {
		return "", errors.New("scanCode 为空")
	}
	data, err := hgData(hgRequest(request{
		method: "POST",
		url:    hypergryphAddr + "/user/auth/v1/token_by_scan_code",
		body:   map[string]any{"scanCode": scanCode},
	}))
	if err != nil {
		return "", fmt.Errorf("换取 token 失败: %w", err)
	}
	token := data.Get("token").String()
	if token == "" {
		return "", errors.New("换取 token 失败: 未返回 token")
	}
	return token, nil
}
