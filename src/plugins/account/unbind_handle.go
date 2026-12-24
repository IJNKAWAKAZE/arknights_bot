package account

import (
	"arknights_bot/config"
	"arknights_bot/utils/repo"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// UnbindHandle 解绑角色
func UnbindHandle(c *tgbotapi.Context) error {
	update := c.Update
	chatId := update.Message.Chat.ID
	userId := update.Message.From.ID
	players, err := repo.GetPlayersByUserId(userId)
	if err := repo.Check(err, chatId); err != nil {
		return err
	}
	if len(players) == 0 {
		config.Arknights.SendText(chatId, "您还未绑定任何角色！")
		return nil
	}
	kb := tgbotapi.NewKeyboard()
	for _, player := range players {
		kb.Row(tgbotapi.Btn(fmt.Sprintf("%s(%s)", player.PlayerName, player.ServerName), "unbind", player.Uid))
	}
	_, err = config.Arknights.SendTo(chatId, "请选择要解绑的角色", tgbotapi.WithKeyboard(kb))
	return err
}
