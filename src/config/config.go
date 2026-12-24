package config

import (
	"errors"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
)

// Config 是 arknights.yaml 的内容，各项的含义见 arknights.example.yaml。
//
// 配置文件修改后会自动重新加载，所以用的时候调 config.Get() 取当前的配置，不要把结果长期存起来。
type Config struct {
	Bot struct {
		Name  string // 机器人的用户名
		Token string
		Owner int64
		Debug bool
	}
	Sticker struct {
		Ping string
	}
	API struct {
		UserAgent             string `mapstructure:"user_agent"`
		Wiki                  string
		VoiceData             string `mapstructure:"voice_data"`
		Enemy                 string
		BilibiliBuvid         string `mapstructure:"bilibili_buvid"`
		BilibiliRegisterBuvid string `mapstructure:"bilibili_register_buvid"`
		BilibiliDynamic       string `mapstructure:"bilibili_dynamic"`
		Telegraph             string
		SkinTable             string `mapstructure:"skin_table"`
		NationTable           string `mapstructure:"nation_table"`
		ItemTable             string `mapstructure:"item_table"`
		Calendar              string
	} `mapstructure:"api"`
	MySQL struct {
		DSN string `mapstructure:"dsn"`
	} `mapstructure:"mysql"`
	Redis struct {
		Addr     string
		Pwd      string
		DB       int `mapstructure:"db"`
		PoolSize int `mapstructure:"pool_size"`
	}
	HTTP struct {
		Host string
		Port string
	} `mapstructure:"http"`
	Screenshot struct {
		ImageTimeout int `mapstructure:"image_timeout"` // 秒
		ImageGrace   int `mapstructure:"image_grace"`   // 秒
	}
	LocalAssets struct {
		Enable         bool
		Dir            string
		RemoteFallback bool `mapstructure:"remote_fallback"`
		Concurrency    int
		Retry          int
	} `mapstructure:"local_assets"`
	Telegraph struct {
		Token string
	}
	OCR struct {
		Key string // ocr.space 的 API key，为空时用公共演示 key（所有人共用，很容易被限流）
	} `mapstructure:"ocr"`
	Headhunt struct {
		Times    int // 每日寻访次数限制
		UpWeight int `mapstructure:"up_weight"`
	}
	Proxy string // 森空岛请求代理，为空不使用

	// 以下几项在配置文件里写成 "a/b/c" 或 "别名-正式名" 的字符串，加载时拆好放在这里。

	MsgDelDelay    time.Duration     `mapstructure:"-"` // 提示类消息自动删除前保留的时间
	PoolUP         map[int]string    `mapstructure:"-"` // 寻访 UP 干员，键是星级（7 表示第二个六星 UP）
	Pool           map[int]string    `mapstructure:"-"` // 寻访常驻干员，键是星级
	RecruitMissing map[string]string `mapstructure:"-"` // 日服公招里没有的干员
	RecruitTagMap  map[string]string `mapstructure:"-"` // 公招标签：识别出的文字 → 标准写法
	EnemyName      map[string]string `mapstructure:"-"` // 敌人别名 → 正式名称
	IgnoreBirthday map[string]string `mapstructure:"-"` // 不推送生日的干员
	ADWords        []string          `mapstructure:"-"` // 广告词
}

var current atomic.Pointer[Config]

// Get 返回当前的配置
func Get() *Config {
	return current.Load()
}

func init() {
	viper.SetConfigName("arknights")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("./")
	viper.SetDefault("local_assets.remote_fallback", true)
	// 这里读不到配置文件只记日志；启动时由 LoadConfig 检查并报错退出
	if err := viper.ReadInConfig(); err != nil {
		log.Println(err)
		Reload()
		return
	}
	Reload()
	watchConfig()
}

// LoadConfig 显式加载配置文件，path 为空时使用默认路径（./arknights.yaml）
func LoadConfig(path string) error {
	if path != "" {
		viper.SetConfigFile(path)
		if err := viper.ReadInConfig(); err != nil {
			return err
		}
		Reload()
		watchConfig()
		return nil
	}
	if viper.ConfigFileUsed() == "" {
		return errors.New("未找到配置文件 arknights.yaml，请复制 arknights.example.yaml 并修改")
	}
	return nil
}

func watchConfig() {
	viper.WatchConfig()
	viper.OnConfigChange(func(e fsnotify.Event) {
		log.Println("Config file changed")
		Reload()
	})
}

// Reload 按 viper 里的最新内容重新生成配置。配置文件变化时自动调用；测试里用 viper.Set 改了配置后也要调一次。
func Reload() {
	cfg := &Config{}
	if err := viper.Unmarshal(cfg); err != nil {
		log.Println("解析配置文件失败:", err)
		return
	}
	cfg.MsgDelDelay = time.Duration(viper.GetFloat64("bot.msg_del_delay") * float64(time.Second))
	cfg.PoolUP = map[int]string{
		7: viper.GetString("headhunt.pool_up_6_1"),
		6: viper.GetString("headhunt.pool_up_6"),
		5: viper.GetString("headhunt.pool_up_5"),
	}
	cfg.Pool = map[int]string{
		6: viper.GetString("headhunt.pool_6"),
		5: viper.GetString("headhunt.pool_5"),
		4: viper.GetString("headhunt.pool_4"),
		3: viper.GetString("headhunt.pool_3"),
	}
	cfg.RecruitMissing = make(map[string]string)
	for _, missing := range strings.Split(viper.GetString("recruit.missing.jp"), "/") {
		cfg.RecruitMissing[missing] = missing
	}
	cfg.RecruitTagMap = splitPairs(viper.GetString("recruit.tags"))
	cfg.EnemyName = splitPairs(viper.GetString("enemy_name"))
	cfg.IgnoreBirthday = make(map[string]string)
	for _, ignore := range viper.GetStringSlice("ignore_birthday") {
		cfg.IgnoreBirthday[ignore] = ignore
	}
	cfg.ADWords = viper.GetStringSlice("ad")
	current.Store(cfg)
}

// splitPairs 把 "a-b/c-d" 拆成 {a: b, c: d}
func splitPairs(s string) map[string]string {
	pairs := make(map[string]string)
	if s == "" {
		return pairs
	}
	for _, pair := range strings.Split(s, "/") {
		key, value, _ := strings.Cut(pair, "-")
		pairs[key] = value
	}
	return pairs
}
