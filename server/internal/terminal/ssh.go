package terminal

import (
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/skyzhao/aiops/internal/model"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// ServerTermWS 通过平台 SSH 登录服务器（需服务器已配置私钥/密码）。
func ServerTermWS(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var srv model.Server
		if err := db.First(&srv, c.Param("id")).Error; err != nil {
			c.JSON(404, gin.H{"error": "server not found"})
			return
		}
		host := srv.PrivateIP
		if host == "" {
			host = srv.PublicIP
		}
		port := srv.SSHPort
		if port == 0 {
			port = 22
		}

		var authMethods []ssh.AuthMethod
		if srv.SSHPrivateKey != "" {
			signer, err := ssh.ParsePrivateKey([]byte(srv.SSHPrivateKey))
			if err != nil {
				c.JSON(500, gin.H{"error": "bad private key: " + err.Error()})
				return
			}
			authMethods = append(authMethods, ssh.PublicKeys(signer))
		}
		if len(authMethods) == 0 {
			c.JSON(400, gin.H{"error": "server has no ssh credential configured"})
			return
		}

		cfg := &ssh.ClientConfig{
			User: orDefault(srv.SSHUser, "root"),
			Auth: authMethods,
			HostKeyCallback: hostKeyCallback(db, &srv), // TOFU：首次记录指纹，之后强校验
		}
		client, err := ssh.Dial("tcp", host+":"+strconv.Itoa(port), cfg)
		if err != nil {
			c.JSON(502, gin.H{"error": "ssh dial: " + err.Error()})
			return
		}
		defer client.Close()

		sess, err := client.NewSession()
		if err != nil {
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		defer sess.Close()

		ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			log.Println("ws upgrade:", err)
			return
		}
		defer ws.Close()

		// 审计会话 + 录像
		uid, _ := c.Get("uid")
		ts := model.TerminalSession{UserID: uid.(uint), Kind: "ssh",
			Target: "server:" + c.Param("id")}
		db.Create(&ts)
		rec, recErr := NewRecorder(ts.ID, "ssh", ts.Target)
		if recErr != nil {
			log.Println("recorder:", recErr)
		}
		if rec != nil {
			db.Model(&ts).Update("recording", rec.Path())
		}
		defer func() {
			now := model.TimeNow()
			ts.EndedAt = &now
			db.Save(&ts)
			if rec != nil {
				rec.Close()
			}
		}()

		var out io.Writer = plainWriter{ws}
		if rec != nil {
			out = recordedWriter{ws, rec}
		}
		sess.Stdout = out
		sess.Stderr = out
		stdin, _ := sess.StdinPipe()

		modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400}
		if err := sess.RequestPty("xterm-256color", 40, 120, modes); err != nil {
			log.Println("pty:", err)
			return
		}
		if err := sess.Shell(); err != nil {
			log.Println("shell:", err)
			return
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				_, data, err := ws.ReadMessage()
				if err != nil {
					return
				}
				stdin.Write(data)
			}
		}()
		sess.Wait()
		_ = ws.WriteMessage(websocket.TextMessage, nil)
		<-done
	}
}

type plainWriter struct{ ws *websocket.Conn }

func (w plainWriter) Write(p []byte) (int, error) {
	if err := w.ws.WriteMessage(websocket.TextMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

type recordedWriter struct {
	ws  *websocket.Conn
	rec *Recorder
}

func (w recordedWriter) Write(p []byte) (int, error) {
	w.rec.Write(p)
	if err := w.ws.WriteMessage(websocket.TextMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// hostKeyCallback TOFU 策略：
// 服务器已存指纹 → 严格比对，不匹配拒绝连接；
// 未存指纹 → 首次记录（AIOPS_STRICT_HOST_KEY=1 时拒绝未知主机）。
func hostKeyCallback(db *gorm.DB, srv *model.Server) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fingerprint := base64.StdEncoding.EncodeToString(key.Marshal())
		if srv.HostKey == "" {
			if os.Getenv("AIOPS_STRICT_HOST_KEY") == "1" {
				return fmt.Errorf("unknown host key for %s (strict mode)", hostname)
			}
			db.Model(srv).Update("host_key", fingerprint)
			return nil
		}
		if srv.HostKey != fingerprint {
			return fmt.Errorf("host key mismatch for %s: possible MITM", hostname)
		}
		return nil
	}
}

func orDefault(s, def string) string {
	if s != "" {
		return s
	}
	return def
}
