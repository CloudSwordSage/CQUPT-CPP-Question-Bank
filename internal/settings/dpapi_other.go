//go:build !windows

package settings

import "errors"

// 非 Windows 构建仅用于静态检查；本项目正式分发只支持 Windows x64。
type unavailableSecretStore struct{}

func (unavailableSecretStore) Encrypt([]byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI")
}

func (unavailableSecretStore) Decrypt([]byte) ([]byte, error) {
	return nil, errors.New("当前平台不支持 Windows DPAPI")
}

func newPlatformSecretStore() SecretStore { return unavailableSecretStore{} }
