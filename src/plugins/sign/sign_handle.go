package sign

import (
	"arknights_bot/config"
	"arknights_bot/plugins/account"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"fmt"
	"log"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// notifyModes 是 /sign 的通知模式参数，序号即数据库里的 notify_mode
var notifyModes = []struct{ param, text string }{
	{"notify_all", "全部通知"},
	{"notify_fail", "仅失败时通知"},
	{"notify_success", "仅成功时通知"},
}

// SignHandle 森空岛签到
func SignHandle(c *tgbotapi.Context) error {
	// 已经解绑的用户也要能关闭
	if c.Arg(0) == "stop" {
		if err := repo.Check(repo.DisableAutoSign(c.UserID()), c.ChatID()); err != nil {
			return err
		}
		return notice.Brief(c, "已关闭自动签到！")
	}
	_, players, ok, err := account.Bound(c)
	if err != nil || !ok {
		return err
	}
	switch param := c.Arg(0); param {
	case "":
	case "auto":
		return enableAutoSign(c)
	default:
		for mode, m := range notifyModes {
			if param == m.param {
				return setNotifyMode(c, mode, m.text)
			}
		}
		return notice.Brief(c, "未知的签到指令参数，请使用 /help 查看使用说明。")
	}

	if len(players) > 1 {
		// 绑定多个角色进行选择，按钮只允许发起签到的用户点击
		kb := tgbotapi.NewKeyboard()
		for _, player := range players {
			kb.Row(tgbotapi.Btn(fmt.Sprintf("%s(%s)", player.PlayerName, player.ServerName), "sign", player.Uid).For(c.UserID()))
		}
		return notice.Send(c, notice.Notice{Text: "请选择要签到的角色", Keyboard: kb, NoReply: true, AutoClean: true})
	}
	return signByUid(c, players[0].Uid)
}

// signByUid 为用户的某个角色签到
func signByUid(c *tgbotapi.Context, uid string) error {
	player, found, err := repo.GetPlayerByUserId(c.UserID(), uid)
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	userAccount, hasAccount, err := repo.GetAccountByUid(c.UserID(), uid)
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if !found || !hasAccount {
		return notice.Send(c, notice.Notice{Text: "未找到该角色，可能已经解绑。", NoReply: true, AutoClean: true})
	}
	return Sign(player, userAccount, c.ChatID())
}

func Sign(player model.UserPlayer, account model.UserAccount, chatId int64) error {
	var skAccount skland.Account
	playerName := player.PlayerName
	skAccount.Hypergryph.Token = account.HypergryphToken
	skAccount.Skland.Token = account.SklandToken
	skAccount.Skland.Cred = account.SklandCred

	_, _ = config.Arknights.SendChatAction(chatId, "typing")

	award, hasSigned, err := skland.SignGamePlayer(player.Uid, skAccount, account.ServerName)
	if err != nil {
		log.Println(playerName, err)
		msg, err := config.Arknights.SendText(chatId, fmt.Sprintf("角色 %s 签到失败！\n失败原因:%s", playerName, err.Error()))
		if err != nil {
			return err
		}
		messagecleaner.AddDelQueue(msg.Chat.ID, msg.MessageID, config.MsgDelDelay)
		return nil
	}
	// 今日已完成签到
	if hasSigned {
		config.Arknights.SendText(chatId, fmt.Sprintf("角色 %s 今天已经签到过了", playerName))
		return nil
	}
	// 签到成功
	config.Arknights.SendText(chatId, fmt.Sprintf("角色 %s 签到成功!\n今日奖励：%s", playerName, award))
	return nil
}

// enableAutoSign 开启自动签到
func enableAutoSign(c *tgbotapi.Context) error {
	_, enabled, err := repo.GetAutoSign(c.UserID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if enabled {
		return notice.Brief(c, "已开启自动签到！")
	}
	if err := repo.Check(repo.EnableAutoSign(c.Message.From), c.ChatID()); err != nil {
		return err
	}
	return notice.Brief(c, "开启自动签到成功！")
}

// setNotifyMode 设置签到通知模式
func setNotifyMode(c *tgbotapi.Context, mode int, text string) error {
	_, enabled, err := repo.GetAutoSign(c.UserID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if !enabled {
		return notice.Brief(c, "请先开启自动签到！(/sign auto)")
	}
	if err := repo.Check(repo.SetSignNotifyMode(c.UserID(), mode), c.ChatID()); err != nil {
		return err
	}
	return notice.Brief(c, "签到通知模式已设置为："+text)
}
