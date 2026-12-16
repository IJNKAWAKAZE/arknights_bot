package repo

import (
	"arknights_bot/utils/model"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

// 抽奖状态
const (
	LotteryEnded   = 0 // 已结束
	LotteryOpen    = 1 // 报名中
	LotteryStopped = 2 // 停止报名
)

// GetLottery 查询群里正在进行的抽奖
func GetLottery(chatId int64) (model.GroupLottery, bool, error) {
	return first[model.GroupLottery]("select * from group_lottery where group_number = ? and status in (1, 2) limit 1", chatId)
}

// CreateLottery 开启抽奖
func CreateLottery(chat *tgbotapi.Chat, endTime time.Time) error {
	id, _ := gonanoid.New(32)
	return insert("group_lottery", &model.GroupLottery{
		Id: id, GroupName: chat.Title, GroupNumber: chat.ID, Status: LotteryOpen, EndTime: endTime,
	})
}

// SetLotteryStatus 修改抽奖状态
func SetLotteryStatus(id string, status int) error {
	return exec("update group_lottery set status = ?, update_time = ? where id = ?", status, time.Now(), id)
}

// StopExpiredLotteries 停止已到截止时间的报名
func StopExpiredLotteries(now time.Time) error {
	return exec("update group_lottery set status = ?, update_time = ? where status = ? and end_time < ?", LotteryStopped, now, LotteryOpen, now)
}

// GetLotteryDetails 查询抽奖参与列表
func GetLotteryDetails(lotteryId string) ([]model.GroupLotteryDetail, error) {
	return list[model.GroupLotteryDetail]("select * from group_lottery_detail where lottery_id = ? order by lottery_number", lotteryId)
}

// GetLotteryByUser 查询用户在某次抽奖中选的号码
func GetLotteryByUser(lotteryId string, userId int64) (model.GroupLotteryDetail, bool, error) {
	return first[model.GroupLotteryDetail]("select * from group_lottery_detail where lottery_id = ? and user_number = ? limit 1", lotteryId, userId)
}

// GetLotteryByNumber 查询某个号码的参与者
func GetLotteryByNumber(lotteryId string, number int) (model.GroupLotteryDetail, bool, error) {
	return first[model.GroupLotteryDetail]("select * from group_lottery_detail where lottery_id = ? and lottery_number = ? limit 1", lotteryId, number)
}

// JoinLottery 保存用户选的号码
func JoinLottery(lotteryId string, user *tgbotapi.User, number int) error {
	id, _ := gonanoid.New(32)
	return insert("group_lottery_detail", &model.GroupLotteryDetail{
		Id: id, LotteryId: lotteryId, UserName: user.FullName(), UserNumber: user.ID, LotteryNumber: int64(number),
	})
}

// MarkLotteryWinner 标记中奖
func MarkLotteryWinner(detailId string) error {
	return exec("update group_lottery_detail set status = 1, update_time = ? where id = ?", time.Now(), detailId)
}
