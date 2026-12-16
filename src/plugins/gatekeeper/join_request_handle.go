package gatekeeper

import (
	"arknights_bot/utils/repo"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

func JoinRequestHandle(update tgbotapi.Update) error {
	joined, err := repo.GetGroup(update.ChatJoinRequest.Chat.ID)
	if err != nil {
		return err
	}
	if joined.RequestMode == 0 { // 不使用此验证
		return nil
	}
	VerifyRequestMember(update)
	return nil
}
