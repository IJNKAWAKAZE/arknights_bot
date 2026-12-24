package gatekeeper

import (
	"arknights_bot/config"
	"log"
	"strconv"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// RequestCallBackData 处理入群申请验证的按钮（题目发在私聊里）。
// 回调数据：request,<申请人>,<群>,<选项>
func RequestCallBackData(c *tgbotapi.Context) error {
	if len(c.Args()) < 3 {
		return nil
	}
	userId, _ := strconv.ParseInt(c.Arg(0), 10, 64)
	chatId, _ := strconv.ParseInt(c.Arg(1), 10, 64)
	applicant := c.CallbackQuery.From

	p, ok := verifySet.take(chatId, userId)
	if !ok {
		return nil
	}
	defer c.Delete()

	if c.Arg(2) != p.Answer {
		c.Alert("验证未通过")
		auditJoin(chatId, userId, applicant.FullName(), "拒绝", "入群申请验证答错")
		config.Arknights.DeclineChatJoinRequest(chatId, userId)
		log.Printf("入群验证：拒绝用户 %d（%s）加入群 %d，原因：答错", userId, applicant.FullName(), chatId)
		return nil
	}

	c.Alert("验证通过！")
	auditJoin(chatId, userId, applicant.FullName(), "验证通过", "入群申请验证答对")
	config.Arknights.ApproveChatJoinRequest(chatId, userId)
	log.Printf("入群验证：通过用户 %d（%s）加入群 %d，原因：答对", userId, applicant.FullName(), chatId)
	chat, err := config.Arknights.GetChatInfo(chatId)
	if err != nil {
		log.Println("获取群信息失败:", err)
		chat.ID = chatId
	}
	if err := sendWelcome(&chat, applicant); err != nil {
		log.Println("发送入群欢迎失败:", err)
	}
	return nil
}
