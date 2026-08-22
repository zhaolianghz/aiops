package auth

import (
	"crypto/tls"
	"fmt"
	"os"
	"strings"

	"github.com/go-ldap/ldap/v3"
	"github.com/skyzhao/aiops/internal/model"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// LDAP 配置（环境变量）：
//   LDAP_URL            ldap://host:389 或 ldaps://host:636
//   LDAP_BIND_DN        服务账号 DN（可空 = 匿名搜索）
//   LDAP_BIND_PASSWORD  服务账号密码
//   LDAP_USER_BASE      用户搜索 Base DN
//   LDAP_USER_FILTER    过滤器，%s 替换用户名（默认 (uid=%s)）

type LDAPConfig struct {
	URL, BindDN, BindPassword, UserBase, UserFilter string
}

func LDAPFromEnv() *LDAPConfig {
	url := os.Getenv("LDAP_URL")
	if url == "" {
		return nil
	}
	filter := os.Getenv("LDAP_USER_FILTER")
	if filter == "" {
		filter = "(uid=%s)"
	}
	return &LDAPConfig{
		URL: url, BindDN: os.Getenv("LDAP_BIND_DN"),
		BindPassword: os.Getenv("LDAP_BIND_PASSWORD"),
		UserBase:     os.Getenv("LDAP_USER_BASE"),
		UserFilter:   filter,
	}
}

// LDAPLogin 校验用户名密码；成功返回（自动开户的）本地用户。
func LDAPLogin(db *gorm.DB, cfg *LDAPConfig, username, password string) (*model.User, error) {
	if password == "" {
		return nil, fmt.Errorf("empty password")
	}
	useTLS := strings.HasPrefix(cfg.URL, "ldaps://")
	conn, err := ldap.DialURL(cfg.URL, ldap.DialWithTLSConfig(&tls.Config{
		InsecureSkipVerify: os.Getenv("LDAP_INSECURE") == "1",
	}))
	_ = useTLS
	if err != nil {
		return nil, fmt.Errorf("ldap dial: %w", err)
	}
	defer conn.Close()

	// 服务账号 bind（匿名则跳过）
	if cfg.BindDN != "" {
		if err := conn.Bind(cfg.BindDN, cfg.BindPassword); err != nil {
			return nil, fmt.Errorf("ldap service bind: %w", err)
		}
	}

	// 搜索用户 DN 与邮箱
	filter := strings.Replace(cfg.UserFilter, "%s", escapeLDAP(username), 1)
	req := ldap.NewSearchRequest(cfg.UserBase, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		1, 10, false, filter, []string{"mail"}, nil)
	sr, err := conn.Search(req)
	if err != nil {
		return nil, fmt.Errorf("ldap search: %w", err)
	}
	if len(sr.Entries) == 0 {
		return nil, fmt.Errorf("user not found in ldap")
	}
	entry := sr.Entries[0]
	// 用户密码校验
	if err := conn.Bind(entry.DN, password); err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}

	uid := "ldap:" + username
	var u model.User
	if err := db.Where("username = ?", uid).First(&u).Error; err == nil {
		return &u, nil
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(""), bcrypt.DefaultCost)
	u = model.User{Username: uid, Password: string(hash), Email: entry.GetAttributeValue("mail"), Source: "ldap"}
	if err := db.Create(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func escapeLDAP(s string) string {
	r := strings.NewReplacer(`\`, `\5c`, `(`, `\28`, `)`, `\29`, `\00`, `\00`, `*`, `\2a`)
	return r.Replace(s)
}
