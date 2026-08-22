package cloud

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SyncAccount 同步一个云账号的全部资产（upsert by instance_id）。
func SyncAccount(db *gorm.DB, acct model.CloudAccount) error {
	secret := acct.Secret
	if dec, err := cryptox.Decrypt(secret); err == nil {
		secret = dec
	}
	cred := Credentials{
		AccessKey: acct.AccessKey,
		Secret:    secret,
		Region:    acct.Region,
		Extra:     map[string]string{},
	}
	if acct.Extra != "" {
		_ = json.Unmarshal([]byte(acct.Extra), &cred.Extra)
	}
	p := New(acct.Provider, cred)
	if p == nil {
		return ErrNotSupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	now := time.Now()
	upsert := func(v any) error {
		return db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "instance_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name", "status", "private_ip", "public_ip", "instance_type", "os", "synced_at",
			}),
		}).Create(v).Error
	}

	if servers, err := p.ListServers(ctx); err != nil {
		log.Printf("[sync] %s/%s servers: %v", acct.Provider, acct.Region, err)
		acct.LastError = err.Error()
	} else {
		for i := range servers {
			servers[i].AccountID = acct.ID
			servers[i].SyncedAt = now
			if err := upsert(&servers[i]); err != nil {
				log.Printf("[sync] upsert server: %v", err)
			}
		}
		acct.LastError = ""
	}

	if dbs, err := p.ListDBInstances(ctx); err == nil {
		for i := range dbs {
			dbs[i].AccountID = acct.ID
			dbs[i].SyncedAt = now
			db.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "instance_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"engine", "version", "status", "endpoint", "port", "synced_at"}),
			}).Create(&dbs[i])
		}
	} else if err != ErrNotSupported {
		log.Printf("[sync] %s/%s dbs: %v", acct.Provider, acct.Region, err)
	}

	if clusters, err := p.ListClusters(ctx); err == nil {
		for i := range clusters {
			clusters[i].AccountID = acct.ID
			clusters[i].SyncedAt = now
			if clusters[i].Kubeconfig != "" {
				if enc, err := cryptox.Encrypt(clusters[i].Kubeconfig); err == nil {
					clusters[i].Kubeconfig = enc
				}
			}
			db.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "name"}},
				DoUpdates: clause.AssignmentColumns([]string{"version", "status", "synced_at"}),
			}).Create(&clusters[i])
		}
	}

	acct.LastSync = &now
	return db.Model(&model.CloudAccount{}).Where("id = ?", acct.ID).
		Updates(map[string]any{"last_sync": acct.LastSync, "last_error": acct.LastError}).Error
}

// SyncAll 同步所有启用的云账号。
func SyncAll(db *gorm.DB) {
	var accounts []model.CloudAccount
	db.Where("enabled = ?", true).Find(&accounts)
	for _, a := range accounts {
		if err := SyncAccount(db, a); err != nil {
			log.Printf("[sync] account %s: %v", a.Name, err)
		}
	}
}
