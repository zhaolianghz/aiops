package cicd

import (
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"time"

	"github.com/skyzhao/aiops/internal/notify"
	"github.com/skyzhao/aiops/internal/model"
	"gorm.io/gorm"
)

// Stage 流水线阶段定义（存储在 Pipeline.Stages JSON 中）
type Stage struct {
	Name    string   `json:"name"`    // build / test / deploy ...
	Image   string   `json:"image"`   // 可选：运行镜像（docker run）；空则宿主机 shell
	Commands []string `json:"commands"` // 依次执行的命令
}

func ParseStages(s string) ([]Stage, error) {
	if s == "" {
		return nil, nil
	}
	var stages []Stage
	if err := json.Unmarshal([]byte(s), &stages); err != nil {
		return nil, err
	}
	return stages, nil
}

// Run 执行一次流水线：顺序执行各阶段命令，日志实时追加到 PipelineRun.Log。
func Run(db *gorm.DB, p model.Pipeline, run *model.PipelineRun) {
	stages, err := ParseStages(p.Stages)
	if err != nil {
		finish(db, p, run, "failed", "parse stages: "+err.Error())
		return
	}
	if len(stages) == 0 {
		finish(db, p, run, "failed", "no stages defined")
		return
	}

	run.Status = "running"
	db.Save(run)

	appendLog := func(format string, args ...any) {
		db.Model(&model.PipelineRun{}).Where("id = ?", run.ID).
			Update("log", gorm.Expr("log || ?", fmt.Sprintf(format, args...)))
	}

	appendLog("=== pipeline %s run #%d ===\n", p.Name, run.ID)
	for _, st := range stages {
		appendLog("--- stage: %s ---\n", st.Name)
		for _, cmdStr := range st.Commands {
			appendLog("$ %s\n", cmdStr)
			var cmd *exec.Cmd
			if st.Image != "" {
				cmd = exec.Command("docker", "run", "--rm", st.Image, "sh", "-c", cmdStr)
			} else {
				cmd = exec.Command("sh", "-c", cmdStr)
			}
			out, err := cmd.CombinedOutput()
			appendLog("%s", out)
			if err != nil {
				appendLog("ERROR: %v\n", err)
				finish(db, p, run, "failed", "")
				return
			}
		}
	}
	appendLog("=== success ===\n")
	finish(db, p, run, "success", "")
}

func finish(db *gorm.DB, p model.Pipeline, run *model.PipelineRun, status, err string) {
	now := time.Now()
	run.Status = status
	run.EndedAt = &now
	if err != "" {
		log.Println("[cicd]", err)
	}
	db.Save(run)
	icon := "✅"
	level := "info"
	if status != "success" {
		icon = "❌"
		level = "error"
	}
	text := fmt.Sprintf("%s 运行 #%d %s\n触发：%s", p.Name, run.ID, status, run.TriggerBy)
	if err != "" {
		text += "\n错误：" + err
	}
	// 兼容老的 env 渠道
	go notify.SendText(fmt.Sprintf("%s AIOps 流水线 [%s] %s", icon, p.Name, text))
	// 派发到所有启用的 NotifyChannel（钉钉 / 企业微信 / 飞书 / Webhook）
	go notify.Send(db, notify.Message{
		Title: fmt.Sprintf("流水线 [%s] %s", p.Name, status),
		Text:  text,
		Level: level,
	})
}
