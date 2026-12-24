package system

import (
	"strings"
	"testing"

	"arknights_bot/config"
)

func TestRecruitTags(t *testing.T) {
	if err := config.LoadConfig("../../../arknights.example.yaml"); err != nil {
		t.Fatal(err)
	}
	tagMap := config.Get().RecruitTagMap
	for name, tc := range map[string]struct{ text, want string }{
		"一行一个": {
			"招募时限\n09:00: 00\n职业需求\n高级资深干员\n费用回复\n近卫干员\n快速复活\n招募预算\n支援机械",
			"高资 费用回复 近卫干员 快速复活 机械",
		},
		// 公共演示 key 的识别结果前面会多一段英文说明，换行也不统一
		"前面带说明": {
			"[Note: the 'helloworld' demo key is for testing only.]\r\n\r\n招募时限\n狙击干员\n召唤\n远程位\n削弱\n招募预算\n支援",
			"狙击干员 召唤 远程位 削弱 支援",
		},
		"两个标签在同一行": {
			"资深干员 医疗干员\r\n治疗 支援\r\n新手",
			"资深 医疗干员 治疗 支援 新手",
		},
		"认错字、多出符号和空格": {
			"高级资深千员\n• 支援\n發用回复\n重 装 干 员\n群攻",
			"高资 支援 费用回复 重装干员 群攻",
		},
		"同一个标签认出两次只算一次": {
			"输出\n输出\n生存",
			"输出 生存",
		},
		"没有标签": {"招募时限\n09:00:00", ""},
	} {
		if got := strings.Join(recruitTags(tc.text, tagMap), " "); got != tc.want {
			t.Errorf("%s: 得到 %q，应为 %q", name, got, tc.want)
		}
	}
}
