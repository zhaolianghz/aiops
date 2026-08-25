package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
)

// ChatMessage 简化结构（与 model.ChatMessage 同名但用于 LLM 调用）
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// LLMResult 同步调用结果
type LLMResult struct {
	Content string
	Tokens  int
	Model   string
}

// StreamHandler 流式回调：chunk -> err
type StreamHandler func(chunk string) error

// Chat 统一入口：根据 provider 类型分发
func Chat(ctx context.Context, p *model.AIProvider, messages []ChatMessage) (*LLMResult, error) {
	key, _ := cryptox.Decrypt(p.APIKey)
	switch p.Type {
	case "openai", "deepseek", "qwen", "ollama", "custom":
		return chatOpenAI(ctx, p, key, messages, nil)
	case "anthropic":
		return chatAnthropic(ctx, p, key, messages)
	default:
		return nil, fmt.Errorf("unsupported provider type: %s", p.Type)
	}
}

// Stream 流式调用
func Stream(ctx context.Context, p *model.AIProvider, messages []ChatMessage, handler StreamHandler) (*LLMResult, error) {
	key, _ := cryptox.Decrypt(p.APIKey)
	switch p.Type {
	case "openai", "deepseek", "qwen", "ollama", "custom":
		return chatOpenAI(ctx, p, key, messages, handler)
	case "anthropic":
		return chatAnthropicStream(ctx, p, key, messages, handler)
	default:
		return nil, fmt.Errorf("unsupported provider type: %s", p.Type)
	}
}

// ---------- OpenAI 兼容（也覆盖 DeepSeek / 通义 / Ollama） ----------

type oaiReq struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type oaiResp struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
		Delta   struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
	Usage struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
	Model string `json:"model"`
}

func chatOpenAI(ctx context.Context, p *model.AIProvider, key string, messages []ChatMessage, stream StreamHandler) (*LLMResult, error) {
	endpoint := strings.TrimRight(p.Endpoint, "/")
	url := endpoint + "/chat/completions"
	body, _ := json.Marshal(oaiReq{
		Model: p.Model, Messages: messages, Stream: stream != nil,
	})
	httpReq, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	if key != "" && p.Type != "ollama" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}

	if stream != nil {
		return streamOpenAI(httpReq, p, stream)
	}
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var r oaiResp
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	if len(r.Choices) == 0 {
		return nil, errors.New("empty response")
	}
	return &LLMResult{
		Content: r.Choices[0].Message.Content,
		Tokens:  r.Usage.TotalTokens,
		Model:   r.Model,
	}, nil
}

func streamOpenAI(req *http.Request, p *model.AIProvider, handler StreamHandler) (*LLMResult, error) {
	cli := &http.Client{Timeout: 120 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var full string
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimPrefix(line, "data:")
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			break
		}
		var r oaiResp
		if err := json.Unmarshal([]byte(payload), &r); err != nil {
			continue
		}
		if len(r.Choices) > 0 {
			chunk := r.Choices[0].Delta.Content
			if chunk != "" {
				full += chunk
				if err := handler(chunk); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return &LLMResult{Content: full, Model: p.Model}, nil
}

// ---------- Anthropic ----------

type antReq struct {
	Model     string        `json:"model"`
	Messages    []antMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens"`
	Stream    bool          `json:"stream"`
}

type antMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type antResp struct {
	Content []struct {
		Text string `json:"text"`
		Type string `json:"type"`
	} `json:"content"`
	Model string `json:"model"`
}

func chatAnthropic(ctx context.Context, p *model.AIProvider, key string, messages []ChatMessage) (*LLMResult, error) {
	endpoint := strings.TrimRight(p.Endpoint, "/")
	if endpoint == "" {
		endpoint = "https://api.anthropic.com/v1"
	}
	// 分离 system
	var system string
	var mlist []antMessage
	for _, m := range messages {
		if m.Role == "system" {
			system += m.Content + "\n"
		} else {
			mlist = append(mlist, antMessage{Role: m.Role, Content: m.Content})
		}
	}
	body := antReq{Model: p.Model, Messages: mlist, MaxTokens: 4096}
	buf, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", endpoint+"/messages", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	if system != "" {
		req.Header.Set("X-System", system)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var r antResp
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	var content string
	for _, c := range r.Content {
		if c.Text != "" {
			content += c.Text
		}
	}
	return &LLMResult{Content: content, Model: r.Model}, nil
}

func chatAnthropicStream(ctx context.Context, p *model.AIProvider, key string, messages []ChatMessage, handler StreamHandler) (*LLMResult, error) {
	endpoint := strings.TrimRight(p.Endpoint, "/")
	if endpoint == "" {
		endpoint = "https://api.anthropic.com/v1"
	}
	var system string
	var mlist []antMessage
	for _, m := range messages {
		if m.Role == "system" {
			system += m.Content + "\n"
		} else {
			mlist = append(mlist, antMessage{Role: m.Role, Content: m.Content})
		}
	}
	body := antReq{Model: p.Model, Messages: mlist, MaxTokens: 4096, Stream: true}
	buf, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", endpoint+"/messages", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	if system != "" {
		req.Header.Set("X-System", system)
	}
	cli := &http.Client{Timeout: 120 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var full string
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimPrefix(line, "data:")
		payload = strings.TrimSpace(payload)
		var ev struct {
			Type string `json:"type"`
			Delta struct {
				Text string `json:"text"`
			} `json:"delta"`
		}
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			continue
		}
		if ev.Type == "content_block_delta" && ev.Delta.Text != "" {
			full += ev.Delta.Text
			if err := handler(ev.Delta.Text); err != nil {
				return nil, err
			}
		}
	}
	return &LLMResult{Content: full, Model: p.Model}, nil
}

// DefaultSystem 智能体系统提示（运维场景）
const DefaultSystem = `你是 AIOps 平台的智能运维助手，能协助排查服务器 / K8s / 数据库 / 监控告警 / 日志 / 流水线相关问题。回答要简洁、用中文，必要时给出可执行的命令或排查步骤。`