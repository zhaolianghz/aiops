package kube

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"github.com/skyzhao/aiops/internal/cloud"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
	"gorm.io/gorm"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

func loadConfig(kubeconfig string) (*rest.Config, error) {
	if kubeconfig != "" {
		return clientcmd.RESTConfigFromKubeConfig([]byte(kubeconfig))
	}
	return rest.InClusterConfig()
}

// refreshGCPToken GCP 集群 kubeconfig 中的静态 token 只有一小时有效，
// 连接前用云账号的服务账号 JSON 铸造新 token 并替换 kubeconfig 中的 token 行。
func refreshGCPToken(db *gorm.DB, cl *model.K8sCluster, kubeconfig string) string {
	if cl.Provider != "gcp" || cl.AccountID == 0 {
		return kubeconfig
	}
	var acct model.CloudAccount
	if err := db.First(&acct, cl.AccountID).Error; err != nil {
		return kubeconfig
	}
	sa, err := cryptox.Decrypt(acct.Secret)
	if err != nil {
		return kubeconfig
	}
	tok, err := cloud.GCPTokenFromSA(sa)
	if err != nil {
		return kubeconfig
	}
	// 我们生成的 kubeconfig 只有一行 "    token: xxx"
	re := regexp.MustCompile(`(?m)^(\s*token: ).*$`)
	return re.ReplaceAllString(kubeconfig, "${1}"+tok)
}

// Client 返回指定集群的 clientset（kubeconfig 来自数据库，解密后使用；GKE 自动刷新 token）。
func Client(db *gorm.DB, cl *model.K8sCluster) (*kubernetes.Clientset, error) {
	kubeconfig, err := cryptox.Decrypt(cl.Kubeconfig)
	if err != nil {
		return nil, err
	}
	kubeconfig = refreshGCPToken(db, cl, kubeconfig)
	cfg, err := loadConfig(kubeconfig)
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfig(cfg)
}

// ClientWithConfig 同时返回 clientset 与 rest.Config（SPDY exec 需要）。
func ClientWithConfig(db *gorm.DB, cl *model.K8sCluster, _ string) (*rest.Config, *kubernetes.Clientset, error) {
	kubeconfig, err := cryptox.Decrypt(cl.Kubeconfig)
	if err != nil {
		return nil, nil, err
	}
	kubeconfig = refreshGCPToken(db, cl, kubeconfig)
	cfg, err := loadConfig(kubeconfig)
	if err != nil {
		return nil, nil, err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, nil, err
	}
	return cfg, cs, nil
}

// Sync 同步集群的 Deployment 与 Pod 列表。
func Sync(db *gorm.DB, cl *model.K8sCluster) error {
	cs, err := Client(db, cl)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	now := time.Now()

	// Deployments（跨全部 namespace）
	depList, err := cs.AppsV1().Deployments("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	for _, d := range depList.Items {
		var images []string
		for _, c := range d.Spec.Template.Spec.Containers {
			images = append(images, c.Image)
		}
		imgJSON, _ := json.Marshal(images)
		rec := model.K8sDeployment{
			ClusterID: cl.ID, Namespace: d.Namespace, Name: d.Name,
			Replicas: int(*d.Spec.Replicas), Ready: int(d.Status.ReadyReplicas),
			Images: string(imgJSON), SyncedAt: now,
		}
		db.Where("cluster_id = ? AND namespace = ? AND name = ?", rec.ClusterID, rec.Namespace, rec.Name).
			Assign(rec).FirstOrCreate(&rec)
	}
	// 清理已删除的资源
	db.Where("cluster_id = ? AND synced_at < ?", cl.ID, now).Delete(&model.K8sDeployment{})

	// Pods
	podList, err := cs.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	for _, p := range podList.Items {
		type container struct{ Name, Image string }
		var cs2 []container
		for _, c := range p.Spec.Containers {
			cs2 = append(cs2, container{c.Name, c.Image})
		}
		csJSON, _ := json.Marshal(cs2)
		labelsJSON, _ := json.Marshal(p.Labels)
		rec := model.K8sPod{
			ClusterID: cl.ID, Namespace: p.Namespace, Name: p.Name,
			Node: p.Spec.NodeName, Status: string(p.Status.Phase),
			PodIP: p.Status.PodIP, Containers: string(csJSON), Labels: string(labelsJSON),
			SyncedAt: now,
		}
		db.Where("cluster_id = ? AND namespace = ? AND name = ?", rec.ClusterID, rec.Namespace, rec.Name).
			Assign(rec).FirstOrCreate(&rec)
	}
	db.Where("cluster_id = ? AND synced_at < ?", cl.ID, now).Delete(&model.K8sPod{})
	return nil
}
