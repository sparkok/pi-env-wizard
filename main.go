package main

// pi_loc_env_wizard —— 以 my-pis 根目录统一管理多个 pi / oh-my-pi 启动环境。
// 运行之初先二选一 agent 类型（pi / oh-my-pi），本次会话固定，只能二选一；
// 环境按类型归档: pi → <my-pis>/.pi/<环境名>，oh-my-pi → <my-pis>/.omp/<环境名>。
// 共享模型库固定在 exe 所在目录的 models/ 下，与环境工程目录解耦:
// exe 拷到哪，模型库就带在哪；my-pis 参数只决定环境工程放哪。
// 用法: pi_loc_env_wizard [my-pis 目录]   （缺省为当前目录，不存在则自动创建）
// 详见同目录 README.md

import (
	"fmt"
	"os"
	"path/filepath"
)

func fatal(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, "[向导] 错误: "+format+"\n", a...)
	os.Exit(1)
}

// exeModelsDir 模型库目录 = exe 所在目录/models/；取不到 exe 路径时退回当前目录
func exeModelsDir() string {
	exe, err := os.Executable()
	if err != nil {
		return filepath.Join(".", modelsDirName)
	}
	return filepath.Join(filepath.Dir(exe), modelsDirName)
}

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fatal("无法解析目录 %s: %v", dir, err)
	}
	if st, err := os.Stat(abs); err != nil {
		// 根目录不存在时自动创建（空 my-pis 由向导引导初始化）
		if mkErr := os.MkdirAll(abs, 0o755); mkErr != nil {
			fatal("目录不存在且无法创建 %s: %v", abs, mkErr)
		}
		fmt.Printf("[向导] 已创建 my-pis 根目录: %s\n", abs)
	} else if !st.IsDir() {
		fatal("%s 不是目录", abs)
	}
	runWizard(abs, exeModelsDir())
}
