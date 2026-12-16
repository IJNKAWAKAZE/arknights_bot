package repo

import (
	"arknights_bot/config"
	"arknights_bot/utils/model"
	"log"
	"slices"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"gorm.io/gorm"
)

// GetAccountByUserId 查询用户的账号，有多个时返回其中一个
func GetAccountByUserId(userId int64) (model.UserAccount, bool, error) {
	return first[model.UserAccount]("select * from user_account where user_number = ? limit 1", userId)
}

// GetAccountBySklandId 查询用户的某个森空岛账号
func GetAccountBySklandId(userId int64, sklandId string) (model.UserAccount, bool, error) {
	return first[model.UserAccount]("select * from user_account where user_number = ? and skland_id = ? limit 1", userId, sklandId)
}

// GetAccountByUid 查询角色所属的账号
func GetAccountByUid(userId int64, uid string) (model.UserAccount, bool, error) {
	return first[model.UserAccount]("select t.* from user_account t, user_player t1 where t.id = t1.account_id and t.user_number = ? and t1.uid = ? limit 1", userId, uid)
}

// CreateAccount 新增账号
func CreateAccount(account *model.UserAccount) error {
	account.Id, _ = gonanoid.New(32)
	return insert("user_account", account)
}

// SaveAccount 更新账号
func SaveAccount(account *model.UserAccount) error {
	return config.DBEngine.Table("user_account").Save(account).Error
}

// UpdateCredentials 更新森空岛账号的登录凭据
func UpdateCredentials(sklandId, hypergryphToken, sklandToken, sklandCred string) error {
	return exec("update user_account set hypergryph_token = ?, skland_token = ?, skland_cred = ? where skland_id = ?",
		hypergryphToken, sklandToken, sklandCred, sklandId)
}

// GetPlayersByUserId 查询绑定角色列表
func GetPlayersByUserId(userId int64) ([]model.UserPlayer, error) {
	return list[model.UserPlayer]("select * from user_player where user_number = ?", userId)
}

// GetPlayerByUserId 查询绑定角色
func GetPlayerByUserId(userId int64, uid string) (model.UserPlayer, bool, error) {
	return first[model.UserPlayer]("select * from user_player where user_number = ? and uid = ? limit 1", userId, uid)
}

// CreatePlayer 新增绑定角色
func CreatePlayer(player *model.UserPlayer) error {
	player.Id, _ = gonanoid.New(32)
	return insert("user_player", player)
}

// SavePlayer 更新绑定角色
func SavePlayer(player *model.UserPlayer) error {
	return config.DBEngine.Table("user_player").Save(player).Error
}

// UpdatePlayerName 同步玩家名称，失败只记录日志
func UpdatePlayerName(uid, name string) {
	if name == "" {
		return
	}
	if err := exec("update user_player set player_name = ? where uid = ?", name, uid); err != nil {
		log.Println("更新玩家名称失败:", err)
	}
}

// UnbindPlayer 解绑角色，并删除不再有角色使用的账号凭据。
// 用户已经没有任何绑定角色时 removedAll 为 true，此时他的账号全部删除。
func UnbindPlayer(userId int64, uid string) (removedAll bool, err error) {
	err = config.DBEngine.Transaction(func(tx *gorm.DB) error {
		var accountIds []string
		if err := tx.Raw("select account_id from user_player where user_number = ? and uid = ? and account_id is not null", userId, uid).Scan(&accountIds).Error; err != nil {
			return err
		}
		if err := tx.Exec("delete from user_player where user_number = ? and uid = ?", userId, uid).Error; err != nil {
			return err
		}
		var used []string
		res := tx.Raw("select coalesce(account_id, '') from user_player where user_number = ?", userId).Scan(&used)
		if res.Error != nil {
			return res.Error
		}
		if len(used) == 0 {
			removedAll = true
			return tx.Exec("delete from user_account where user_number = ?", userId).Error
		}
		for _, id := range accountIds {
			if !slices.Contains(used, id) {
				if err := tx.Exec("delete from user_account where user_number = ? and id = ?", userId, id).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	return removedAll && err == nil, err
}

// GetAutoSignUsers 查询自动签到用户
func GetAutoSignUsers() ([]model.UserSign, error) {
	return list[model.UserSign]("select * from user_sign")
}

// GetAutoSign 查询用户的自动签到设置
func GetAutoSign(userId int64) (model.UserSign, bool, error) {
	return first[model.UserSign]("select * from user_sign where user_number = ? limit 1", userId)
}

// EnableAutoSign 开启自动签到
func EnableAutoSign(user *tgbotapi.User) error {
	id, _ := gonanoid.New(32)
	return insert("user_sign", &model.UserSign{Id: id, UserName: user.FullName(), UserNumber: user.ID})
}

// DisableAutoSign 关闭自动签到
func DisableAutoSign(userId int64) error {
	return exec("delete from user_sign where user_number = ?", userId)
}

// SetSignNotifyMode 设置签到通知模式
func SetSignNotifyMode(userId int64, mode int) error {
	return exec("update user_sign set notify_mode = ?, update_time = ? where user_number = ?", mode, time.Now(), userId)
}

// GetApRemindUsers 获取开启理智提醒的用户
func GetApRemindUsers() ([]model.UserApRemind, error) {
	return list[model.UserApRemind]("select * from user_ap_remind")
}

// GetApRemind 查询用户的理智提醒设置
func GetApRemind(userId int64) (model.UserApRemind, bool, error) {
	return first[model.UserApRemind]("select * from user_ap_remind where user_number = ? limit 1", userId)
}

// EnableApRemind 开启理智提醒
func EnableApRemind(user *tgbotapi.User, threshold int) error {
	id, _ := gonanoid.New(32)
	return insert("user_ap_remind", &model.UserApRemind{Id: id, UserName: user.FullName(), UserNumber: user.ID, ApThreshold: threshold})
}

// DisableApRemind 关闭理智提醒
func DisableApRemind(userId int64) error {
	return exec("delete from user_ap_remind where user_number = ?", userId)
}

// SetApThreshold 设置理智提醒阈值
func SetApThreshold(userId int64, threshold int) error {
	return exec("update user_ap_remind set ap_threshold = ?, update_time = ? where user_number = ?", threshold, time.Now(), userId)
}
