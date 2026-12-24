package account

import (
	"arknights_bot/utils/repo"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// SetTokenHandle 重设token
func SetTokenHandle(c *tgbotapi.Context) error {
	_, found, err := repo.GetAccountByUserId(c.UserID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if !found {
		_, err := c.Send("未查询到绑定账号，请先进行绑定。")
		return err
	}
	kb := tgbotapi.NewKeyboard().
		Row(tgbotapi.Btn("国服", "chooseServer", "国服", "resetToken"), tgbotapi.Btn("国际服", "chooseServer", "国际服", "resetToken")).
		// 扫码重置：不用再复制 token（仅国服）
		Row(tgbotapi.Btn("📷 国服扫码重置", "qrLogin", "reset"))
	_, err = c.Send("请选择要绑定的服务器", tgbotapi.WithKeyboard(kb))
	return err
}

// ResetToken 重设token
func ResetToken(c *tgbotapi.Context) error {
	token, _, account, err := loginByMessage(c, WaitResetToken)
	if err != nil {
		return err
	}
	return finishReset(c.ChatID(), c.UserID(), token, account)
}
