package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
)

// Message 通用消息体
type Message struct {
	Title  string
	Text   string
	Level  string // info / warning / error
	Mention string // @手机号列表（企业微信）
}

// Send 派发到所有 enabled 的渠道
func Send(db *gorm.DB, m Message) {
	if db == nil {
		return
	}
	var channels []model.NotifyChannel
	if err := db.Where("enabled = ?", true).Find(&channels).Error; err != nil {
		return
	}
	for _, ch := range channels {
		if err := sendOne(db, &ch, m); err != nil {
			ch.LastError = err.Error()
			db.Save(&ch)
		}
	}
}

// sendOne 单个渠道发送
func sendOne(db *gorm.DB, ch *model.NotifyChannel, m Message) error {
	switch ch.Type {
	case "dingtalk":
		return sendDingTalk(ch, m)
	case "wecom":
		return sendWeCom(ch, m)
	case "feishu":
		return sendFeishu(ch, m)
	case "webhook":
		return sendGenericWebhook(ch, m)
	default:
		return fmt.Errorf("unknown channel type: %s", ch.Type)
	}
}

// postJSON 通用 POST 工具
func postJSON(urlStr string, body interface{}) error {
	buf, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", urlStr, bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(raw))
	}
	// 部分平台返回 200 但 body 含 errcode != 0
	var er struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(raw, &er) == nil {
		if er.ErrCode != 0 && er.ErrCode != 200 {
			return fmt.Errorf("errcode %d: %s", er.ErrCode, er.ErrMsg)
		}
		if er.Error != "" {
			return fmt.Errorf("error: %s", er.Error)
		}
	}
	return nil
}

// ---------- 钉钉 ----------

func sendDingTalk(ch *model.NotifyChannel, m Message) error {
	webhook := ch.Webhook
	secret := ch.Secret
	if secret != "" {
		if dec, err := cryptox.Decrypt(secret); err == nil {
			secret = dec
		}
	}
	if secret != "" {
		ts := fmt.Sprintf("%d", time.Now().UnixMilli())
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "\n" + secret))
		sig := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		webhook += fmt.Sprintf("&timestamp=%s&sign=%s", ts, sig)
	}
	body := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": "通知",
			"text":  "## " + m.Title + "\n\n" + m.Text,
		},
	}
	return postJSON(webhook, body)
}

// ---------- 企业微信群机器人 ----------

// 企业微信支持 markdown 类型 + mentioned_list
func sendWeCom(ch *model.NotifyChannel, m Message) error {
	body := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"content": "## <font color=\"warning\">" + m.Title + "</font>\n\n" + m.Text,
		},
	}
	if ch.Mention != "" {
		// mention 字段支持 userid / 手机号，用 mentioned_list
		parts := strings.Split(ch.Mention, ",")
		body["mentioned_list"] = parts
	}
	return postJSON(ch.Webhook, body)
}

// ---------- 飞书群机器人 ----------

func sendFeishu(ch *model.NotifyChannel, m Message) error {
	webhook := ch.Webhook
	secret := ch.Secret
	if secret != "" {
		if dec, err := cryptox.Decrypt(secret); err == nil {
			secret = dec
		}
	}
	if secret != "" {
		// 飞书加签：HmacSHA256(key=secret, string=timestamp + "\n" + secret)
		ts := fmt.Sprintf("%d", time.Now().Unix())
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "\n" + secret))
		sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		webhook += fmt.Sprintf("&timestamp=%s&sign=%s", ts, sig)
	}
	body := map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"header": map[string]any{
				"title": map[string]string{"tag": "plain_text", "content": m.Title},
				"template": levelColor(m.Level),
			},
			"elements": []map[string]any{
				{"tag": "markdown", "content": map[string]string{"tag": "plain_text", "content": m.Text}},
			},
		},
	}
	return postJSON(webhook, body)
}

func levelColor(lv string) string {
	switch lv {
	case "error", "critical":
		return "red"
	case "warning":
		return "orange"
	default:
		return "blue"
	}
}

// ---------- 通用 Webhook ----------

// sendGenericWebhook 透传 JSON，body 含 title/text/level
func sendGenericWebhook(ch *model.NotifyChannel, m Message) error {
	body := map[string]any{
		"title": m.Title,
		"text":  m.Text,
		"level": m.Level,
		"ts":    time.Now().Unix(),
	}
	return postJSON(ch.Webhook, body)
}

// ---------- 测试发送 ----------

// SendByChannelID 测试单条渠道
func SendByChannelID(db *gorm.DB, id uint) error {
	var ch model.NotifyChannel
	if err := db.First(&ch, id).Error; err != nil {
		return err
	}
	return sendOne(db, &ch, Message{
		Title: "AIOps 通知测试",
		Text:  "这是一条测试消息，验证通知渠道配置是否正确。",
		Level: "info",
	})
}

// SendText 兼容旧调用（从环境变量 DINGTALK_ROBOT_WEBHOOK 单渠道发）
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