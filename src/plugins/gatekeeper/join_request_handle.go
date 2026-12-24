package gatekeeper

import (
	"arknights_bot/utils/repo"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// JoinRequestHandle 收到入群申请。只有开启了申请验证的群才出题
func JoinRequestHandle(c *tgbotapi.Context) error {
	joined, err := repo.GetGroup(c.ChatJoinRequest.Chat.ID)
	if err != nil {
		return err
	}
	if joined.RequestMode == 0 { // 不使用此验证
		return nil
	}
	VerifyRequestMember(c.Update)
	return nil
}
