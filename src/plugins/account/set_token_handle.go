package account

import (
	"arknights_bot/config"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/repo"
	"encoding/json"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// SetTokenHandle 重设token
func SetTokenHandle(update tgbotapi.Update) error {
	chatId := update.Message.Chat.ID
	userId := update.Message.From.ID

	var userAccount UserAccount

	res := repo.GetAccountByUserId(userId).Scan(&userAccount)
	if err := repo.CheckDB(res, chatId); err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		// 未绑定账号
		config.Arknights.SendText(chatId, "未查询到绑定账号，请先进行绑定。")
		return nil
	}
	kb := tgbotapi.NewKeyboard().
		Row(tgbotapi.Btn("国服", "chooseServer", "国服", "resetToken"), tgbotapi.Btn("国际服", "chooseServer", "国际服", "resetToken")).
		// 扫码重置：不用再复制 token（仅国服）
		Row(tgbotapi.Btn("📷 国服扫码重置", "qrLogin", "reset"))
	_, err := config.Arknights.SendTo(chatId, "请选择要绑定的服务器", tgbotapi.WithKeyboard(kb))
	return err
}

// ResetToken 重设token
func ResetToken(update tgbotapi.Update) error {
	message := update.Message
	chatId := message.Chat.ID
	userId := message.From.ID
	token := message.Text

	_, _ = config.Arknights.SendChatAction(chatId, "typing")

	var userToken UserToken
	if err := json.Unmarshal([]byte(token), &userToken); err == nil {
		token = userToken.Data.Content
	}
	account, err := skland.Login(token, getServerName(chatId))
	if err != nil {
		config.Arknights.SendText(chatId, "登录失败！请检查token是否正确。")
		return err
	}
	return finishReset(chatId, userId, token, account)
}
