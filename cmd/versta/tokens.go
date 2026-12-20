package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// fileTokens 把远程 MCP 服务器的登录保存在只有本人能读的文件里，重启后不用再登录。
// 不用系统钥匙串：它按签名认程序，每次更新后都会要用户输入密码。
// 文件放在 Ogma 的数据目录，沙箱里的命令读不到那里。
type fileTokens struct {
	mu   sync.Mutex
	path string
}

func (f *fileTokens) load() (map[string][]byte, error) {
	b, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]byte{}, nil
	}
	if err != nil {
		return nil, err
	}
	all := map[string][]byte{}
	if json.Unmarshal(b, &all) != nil {
		return nil, errors.New(f.path + " is damaged; remove it and sign in again")
	}
	return all, nil
}

func (f *fileTokens) Get(key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	all, err := f.load()
	if err != nil {
		return nil, err
	}
	b, ok := all[key]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return b, nil
}

func (f *fileTokens) Set(key string, b []byte) error {
	return f.change(func(all map[string][]byte) { all[key] = b })
}

func (f *fileTokens) Delete(key string) error {
	return f.change(func(all map[string][]byte) { delete(all, key) })
}

func (f *fileTokens) change(edit func(map[string][]byte)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	all, err := f.load()
	if err != nil {
		return err
	}
	before := len(all)
	edit(all)
	if before == 0 && len(all) == 0 {
		return nil
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".mcp-credentials-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.path)
}
