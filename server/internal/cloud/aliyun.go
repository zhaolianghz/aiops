package cloud

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/skyzhao/aiops/internal/model"
)

// aliyunProvider: ECS DescribeInstances / RDS DescribeDBInstances / ACK ListClusters
// ECS/RDS 使用 RPC API 签名(HMAC-SHA1)，ACK 使用 ROA(Bearer 暂不支持，仅记录)。
type aliyunProvider struct{ cred Credentials }

func (p *aliyunProvider) Name() string { return "aliyun" }

func percentEncode(s string) string {
	s = url.QueryEscape(s)
	s = strings.ReplaceAll(s, "+", "%20")
	s = strings.ReplaceAll(s, "*", "%2A")
	s = strings.ReplaceAll(s, "%7E", "~")
	return s
}

// rpcCall 发起带签名的 RPC API GET 请求，返回响应体。
func (p *aliyunProvider) rpcCall(host, action, version string, biz map[string]string) ([]byte, error) {
	params := map[string]string{
		"Action":           action,
		"Format":           "JSON",
		"Version":          version,
		"AccessKeyId":      p.cred.AccessKey,
		"SignatureMethod":  "HMAC-SHA1",
		"SignatureVersion": "1.0",
		"SignatureNonce":   fmt.Sprintf("%d", time.Now().UnixNano()),
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"RegionId":         p.cred.Region,
	}
	for k, v := range biz {
		params[k] = v
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, percentEncode(k)+"="+percentEncode(params[k]))
	}
	canonical := strings.Join(pairs, "&")
	stringToSign := "GET&%2F&" + percentEncode(canonical)

	mac := hmac.New(sha1.New, []byte(p.cred.Secret+"&"))
	mac.Write([]byte(stringToSign))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	reqURL := fmt.Sprintf("https://%s/?%s&Signature=%s", host, canonical, percentEncode(sig))
	resp, err := http.Get(reqURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aliyun %s %s: %s", action, resp.Status, truncate(body, 200))
	}
	return body, nil
}

func truncate(b []byte, n int) string {
	if len(b) > n {
		return string(b[:n])
	}
	return string(b)
}

func (p *aliyunProvider) ListServers(ctx context.Context) ([]model.Server, error) {
	host := fmt.Sprintf("ecs.%s.aliyuncs.com", p.cred.Region)
	body, err := p.rpcCall(host, "DescribeInstances", "2014-05-26", map[string]string{"PageSize": "100"})
	if err != nil {
		return nil, err
	}
	var out struct {
		Instances struct {
			Instance []struct {
				InstanceId   string
				InstanceName string
				InstanceType string
				Status       string
				OSName       string
				Cpu          int
				Memory       int
				VpcAttributes struct {
					PrivateIpAddress struct {
						IpAddress []string
					}
				}
				PublicIpAddress struct {
					IpAddress []string
				}
				EipAddress struct {
					IpAddress string
				}
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var servers []model.Server
	for _, i := range out.Instances.Instance {
		s := model.Server{
			Provider:     "aliyun",
			Region:       p.cred.Region,
			InstanceID:   "aliyun:" + p.cred.Region + ":" + i.InstanceId,
			Name:         i.InstanceName,
			InstanceType: i.InstanceType,
			Status:       i.Status,
			OS:           i.OSName,
			CPU:          i.Cpu,
			MemoryMB:     i.Memory * 1024,
		}
		if n := len(i.VpcAttributes.PrivateIpAddress.IpAddress); n > 0 {
			s.PrivateIP = i.VpcAttributes.PrivateIpAddress.IpAddress[n-1]
		}
		if i.EipAddress.IpAddress != "" {
			s.PublicIP = i.EipAddress.IpAddress
		} else if n := len(i.PublicIpAddress.IpAddress); n > 0 {
			s.PublicIP = i.PublicIpAddress.IpAddress[n-1]
		}
		servers = append(servers, s)
	}
	return servers, nil
}

func (p *aliyunProvider) ListDBInstances(ctx context.Context) ([]model.DBInstance, error) {
	host := fmt.Sprintf("rds.%s.aliyuncs.com", p.cred.Region)
	body, err := p.rpcCall(host, "DescribeDBInstances", "2014-08-15", map[string]string{"PageSize": "100"})
	if err != nil {
		return nil, err
	}
	var out struct {
		Items struct {
			DBInstance []struct {
				DBInstanceId             string
				Engine                   string
				EngineVersion            string
				DBInstanceStatus         string
				ConnectionConnectionString string
				Port                     string
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var dbs []model.DBInstance
	for _, i := range out.Items.DBInstance {
		port := 0
		fmt.Sscanf(i.Port, "%d", &port)
		dbs = append(dbs, model.DBInstance{
			Provider: "aliyun", Region: p.cred.Region,
			InstanceID: "aliyun:" + p.cred.Region + ":" + i.DBInstanceId,
			Engine:     i.Engine, Version: i.EngineVersion, Status: i.DBInstanceStatus,
			Endpoint: i.ConnectionConnectionString, Port: port,
		})
	}
	return dbs, nil
}


// ---------- ACK 集群自动发现（ROA 风格 API，ACS HMAC-SHA1 签名） ----------

func (p *aliyunProvider) roaCall(path string) ([]byte, error) {
	host := fmt.Sprintf("cs.%s.aliyuncs.com", p.cred.Region)
	date := time.Now().UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT")
	nonce := fmt.Sprintf("%d", time.Now().UnixNano())

	headers := map[string]string{
		"date":                     date,
		"x-acs-signature-method":   "HMAC-SHA1",
		"x-acs-signature-nonce":    nonce,
		"x-acs-version":            "2015-12-15",
		"accept":                   "application/json",
	}
	// canonicalized headers（x-acs- 前缀，按 key 排序）
	keys := make([]string, 0, len(headers))
	for k := range headers {
		if strings.HasPrefix(k, "x-acs-") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var canon strings.Builder
	for _, k := range keys {
		canon.WriteString(k + ":" + headers[k] + "\n")
	}
	stringToSign := "GET\n\n\n" + date + "\n" + canon.String() + path

	mac := hmac.New(sha1.New, []byte(p.cred.Secret+"&"))
	mac.Write([]byte(stringToSign))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	req, _ := http.NewRequest("GET", "https://"+host+path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", "acs "+p.cred.AccessKey+":"+sig)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("aliyun ROA %s %s: %s", path, resp.Status, truncate(body, 200))
	}
	return body, nil
}

func (p *aliyunProvider) ListClusters(ctx context.Context) ([]model.K8sCluster, error) {
	body, err := p.roaCall("/clusters")
	if err != nil {
		return nil, err
	}
	var clusters []struct {
		ClusterID    string `json:"cluster_id"`
		Name         string `json:"name"`
		RegionID     string `json:"region_id"`
		State        string `json:"state"`
		Version      string `json:"current_version"`
		APIServerSLB string `json:"api_server_slb"`
	}
	if err := json.Unmarshal(body, &clusters); err != nil {
		return nil, err
	}
	var out []model.K8sCluster
	for _, c := range clusters {
		cl := model.K8sCluster{
			Provider: "aliyun", Name: c.Name, Region: c.RegionID,
			Version: c.Version, Status: c.State, APIServer: c.APIServerSLB,
		}
		// 自动拉取 kubeconfig（失败不阻塞集群发现）
		if kc, err := p.roaCall("/clusters/" + c.ClusterID + "/kubeconfig"); err == nil {
			cl.Kubeconfig = string(kc)
		}
		out = append(out, cl)
	}
	return out, nil
}
