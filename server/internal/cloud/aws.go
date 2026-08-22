package cloud

import (
	"encoding/base64"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/skyzhao/aiops/internal/model"
)

// awsProvider: EC2 DescribeInstances，AWS Signature V4。
type awsProvider struct{ cred Credentials }

func (p *awsProvider) Name() string { return "aws" }

func hmacSHA256(key, s string) []byte {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(s))
	return mac.Sum(nil)
}

func sigv4Sign(method, service, host, canonicalURI, query string, payload []byte, amzdate, datestamp string, cred Credentials) string {
	payloadHash := sha256hex(string(payload))
	canonicalHeaders := "host:" + host + "\nx-amz-date:" + amzdate + "\n"
	signedHeaders := "host;x-amz-date"
	canonicalReq := strings.Join([]string{method, canonicalURI, query, canonicalHeaders, signedHeaders, payloadHash}, "\n")

	scope := datestamp + "/" + cred.Region + "/" + service + "/aws4_request"
	sts := "AWS4-HMAC-SHA256\n" + amzdate + "\n" + scope + "\n" + sha256hex(canonicalReq)

	kDate := hmacSHA256("AWS4"+cred.Secret, datestamp)
	kRegion := hmacSHA256(string(kDate), cred.Region)
	kService := hmacSHA256(string(kRegion), service)
	kSigning := hmacSHA256(string(kService), "aws4_request")
	mac := hmac.New(sha256.New, kSigning)
	mac.Write([]byte(sts))
	return hex.EncodeToString(mac.Sum(nil))
}

func (p *awsProvider) signedGet(service, host, path, query string) ([]byte, error) {
	// canonical query 排序
	params := map[string]string{}
	for _, kv := range strings.Split(query, "&") {
		if kv == "" {
			continue
		}
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) == 2 {
			params[parts[0]] = parts[1]
		}
	}
	keys := make([]string, 0, len(params))
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, percentEncode(k)+"="+percentEncode(params[k]))
	}
	qs := strings.Join(pairs, "&")

	now := time.Now().UTC()
	amzdate := now.Format("20060102T150405Z")
	datestamp := now.Format("20060102")
	payload := ""
	sig := sigv4Sign("GET", service, host, path, qs, []byte(payload), amzdate, datestamp, p.cred)
	authorization := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s/%s/%s/aws4_request, SignedHeaders=host;x-amz-date, Signature=%s",
		p.cred.AccessKey, datestamp, p.cred.Region, service, sig)

	req, _ := http.NewRequest("GET", "https://"+host+path+"?"+qs, nil)
	req.Header.Set("X-Amz-Date", amzdate)
	req.Header.Set("Authorization", authorization)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aws %s %s: %s", path, resp.Status, truncate(body, 200))
	}
	return body, nil
}

func (p *awsProvider) ec2Describe(action string, params map[string]string) ([]byte, error) {
	host := fmt.Sprintf("ec2.%s.amazonaws.com", p.cred.Region)
	q := make([]string, 0, len(params))
	for k, v := range params {
		q = append(q, percentEncode(k)+"="+percentEncode(v))
	}
	return p.signedGet("ec2", host, "/", strings.Join(q, "&"))
}

