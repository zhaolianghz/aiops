package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/skyzhao/aiops/internal/model"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// OAuthProvider 抽象第三方登录（钉钉/企业微信/GitHub...）
type OAuthProvider interface {
	Name() string
	AuthorizeURL(state string) string
	ExchangeUserInfo(code string) (uid, name, email string, err error)
}

var providers = map[string]OAuthProvider{}

func Register(p OAuthProvider) { providers[p.Name()] = p }
func Get(name string) OAuthProvider { return providers[name] }

// ---------- 钉钉扫码登录（OAuth2 auth code 流程） ----------

type DingTalk struct{ ClientID, Secret, RedirectURL string }

func NewDingTalkFromEnv() *DingTalk {
	d := &DingTalk{
		ClientID:   os.Getenv("DINGTALK_CLIENT_ID"),
		Secret:     os.Getenv("DINGTALK_CLIENT_SECRET"),
		RedirectURL: os.Getenv("DINGTALK_REDIRECT_URL"),
	}
	if d.ClientID != "" && d.Secret != "" {
		Register(d)
	}
	return d
}

func (d *DingTalk) Name() string { return "dingtalk" }

func (d *DingTalk) AuthorizeURL(state string) string {
	return fmt.Sprintf(
		"https://login.dingtalk.com/oauth2/auth?redirect_uri=%s&response_type=code&client_id=%s&scope=openid&state=%s&prompt=consent",
		urlEncode(d.RedirectURL), d.ClientID, state)
}

func (d *DingTalk) ExchangeUserInfo(code string) (uid, name, email string, err error) {
	// 1. code → user access token
	tokBody, _ := json.Marshal(map[string]string{
		"clientId": d.ClientID, "clientSecret": d.Secret,
		"code": code, "grantType": "authorization_code",
	})
	resp, err := http.Post("https://api.dingtalk.com/v1.0/oauth2/userAccessToken",
		"application/json", bytes.NewReader(tokBody))
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken string `json:"accessToken"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return "", "", "", err
	}
	if tok.AccessToken == "" {
		return "", "", "", fmt.Errorf("dingtalk token exchange failed: %s", tok.Error)
	}

	// 2. token → 用户信息
	req, _ := http.NewRequest("GET", "https://api.dingtalk.com/v1.0/contact/users/me", nil)
	req.Header.Set("x-acs-dingtalk-access-token", tok.AccessToken)
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer resp2.Body.Close()
	var user struct {
		UnionID string `json:"unionId"`
		Nick    string `json:"nick"`
		Email   string `json:"email"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&user); err != nil {
		return "", "", "", err
	}
	return "dingtalk:" + user.UnionID, user.Nick, user.Email, nil
}

func urlEncode(s string) string {
	// 复用简单百分号编码
	out := make([]byte, 0, len(s))
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			out = append(out, c)
		} else {
			out = append(out, fmt.Sprintf("%%%02X", c)...)
		}
	}
	return string(out)
}

// FindOrCreateUser 第三方登录用户自动开户（无密码，不可本地登录）
func FindOrCreateUser(db *gorm.DB, source, uid, name, email string) (*model.User, error) {
	var u model.User
	err := db.Where("username = ?", uid).First(&u).Error
	if err == nil {
		return &u, nil
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(""), bcrypt.DefaultCost)
	u = model.User{Username: uid, Password: string(hash), Email: email, Source: source}
	if err := db.Create(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}
