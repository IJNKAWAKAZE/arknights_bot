package account

import (
	"arknights_bot/config"
	"arknights_bot/utils/repo"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// UnbindHandle 解绑角色
func UnbindHandle(update tgbotapi.Update) error {
	chatId := update.Message.Chat.ID
	userId := update.Message.From.ID
	var players []UserPlayer
	res := repo.GetPlayersByUserId(userId).Scan(&players)
	if err := repo.CheckDB(res, chatId); err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		config.Arknights.SendText(chatId, "您还未绑定任何角色！")
		return nil
	}
	kb := tgbotapi.NewKeyboard()
	for _, player := range players {
		kb.Row(tgbotapi.Btn(fmt.Sprintf("%s(%s)", player.PlayerName, player.ServerName), "unbind", player.Uid))
	}
	_, err := config.Arknights.SendTo(chatId, "请选择要解绑的角色", tgbotapi.WithKeyboard(kb))
	return err
}
