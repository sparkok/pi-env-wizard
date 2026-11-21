package main

// pi-ui —— pi / oh-my-pi 环境一键启动器。
// 放在 my-pis 根目录（与 .pi\ / .omp\ 同级），运行 `pi-ui`：
//   1. 按当前系统选平台子目录: Windows → win\，macOS → mac\，Linux → linux\
//   2. 在 exe 所在目录下扫描 .pi\<环境>\ 与 .omp\<环境>\，
//      只列出已生成对应平台产物（runpi / runomp）的环境
//   3. 输入序号直接执行该环境的启动脚本（配置钉在环境旁的 .pi-agent / .omp-agent；
//      工作目录保持 pi-ui 的当前目录 = 项目目录，脚本自身从不 cd）
// 纯 Go 标准库实现，与 pi_loc_env_wizard 生成的目录约定配套。

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	piRoot  = ".pi"  // pi 环境工程根目录名（与向导 EnvRootName 一致）
	ompRoot = ".omp" // oh-my-pi 环境工程根目录名
)

// platformDir 运行平台 → 环境工程下的平台子目录名（与向导 targets 一致）
func platformDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		return "win", nil
	case "darwin":
		return "mac", nil
	case "linux":
		return "linux", nil
	default:
		return "", fmt.Errorf("不支持的系统 %s（只支持 Windows / macOS / Linux）", runtime.GOOS)
	}
}

// scriptNames 某类环境在该平台下的候选启动脚本名（主脚本优先，缺主脚本时退回 -loc 纯隔离脚本）
func scriptNames(kindRoot, ext string) []string {
	base := "runpi" // .pi\ → runpi，.omp\ → runomp（向导生成约定）
	if kindRoot == ompRoot {
		base = "runomp"
	}
	return []string{base + ext, base + "-loc" + ext}
}

// envEntry 一个可启动的环境
type envEntry struct {
	kind   string // pi / omp（按所在根目录判定）
	name   string // 环境目录名
	script string // 启动脚本绝对路径
}

// scanEnvs 扫描 <root>/<kindRoot>/<环境>/<plat>/ 下可用的启动脚本
// 没有对应平台产物的环境不进列表，记入 skipped
func scanEnvs(root, plat, ext string) (envs []envEntry, skipped []string) {
	for _, kindRoot := range []string{piRoot, ompRoot} {
		kind := "pi"
		if kindRoot == ompRoot {
			kind = "omp"
		}
		entries, err := os.ReadDir(filepath.Join(root, kindRoot))
		if err != nil {
			continue // 该类环境根目录不存在
		}
		var names []string
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			envDir := filepath.Join(root, kindRoot, name)
			script := ""
			for _, cand := range scriptNames(kindRoot, ext) {
				p := filepath.Join(envDir, plat, cand)
				if st, err := os.Stat(p); err == nil && !st.IsDir() {
					script = p
					break
				}
			}
			if script == "" {
				skipped = append(skipped, kind+"/"+name)
				continue
			}
			envs = append(envs, envEntry{kind: kind, name: name, script: script})
		}
	}
	return envs, skipped
}

// setupDefault 读环境的 .pi-setup/setup.toml 里的 default 缺省模型（best-effort，读不到就空串）
func setupDefault(scriptPath string) string {
	envDir := filepath.Dir(filepath.Dir(scriptPath)) // <环境>\win\runpi.cmd → <环境>\
	data, err := os.ReadFile(filepath.Join(envDir, ".pi-setup", "setup.toml"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "default"); ok {
			rest = strings.TrimSpace(rest)
			if strings.HasPrefix(rest, "=") {
				return strings.Trim(strings.TrimSpace(rest[1:]), `"`)
			}
		}
	}
	return ""
}

