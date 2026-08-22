package terminal

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// asciinema v2 格式录像：
//   {"version":2,"width":W,"height":H,...}     头
//   [相对秒, "o", "输出内容"]                    帧
// 存储目录：AIOPS_RECORD_DIR（默认 ./recordings）

type Recorder struct {
	mu   sync.Mutex
	file *os.File
	t0   time.Time
}

func NewRecorder(sessionID uint, kind, target string) (*Recorder, error) {
	dir := os.Getenv("AIOPS_RECORD_DIR")
	if dir == "" {
		dir = "recordings"
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, time.Now().Format("20060102")+"-"+kind+"-"+itoa(uint64(sessionID))+".cast")
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	header, _ := json.Marshal(map[string]any{
		"version": 2, "width": 120, "height": 40, "env": map[string]string{"SHELL": "/bin/sh", "TERM": "xterm-256color"},
	})
	f.Write(header)
	f.Write([]byte("\n"))
	return &Recorder{file: f, t0: time.Now()}, nil
}

// Write 记录一帧输出
func (r *Recorder) Write(p []byte) (int, error) {
	if r == nil || r.file == nil {
		return len(p), nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	frame, _ := json.Marshal([]any{time.Since(r.t0).Seconds(), "o", string(p)})
	r.file.Write(frame)
	r.file.Write([]byte("\n"))
	return len(p), nil
}

func (r *Recorder) Close() {
	if r != nil && r.file != nil {
		r.file.Close()
	}
}

func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

var _ = base64.StdEncoding

func (r *Recorder) Path() string {
	if r == nil || r.file == nil {
		return ""
	}
	return r.file.Name()
}
