package gatekeeper

import (
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

func LeftMemberHandle(c *tgbotapi.Context) error {
	_ = c.Delete() // 删不掉也无妨
	return nil
}
