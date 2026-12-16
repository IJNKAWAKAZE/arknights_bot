package repo

import (
	"arknights_bot/config"
	"arknights_bot/utils/model"
	"log"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

// 可以单独修改的群设置
const (
	GroupNews        = "news"
	GroupBirthday    = "birthday"
	GroupRequestMode = "request_mode"
	GroupWelcome     = "welcome"
	GroupRegulation  = "reg"
)

// GetGroup 查询群设置，没有记录时返回默认设置
func GetGroup(chatId int64) (model.GroupJoined, error) {
	group, found, err := first[model.GroupJoined]("select * from group_joined where group_number = ? limit 1", chatId)
	if !found {
		group = model.GroupJoined{GroupNumber: chatId, Reg: -1}
	}
	return group, err
}

// SaveGroup 登记机器人加入的群，已有记录时保留原来的设置
func SaveGroup(chat *tgbotapi.Chat) error {
	_, found, err := first[model.GroupJoined]("select * from group_joined where group_number = ? limit 1", chat.ID)
	if err != nil || found {
		return err
	}
	id, _ := gonanoid.New(32)
	return insert("group_joined", &model.GroupJoined{Id: id, GroupName: chat.Title, GroupNumber: chat.ID, Reg: -1})
}

// SetGroup 修改一项群设置。没有记录时先登记；重复进群留下多条记录时一并修改。
func SetGroup(chat *tgbotapi.Chat, setting string, value any) error {
	if err := SaveGroup(chat); err != nil {
		return err
	}
	return config.DBEngine.Table("group_joined").Where("group_number = ?", chat.ID).
		Updates(map[string]any{setting: value, "update_time": time.Now()}).Error
}

// GetNewsGroups 获取开启消息推送的群组
func GetNewsGroups() ([]int64, error) {
	return list[int64]("select group_number from group_joined where news = 1 and group_number <> 0 group by group_number")
}

// GetBirthdayGroups 获取开启生日推送的群组
func GetBirthdayGroups() ([]int64, error) {
	return list[int64]("select group_number from group_joined where birthday = 1 and group_number <> 0 group by group_number")
}

// SaveInvite 保存邀请记录
func SaveInvite(message *tgbotapi.Message, member *tgbotapi.User) {
	id, _ := gonanoid.New(32)
	if err := insert("group_invite", &model.GroupInvite{
		Id:           id,
		GroupName:    message.Chat.Title,
		GroupNumber:  message.Chat.ID,
		UserName:     message.From.FullName(),
		UserNumber:   message.From.ID,
		MemberName:   member.FullName(),
		MemberNumber: member.ID,
	}); err != nil {
		log.Println("保存邀请记录失败:", err)
	}
}
