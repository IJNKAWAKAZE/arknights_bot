package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/notice"
	"fmt"
	"log"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// ReportHandle 举报：回复一条消息并发送 /report，通知所有管理员处理
func ReportHandle(c *tgbotapi.Context) error {
	c.Delete()
	reported := c.Message.ReplyToMessage
	if reported == nil {
		return nil
	}
	chatId := c.ChatID()
	target := reported.From.ID
	if config.Arknights.IsAdmin(chatId, target) {
		return notice.Send(c, notice.Notice{Text: "无法举报管理员！", NoReply: true, AutoClean: true})
	}

	var text strings.Builder
	text.WriteString("被举报人：" + reported.From.Mention(tgbotapi.ModeMarkdownV2) + "\n")
	text.WriteString("消息存放：" + messageLink(reported))
	// 用不可见字符提及每个管理员，让他们都收到通知
	admins, err := config.Arknights.GetChatAdministrators(tgbotapi.ChatAdministratorsConfig{
		ChatConfig: tgbotapi.ChatConfig{ChatID: chatId},
	})
	if err != nil {
		log.Println("获取管理员列表失败:", err)
	}
	for _, admin := range admins {
		if !admin.User.IsBot {
			text.WriteString(fmt.Sprintf("[\u200b](tg://user?id=%d) ", admin.User.ID))
		}
	}

	kb := tgbotapi.NewKeyboard().Row(
		tgbotapi.Btn("🚫封禁", "report", "BAN", target, reported.MessageID),
		tgbotapi.Btn("❌关闭", "report", "CLOSE", target, reported.MessageID),
	)
	_, err = c.Send(text.String(), tgbotapi.WithKeyboard(kb), tgbotapi.WithMarkdownV2())
	return err
}
