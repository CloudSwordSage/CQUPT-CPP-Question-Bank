package services

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppService 提供应用级信息与目录操作。
type AppService struct {
	core *Core
}

// NewAppService 创建应用服务。
func NewAppService(core *Core) *AppService {
	return &AppService{core: core}
}

// ServiceName 返回服务名，用于 Wails 日志。
func (s *AppService) ServiceName() string { return "AppService" }

// ServiceStartup 在应用启动时预热 OCR，失败不阻止启动。
func (s *AppService) ServiceStartup(context.Context, application.ServiceOptions) error {
	s.core.StartBackground()
	return nil
}

// GetVersion 返回应用版本号。
func (s *AppService) GetVersion() string {
	return s.core.Version
}

// OpenDataDir 在资源管理器中打开用户数据目录。
func (s *AppService) OpenDataDir() error {
	return openDirectory(s.core.Paths.DataDir)
}

// OpenLogDir 在资源管理器中打开日志目录。
func (s *AppService) OpenLogDir() error {
	return openDirectory(s.core.Paths.LogDir)
}

func openDirectory(path string) error {
	if err := exec.Command("explorer.exe", path).Start(); err != nil {
		return fmt.Errorf("打开目录 %s 失败: %w", path, err)
	}
	return nil
}
