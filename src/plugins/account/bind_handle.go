package account

import (
	"arknights_bot/config"
	"arknights_bot/plugins/skland"
	"encoding/json"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"strings"
)

// BindHandle 绑定角色
func BindHandle(c *tgbotapi.Context) error {
	update := c.Update
	chatId := update.Message.Chat.ID
	kb := tgbotapi.NewKeyboard().
		Row(tgbotapi.Btn("国服", "chooseServer", "国服", "setToken"), tgbotapi.Btn("国际服", "chooseServer", "国际服", "setToken")).
		// 扫码绑定：少一步复制 token（仅国服，国际服仍走 Token）
		Row(tgbotapi.Btn("📷 国服扫码登录", "qrLogin"))
	_, err := config.Arknights.SendTo(chatId, "请选择要绑定的服务器", tgbotapi.WithKeyboard(kb))
	return err
}

// 等待用户发送 token 的两种场景，附带数据为服务器名称
const (
	WaitSetToken   = "setToken"
	WaitResetToken = "resetToken"
)

// SetToken 设置token
func SetToken(c *tgbotapi.Context) error {
	token, serverName, account, err := loginByMessage(c, WaitSetToken)
	if err != nil {
		return err
	}
	return finishBind(c.ChatID(), c.UserID(), c.Msg().From.FullName(), serverName, token, account)
}

// login 登录森空岛，测试时替换
var login = skland.Login

// loginByMessage 用收到的 token 登录。失败时继续等待，用户可以直接重新发送。
func loginByMessage(c *tgbotapi.Context, waitKey string) (token, serverName string, account skland.Account, err error) {
	chatId := c.ChatID()
	serverName, _ = c.WaitData().(string)
	token = strings.TrimSpace(c.Msg().Text)
	_, _ = config.Arknights.SendChatAction(chatId, "typing")

	var userToken UserToken
	if json.Unmarshal([]byte(token), &userToken) == nil && userToken.Data.Content != "" {
		token = userToken.Data.Content
	}
	account, err = login(token, serverName)
	if err != nil {
		config.Arknights.SetWaitMessage(c.UserID(), waitKey, serverName)
		config.Arknights.SendText(chatId, "登录失败！请检查token是否正确，然后重新发送，或使用 /cancel 取消。")
	}
	return
}

// CancelHandle 取消操作
func CancelHandle(c *tgbotapi.Context) error {
	update := c.Update
	chatId := update.Message.Chat.ID
	userId := update.Message.From.ID
	config.Arknights.ClearWaitMessage(userId)
	config.Arknights.SendText(chatId, "已取消操作")
	return nil
}
