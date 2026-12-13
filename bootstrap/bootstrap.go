// Package bootstrap 声明默认壳的应用信息和随程序编译的模块。
package bootstrap

import (
	"github.com/zane-xin/sparq"
	"github.com/zane-xin/sparq-platform"
	"github.com/zane-xin/sparq/module"
)

// Options 为进程启动、命令发现和路由构建提供同一份模块清单。
func Options() sparq.Options {
	return sparq.Options{
		Info:   module.Info{Name: "sparq", Version: platform.Version()},
		Server: &sparq.ServerOptions{},
		Modules: []module.Definition{
			platform.Default(),
		},
	}
}
