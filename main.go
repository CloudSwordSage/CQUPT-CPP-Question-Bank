package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/internal/auth"
	"github.com/CloudSwordSage/CQUPT-CPP-Question-Bank/services"
)

//go:embed all:frontend/dist
var assets embed.FS

// version 是应用版本，发行构建可通过 -ldflags 覆盖。
var version = "1.1.0"

func init() {
	application.RegisterEvent[auth.AuthState]("auth:changed")
	application.RegisterEvent[map[string]string]("auth:expired")
	application.RegisterEvent[map[string]string]("auth:progress")
	application.RegisterEvent[map[string]any]("sync:progress")
	application.RegisterEvent[map[string]any]("sync:done")
}

func main() {
	core, err := services.NewCore(version)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}

	app := application.New(application.Options{
		Name:        "CQUPT-CPP-Question-Bank",
		Description: "重庆邮电大学 C++ 题库客户端",
		Services: []application.Service{
			application.NewService(services.NewAppService(core)),
			application.NewService(services.NewSettingsService(core)),
			application.NewService(services.NewAuthService(core)),
			application.NewService(services.NewPracticeService(core)),
			application.NewService(services.NewLLMService(core)),
			application.NewService(services.NewHistoryService(core)),
			application.NewService(services.NewStatsService(core)),
			application.NewService(services.NewProgressService(core)),
			application.NewService(services.NewWrongBookService(core)),
			application.NewService(services.NewExportService(core)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		OnShutdown: core.Close,
	})
	core.AttachApp(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "CQUPT C++ 题库",
		Width:            1200,
		Height:           800,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(246, 247, 249),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatalf("应用运行失败: %v", err)
	}
}
