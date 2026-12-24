package skland

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Sign 给角色做森空岛每日签到，返回奖励内容；今天已经签过时 alreadySigned 为 true
func (c *Client) Sign(uid string) (award string, alreadySigned bool, err error) {
	if err := c.ensureLogin(); err != nil {
		return "", false, err
	}
	headers := map[string]string{}
	if c.cred.Server == Global {
		headers["sk-language"] = "zh_Hans"
	}
	var data SignGameData
	err = c.sklandRequest(request{
		method:  "POST",
		url:     "/api/v1/game/attendance",
		body:    map[string]any{"gameId": "1", "uid": uid},
		headers: headers,
	}, true, &data)

	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Message == "请勿重复签到！" {
		return "", true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("sign game error: %w", err)
	}
	return data.Awards.shortString(), false, nil
}

func (t SignGameAwards) shortString() string {
	v := make([]string, len(t))
	for i, a := range t {
		if a.Resource != nil {
			v[i] = a.Resource.Name + "*" + strconv.Itoa(a.Count)
		}
	}
	return strings.Join(v, ", ")
}
