package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/skyzhao/aiops/internal/model"
)

// azureProvider: ARM API（服务主体 client credentials 流程）
// Credentials.Extra: tenant_id, client_id, subscription_id；Secret=client_secret
type azureProvider struct{ cred Credentials }

func (p *azureProvider) Name() string { return "azure" }

var azureToken = struct {
	token string
	exp   time.Time
}{}

// armToken 获取（并缓存）ARM access token
func (p *azureProvider) armToken() (string, error) {
	if azureToken.token != "" && time.Now().Before(azureToken.exp) {
		return azureToken.token, nil
	}
	tenant := p.cred.Extra["tenant_id"]
	if tenant == "" || p.cred.AccessKey == "" || p.cred.Secret == "" {
		return "", fmt.Errorf("azure requires tenant_id/client_id(Extra)/secret config")
	}
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {p.cred.AccessKey},
		"client_secret": {p.cred.Secret},
		"resource":      {"https://management.azure.com/"},
	}
	resp, err := http.Post("https://login.microsoftonline.com/"+tenant+"/oauth2/token",
		"application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("azure token %s: %s", resp.Status, truncate(body, 200))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	azureToken = struct {
		token string
		exp   time.Time
	}{out.AccessToken, time.Now().Add(time.Duration(out.ExpiresIn-60) * time.Second)}
	return out.AccessToken, nil
}

func (p *azureProvider) armGet(path string) ([]byte, error) {
	token, err := p.armToken()
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequest("GET", "https://management.azure.com"+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("azure GET %s %s: %s", path, resp.Status, truncate(body, 200))
	}
	return body, nil
}

func (p *azureProvider) sub() string { return p.cred.Extra["subscription_id"] }

func (p *azureProvider) ListServers(ctx context.Context) ([]model.Server, error) {
	body, err := p.armGet(fmt.Sprintf("/subscriptions/%s/providers/Microsoft.Compute/virtualMachines?api-version=2023-03-01&$expand=instanceView", p.sub()))
	if err != nil {
		return nil, err
	}
	var out struct {
		Value []struct {
			Name     string
			Location string
			Properties struct {
				OsProfile struct{ ComputerName, OsType string }
				StorageProfile struct{ ImageReference struct{ Offer, Sku string } }
				VMID string
				NetworkProfile struct {
					NetworkInterfaces []struct {
						ID string `json:"id"`
						Properties struct{ Primary bool }
					}
				}
				InstanceView struct {
					Statuses []struct{ Code string }
				}
			}
			Zones []string
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var servers []model.Server
	for _, vm := range out.Value {
		s := model.Server{
			Provider:   "azure",
			Region:     vm.Location,
			InstanceID: "azure:" + vm.Location + ":" + vm.Properties.VMID,
			Name:       vm.Name,
			OS:         vm.Properties.StorageProfile.ImageReference.Offer + " " + vm.Properties.StorageProfile.ImageReference.Sku,
			Status:     azurePowerState(vm.Properties.InstanceView.Statuses),
		}
		// 主网卡取内网 IP（每个 VM 一次请求，量大会慢，可后续优化为并行）
		for _, nic := range vm.Properties.NetworkProfile.NetworkInterfaces {
			if nicBody, err := p.armGet(nic.ID + "?api-version=2023-04-01"); err == nil {
				var nicOut struct {
					Properties struct {
						IPConfigurations []struct {
							Properties struct {
								PrivateIPAddress string
								PublicIPAddress  struct{ ID string }
							}
						}
					}
				}
				if json.Unmarshal(nicBody, &nicOut) == nil {
					for _, ip := range nicOut.Properties.IPConfigurations {
						if s.PrivateIP == "" {
							s.PrivateIP = ip.Properties.PrivateIPAddress
						}
					}
				}
			}
			break // 只取主网卡
		}
		servers = append(servers, s)
	}
	return servers, nil
}

func (p *azureProvider) ListDBInstances(ctx context.Context) ([]model.DBInstance, error) {
	// PostgreSQL flexible servers
	body, err := p.armGet(fmt.Sprintf("/subscriptions/%s/providers/Microsoft.DBforPostgreSQL/flexibleServers?api-version=2023-03-01-preview", p.sub()))
	if err != nil {
		return nil, err
	}
	var out struct {
		Value []struct {
			Name, Location string
			Properties struct {
				Version string
				State   string
				Network struct{ PublicNetworkAccess string }
			}
			ID string
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var dbs []model.DBInstance
	for _, d := range out.Value {
		dbs = append(dbs, model.DBInstance{
			Provider: "azure", Region: d.Location,
			InstanceID: "azure:" + d.Location + ":" + d.Name,
			Engine: "postgres", Version: d.Properties.Version,
			Status: strings.ToLower(d.Properties.State),
		})
	}
	return dbs, nil
}

func (p *azureProvider) ListClusters(ctx context.Context) ([]model.K8sCluster, error) {
	body, err := p.armGet(fmt.Sprintf("/subscriptions/%s/providers/Microsoft.ContainerService/managedClusters?api-version=2023-02-01", p.sub()))
	if err != nil {
		return nil, err
	}
	var out struct {
		Value []struct {
			Name, Location string
			Properties struct {
				ProvisioningState string
				KubernetesVersion string
				Fqdn              string
			}
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	var clusters []model.K8sCluster
	for _, c := range out.Value {
		rec := model.K8sCluster{
			Provider: "azure", Name: c.Name, Region: c.Location,
			Version: c.Properties.KubernetesVersion,
			Status:  strings.ToLower(c.Properties.ProvisioningState),
			APIServer: "https://" + c.Properties.Fqdn,
		}
		// 拉取用户 kubeconfig
		kc, err := p.armListKubeconfig(c.Name)
		if err == nil && kc != "" {
			rec.Kubeconfig = kc
		}
		clusters = append(clusters, rec)
	}
	return clusters, nil
}

// armListKubeconfig POST listClusterUserCredentials，取 base64 kubeconfig
func (p *azureProvider) armListKubeconfig(cluster string) (string, error) {
	token, err := p.armToken()
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("/subscriptions/%s/providers/Microsoft.ContainerService/managedClusters/%s/listClusterUserCredentials?api-version=2023-02-01",
		p.sub(), cluster)
	req, _ := http.NewRequest("POST", "https://management.azure.com"+path, bytes.NewReader(nil))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("azure kubeconfig %s", resp.Status)
	}
	var out struct {
		Kubeconfigs []struct {
			Name  string
			Value string `json:"value"` // base64
		}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	for _, k := range out.Kubeconfigs {
		if k.Name == "clusterUser" || len(out.Kubeconfigs) == 1 {
			return decodeBase64(k.Value)
		}
	}
	return "", nil
}

// azurePowerState 从 instanceView statuses 提取电源状态
func azurePowerState(statuses []struct{ Code string }) string {
	for _, s := range statuses {
		// 形如 PowerState/running、PowerState/deallocated
		if strings.HasPrefix(s.Code, "PowerState/") {
			return strings.TrimPrefix(s.Code, "PowerState/")
		}
	}
	return "unknown"
}
