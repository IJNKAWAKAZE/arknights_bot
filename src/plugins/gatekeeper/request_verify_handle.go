package gatekeeper

import (
	"arknights_bot/config"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"runtime/debug"
)

func VerifyRequestMember(update tgbotapi.Update) {
	chatId := update.ChatJoinRequest.Chat.ID
	userId := update.ChatJoinRequest.From.ID
	name := update.ChatJoinRequest.From.FullName()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("入群验证协程异常：%v\n%s", r, debug.Stack())
			verifySet.take(chatId, userId)
			config.Arknights.DeclineChatJoinRequest(chatId, userId)
		}
	}()
	if verifySet.has(chatId, userId) {
		return
	}
	// 昵称广告词检查
	if hasAdWord(name) {
		log.Printf("入群验证：用户 %d 昵称含广告词，拒绝申请", userId)
		auditJoin(chatId, userId, name, "拒绝", "昵称含广告词")
		config.Arknights.DeclineChatJoinRequest(chatId, userId)
		return
	}
	// bio 广告词检查
	chat, err := config.Arknights.GetChatInfo(userId)
	if err == nil && hasAdWord(chat.Bio) {
		log.Printf("入群验证：用户 %d bio 含广告词，拒绝申请", userId)
		auditJoin(chatId, userId, name, "拒绝", "bio 含广告词")
		config.Arknights.DeclineChatJoinRequest(chatId, userId)
		return
	}
	// 出题
	ch, ok := question()
	if !ok {
		log.Printf("入群验证：干员数据不足，拒绝用户 %d 加入群 %d", userId, chatId)
		config.Arknights.DeclineChatJoinRequest(chatId, userId)
		return
	}
	p := verifySet.add(pending{ChatID: chatId, UserID: userId, Name: name, Challenge: ch, Request: true})

	sent, textOnly, err := sendChallenge(userId, ch, "", requestButtons(ch, userId, chatId))
	if err != nil {
		log.Printf("发送验证题目失败，拒绝入群申请。用户：%d，群：%d，原因：%s", userId, chatId, err.Error())
		config.Arknights.DeclineChatJoinRequest(chatId, userId)
		verifySet.takeIf(chatId, userId, p.ID)
		return
	}
	verifySet.setPhoto(p, sent, textOnly)
	startTimer(p)
}

// requestButtons 是入群申请验证的按钮。题目发在私聊里，所以回调里要带上群的 ID
func requestButtons(ch challenge, userId, chatId int64) [][]tgbotapi.InlineKeyboardButton {
	return ch.buttons(func(choice string) string {
		return fmt.Sprintf("request,%d,%d,%s", userId, chatId, choice)
	})
}

// requestExpired 拒绝超时未作答的入群申请
func requestExpired(p pending) {
	log.Printf("入群验证：拒绝用户 %d 加入群 %d，原因：验证超时", p.UserID, p.ChatID)
	auditJoin(p.ChatID, p.UserID, p.Name, "拒绝", "验证超时")
	config.Arknights.DeclineChatJoinRequest(p.ChatID, p.UserID)
	deleteMessage(p.UserID, p.PhotoMessageID)
}
