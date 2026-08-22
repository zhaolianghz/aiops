package cloud

import (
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
		Clusters []struct {
			Name    string `json:"name"`
			Status  string `json:"status"`
			Version string `json:"version"`
			Endpoint string `json:"endpoint"`
			Arn     string `json:"arn"`
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var clusters []model.K8sCluster
	for _, c := range out.Clusters {
		// kubeconfig 需 STS presigned token，暂不自动拉取，可手动导入或后续实现
		clusters = append(clusters, model.K8sCluster{
			Provider: "aws", Region: p.cred.Region, Name: c.Name,
			Version: c.Version, Status: c.Status, APIServer: c.Endpoint,
		})
	}
	return clusters, nil
}
