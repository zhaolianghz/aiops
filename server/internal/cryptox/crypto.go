package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
)

// Key 从环境变量 AIOPS_SECRET_KEY（32 字节 base64 或原文）获取。
// 未配置时返回明文模式（仅限开发环境）。

func key() ([]byte, error) {
	k := os.Getenv("AIOPS_SECRET_KEY")
	if k == "" {
		return nil, nil
	} else if len(k) == 32 {
		return []byte(k), nil
	}
	if b, err := base64.StdEncoding.DecodeString(k); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("AIOPS_SECRET_KEY must be 32 bytes or base64 of 32 bytes")
}

// Encrypt 返回 base64 密文；未配置 key 时原文返回。
func Encrypt(plain string) (string, error) {
	k, err := key()
	if err != nil {
		return "", err
	}
	if k == nil {
		return plain, nil
	}
	block, _ := aes.NewCipher(k)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func Decrypt(enc string) (string, error) {
	k, err := key()
	if err != nil {
		return "", err
	}
	if k == nil {
		return enc, nil
	}
	data, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, _ := aes.NewCipher(k)
	gcm, _ := cipher.NewGCM(block)
	if len(data) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
