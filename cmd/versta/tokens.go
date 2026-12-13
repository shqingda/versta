package main

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// keychainTokens 把远程 MCP 服务器的登录保存在系统钥匙串里，重启后不用再登录。
type keychainTokens struct{}

const tokenService = "versta-mcp"

func (keychainTokens) Get(key string) ([]byte, error) {
	s, err := keyring.Get(tokenService, key)
	return []byte(s), err
}

func (keychainTokens) Set(key string, b []byte) error {
	return keyring.Set(tokenService, key, string(b))
}

func (keychainTokens) Delete(key string) error {
	if err := keyring.Delete(tokenService, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
