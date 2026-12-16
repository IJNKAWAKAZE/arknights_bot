package account

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/utils/repo"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
)

// Bound 查询发送者绑定的账号和角色。
// 没有绑定或查询失败时会直接提示用户，此时 ok 为 false，调用方应结束处理。
func Bound(c *tgbotapi.Context) (userAccount UserAccount, players []UserPlayer, ok bool, err error) {
	res := repo.GetAccountByUserId(c.UserID()).Scan(&userAccount)
	if err = repo.CheckDB(res, c.ChatID()); err != nil {
		return
	}
	if res.RowsAffected == 0 {
		msg, sendErr := c.Reply(fmt.Sprintf("未查询到绑定账号，请先进行[绑定](https://t.me/%s)。", viper.GetString("bot.name")), tgbotapi.WithMarkdownV2())
		return userAccount, nil, false, cleanPrompt(c, msg, sendErr)
	}
	res = repo.GetPlayersByUserId(c.UserID()).Scan(&players)
	if err = repo.CheckDB(res, c.ChatID()); err != nil {
		return
	}
	if res.RowsAffected == 0 {
		msg, sendErr := c.Send("您还未绑定任何角色！")
		return userAccount, nil, false, cleanPrompt(c, msg, sendErr)
	}
	return userAccount, players, true, nil
}

// cleanPrompt 定时删除触发命令的消息和机器人的提示
func cleanPrompt(c *tgbotapi.Context, prompt tgbotapi.Message, sendErr error) error {
	messagecleaner.AddDelQueue(c.ChatID(), c.Msg().MessageID, 5)
	if sendErr != nil {
		return sendErr
	}
	messagecleaner.AddDelQueue(prompt.Chat.ID, prompt.MessageID, config.MsgDelDelay)
	return nil
}
