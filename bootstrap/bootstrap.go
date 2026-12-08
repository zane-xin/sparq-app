// Package bootstrap 声明默认壳的应用信息和随程序编译的模块。
package bootstrap

import (
	"github.com/zane-xin/sparq"
	"github.com/zane-xin/sparq-kernel"
	"github.com/zane-xin/sparq-kernel/module"
)

// Options 为进程启动、命令发现和路由构建提供同一份模块清单。
func Options() kernel.Options {
	return kernel.Options{
		Info:   module.Info{Name: "sparq", Version: sparq.Version()},
		Server: &kernel.ServerOptions{},
		Modules: []module.Definition{
			sparq.Default(),
		},
	}
}
