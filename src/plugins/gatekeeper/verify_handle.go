package gatekeeper

import (
	"arknights_bot/config"
	"arknights_bot/utils/media"
	"arknights_bot/utils/model"
	"arknights_bot/utils/search"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"math/rand/v2"
)

// optionCount 是每道题的选项数
const optionCount = 12

// question 抽取题目，干员数据不足时 ok 为 false
func question() (options []model.Operator, correct model.Operator, ok bool) {
	options = search.RandomOperators(optionCount)
	if len(options) < optionCount {
		return nil, model.Operator{}, false
	}
	return options, options[rand.IntN(len(options))], true
}

// optionButtons 把选项排成每行两个按钮
func optionButtons(options []model.Operator, data func(name string) string) [][]tgbotapi.InlineKeyboardButton {
	var buttons [][]tgbotapi.InlineKeyboardButton
	for i := 0; i+1 < len(options); i += 2 {
		buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(options[i].Name, data(options[i].Name)),
			tgbotapi.NewInlineKeyboardButtonData(options[i+1].Name, data(options[i+1].Name)),
		))
	}
	return buttons
}

func VerifyMember(message *tgbotapi.Message) {
	chatId := message.Chat.ID
	userId := message.From.ID
	name := message.From.FullName()
	messageId := message.MessageID

	options, correct, ok := question()
	if !ok {
		log.Println("入群验证：干员数据不足，不验证用户", userId)
		auditJoin(chatId, userId, name, "未验证放行", "干员数据不足")
		return
	}
	// 先登记再禁言：中途重启时才知道有谁被禁言了
	p := verifySet.add(pending{ChatID: chatId, UserID: userId, Name: name, Answer: correct.Name, JoinMessageID: messageId})
	// 限制用户发送消息
	if _, err := config.Arknights.RestrictChatMember(chatId, userId, tgbotapi.NoMessagesPermission); err != nil {
		log.Println("入群验证：禁言失败:", err)
		verifySet.takeIf(chatId, userId, p.ID)
		return
	}

	buttons := optionButtons(options, func(name string) string {
		return fmt.Sprintf("verify,%d,%s,%d", userId, name, messageId)
	})
	buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("✅放行", fmt.Sprintf("verify,%d,PASS,%d", userId, messageId)),
		tgbotapi.NewInlineKeyboardButtonData("🚫封禁", fmt.Sprintf("verify,%d,BAN,%d", userId, messageId)),
	))
	sendPhoto := tgbotapi.NewPhoto(chatId, tgbotapi.FileBytes{Bytes: media.GetImg(correct.Skins[0].Url)})
	sendPhoto.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(buttons...)
	sendPhoto.Caption = fmt.Sprintf("欢迎[%s](tg://user?id=%d)，请选择上图干员的正确名字，60秒未选择自动踢出。", tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, name), userId)
	sendPhoto.ParseMode = tgbotapi.ModeMarkdownV2
	photo, err := config.Arknights.Send(sendPhoto)
	if err != nil {
		log.Printf("发送图片失败：%s，原因：%s", correct.Skins[0].Url, err.Error())
		auditJoin(chatId, userId, name, "未验证放行", "发送验证图片失败，恢复发言权限")
		config.Arknights.RestrictChatMember(chatId, userId, tgbotapi.AllPermissions)
		verifySet.takeIf(chatId, userId, p.ID)
		return
	}
	verifySet.setPhoto(p, photo.MessageID)
	startTimer(p)
}

// memberExpired 踢出超时未验证的用户
func memberExpired(p pending) {
	auditJoin(p.ChatID, p.UserID, p.Name, "踢出", "验证超时未作答")
	kick(p.ChatID, p.UserID)
	deleteMessage(p.ChatID, p.JoinMessageID)
	deleteMessage(p.ChatID, p.PhotoMessageID)
}
