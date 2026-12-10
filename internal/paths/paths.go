// Package paths 解析并创建应用的本地数据目录。
//
// 所有用户数据固定写入 %APPDATA%\CQUPT-CPP-Question-Bank，
// 不跟随当前工作目录，避免从快捷方式启动时散落文件。
package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

// Paths 汇总应用使用的本地路径。
type Paths struct {
	DataDir       string
	CacheDir      string
	LogDir        string
	ModelsDir     string
	SettingsFile  string
	AnswersFile   string
	SubmissionsFile string
	WrongBookFile string
}

// Resolve 根据 %APPDATA% 计算数据路径；APPDATA 缺失时返回错误。
func Resolve() (Paths, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return Paths{}, fmt.Errorf("环境变量 APPDATA 未设置，无法定位用户数据目录")
	}
	base := filepath.Join(appData, "CQUPT-CPP-Question-Bank")
	return Paths{
		DataDir:         base,
		CacheDir:        filepath.Join(base, "cache"),
		LogDir:          filepath.Join(base, "logs"),
		ModelsDir:       filepath.Join(base, "models"),
		SettingsFile:    filepath.Join(base, "settings.json"),
		AnswersFile:     filepath.Join(base, "answers.json"),
		SubmissionsFile: filepath.Join(base, "submissions.json"),
		WrongBookFile:   filepath.Join(base, "wrongbook.json"),
	}, nil
}

// Ensure 创建数据、缓存和日志目录，可重复调用。
func (p Paths) Ensure() error {
	for _, dir := range []string{p.DataDir, p.CacheDir, p.LogDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s: %w", dir, err)
		}
	}
	return nil
}
