package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// ProviderHasOverride reports whether a higher-priority file defines this ID.
func ProviderHasOverride(id string) bool {
	for _, path := range []string{"web-tools.json", os.Getenv("WEB_TOOLS_CONFIG")} {
		if cfg, err := loadConfigFile(path); err == nil {
			if _, ok := cfg.Providers[id]; ok {
				return true
			}
		}
	}
	return false
}

var ErrProviderExists = errors.New("provider already exists")
var ErrProviderType = errors.New("existing provider uses a different type")

// SaveUserProvider replaces one provider, leaving other sections and unknown fields intact.
func SaveUserProvider(id string, cfg ProviderConfig, replace bool) error {
	path := UserConfigPath()
	var root map[string]json.RawMessage
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}
	providers := make(map[string]json.RawMessage)
	if raw, ok := root["providers"]; ok {
		if err := json.Unmarshal(raw, &providers); err != nil {
			return err
		}
		if providers == nil {
			providers = make(map[string]json.RawMessage)
		}
	}
	entry := make(map[string]json.RawMessage)
	if raw, ok := providers[id]; ok {
		if !replace {
			return ErrProviderExists
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return err
		}
		var kind string
		if err := json.Unmarshal(entry["type"], &kind); err != nil || kind != cfg.Type {
			return ErrProviderType
		}
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return err
	}
	for _, field := range []string{"type", "auth_env", "enabled_if_env", "capabilities", "search", "reader"} {
		if value, ok := fields[field]; ok {
			entry[field] = value
		} else {
			delete(entry, field)
		}
	}
	if providers[id], err = json.Marshal(entry); err != nil {
		return err
	}
	if root["providers"], err = json.Marshal(providers); err != nil {
		return err
	}
	data, err = json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".web-tools-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(append(data, '\n'))
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
