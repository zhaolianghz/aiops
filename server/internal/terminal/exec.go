package terminal

import (
	"io"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
	"github.com/gorilla/websocket"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/remotecommand"
	"gorm.io/gorm"
)

// ContainerTermWS: /terminal/cluster/:cluster/ns/:ns/pod/:pod/container/:container
// 通过集群 kubeconfig 执行 kubectl exec，双向转发 WebSocket。
func ContainerTermWS(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var cl model.K8sCluster
		if err := db.Where("name = ?", c.Param("cluster")).First(&cl).Error; err != nil {
			c.JSON(404, gin.H{"error": "cluster not found"})
			return
		}
		kubeconfig, err := cryptox.Decrypt(cl.Kubeconfig)
		if err != nil {
			c.JSON(500, gin.H{"error": "decrypt kubeconfig: " + err.Error()})
			return
		}
		restCfg, err := loadRestConfig(kubeconfig)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		clientset, err := kubernetes.NewForConfig(restCfg)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}

		req := clientset.CoreV1().RESTClient().Post().
			Resource("pods").
			Namespace(c.Param("ns")).
			Name(c.Param("pod")).
			SubResource("exec").
			Param("container", c.Param("container")).
			Param("stdin", "true").
			Param("stdout", "true").
			Param("stderr", "true").
			Param("tty", "true")

		ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			log.Println("ws upgrade:", err)
			return
		}

		uid, _ := c.Get("uid")
		ts := model.TerminalSession{UserID: uid.(uint), Kind: "exec",
			Target: c.Param("cluster") + ":" + c.Param("ns") + ":" + c.Param("pod")}
		db.Create(&ts)
		rec, _ := NewRecorder(ts.ID, "exec", ts.Target)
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
			ws.Close()
		}()

		exec, err := remotecommand.NewSPDYExecutor(restCfg, "POST", req.URL())
		if err != nil {
			ws.WriteJSON(gin.H{"error": err.Error()})
			return
		}
		sizeCh := make(chan [2]uint16, 4)
		var out io.Writer = plainWriter{ws}
		if rec != nil {
			out = recordedWriter{ws, rec}
		}
		_ = exec.StreamWithContext(c.Request.Context(), remotecommand.StreamOptions{
			Stdin:  wsReader{ws: ws, sizeCh: sizeCh},
			Stdout: out,
			Stderr: out,
			Tty:    true,
			TerminalSizeQueue: sizeQueue{ch: sizeCh},
		})
	}
}

func loadRestConfig(kubeconfig string) (*rest.Config, error) {
	if kubeconfig != "" {
		return clientcmd.RESTConfigFromKubeConfig([]byte(kubeconfig))
	}
	return rest.InClusterConfig()
}

// wsReader 实现 io.Reader：从 WebSocket 读输入；resize 帧（首字节 1）转入 sizeCh
type wsReader struct {
	ws     *websocket.Conn
	sizeCh chan [2]uint16
}

func (r wsReader) Read(p []byte) (int, error) {
	for {
		_, data, err := r.ws.ReadMessage()
		if err != nil {
			return 0, err
		}
		if len(data) == 0 {
			continue
		}
		// 协议：首字节 0=原始输入；1+cols(LE16)+rows(LE16)=resize
		if data[0] == 1 && len(data) == 5 {
			cols := uint16(data[1]) | uint16(data[2])<<8
			rows := uint16(data[3]) | uint16(data[4])<<8
			if r.sizeCh != nil {
				select {
				case r.sizeCh <- [2]uint16{cols, rows}:
				default:
				}
			}
			continue
		}
		n := copy(p, data)
		return n, nil
	}
}

// sizeQueue 实现 remotecommand.TerminalSizeQueue，动态响应前端 resize
type sizeQueue struct{ ch chan [2]uint16 }

func (q sizeQueue) Next() *remotecommand.TerminalSize {
	size, ok := <-q.ch
	if !ok {
		return nil
	}
	return &remotecommand.TerminalSize{Width: size[0], Height: size[1]}
}

