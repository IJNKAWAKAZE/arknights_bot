package gatekeeper

import (
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

func JoinRequestHandle(update tgbotapi.Update) error {
	var joined model.GroupJoined
	if err := repo.GetJoinedByChatId(update.ChatJoinRequest.Chat.ID).Scan(&joined).Error; err != nil {
		return err
	}
	if joined.RequestMode == 0 { // 不使用此验证
		return nil
	}
	VerifyRequestMember(update)
	return nil
}
