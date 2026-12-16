package player

import (
	"arknights_bot/config"
	"arknights_bot/plugins/account"
	"arknights_bot/plugins/commandoperation"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/render"
	"errors"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

type PlayerOperationState struct {
	commandoperation.OperationAbstract
}

// Run 当前状态：取数据 → 渲染 → 发送
func (_ PlayerOperationState) Run(uid string, userAccount account.UserAccount, chatId int64, message *tgbotapi.Message) error {
	messageId := message.MessageID
	if userAccount.ServerName == "国际服" {
		config.Arknights.ReplyText(chatId, messageId, "国际服暂不可用")
		return nil
	}
	_, _ = config.Arknights.SendChatAction(chatId, "upload_photo")

	state, err := loadState(userAccount, uid)
	if err != nil {
		return replyLoadError(chatId, messageId, err)
	}
	pic, err := render.Image("State.tmpl", state, 1)
	if err != nil {
		return replyRenderError(chatId, messageId, err)
	}
	_, err = config.Arknights.SendPhotoTo(chatId, tgbotapi.FileBytes{Bytes: pic, Name: "state.jpg"}, tgbotapi.WithReplyTo(messageId))
	return err
}

// loadState 获取状态页需要的数据
func loadState(userAccount account.UserAccount, uid string) (*skland.PlayerStatistic, error) {
	playerData, userAccount, skAccount, err := GetPlayerData(userAccount.UserNumber, userAccount.SklandId, uid)
	if err != nil {
		return nil, err
	}
	state, _, err := skland.GetPlayerStatistic(uid, skAccount, userAccount.ServerName)
	if err != nil {
		return nil, err
	}
	if state == nil {
		return nil, errors.New("森空岛未返回状态数据")
	}
	state.Avatar = playerData.Status.Secretary.SkinID
	return state, nil
}
