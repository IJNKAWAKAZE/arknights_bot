package account

import (
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"log"
)

// Client 用数据库里的账号创建森空岛客户端。
// 森空岛凭据失效、自动重新登录后，新的凭据会存回数据库。
func Client(account model.UserAccount) *skland.Client {
	client := skland.NewClient(credentials(account))
	client.OnRelogin = func(cred skland.Credentials) {
		if err := repo.UpdateCredentials(cred.UserID, cred.HypergryphToken, cred.Token, cred.Cred); err != nil {
			log.Println("保存账号凭据失败:", err)
		}
	}
	return client
}

func credentials(account model.UserAccount) skland.Credentials {
	return skland.Credentials{
		Server:          skland.Server(account.ServerName),
		UserID:          account.SklandId,
		HypergryphToken: account.HypergryphToken,
		Cred:            account.SklandCred,
		Token:           account.SklandToken,
	}
}
