package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"
)

// 钉钉群机器人通知（环境变量 DINGTALK_ROBOT_WEBHOOK，可选 DINGTALK_ROBOT_SECRET 加签）
// 未配置时静默跳过。

func SendText(text string) {
	webhook := os.Getenv("DINGTALK_ROBOT_WEBHOOK")
	if webhook == "" {
		return
	}
	if secret := os.Getenv("DINGTALK_ROBOT_SECRET"); secret != "" {
		ts := fmt.Sprintf("%d", time.Now().UnixMilli())
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "\n" + secret))
		sig := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		webhook += fmt.Sprintf("&timestamp=%s&sign=%s", ts, sig)
	}
	body, _ := json.Marshal(map[string]any{
		"msgtype": "text",
		"text":    map[string]string{"content": text},
	})
	resp, err := http.Post(webhook, "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Println("[notify] dingtalk:", err)
		return
	}
	resp.Body.Close()
}
