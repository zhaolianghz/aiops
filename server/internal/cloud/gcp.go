package cloud

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/skyzhao/aiops/internal/model"
	"github.com/golang-jwt/jwt/v5"
)

// gcpProvider: 服务账号 JSON（Secret 存完整 JSON）→ OAuth2 token → REST API
// Extra: 无必填（project 从服务账号 JSON 读取）
type gcpProvider struct{ cred Credentials }

func (p *gcpProvider) Name() string { return "gcp" }

var gcpToken = struct {
	token string
	exp   time.Time
}{}

func (p *gcpProvider) sa() (email, project, privateKeyPEM string, err error) {
	var sa struct {
		ClientEmail string `json:"client_email"`
		ProjectID   string `json:"project_id"`
		PrivateKey  string `json:"private_key"`
	}
	if err := json.Unmarshal([]byte(p.cred.Secret), &sa); err != nil {
		return "", "", "", fmt.Errorf("gcp secret must be service account JSON")
	}
	if sa.ClientEmail == "" || sa.PrivateKey == "" {
		return "", "", "", fmt.Errorf("invalid service account JSON")
	}
	return sa.ClientEmail, sa.ProjectID, sa.PrivateKey, nil
}

// GCPTokenFromSA 用服务账号 JSON 铸造 access token（供 kube 包连接 GKE 时刷新）
func GCPTokenFromSA(saJSON string) (string, error) {
	p := &gcpProvider{cred: Credentials{Secret: saJSON}}
	return p.token()
}

// gcpToken 获取（并缓存）OAuth2 access token
func (p *gcpProvider) token() (string, error) {
	if gcpToken.token != "" && time.Now().Before(gcpToken.exp) {
		return gcpToken.token, nil
	}
	email, _, pem, err := p.sa()
	if err != nil {
		return "", err
	}
	key := jwt.ParseRSAPrivateKeyFromPEM
	pk, err := key([]byte(pem))
	if err != nil {
		return "", err
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":   email,
		"scope": "https://www.googleapis.com/auth/cloud-platform",
		"aud":   "https://oauth2.googleapis.com/token",
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(pk)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {signed},
	}
	resp, err := http.Post("https://oauth2.googleapis.com/token",
		"application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("gcp token %s: %s", resp.Status, truncate(body, 200))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	gcpToken = struct {
		token string
		exp   time.Time
	}{out.AccessToken, time.Now().Add(time.Duration(out.ExpiresIn-60) * time.Second)}
	return out.AccessToken, nil
}

func (p *gcpProvider) apiGet(u string) ([]byte, error) {
	token, err := p.token()
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("gcp GET %s %s: %s", u, resp.Status, truncate(body, 200))
	}
	return body, nil
}

func (p *gcpProvider) ListServers(ctx context.Context) ([]model.Server, error) {
	_, project, _, err := p.sa()
	if err != nil {
		return nil, err
	}
	// aggregated 一次拉全部 zone 的实例
	body, err := p.apiGet(fmt.Sprintf("https://compute.googleapis.com/compute/v1/projects/%s/aggregated/instances", project))
	if err != nil {
		return nil, err
	}
	var out struct {
		Items map[string]struct {
			Instances []struct {
				Name       string
				Zone       string // 完整 URL
				MachineType string
				Status     string // RUNNING / TERMINATED
				NetworkInterfaces []struct {
					NetworkIP   string
					AccessConfigs []struct{ NatIP string }
				}
				Labels map[string]string
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var servers []model.Server
	for zone, agg := range out.Items {
		region := strings.TrimPrefix(zone, "zones/")
		for _, i := range agg.Instances {
			s := model.Server{
				Provider:     "gcp",
				Region:       region,
				InstanceID:   "gcp:" + region + ":" + i.Name,
				Name:         i.Name,
				Status:       strings.ToLower(i.Status),
				InstanceType: lastSegment(i.MachineType),
			}
			for _, ni := range i.NetworkInterfaces {
				if s.PrivateIP == "" {
					s.PrivateIP = ni.NetworkIP
				}
				for _, ac := range ni.AccessConfigs {
					if ac.NatIP != "" {
						s.PublicIP = ac.NatIP
					}
				}
			}
			if labels, err := json.Marshal(i.Labels); err == nil {
				s.Tags = string(labels)
			}
			servers = append(servers, s)
		}
	}
	return servers, nil
}

func (p *gcpProvider) ListDBInstances(ctx context.Context) ([]model.DBInstance, error) {
	_, project, _, err := p.sa()
	if err != nil {
		return nil, err
	}
	body, err := p.apiGet(fmt.Sprintf("https://sqladmin.googleapis.com/sql/v1beta4/projects/%s/instances", project))
	if err != nil {
		return nil, err
	}
	var out struct {
		Items []struct {
			Name, DatabaseVersion, State, Region string
			IPAddresses []struct{ IPAddress, Type string }
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var dbs []model.DBInstance
	for _, d := range out.Items {
		dbi := model.DBInstance{
			Provider: "gcp", Region: d.Region,
			InstanceID: "gcp:" + d.Region + ":" + d.Name,
			Engine: strings.SplitN(d.DatabaseVersion, "_", 2)[0],
			Version: strings.SplitN(d.DatabaseVersion, "_", 2)[0] + "/" + strings.Join(strings.SplitN(d.DatabaseVersion, "_", 2)[1:], "_"),
			Status:  strings.ToLower(strings.TrimSuffix(d.State, "_STATE")),
		}
		for _, ip := range d.IPAddresses {
			if ip.Type == "PRIMARY" {
				dbi.Endpoint = ip.IPAddress
			}
		}
		dbs = append(dbs, dbi)
	}
	return dbs, nil
}

func (p *gcpProvider) ListClusters(ctx context.Context) ([]model.K8sCluster, error) {
	_, project, _, err := p.sa()
	if err != nil {
		return nil, err
	}
	body, err := p.apiGet(fmt.Sprintf("https://container.googleapis.com/v1/projects/%s/locations/-/clusters", project))
	if err != nil {
		return nil, err
	}
	var out struct {
		Clusters []struct {
			Name, Zone, Status, CurrentMasterVersion string
			Endpoint string
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var clusters []model.K8sCluster
	for _, c := range out.Clusters {
		rec := model.K8sCluster{
			Provider: "gcp", Name: c.Name, Region: c.Zone,
			Version: c.CurrentMasterVersion, Status: strings.ToLower(c.Status),
			APIServer: "https://" + c.Endpoint,
		}
		// 生成静态 token 版 kubeconfig（1 小时有效；kube.Client 连接时会用新 token 替换刷新）
		if tok, err := p.token(); err == nil {
			rec.Kubeconfig = fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://%s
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
`, c.Endpoint, c.Name, c.Name, c.Name, c.Name, c.Name, c.Name, tok)
		}
		clusters = append(clusters, rec)
	}
	return clusters, nil
}

func lastSegment(s string) string {
	parts := strings.Split(s, "/")
	return parts[len(parts)-1]
}

func decodeBase64(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
