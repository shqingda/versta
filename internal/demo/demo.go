// Package demo 让桌面演示和端到端测试使用同一个离线模型。
package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Configure 只在独立的 Ogma 目录里注册仓库自带的插件。
// 旧演示可能只有 fallback 等设置。只补缺少的插件，保留其他字段和已有的信任选择。
func Configure(home, fixture string) error {
	if !filepath.IsAbs(fixture) {
		return fmt.Errorf("请通过 scripts/demo.sh 启动离线演示")
	}
	if info, err := os.Stat(fixture); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("找不到离线模型插件 %s", fixture)
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return err
	}
	path := filepath.Join(home, "config.json")
	cfg := make(map[string]json.RawMessage)
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil || cfg == nil {
			return fmt.Errorf("无法解析演示配置 %s", path)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	var plugins []map[string]any
	if raw, ok := cfg["plugins"]; ok {
		if err := json.Unmarshal(raw, &plugins); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	for _, plugin := range plugins {
		if plugin["path"] != fixture {
			continue
		}
		if plugin["trusted"] != true {
			return fmt.Errorf("%s 未信任离线插件，请用 scripts/demo.sh --fresh 创建新演示", path)
		}
		return nil
	}
	plugins = append(plugins, map[string]any{"path": fixture, "trusted": true})
	cfg["plugins"], err = json.Marshal(plugins)
	if err != nil {
		return err
	}

	// 先写完再替换，避免中断启动时留下半份配置。
	f, err := os.CreateTemp(home, "config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := json.NewEncoder(f).Encode(cfg); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
