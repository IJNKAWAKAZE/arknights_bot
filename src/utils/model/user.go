package model

import "time"

type UserAccount struct {
	Id              string    `json:"id" gorm:"primaryKey"`
	UserName        string    `json:"userName"`
	UserNumber      int64     `json:"userNumber"`
	HypergryphToken string    `json:"hypergryphToken"`
	SklandToken     string    `json:"sklandToken"`
	SklandCred      string    `json:"sklandCred"`
	SklandId        string    `json:"sklandId"`
	ServerName      string    `json:"serverName"`
	CreateTime      time.Time `json:"createTime" gorm:"autoCreateTime"`
	UpdateTime      time.Time `json:"updateTime" gorm:"autoUpdateTime"`
	Remark          string    `json:"remark"`
}

type UserPlayer struct {
	Id         string    `json:"id" gorm:"primaryKey"`
	AccountId  string    `json:"accountId"`
	UserName   string    `json:"userName"`
	UserNumber int64     `json:"userNumber"`
	Uid        string    `json:"uid"`
	ServerName string    `json:"serverName"`
	PlayerName string    `json:"playerName"`
	CreateTime time.Time `json:"createTime" gorm:"autoCreateTime"`
	UpdateTime time.Time `json:"updateTime" gorm:"autoUpdateTime"`
	Remark     string    `json:"remark"`
}

type UserSign struct {
	Id         string    `json:"id" gorm:"primaryKey"`
	UserName   string    `json:"userName"`
	UserNumber int64     `json:"userNumber"`
	NotifyMode int       `json:"notifyMode"` // 签到通知模式 0-全部通知 1-仅失败通知 2-仅成功通知
	CreateTime time.Time `json:"createTime" gorm:"autoCreateTime"`
	UpdateTime time.Time `json:"updateTime" gorm:"autoUpdateTime"`
	Remark     string    `json:"remark"`
}

type UserApRemind struct {
	Id          string    `json:"id" gorm:"primaryKey"`
	UserName    string    `json:"userName"`
	UserNumber  int64     `json:"userNumber"`
	ApThreshold int       `json:"apThreshold"` // 理智提醒阈值百分比 默认80
	ApNotified  int       `json:"apNotified"`  // 已不再使用，提醒状态按角色记录在 Redis
	CreateTime  time.Time `json:"createTime" gorm:"autoCreateTime"`
	UpdateTime  time.Time `json:"updateTime" gorm:"autoUpdateTime"`
	Remark      string    `json:"remark"`
}

type UserGacha struct {
	Id         string    `json:"id" gorm:"primaryKey"`
	UserName   string    `json:"userName"`
	UserNumber int64     `json:"userNumber"`
	Uid        string    `json:"uid"`
	PoolName   string    `json:"poolName"`
	PoolOrder  int       `json:"poolOrder"`
	CharName   string    `json:"charName"`
	IsNew      bool      `json:"isNew"`
	Rarity     int64     `json:"rarity"`
	Ts         int64     `json:"ts"`
	CreateTime time.Time `json:"createTime" gorm:"autoCreateTime"`
	UpdateTime time.Time `json:"updateTime" gorm:"autoUpdateTime"`
	Remark     string    `json:"remark"`
}

type PoolCount struct {
	PoolName  string `json:"poolName"`
	PoolCount int    `json:"count"`
}
