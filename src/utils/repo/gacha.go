package repo

import (
	"arknights_bot/config"
	"arknights_bot/utils/model"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"gorm.io/gorm"
)

// GetUserGacha 获取角色抽卡记录，从新到旧
func GetUserGacha(userId int64, uid string) ([]model.UserGacha, error) {
	return list[model.UserGacha]("select * from user_gacha where user_number = ? and uid = ? order by ts desc, pool_order desc", userId, uid)
}

// GetUserPoolCount 获取角色卡池水位
func GetUserPoolCount(userId int64, uid string) ([]model.PoolCount, error) {
	return list[model.PoolCount]("select pool_name, count(1) pool_count, max(ts) ts from user_gacha where user_number = ? and uid = ? group by pool_name order by ts", userId, uid)
}

// GetLastGachaTime 获取最近一条抽卡记录的时间，没有记录时为 0
func GetLastGachaTime(userId int64, uid string) (int64, error) {
	ts, _, err := first[int64]("select ts from user_gacha where user_number = ? and uid = ? order by ts desc limit 1", userId, uid)
	return ts, err
}

// GetGachaTimes 获取角色已有记录的全部时间
func GetGachaTimes(userId int64, uid string) (map[int64]bool, error) {
	times, err := list[int64]("select distinct ts from user_gacha where user_number = ? and uid = ?", userId, uid)
	set := make(map[int64]bool, len(times))
	for _, ts := range times {
		set[ts] = true
	}
	return set, err
}

// AddGacha 保存抽卡记录，要么全部成功，要么全部不写入。
// 如果只写入一部分，下次会因为已有相同或更新的时间而跳过剩下的记录。
func AddGacha(records []model.UserGacha) error {
	if len(records) == 0 {
		return nil
	}
	for i := range records {
		id, err := gonanoid.New(32)
		if err != nil {
			return err
		}
		records[i].Id = id
	}
	return config.DBEngine.Transaction(func(tx *gorm.DB) error {
		return tx.Table("user_gacha").CreateInBatches(records, 200).Error
	})
}
