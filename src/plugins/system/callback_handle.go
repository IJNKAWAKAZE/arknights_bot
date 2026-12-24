package system

import (
	"arknights_bot/config"
	"log"
	"strconv"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// Report 处理举报消息下的按钮，只有能封禁成员的管理员可以操作。
// 回调数据：report,<BAN 或 CLOSE>,<被举报人>,<被举报的消息 ID>
func Report(c *tgbotapi.Context) error {
	if len(c.Args()) < 3 {
		return nil
	}
	chatId := c.ChatID()
	admin := c.CallbackQuery.From
	if !config.Arknights.IsAdminWithPermissions(chatId, admin.ID, tgbotapi.AdminCanRestrictMembers) {
		return c.Alert("无使用权限！")
	}

	if c.Arg(0) == "BAN" {
		target, _ := strconv.ParseInt(c.Arg(1), 10, 64)
		targetMessageId, _ := strconv.ParseInt(c.Arg(2), 10, 64)
		log.Printf("在群组 %s 用户 %s 封禁了 %d", c.CallbackQuery.Message.Chat.Title, admin.FullName(), target)
		config.Arknights.BanChatMember(chatId, target)
		config.Arknights.Send(tgbotapi.NewDeleteMessage(chatId, targetMessageId))
	}
	return c.Delete()
}
