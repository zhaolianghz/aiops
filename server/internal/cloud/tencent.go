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
	"strings"
	"time"

	"github.com/skyzhao/aiops/internal/model"
)

// tencentProvider: CVM DescribeInstances / TDSQL，TC3-HMAC-SHA256 签名。
type tencentProvider struct{ cred Credentials }

func (p *tencentProvider) Name() string { return "tencent" }

func sha256hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func hmachex(key, s string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(s))
	return string(mac.Sum(nil))
}

// tc3Call 发起 TC3 签名 POST 请求。
func (p *tencentProvider) tc3Call(service, action, version, payload string) ([]byte, error) {
	host := fmt.Sprintf("%s.tencentcloudapi.com", service)
	endpoint := "https://" + host
	t := time.Now().UTC()
	date := t.Format("2006-01-02")
	timestamp := fmt.Sprintf("%d", t.Unix())

	// 1. canonical request
	hashedPayload := sha256hex(payload)
	canonicalHeaders := "content-type:application/json; charset=utf-8\nhost:" + host + "\nx-tc-action:" + strings.ToLower(action) + "\n"
	signedHeaders := "content-type;host;x-tc-action"
	canonicalReq := "POST\n/\n\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + hashedPayload

	// 2. string to sign
	sts := "TC3-HMAC-SHA256\n" + timestamp + "\n" + date + "/" + service + "/tc3_request\n" + sha256hex(canonicalReq)

	// 3. signature
	secretDate := hmachex("TC3"+p.cred.Secret, date)
	secretService := hmachex(secretDate, service)
	secretSigning := hmachex(secretService, "tc3_request")
	mac := hmac.New(sha256.New, []byte(secretSigning))
	mac.Write([]byte(sts))
	sig := hex.EncodeToString(mac.Sum(nil))
	authorization := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s/%s/tc3_request, SignedHeaders=%s, Signature=%s",
		p.cred.AccessKey, date, service, signedHeaders, sig)

	req, _ := http.NewRequest("POST", endpoint, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", version)
	req.Header.Set("X-TC-Timestamp", timestamp)
	req.Header.Set("X-TC-Region", p.cred.Region)
	req.Header.Set("Authorization", authorization)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tencent %s %s: %s", action, resp.Status, truncate(body, 200))
	}
	return body, nil
}

func (p *tencentProvider) ListServers(ctx context.Context) ([]model.Server, error) {
	body, err := p.tc3Call("cvm", "DescribeInstances", "2017-03-12",
		`{"Limit":100}`)
	if err != nil {
		return nil, err
	}
	var out struct {
		Response struct {
			InstanceSet []struct {
				InstanceId   string
				InstanceName string
				InstanceType string
				InstanceState string
				OsName       string
				CPU          int
				Memory       int // MB
				PrivateIpAddresses  []string
				PublicIpAddresses  []string
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var servers []model.Server
	for _, i := range out.Response.InstanceSet {
		s := model.Server{
			Provider:     "tencent",
			Region:       p.cred.Region,
			InstanceID:   "tencent:" + p.cred.Region + ":" + i.InstanceId,
			Name:         i.InstanceName,
			InstanceType: i.InstanceType,
			Status:       strings.ToLower(i.InstanceState),
			OS:           i.OsName,
			CPU:          i.CPU,
			MemoryMB:     i.Memory,
		}
		if n := len(i.PrivateIpAddresses); n > 0 {
			s.PrivateIP = i.PrivateIpAddresses[n-1]
		}
		if n := len(i.PublicIpAddresses); n > 0 {
			s.PublicIP = i.PublicIpAddresses[n-1]
		}
		servers = append(servers, s)
	}
	return servers, nil
}

func (p *tencentProvider) ListDBInstances(ctx context.Context) ([]model.DBInstance, error) {
	body, err := p.tc3Call("cdb", "DescribeDBInstances", "2017-03-20",
		`{"Limit":100}`)
	if err != nil {
		return nil, err
	}
	var out struct {
		Response struct {
			Items []struct {
				InstanceId string
				EngineVersion string
				Status     int
				Vip        string
				Vport      int
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var dbs []model.DBInstance
	status := map[int]string{0: "running", 1: "isolated"}
	for _, i := range out.Response.Items {
		dbs = append(dbs, model.DBInstance{
			Provider: "tencent", Region: p.cred.Region,
			InstanceID: "tencent:" + p.cred.Region + ":" + i.InstanceId,
			Engine: "mysql", Version: i.EngineVersion,
			Status: status[i.Status], Endpoint: i.Vip, Port: i.Vport,
		})
	}
	return dbs, nil
}



// ---------- TKE 集群自动发现 ----------

func (p *tencentProvider) ListClusters(ctx context.Context) ([]model.K8sCluster, error) {
	body, err := p.tc3Call("tke", "DescribeClusters", "2018-05-25", `{"Limit":100}`)
	if err != nil {
		return nil, err
	}
	var out struct {
		Response struct {
			Clusters []struct {
				ClusterId string `json:"ClusterId"`
				ClusterName string `json:"ClusterName"`
				ClusterStatus string `json:"ClusterStatus"`
				ClusterVersion string `json:"ClusterVersion"`
				ClusterOs string `json:"ClusterOs"`
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var clusters []model.K8sCluster
	for _, c := range out.Response.Clusters {
		cl := model.K8sCluster{
			Provider: "tencent", Region: p.cred.Region,
			Name: c.ClusterName, Version: c.ClusterVersion,
			Status: strings.ToLower(c.ClusterStatus),
		}
		if kc, err := p.fetchTKEKubeconfig(c.ClusterId); err == nil {
			cl.Kubeconfig = kc
		}
		clusters = append(clusters, cl)
	}
	return clusters, nil
}

func (p *tencentProvider) fetchTKEKubeconfig(clusterID string) (string, error) {
	payload := fmt.Sprintf(`{"ClusterId":"%s"}`, clusterID)
	body, err := p.tc3Call("tke", "DescribeClusterKubeconfig", "2018-05-25", payload)
	if err != nil {
		return "", err
	}
	var out struct {
		Response struct {
			Kubeconfig string `json:"Kubeconfig"`
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	return out.Response.Kubeconfig, nil
}
