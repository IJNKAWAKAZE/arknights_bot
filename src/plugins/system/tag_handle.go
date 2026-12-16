package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// TagHandle 自定义成员标签
func TagHandle(c *tgbotapi.Context) error {
	messagecleaner.AddDelQueue(c.ChatID(), c.Message.MessageID, config.MsgDelDelay)
	if config.Arknights.IsAdmin(c.ChatID(), c.UserID()) {
		return notice.Brief(c, "此指令仅普通成员可使用！")
	}
	tag := c.Message.CommandArguments()
	if tag == "" {
		return notice.Brief(c, "请输入要设置的标签！")
	}
	if _, err := config.Arknights.SetMemberTag(c.ChatID(), c.UserID(), tag); err != nil {
		return notice.Brief(c, "设置失败："+err.Error())
	}
	return notice.Brief(c, "自定义标签成功！")
}
