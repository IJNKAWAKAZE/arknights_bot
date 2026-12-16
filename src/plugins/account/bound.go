package account

import (
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
)

// Bound 查询发送者绑定的账号和角色。
// 没有绑定或查询失败时会直接提示用户，此时 ok 为 false，调用方应结束处理。
func Bound(c *tgbotapi.Context) (userAccount model.UserAccount, players []model.UserPlayer, ok bool, err error) {
	userAccount, found, err := repo.GetAccountByUserId(c.UserID())
	if err = repo.Check(err, c.ChatID()); err != nil {
		return
	}
	if !found {
		text := fmt.Sprintf("未查询到绑定账号，请先进行[绑定](https://t.me/%s)。", viper.GetString("bot.name"))
		return userAccount, nil, false, prompt(c, notice.Notice{Text: text, ParseMode: tgbotapi.ModeMarkdownV2})
	}
	players, err = repo.GetPlayersByUserId(c.UserID())
	if err = repo.Check(err, c.ChatID()); err != nil {
		return
	}
	if len(players) == 0 {
		return userAccount, nil, false, prompt(c, notice.Notice{Text: "您还未绑定任何角色！", NoReply: true})
	}
	return userAccount, players, true, nil
}

// prompt 提示用户去绑定，并清理触发命令的消息
func prompt(c *tgbotapi.Context, n notice.Notice) error {
	messagecleaner.AddDelQueue(c.ChatID(), c.Msg().MessageID, 5)
	n.AutoClean = true
	return notice.Send(c, n)
}
