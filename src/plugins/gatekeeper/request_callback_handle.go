package gatekeeper

import (
	"arknights_bot/config"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"strconv"
	"strings"
)

func RequestCallBackData(callBack tgbotapi.Update) error {
	callbackQuery := callBack.CallbackQuery
	data := callBack.CallbackData()
	d := strings.Split(data, ",")

	if len(d) < 4 {
		return nil
	}

	userId, _ := strconv.ParseInt(d[1], 10, 64)
	chatId, _ := strconv.ParseInt(d[2], 10, 64)

	if p, ok := verifySet.take(chatId, userId); ok {
		if d[3] != p.Answer {
			callbackQuery.Answer(true, "验证未通过")
			auditJoin(chatId, userId, callbackQuery.From.FullName(), "拒绝", "入群申请验证答错")
			config.Arknights.DeclineChatJoinRequest(chatId, userId)
			log.Printf("入群验证：拒绝用户 %d（%s）加入群 %d，原因：答错", userId, callbackQuery.From.FullName(), chatId)
		} else {
			callbackQuery.Answer(true, "验证通过！")
			auditJoin(chatId, userId, callbackQuery.From.FullName(), "验证通过", "入群申请验证答对")
			config.Arknights.ApproveChatJoinRequest(chatId, userId)
			log.Printf("入群验证：通过用户 %d（%s）加入群 %d，原因：答对", userId, callbackQuery.From.FullName(), chatId)
			chat, err := config.Arknights.GetChatInfo(chatId)
			if err != nil {
				log.Println("获取群信息失败:", err)
				chat.ID = chatId
			}
			if err := sendWelcome(&chat, callbackQuery.From); err != nil {
				log.Println("发送入群欢迎失败:", err)
			}
		}
		callbackQuery.Delete()
	}
	return nil
}
