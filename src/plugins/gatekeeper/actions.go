package gatekeeper

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

var (
	verifyTimeout = time.Minute // 作答时间
	retryAfter    = time.Minute // 验证未通过后多久可以重新加入
)

// kick 移出用户，一分钟后可以重新加入
func kick(chatId, userId int64) {
	// 同时设置到期时间：解封任务只在内存里，重启丢失后由 Telegram 自动解封
	_, err := config.Arknights.Request(tgbotapi.BanChatMemberConfig{
		ChatMemberConfig: tgbotapi.ChatMemberConfig{ChatID: chatId, UserID: userId},
		UntilDate:        time.Now().Add(retryAfter + time.Minute).Unix(),
		RevokeMessages:   true,
	})
	if err != nil {
		log.Printf("入群验证：移出用户 %d 失败（群 %d）：%v", userId, chatId, err)
		return
	}
	verificationTasks.schedule(retryAfter, func() { config.Arknights.UnbanChatMember(chatId, userId) })
}

func deleteMessage(chatId, messageId int64) {
	if messageId != 0 {
		config.Arknights.Request(tgbotapi.NewDeleteMessage(chatId, messageId))
	}
}

// isRejected 判断是否为 Telegram 明确拒绝（参数或权限问题），而不是网络等临时故障
func isRejected(err error) bool {
	var apiErr *tgbotapi.Error
	return errors.As(err, &apiErr) && (apiErr.Code == 400 || apiErr.Code == 403)
}

// sendWelcome 发送新人入群提醒
func sendWelcome(chat *tgbotapi.Chat, user *tgbotapi.User) error {
	var joined model.GroupJoined
	if err := repo.GetJoinedByChatId(chat.ID).Scan(&joined).Error; err != nil {
		log.Println("查询群设置失败:", err)
	}
	text := func(welcome string) string {
		if welcome != "" {
			welcome = "，" + welcome
		}
		s := fmt.Sprintf("欢迎[%s](tg://user?id=%d)%s\n", tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, user.FullName()), user.ID, welcome)
		if joined.Reg > 0 {
			link := "c/" + strings.TrimPrefix(strconv.FormatInt(chat.ID, 10), "-100")
			if chat.UserName != "" {
				link = chat.UserName
			}
			s += fmt.Sprintf("建议阅读群公约：[点击阅读](https://t.me/%s/%d)", link, joined.Reg)
		}
		return s
	}
	// 管理员可以在欢迎信息里使用 MarkdownV2；写的是普通文字、含有未转义的符号时按原文发送
	msg, err := config.Arknights.SendMarkdownV2(chat.ID, text(joined.Welcome))
	if err != nil && joined.Welcome != "" && isRejected(err) {
		msg, err = config.Arknights.SendMarkdownV2(chat.ID, text(tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, joined.Welcome)))
	}
	if err != nil {
		return err
	}
	messagecleaner.AddDelQueue(chat.ID, msg.MessageID, 3600)
	return nil
}
