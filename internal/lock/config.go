package lock

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type CanonicalDirConfig struct {
	Global  string `json:"global,omitempty"`
	Project string `json:"project,omitempty"`
}

type Config struct {
	CanonicalDir CanonicalDirConfig `json:"canonicalDir"`
}

func GetConfigPath() string {
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		home, _ := os.UserHomeDir()
		configHome = filepath.Join(home, ".config")
	}
	return filepath.Join(configHome, "skills", "config.json")
}

func LoadConfig() (*Config, error) {
	data, err := os.ReadFile(GetConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{}, nil
		}
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return &Config{}, nil
	}
	return &cfg, nil
}

func SaveConfig(cfg *Config) error {
	path := GetConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func SetConfigKey(key, value string) error {
	cfg, err := LoadConfig()
	if err != nil || cfg == nil {
		cfg = &Config{}
	}
	switch key {
	case "canonicalDir.global":
		cfg.CanonicalDir.Global = value
	case "canonicalDir.project":
		cfg.CanonicalDir.Project = value
	default:
		return fmt.Errorf("unknown config key %q", key)
	}
	return SaveConfig(cfg)
}

func ResolvePath(p, cwd string) string {
	if strings.HasPrefix(p, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			if p == "~" {
				return home
			}
			if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
				return filepath.Join(home, p[2:])
			}
			return filepath.Join(home, p[1:])
		}
	}
	if !filepath.IsAbs(p) && cwd != "" {
		return filepath.Join(cwd, p)
	}
	return p
}

func GetCanonicalSkillsDir(global bool, cwd string) string {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	cfg, err := LoadConfig()
	if err == nil && cfg != nil {
		if global && cfg.CanonicalDir.Global != "" {
			return ResolvePath(cfg.CanonicalDir.Global, cwd)
		}
		if !global && cfg.CanonicalDir.Project != "" {
			return ResolvePath(cfg.CanonicalDir.Project, cwd)
		}
	}
	if global {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, ".agents", "skills")
		}
		return filepath.Join(cwd, ".agents", "skills")
	}
	return filepath.Join(cwd, ".agents", "skills")
}

func GetSkillDir(skillName string, global bool, cwd string) string {
	// Callers sanitize names before reaching here.
	return filepath.Join(GetCanonicalSkillsDir(global, cwd), skillName)
}
