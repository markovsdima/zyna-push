package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Listen    string   `yaml:"listen"`
	AuthToken string   `yaml:"auth_token"`
	APNs      APNsConf `yaml:"apns"`
}

type APNsConf struct {
	KeyPath    string `yaml:"key_path"`
	KeyID      string `yaml:"key_id"`
	TeamID     string `yaml:"team_id"`
	BundleID   string `yaml:"bundle_id"`
	Production bool   `yaml:"production"`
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
		c.Listen = ":8080"
	}
	if c.APNs.KeyPath == "" || c.APNs.KeyID == "" || c.APNs.TeamID == "" || c.APNs.BundleID == "" {
		return nil, fmt.Errorf("apns: key_path, key_id, team_id, bundle_id are required")
	}
	if c.AuthToken == "" {
		return nil, fmt.Errorf("auth_token is required")
	}
	return &c, nil
}
