package main

// pi-ui —— pi / oh-my-pi 环境一键启动器。
// 放在 my-pis 根目录（与 .pi\ / .omp\ 同级），运行 `pi-ui`：
//   1. 按当前系统选平台子目录: Windows → win\，macOS → mac\，Linux → linux\
//   2. 启动时先加载 exe 旁的 .env（KEY=VALUE 一行一个），逐条设置进进程环境，
//      被启动的脚本自动继承（模型 toml 的 apiKey = 变量名 写法由此兜底供 key）
//   3. exe 旁若有 resource\<平台>\（fd.exe / rg.exe 等初始化资源），启动时同步进每个
//      可启动环境的隔离配置目录 bin\（pi / omp 最先查自带缓存，就地复用不再联网下载；
//      环境不经过 pi-ui 直接跑 runpi / runomp 也同样可用）
//   4. 在 exe 所在目录下扫描 .pi\<环境>\ 与 .omp\<环境>\，
//      只列出已生成对应平台产物（runpi / runomp）的环境
//   5. 输入序号直接执行该环境的启动脚本（配置钉在环境旁的 .pi-agent / .omp-agent；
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

// uiRoot pi-ui 所在目录（exe 旁找 .pi / .omp 与 .env）；取不到 exe 路径时退回当前目录
func uiRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// validEnvName 变量名须 [A-Za-z_][A-Za-z0-9_]*（与向导 apiKey 环境变量约定一致）
func validEnvName(k string) bool {
	if k == "" {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		switch {
		case c == '_', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

// loadDotEnv 读 exe 旁的 .env（KEY=VALUE 一行一个），逐条设置进进程环境，
// 子进程（runpi / runomp 脚本）自动继承；文件不存在时静默跳过。
// 写法: 空行 / # 注释、可选 export 前缀、值去成对的首尾引号（" 或 '）、
// 未加引号值里 " #" 之后视为行尾注释（dotenv 惯例）；值原样使用，不做变量展开。
// 返回成功加载的变量名列表（值不回显，避免密钥进终端）。
func loadDotEnv(dir string) []string {
	data, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		return nil
	}
	var loaded []string
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if i == 0 {
			line = strings.TrimPrefix(line, "\ufeff") // 去 UTF-8 BOM
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
			line = strings.TrimSpace(rest) // 允许 shell 风格 export 前缀
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			fmt.Fprintf(os.Stderr, "[pi-ui] 警告: .env 第 %d 行没有 '='，已跳过\n", i+1)
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if !validEnvName(key) {
			fmt.Fprintf(os.Stderr, "[pi-ui] 警告: .env 第 %d 行变量名 %q 不合法（须 [A-Za-z_][A-Za-z0-9_]*），已跳过\n", i+1, key)
			continue
		}
		if len(val) >= 2 && (val[0] == '"' && val[len(val)-1] == '"' || val[0] == '\'' && val[len(val)-1] == '\'') {
			val = val[1 : len(val)-1] // 成对引号剥掉，值含 # / 空格时用引号包起来
		} else if j := strings.Index(val, " #"); j >= 0 {
			val = strings.TrimSpace(val[:j]) // 未加引号时行尾 # 注释（dotenv 惯例）
		}
		os.Setenv(key, val)
		loaded = append(loaded, key)
	}
	return loaded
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

// agentDirName 该类环境产物内的隔离配置目录名（与向导 AgentDef.AgentDirName 一致）
func agentDirName(kind string) string {
	if kind == "omp" {
		return ".omp-agent"
	}
	return ".pi-agent"
}

// syncResources 把 exe 旁 resource\<plat>\ 下的文件同步进每个可启动环境的隔离配置目录：
//   <环境>\<plat>\.pi-agent\bin\ 或 <环境>\<plat>\.omp-agent\bin\
// pi / omp 找搜索工具（fd / rg）时最先查自带缓存（$PI_CODING_AGENT_DIR/bin），
// 同步过去即不再联网下载；环境不经过 pi-ui 直接跑 runpi / runomp 也同样可用（拷走即用）。
// 只同步普通文件（不含子目录）；目标不存在或大小不同才写，已是最新则零拷贝；
// resource\<plat>\ 不存在或为空时静默跳过。返回 (新写入文件数, 有更新的环境数)。
func syncResources(root, plat string, envs []envEntry) (files, envCount int) {
	srcDir := filepath.Join(root, "resource", plat)
	dirEntries, err := os.ReadDir(srcDir)
	if err != nil {
		return 0, 0
	}
	type resFile struct {
		name string
		data []byte
	}
	var srcs []resFile
	for _, de := range dirEntries {
		if de.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(srcDir, de.Name()))
		if err != nil {
			continue
		}
		srcs = append(srcs, resFile{name: de.Name(), data: data})
	}
	if len(srcs) == 0 {
		return 0, 0
	}
	for _, e := range envs {
		binDir := filepath.Join(filepath.Dir(e.script), agentDirName(e.kind), "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			continue
		}
		wrote := false
		for _, s := range srcs {
			dst := filepath.Join(binDir, s.name)
			if st, err := os.Stat(dst); err == nil && st.Size() == int64(len(s.data)) {
				continue // 已是同一份（按大小判断），零拷贝
			}
			if os.WriteFile(dst, s.data, 0o755) != nil {
				continue
			}
			files++
			wrote = true
		}
		if wrote {
			envCount++
		}
	}
	return files, envCount
}

func fatal(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, "[pi-ui] 错误: "+format+"\n", a...)
	os.Exit(1)
}

func main() {
	root := uiRoot()
	if keys := loadDotEnv(root); len(keys) > 0 {
		fmt.Printf("[pi-ui] 已从 .env 加载 %d 个变量（值不回显）: %s\n", len(keys), strings.Join(keys, ", "))
	}
	plat, err := platformDir()
	if err != nil {
		fatal("%v", err)
	}
	ext := ".sh"
	if runtime.GOOS == "windows" {
		ext = ".cmd"
	}

	envs, skipped := scanEnvs(root, plat, ext)
	if files, envCount := syncResources(root, plat, envs); files > 0 {
		fmt.Printf("[pi-ui] 已从 resource\\%s\\ 同步 %d 个文件到 %d 个环境的 agent bin\\（pi / omp 不再联网下载 fd / rg）\n",
			plat, files, envCount)
	}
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
