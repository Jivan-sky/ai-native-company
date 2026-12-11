// Package feishu —— 只做 onboarding 需要的那一个调用：
// 「这个飞书应用的创建者（owner）是谁」。
//
// 为什么需要它：`anc org init` 写的是占位符 `ou_<名字>`，bot 连得上却认不出人；
// 上游 `cc-connect feishu bind` 对已有 app 不返回 owner（只有 QR 注册流程带），
// 所以这一步得 ANC 自己取。
//
// 边界：**只读**。不创建应用、不改配置、不落任何凭据。
package feishu

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultBase 是飞书开放平台。测试可替换（httptest）。
const DefaultBase = "https://open.feishu.cn"

// Client 是最小客户端：两个 POST/GET，别无其他。
type Client struct {
	Base  string
	HTTP  *http.Client
	Clock func() time.Time
}

func New(base string) *Client {
	if strings.TrimSpace(base) == "" {
		base = DefaultBase
	}
	return &Client{Base: strings.TrimRight(base, "/"), HTTP: &http.Client{Timeout: 10 * time.Second}, Clock: time.Now}
}

// AppOwner 返回应用的创建者 open_id 与应用名。
//
// 失败时把飞书原话带回来（不吞、不猜）—— 调用方据此如实说"取不到"。
func (c *Client) AppOwner(appID, appSecret string) (openID, appName string, err error) {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return "", "", fmt.Errorf("缺 app_id")
	}
	if strings.TrimSpace(appSecret) == "" {
		return "", "", fmt.Errorf("缺 app_secret")
	}
	tok, err := c.tenantToken(appID, appSecret)
	if err != nil {
		return "", "", err
	}
	req, _ := http.NewRequest("GET", c.Base+"/open-apis/application/v6/applications/"+appID+"?lang=zh_cn", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("连不上飞书：%w", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			App struct {
				AppName   string `json:"app_name"`
				CreatorID string `json:"creator_id"`
			} `json:"app"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", "", fmt.Errorf("飞书返回的不是 JSON（HTTP %d）", res.StatusCode)
	}
	if out.Code != 0 {
		return "", "", fmt.Errorf("飞书拒绝了：code=%d %s", out.Code, strings.TrimSpace(out.Msg))
	}
	if strings.TrimSpace(out.Data.App.CreatorID) == "" {
		return "", "", fmt.Errorf("飞书没给 creator_id —— 这个应用可能不是自建应用")
	}
	return out.Data.App.CreatorID, out.Data.App.AppName, nil
}

func (c *Client) tenantToken(appID, appSecret string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"app_id": appID, "app_secret": appSecret})
	req, _ := http.NewRequest("POST", c.Base+"/open-apis/auth/v3/tenant_access_token/internal", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("连不上飞书：%w", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var out struct {
		Code  int    `json:"code"`
		Msg   string `json:"msg"`
		Token string `json:"tenant_access_token"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("飞书返回的不是 JSON（HTTP %d）", res.StatusCode)
	}
	if out.Token == "" {
		return "", fmt.Errorf("换不到 tenant token：code=%d %s", out.Code, strings.TrimSpace(out.Msg))
	}
	return out.Token, nil
}
