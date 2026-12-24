package player

import (
	"arknights_bot/utils/cache"
	"log"
	"strings"
	"time"
)

// RedeemHandle CDK兑换
var RedeemHandle = command{
	prompt: "请选择要兑换的角色",
	cnOnly: noGlobalAPI,
	check: func(args string) string {
		if args == "" {
			return "请输入CDK！"
		}
		return ""
	},
	run: redeem,
}.handle

func redeem(q *query) error {
	if cache.RedisIsExists("risk_control") {
		_, err := q.Reply("触发风控，请等待解除后再进行兑换！")
		return err
	}
	failure, err := q.Skland.Redeem(q.UID, strings.ToUpper(q.Args))
	if err != nil {
		return q.replyLoadError(err)
	}
	if failure != "" {
		log.Println("CDK兑换失败:", failure)
		if failure == "需要验证" {
			cache.RedisSet("risk_control", "1", time.Hour)
		}
		_, err = q.Reply(failure)
		return err
	}
	_, err = q.Reply("CDK兑换成功，请进入游戏领取奖励。")
	return err
}
