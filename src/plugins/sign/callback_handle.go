package sign

import (
	"strconv"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// SignPlayer 选择签到角色。
// 按钮通过 Btn(...).For(userId) 绑定给发起签到的用户，别人点击时 SDK 会直接拦截，不会进入这里。
func SignPlayer(c *tgbotapi.Context) error {
	args := c.Args()
	var uid string
	switch len(args) {
	case 1:
		// 新格式：sign,<uid>,@<userId>
		uid = args[0]
	case 2:
		// 旧格式（升级前发出的按钮）：sign,<userId>,<uid>
		clickUserId, _ := strconv.ParseInt(args[0], 10, 64)
		if clickUserId != c.UserID() {
			return c.Alert("这不是你的角色！")
		}
		uid = args[1]
	default:
		return nil
	}

	_ = c.Answer("")
	return signByUid(c, uid)
}
