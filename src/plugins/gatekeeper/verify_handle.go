package gatekeeper

import (
	"arknights_bot/config"
	"arknights_bot/utils/render"
	"arknights_bot/utils/search"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"time"
)

// question 抽干员出一道部署演练题，干员数据不足时 ok 为 false
func question() (ch challenge, ok bool) {
	operators := search.RandomOperators(deployCount)
	if len(operators) < deployCount {
		return challenge{}, false
	}
	return newChallenge(operators), true
}

// rules 是题目的说明文字
func rules() string {
	return "请完成部署演练：按图上 1、2、3 的顺序，先点干员所在的格子，再点干员的朝向。"
}

// sendChallenge 把题目发到 chatId：一张题面图，说明文字和按钮都在这条消息上。
// 题面图生成或发送失败时改发文字画的题面，返回的 textOnly 为 true。
// intro 是说明文字的开头（MarkdownV2），buttons 是按钮。
func sendChallenge(chatId int64, ch challenge, intro string, buttons [][]tgbotapi.InlineKeyboardButton) (messageId int64, textOnly bool, err error) {
	keyboard := tgbotapi.WithKeyboard(tgbotapi.NewInlineKeyboardMarkup(buttons...))
	pic, err := render.Image("Verify.tmpl", ch.field(), render.Options{Scale: 1})
	if err == nil {
		var photo tgbotapi.Message
		photo, err = config.Arknights.SendPhotoTo(chatId, tgbotapi.FileBytes{Bytes: pic, Name: "verify.jpg"},
			tgbotapi.WithCaption(promptText(intro, ch, false)), tgbotapi.WithMarkdownV2(), keyboard)
		if err == nil {
			return photo.MessageID, false, nil
		}
	}
	log.Println("入群验证：题面图发送失败，改用文字题面:", err)
	message, err := config.Arknights.SendTo(chatId, promptText(intro, ch, true), tgbotapi.WithMarkdownV2(), keyboard)
	return message.MessageID, true, err
}

// promptText 拼出题目消息的文字（MarkdownV2）：开头、规则、当前进度和时限。
// textOnly 为 true 时把文字画的题面也放进去。
func promptText(intro string, ch challenge, textOnly bool) string {
	text := rules()
	if textOnly {
		text += "\n\n" + ch.fieldText()
	}
	text += fmt.Sprintf("\n\n%s\n%d 分钟内未完成视为验证失败。", ch.status(), int(verifyTimeout.Minutes()))
	return intro + tgbotapi.EscapeMarkdownV2(text)
}

// memberIntro 是群内验证的开头：@ 一下新成员
func memberIntro(name string, userId int64) string {
	return fmt.Sprintf("欢迎[%s](tg://user?id=%d)，", tgbotapi.EscapeMarkdownV2(name), userId)
}

// memberButtons 是群内验证的按钮：题目的按钮，加上管理员用的放行和封禁
func memberButtons(ch challenge, userId, joinMessageId int64) [][]tgbotapi.InlineKeyboardButton {
	data := func(choice string) string {
		return fmt.Sprintf("verify,%d,%s,%d", userId, choice, joinMessageId)
	}
	return append(ch.buttons(data), tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("✅放行", data("PASS")),
		tgbotapi.NewInlineKeyboardButtonData("🚫封禁", data("BAN")),
	))
}

func VerifyMember(message *tgbotapi.Message) {
	chatId := message.Chat.ID
	userId := message.From.ID
	name := message.From.FullName()
	messageId := message.MessageID

	ch, ok := question()
	if !ok {
		log.Println("入群验证：干员数据不足，不验证用户", userId)
		auditJoin(chatId, userId, name, "未验证放行", "干员数据不足")
		return
	}
	// 先登记再禁言：中途重启时才知道有谁被禁言了
	p := verifySet.add(pending{ChatID: chatId, UserID: userId, Name: name, Challenge: ch, JoinMessageID: messageId})
	// 限制用户发送消息
	if _, err := config.Arknights.MuteMember(chatId, userId, time.Time{}); err != nil {
		log.Println("入群验证：禁言失败:", err)
		verifySet.takeIf(chatId, userId, p.ID)
		return
	}

	sent, textOnly, err := sendChallenge(chatId, ch, memberIntro(name, userId), memberButtons(ch, userId, messageId))
	if err != nil {
		log.Println("入群验证：题目发送失败:", err)
		auditJoin(chatId, userId, name, "未验证放行", "发送验证题目失败，恢复发言权限")
		config.Arknights.UnrestrictMember(chatId, userId)
		verifySet.takeIf(chatId, userId, p.ID)
		return
	}
	verifySet.setPhoto(p, sent, textOnly)
	startTimer(p)
}

// memberExpired 踢出超时未验证的用户
func memberExpired(p pending) {
	auditJoin(p.ChatID, p.UserID, p.Name, "踢出", "验证超时未作答")
	kick(p.ChatID, p.UserID)
	deleteMessage(p.ChatID, p.JoinMessageID)
	deleteMessage(p.ChatID, p.PhotoMessageID)
}
