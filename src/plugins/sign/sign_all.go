package sign

import (
	"arknights_bot/plugins/notice"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// SignAllHandle 立即执行一次全部账号的自动签到，仅拥有者可用
func SignAllHandle(c *tgbotapi.Context) error {
	notice.CleanCommand(c)
	if err := notice.Brief(c, "签到全部账号开始"); err != nil {
		return err
	}
	if err := RunAutoSign(); err != nil {
		_, sendErr := c.Send("批量签到未完成：" + err.Error())
		return sendErr
	}
	return notice.Send(c, notice.Notice{Text: "签到全部账号结束", NoReply: true, AutoClean: true})
}
