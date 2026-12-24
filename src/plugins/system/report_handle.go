package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"bytes"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
)

// ReportHandle 举报
func ReportHandle(c *tgbotapi.Context) error {
	update := c.Update
	message := update.Message
	chatId := message.Chat.ID

	c.Delete()

	if message.ReplyToMessage != nil {
		replyToMessage := message.ReplyToMessage
		replyMessageId := replyToMessage.MessageID
		target := replyToMessage.From.ID
		name := replyToMessage.From.FullName()

		if config.Arknights.IsAdmin(chatId, target) {
			msg, err := config.Arknights.SendText(chatId, "无法举报管理员！")
			if err != nil {
				return err
			}
			messagecleaner.AddDelQueue(msg.Chat.ID, msg.MessageID, config.MsgDelDelay)
			return nil
		}

		// 获取全部管理员
		getAdmins := tgbotapi.ChatAdministratorsConfig{
			ChatConfig: tgbotapi.ChatConfig{
				ChatID: chatId,
			},
		}

		var text bytes.Buffer
		text.WriteString(fmt.Sprintf("被举报人：[%s](tg://user?id=%d)\n", tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, name), target))
		text.WriteString("消息存放：" + messageLink(replyToMessage))
		charAdmins, err := config.Arknights.GetChatAdministrators(getAdmins)
		if err != nil {
			log.Println("获取管理员列表失败:", err)
		}
		var admins []int64
		for _, admin := range charAdmins {
			if !admin.User.IsBot {
				admins = append(admins, admin.User.ID)
			}
		}

		for _, admin := range admins {
			text.WriteString(fmt.Sprintf("[\u200b](tg://user?id=%d) ", admin))
		}

		kb := tgbotapi.NewKeyboard().Row(
			tgbotapi.Btn("🚫封禁", "report", "BAN", target, replyMessageId),
			tgbotapi.Btn("❌关闭", "report", "CLOSE", target, replyMessageId),
		)
		if _, err := config.Arknights.SendTo(chatId, text.String(), tgbotapi.WithKeyboard(kb), tgbotapi.WithMarkdownV2()); err != nil {
			return err
		}
	}

	return nil
}
