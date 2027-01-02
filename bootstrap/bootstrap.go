// Package bootstrap 声明默认壳的应用信息和随程序编译的扩展包。
package bootstrap

import (
	"github.com/zane-xin/sparq"
	"github.com/zane-xin/sparq-platform"
	"github.com/zane-xin/sparq/config"
)

// Options 为进程启动、命令发现和路由构建提供同一份扩展包清单。
// 默认壳无需生成本地插件文件，定制入口可通过 platform.Plugin 的 Packages 指定清单。
func Options(options ...platform.Option) sparq.Options {
	return sparq.Options{
		Config: config.Options{
			Defaults: map[string]any{"log.file.daily": true, "log.file.name": "app"},
		},
		Info:       sparq.Info{Name: "sparq", Version: platform.Version()},
		Server:     &sparq.ServerOptions{},
		Routes:     sparq.Routes{Health: "/__healthz__", Ready: "/__readyz__"},
		Background: sparq.DefaultBackground(),
		Packages: []sparq.Package{
			platform.Default(options...),
		},
	}
}
