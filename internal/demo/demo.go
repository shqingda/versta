// Package demo 让桌面演示和端到端测试使用同一个离线模型。
package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Configure 只在独立的 Ogma 目录里注册仓库自带的插件。
// 重开演示时保留设置。旧配置没有这个插件时，不自动改写或改用其他模型。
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
	type plugin struct {
		Path    string `json:"path"`
		Trusted bool   `json:"trusted"`
	}
	var cfg struct {
		Plugins []plugin `json:"plugins"`
	}
	path := filepath.Join(home, "config.json")
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for _, p := range cfg.Plugins {
			if p.Path == fixture && p.Trusted {
				return nil
			}
		}
		return fmt.Errorf("%s 未配置离线模型，请用 scripts/demo.sh --fresh 创建新演示", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	cfg.Plugins = []plugin{{Path: fixture, Trusted: true}}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(cfg)
}