func (p *awsProvider) ListServers(ctx context.Context) ([]model.Server, error) {
	body, err := p.ec2Describe("DescribeInstances", map[string]string{
		"Action": "DescribeInstances", "Version": "2016-11-15", "MaxResults": "1000",
	})
	if err != nil {
		return nil, err
	}
	var out struct {
		Reservations []struct {
			Instances []struct {
				InstanceId   string
				InstanceType string
				State        struct{ Name string }
				PrivateIpAddress string
				PublicIpAddress  string
				Tags          []struct{ Key, Value string }
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var servers []model.Server
	for _, r := range out.Reservations {
		for _, i := range r.Instances {
			var name, os string
			for _, t := range i.Tags {
				switch t.Key {
				case "Name":
					name = t.Value
				}
			}
			servers = append(servers, model.Server{
				Provider:     "aws",
				Region:       p.cred.Region,
				InstanceID:   "aws:" + p.cred.Region + ":" + i.InstanceId,
				Name:         name,
				InstanceType: i.InstanceType,
				Status:       i.State.Name,
				OS:           os,
				PrivateIP:    i.PrivateIpAddress,
				PublicIP:     i.PublicIpAddress,
			})
		}
	}
	return servers, nil
}

func (p *awsProvider) ListDBInstances(ctx context.Context) ([]model.DBInstance, error) {
	return nil, ErrNotSupported // RDS 需独立签名调用，后续实现
}

func (p *awsProvider) ListClusters(ctx context.Context) ([]model.K8sCluster, error) {
	host := fmt.Sprintf("eks.%s.amazonaws.com", p.cred.Region)
	body, err := p.signedGet("eks", host, "/clusters", "")
	if err != nil {
		return nil, err
	}
	var out struct {
		Clusters []string `json:"clusters"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	ekshost := fmt.Sprintf("eks.%s.amazonaws.com", p.cred.Region)
	var clusters []model.K8sCluster
	for _, name := range out.Clusters {
		detail, derr := p.signedGet("eks", ekshost, "/clusters/"+name, "")
		if derr != nil {
			continue
		}
		var cl struct {
			Cluster struct {
				Name    string `json:"name"`
				Status  string `json:"status"`
				Version string `json:"version"`
				Endpoint string `json:"endpoint"`
				Certificate struct {
					Data string `json:"data"`
				} `json:"certificateAuthority"`
			} `json:"cluster"`
		}
		if uerr := json.Unmarshal(detail, &cl); uerr != nil {
			continue
		}
		rec := model.K8sCluster{
			Provider: "aws", Region: p.cred.Region, Name: name,
			Version: cl.Cluster.Version, Status: cl.Cluster.Status,
			APIServer: cl.Cluster.Endpoint,
		}
		if kc, err := p.eksKubeconfig(name, cl.Cluster.Endpoint, cl.Cluster.Certificate.Data); err == nil {
			rec.Kubeconfig = kc
		}
		clusters = append(clusters, rec)
	}
	return clusters, nil
}

// ---------- EKS kubeconfig 生成（STS presigned token，官方 k8s-aws-v1 格式） ----------

// presignSTS 生成 GetCallerIdentity 的 SigV4 预签名 URL（15 分钟有效）。
func (p *awsProvider) presignSTS(sessionName string) (string, error) {
	host := "sts.amazonaws.com"
	now := time.Now().UTC()
	amzdate := now.Format("20060102T150405Z")
	datestamp := now.Format("20060102")

	params := map[string]string{
		"Action":          "GetCallerIdentity",
		"Version":         "2011-06-15",
		"X-Amz-Algorithm": "AWS4-HMAC-SHA256",
		"X-Amz-Credential": p.cred.AccessKey + "/" + datestamp + "/us-east-1/sts/aws4_request",
		"X-Amz-Date":     amzdate,
		"X-Amz-Expires":  "900",
		"X-Amz-SignedHeaders": "host",
		"x-amz-security-token": p.cred.Extra["session_token"],
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		if params[k] != "" || k == "x-amz-security-token" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, percentEncode(k)+"="+percentEncode(params[k]))
	}
	query := strings.Join(pairs, "&")

	// 预签名：payload hash 为 UNSIGNED-PAYLOAD
	canonicalReq := strings.Join([]string{"GET", "/", query, "host:" + host + "\n", "host", "UNSIGNED-PAYLOAD"}, "\n")
	scope := datestamp + "/us-east-1/sts/aws4_request"
	sts := "AWS4-HMAC-SHA256\n" + amzdate + "\n" + scope + "\n" + sha256hex(canonicalReq)

	kDate := hmacSHA256("AWS4"+p.cred.Secret, datestamp)
	kRegion := hmacSHA256(string(kDate), "us-east-1")
	kService := hmacSHA256(string(kRegion), "sts")
	kSigning := hmacSHA256(string(kService), "aws4_request")
	mac := hmac.New(sha256.New, kSigning)
	mac.Write([]byte(sts))
	sig := hex.EncodeToString(mac.Sum(nil))

	// 重新拼 query 带签名（保持排序）
	filtered := map[string]string{}
	for k, v := range params {
		filtered[k] = v
	}
	filtered["X-Amz-Signature"] = sig
	keys = keys[:0]
	for k := range filtered {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs = pairs[:0]
	for _, k := range keys {
		pairs = append(pairs, percentEncode(k)+"="+percentEncode(filtered[k]))
	}
	return "https://" + host + "/?" + strings.Join(pairs, "&"), nil
}

// eksKubeconfig 生成使用 presigned token 的 kubeconfig YAML。
func (p *awsProvider) eksKubeconfig(clusterName, endpoint, caData string) (string, error) {
	url, err := p.presignSTS("aiops-" + clusterName)
	if err != nil {
		return "", err
	}
	token := "k8s-aws-v1." + base64.StdEncoding.EncodeToString([]byte(url))
	return fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- cluster:
    server: %s
    certificate-authority-data: %s
  name: %s
contexts:
- context:
    cluster: %s
    user: %s
  name: %s
current-context: %s
users:
- name: %s
  user:
    token: %s
`, endpoint, caData, clusterName, clusterName, clusterName, clusterName, clusterName, clusterName, token), nil
}
