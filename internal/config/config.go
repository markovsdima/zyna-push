package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Listen string   `yaml:"listen"`
	APNs   APNsConf `yaml:"apns"`
	FCM    FCMConf  `yaml:"fcm"`
}

type APNsConf struct {
	AppID      string `yaml:"app_id"`
	KeyPath    string `yaml:"key_path"`
	KeyID      string `yaml:"key_id"`
	TeamID     string `yaml:"team_id"`
	BundleID   string `yaml:"bundle_id"`
	Production bool   `yaml:"production"`
}

type FCMConf struct {
	AppID              string `yaml:"app_id"`
	ProjectID          string `yaml:"project_id"`
	ServiceAccountPath string `yaml:"service_account_path"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8080"
	}
	if c.APNs.KeyPath == "" || c.APNs.KeyID == "" || c.APNs.TeamID == "" || c.APNs.BundleID == "" {
		return nil, fmt.Errorf("apns: key_path, key_id, team_id, bundle_id are required")
	}
	if c.APNs.AppID == "" {
		c.APNs.AppID = c.APNs.BundleID
	}
	if c.FCM.Enabled() {
		if c.FCM.AppID == "" || c.FCM.ProjectID == "" || c.FCM.ServiceAccountPath == "" {
			return nil, fmt.Errorf("fcm: app_id, project_id, service_account_path are required when fcm is configured")
		}
	}
	return &c, nil
}

func (c FCMConf) Enabled() bool {
	return c.AppID != "" || c.ProjectID != "" || c.ServiceAccountPath != ""
}