// uiRoot pi-ui 所在目录（exe 旁找 .pi / .omp）；取不到 exe 路径时退回当前目录
func uiRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// runScript 执行启动脚本，返回退出码；stdio 全透传（交互 TUI 直接可用）。
// 不改工作目录：脚本自身从不 cd（配置用脚本旁的 .pi-agent / .omp-agent 钉住），
// pi-ui 的当前目录就是项目目录 —— 与直接在命令行运行该脚本的行为完全一致。
func runScript(script string) int {
	cmd := exec.Command(script)
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", script)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	// unix 下 exec 位可能被 zip 拷贝弄丢 → 退回 bash 解释执行
	if runtime.GOOS != "windows" && err != nil && os.IsPermission(err) {
		cmd = exec.Command("bash", script)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		err = cmd.Run()
	}
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	fmt.Fprintf(os.Stderr, "[pi-ui] 启动失败: %v\n", err)
	return 1
}

func fatal(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, "[pi-ui] 错误: "+format+"\n", a...)
	os.Exit(1)
}

func main() {
	root := uiRoot()
	plat, err := platformDir()
	if err != nil {
		fatal("%v", err)
	}
	ext := ".sh"
	if runtime.GOOS == "windows" {
		ext = ".cmd"
	}

	envs, skipped := scanEnvs(root, plat, ext)
	if len(envs) == 0 {
		fmt.Printf("pi-ui —— pi / oh-my-pi 环境启动器（本机平台: %s → %s\\）\n", runtime.GOOS, plat)
		fmt.Printf("在 %s 下没有找到可启动的环境（需要 .pi\\<环境>\\%s\\ 或 .omp\\<环境>\\%s\\ 里有 runpi%s / runomp%s）。\n",
			filepath.ToSlash(root), plat, plat, ext, ext)
		if len(skipped) > 0 {
			fmt.Printf("有环境但未生成 %s 产物: %s\n", plat, strings.Join(skipped, ", "))
		}
		os.Exit(1)
	}

	cwd, _ := os.Getwd()
	fmt.Printf("pi-ui —— pi / oh-my-pi 环境启动器（本机平台: %s → %s\\）\n", runtime.GOOS, plat)
	fmt.Printf("环境根目录: %s", filepath.ToSlash(root))
	if cwd != "" {
		fmt.Printf("    项目目录(启动后的工作目录): %s", filepath.ToSlash(cwd))
	}
	fmt.Printf("\n\n")
	fmt.Println("可启动的环境:")
	for i, e := range envs {
		def := setupDefault(e.script)
		extra := ""
		if def != "" {
			extra = "  缺省 " + def
		}
		fmt.Printf("  %d) [%-3s] %-*s  %s%s\n", i+1, e.kind,
			maxEnvWidth(envs), e.name, relScript(root, e.script), extra)
	}
	if len(skipped) > 0 {
		fmt.Printf("  (未生成 %s 产物、不可在此启动: %s)\n", plat, strings.Join(skipped, ", "))
	}

	in := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("\n输入序号运行 (q 退出): ")
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			fmt.Println("\n[pi-ui] 输入结束，退出")
			os.Exit(0)
		}
		line = strings.TrimSpace(line)
		if strings.EqualFold(line, "q") || strings.EqualFold(line, "quit") {
			os.Exit(0)
		}
		n := 0
		if _, aerr := fmt.Sscanf(line, "%d", &n); aerr != nil || n < 1 || n > len(envs) {
			fmt.Printf("  (无效序号，请输入 1-%d)\n", len(envs))
			continue
		}
		e := envs[n-1]
		fmt.Printf("[pi-ui] 启动 %s\n\n", relScript(root, e.script))
		os.Exit(runScript(e.script))
	}
}

// maxEnvWidth 环境名最长宽度（对齐用，按字节，与向导 %-Ns 风格一致）
func maxEnvWidth(envs []envEntry) int {
	w := 0
	for _, e := range envs {
		if len(e.name) > w {
			w = len(e.name)
		}
	}
	return w
}

// relScript 脚本相对根目录的展示路径（正斜杠）
func relScript(root, script string) string {
	rel, err := filepath.Rel(root, script)
	if err != nil {
		return script
	}
	return filepath.ToSlash(rel)
}
