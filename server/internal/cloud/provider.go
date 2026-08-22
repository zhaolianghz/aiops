package cloud

import (
	"context"

	"github.com/skyzhao/aiops/internal/model"
)

// Provider 抽象各云厂商 API。凭据签名在各自实现内完成（纯 HTTP，无重型 SDK）。
type Provider interface {
	Name() string
	ListServers(ctx context.Context) ([]model.Server, error)
	ListDBInstances(ctx context.Context) ([]model.DBInstance, error) // 可返回 nil, ErrNotSupported
	ListClusters(ctx context.Context) ([]model.K8sCluster, error)   // 可返回 nil, ErrNotSupported
}

var ErrNotSupported = errNotSupported{}

type errNotSupported struct{}

func (errNotSupported) Error() string { return "not supported yet" }

type Credentials struct {
	AccessKey string
	Secret    string
	Region    string
	Extra     map[string]string
}

func New(provider string, cred Credentials) Provider {
	switch provider {
	case "aliyun":
		return &aliyunProvider{cred: cred}
	case "tencent":
		return &tencentProvider{cred: cred}
	case "aws":
		return &awsProvider{cred: cred}
	case "azure":
		return &azureProvider{cred: cred}
	case "gcp":
		return &gcpProvider{cred: cred}
	default:
		return nil
	}
}

func Providers() []string { return []string{"aliyun", "tencent", "aws", "azure", "gcp"} }
