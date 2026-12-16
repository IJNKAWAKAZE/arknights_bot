package account

import (
	"arknights_bot/config"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// finishBind 登录成功后的收尾：落库 + 抛出可选角色
func finishBind(chatId, userId int64, userName, serverName, token string, account skland.Account) error {
	userAccount, found, err := repo.GetAccountBySklandId(userId, account.UserId)
	if err := repo.Check(err, chatId); err != nil {
		return err
	}
	if found {
		// 更新账户信息
		userAccount.ServerName = serverName
		userAccount.HypergryphToken = token
		userAccount.SklandToken = account.Skland.Token
		userAccount.SklandCred = account.Skland.Cred
		if err := repo.Check(repo.SaveAccount(&userAccount), chatId); err != nil {
			return err
		}
	} else {
		// 不存在 新增账户
		userAccount = model.UserAccount{
			UserName:        userName,
			UserNumber:      userId,
			HypergryphToken: token,
			SklandToken:     account.Skland.Token,
			SklandCred:      account.Skland.Cred,
			SklandId:        account.UserId,
			ServerName:      serverName,
		}
		if err := repo.Check(repo.CreateAccount(&userAccount), chatId); err != nil {
			return err
		}
	}
	config.Arknights.ClearWaitMessage(userId)

	// 获取角色列表
	players, err := skland.ArknightsPlayers(account.Skland, userAccount.ServerName)
	if err != nil || len(players) == 0 {
		config.Arknights.SendText(chatId, "未查询到绑定角色！")
		return err
	}

	setBindSession(chatId, account.UserId, players)
	kb := tgbotapi.NewKeyboard()
	for _, player := range players {
		kb.Row(tgbotapi.Btn(fmt.Sprintf("%s(%s)", player.NickName, player.ChannelName), "bind", player.Uid))
	}
	_, err = config.Arknights.SendTo(chatId, "请选择要绑定的角色", tgbotapi.WithKeyboard(kb))
	return err
}

// finishReset 重设 token 后的收尾：只刷新凭据，不重选角色
func finishReset(chatId, userId int64, token string, account skland.Account) error {
	userAccount, found, err := repo.GetAccountBySklandId(userId, account.UserId)
	if err := repo.Check(err, chatId); err != nil {
		return err
	}
	config.Arknights.ClearWaitMessage(userId)
	if !found {
		// 换了账号扫码/换 token 时会对不上，提示走绑定
		config.Arknights.SendText(chatId, "未查询到绑定账号，请先进行绑定。")
		return nil
	}

	userAccount.HypergryphToken = token
	userAccount.SklandToken = account.Skland.Token
	userAccount.SklandCred = account.Skland.Cred
	if err := repo.Check(repo.SaveAccount(&userAccount), chatId); err != nil {
		return err
	}
	config.Arknights.SendText(chatId, "重设token成功！")
	return nil
}
