package account

import (
	"arknights_bot/utils/repo"
	"fmt"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// UnbindHandle 解绑角色
func UnbindHandle(c *tgbotapi.Context) error {
	players, err := repo.GetPlayersByUserId(c.UserID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if len(players) == 0 {
		_, err := c.Send("您还未绑定任何角色！")
		return err
	}
	kb := tgbotapi.NewKeyboard()
	for _, player := range players {
		kb.Row(tgbotapi.Btn(fmt.Sprintf("%s(%s)", player.PlayerName, player.ServerName), "unbind", player.Uid))
	}
	_, err = c.Send("请选择要解绑的角色", tgbotapi.WithKeyboard(kb))
	return err
}
