package main

// 交互式向导：以 my-pis 为根目录统一管理多个 pi / oh-my-pi 启动环境。
// 启动之初先二选一 agent 类型（pi / oh-my-pi），本次会话固定；
// 环境按类型归类到对应根目录（与其全局配置目录约定对应）:
//   my-pis/
//   ├── models/           共享模型库 (model_*.toml，两类 agent 通用)
//   ├── .pi/              pi 环境工程根目录
//   │   └── <env>/        一个 pi 启动工程（如 test-15b）
//   │       ├── .pi-setup/    该环境的配置信息 (setup.toml + 模型快照)
//   │       └── {win,mac,linux}/  各平台一键运行产物（runpi* + .pi-agent）
//   └── .omp/             oh-my-pi 环境工程根目录
//       └── <env>/        一个 omp 启动工程（产物 runomp* + .omp-agent）

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var stdin = bufio.NewReader(os.Stdin)

func ask(prompt string) string {
	fmt.Print(prompt)
	line, err := stdin.ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		fmt.Println("\n[向导] 输入结束，退出")
		os.Exit(0)
	}
	return strings.TrimSpace(line)
}

func askOr(prompt, def string) string {
	if v := ask(prompt); v != "" {
		return v
	}
	return def
}

func yesNo(prompt string, def bool) bool {
	v := strings.ToLower(ask(prompt))
	if v == "" {
		return def
	}
	return v == "y" || v == "yes"
}

// parseSelection 解析 "1,3-5" 形式的序号选择（升序去重）
func parseSelection(s string, max int) []int {
	seen := map[int]bool{}
	var out []int
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		lo, hi := part, part
		if i := strings.Index(part, "-"); i > 0 {
			lo, hi = part[:i], part[i+1:]
		}
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		b, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 != nil || err2 != nil || a < 1 || b < a || b > max {
			continue
		}
		for n := a; n <= b; n++ {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Ints(out)
	return out
}

func printLibrary(modelsDir string, lib []Model) {
	fmt.Printf("\n共享模型库 (%s, model_*.toml):\n", filepath.ToSlash(modelsDir))
	for i, m := range lib {
		key := "无apiKey"
		if m.APIKeyEnv {
			key = "env:" + m.APIKey
		} else if m.APIKey != "" {
			key = "含apiKey"
		}
		fmt.Printf("  %d) %-20s %-28s %s [%s]\n", i+1, m.Full(), m.BaseURL, key, m.Name)
	}
}

func chooseModels(modelsDir string, lib []Model) []Model {
	printLibrary(modelsDir, lib)
	for {
		sel := parseSelection(ask("选择要纳入的模型序号(逗号/区间, 如 1,3-4): "), len(lib))
		if len(sel) > 0 {
			var chosen []Model
			for _, n := range sel {
				chosen = append(chosen, lib[n-1])
			}
			return chosen
		}
		fmt.Println("  (没有有效选择，请重输)")
	}
}

func chooseDefault(chosen []Model) Model {
	if len(chosen) == 1 {
		return chosen[0]
	}
	fmt.Println("\n缺省模型:")
	for i, m := range chosen {
		fmt.Printf("  %d) %s\n", i+1, m.Full())
	}
	for {
		n, err := strconv.Atoi(askOr("选择缺省模型序号 [1]: ", "1"))
		if err == nil && n >= 1 && n <= len(chosen) {
			return chosen[n-1]
		}
		fmt.Println("  (无效序号，请重输)")
	}
}

// platformsToInput 把平台列表转成序号串
func platformsToInput(ps []string) string {
	order := map[string]string{"win": "1", "linux": "2", "mac": "3"}
	var nums []string
	for _, want := range targetOrder {
		for _, p := range ps {
			if p == want {
				nums = append(nums, order[want])
				break
			}
		}
	}
	return strings.Join(nums, ",")
}

// parsePlatformsInput 解析平台序号输入；空输入沿用 def
func parsePlatformsInput(input string, def []string) []string {
	if strings.TrimSpace(input) == "" {
		input = platformsToInput(def)
	}
	names := map[string]string{"1": "win", "2": "linux", "3": "mac",
		"win": "win", "linux": "linux", "mac": "mac"}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(input, ",") {
		if name := names[strings.TrimSpace(strings.ToLower(part))]; name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		out = def
	}
	if len(out) == 0 {
		out = []string{"win", "linux", "mac"}
	}
	return out
}

func choosePlatforms(def []string, a AgentDef) []string {
	fmt.Println("\n目标平台 (产物落在 <环境>\\ 平台子目录):")
	for i, name := range targetOrder {
		t := targets[name]
		ext := ".sh"
		if t.Name == "win" {
			ext = ".cmd"
		}
		fmt.Printf("  %d) %-5s %-8s → <环境>\\%s\\  (%s / %s)\n",
			i+1, name, t.Desc, t.Dir, a.ScriptBase+ext, a.ScriptBase+"-loc"+ext)
	}
	d := platformsToInput(def)
	if d == "" {
		d = "1,2,3"
	}
	for {
		out := parsePlatformsInput(askOr(fmt.Sprintf("选择平台序号(可多个,逗号分隔) [%s]: ", d), d), nil)
		if len(out) > 0 {
			return out
		}
	}
}

// validEnvName 环境名只能是字母/数字/-/_/.（防止路径注入）
func validEnvName(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '-' || r == '_' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}

func askEnvName(myPisDir, agent string) string {
	for {
		name := ask("环境名称(如 test-15b): ")
		if !validEnvName(name) {
			fmt.Println("  (只允许字母/数字/-/_/.)")
			continue
		}
		if _, err := os.Stat(setupPath(filepath.Join(envRoot(myPisDir, agent), name))); err == nil {
			if !yesNo(fmt.Sprintf("%s 已存在环境定义，覆盖其配置与产物? (y/N): ", name), false) {
				continue
			}
		}
		return name
	}
}

func doGenerate(myPisDir, envName string, chosen []Model, proj *Project) {
	// proj.Default 与所选模型不符时回退为第一个
	if _, ok := findModel(chosen, proj.Default); !ok {
		proj.Default = chosen[0].Full()
	}
	proj.Name = envName
	proj.Models = nil
	for _, m := range chosen {
		proj.Models = append(proj.Models, m.Full())
	}
	// 环境按类型归类: pi → <my-pis>/.pi/<name>，oh-my-pi → <my-pis>/.omp/<name>
	envDir := envRoot(myPisDir, proj.Agent)
	if err := os.MkdirAll(envDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "[向导] 错误: 无法创建环境根目录 %s: %v\n", filepath.ToSlash(envDir), err)
		return
	}
	envDir = filepath.Join(envDir, envName)
	if err := saveSnapshot(envDir, chosen); err != nil {
		fmt.Fprintf(os.Stderr, "[向导] 警告: 模型快照写入失败: %v\n", err)
	}
	written, err := generateAll(envDir, chosen, proj)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[向导] 错误: 生成失败: %v\n", err)
		return
	}
	if err := saveSetup(envDir, proj); err != nil {
		fmt.Fprintf(os.Stderr, "[向导] 错误: 无法保存 %s: %v\n", setupPath(envDir), err)
		return
	}
	fmt.Println("\n[向导] 已生成:")
	for _, w := range written {
		fmt.Printf("  %s\n", filepath.ToSlash(w))
	}
	fmt.Printf("[向导] 配置信息已保存: %s（下次「打开环境」即可编辑）\n",
		filepath.ToSlash(filepath.Join(setupDirName, setupFile)))
	fmt.Printf("[向导] 把 <环境>\\<平台>\\ 整个目录拷到目标机器，运行其中的 %s 即可。\n", agentDef(proj.Agent).ScriptBase)
}

// ensureLibrary 保证共享模型库可用；为空时引导生成示例（库固定在 exe 所在目录 models/ 下）
func ensureLibrary(modelsDir string) []Model {
	lib := loadModelLibrary(modelsDir)
	if len(lib) > 0 {
		return lib
	}
	fmt.Printf("\n%s 下没有可用模型（需要 model_*.toml，一个文件一个模型）。\n", filepath.ToSlash(modelsDir))
	if yesNo("生成示例 model_minicpm5.toml (openbmb/MiniCPM5-15B-A2.5B)? (Y/n): ", true) {
		if err := writeExampleModel(modelsDir); err != nil {
			fmt.Fprintf(os.Stderr, "[向导] 错误: 无法写入示例: %v\n", err)
			return nil
		}
		fmt.Printf("[向导] 已写入 %s，apiKey 缺省引用环境变量 OPEN_BMB_API_KEY（运行前请设置）；也可改成带引号的明文，安全性由你自己控制。\n",
			filepath.ToSlash(filepath.Join(modelsDir, "model_minicpm5.toml")))
		return loadModelLibrary(modelsDir)
	}
	return nil
}

// chooseAgent 向导启动时的强制二选一：本次会话只管理一种 agent 类型的环境。
// 不提供"两者都要"的选项；如需操作另一类型，退出后重新运行向导再选。
func chooseAgent() string {
	fmt.Println("\n选择要管理的 agent（二选一，本次会话固定）:")
	for i, k := range agentOrder {
		d := agentDefs[k]
		fmt.Printf("  %d) %-9s 命令 %-4s 产物配置 %-10s (%s)\n",
			i+1, d.Label, d.Cmd, d.AgentDirName, d.Package)
	}
	for {
		n, err := strconv.Atoi(askOr("选择 [1]: ", "1"))
		if err == nil && n >= 1 && n <= len(agentOrder) {
			return agentOrder[n-1]
		}
		fmt.Println("  (无效序号，请重输)")
	}
}

func printEnvList(myPisDir string, agent string) []string {
	envs := listEnvs(myPisDir, agent)
	if len(envs) == 0 {
		fmt.Printf("\n(%s 下还没有环境工程——主菜单选 1 新建)\n",
			filepath.ToSlash(envRoot(myPisDir, agent)))
		return nil
	}
	fmt.Printf("\n环境工程 (%s, 位于 %s):\n",
		agentDef(agent).Label, filepath.ToSlash(envRoot(myPisDir, agent)))
	for i, e := range envs {
		fmt.Printf("  %d) %s\n", i+1, e)
	}
	return envs
}

func flowNew(myPisDir, modelsDir, agent string) {
	name := askEnvName(myPisDir, agent)
	lib := ensureLibrary(modelsDir)
	if len(lib) == 0 {
		fmt.Println("[向导] 没有可用模型，返回主菜单。")
		return
	}
	chosen := chooseModels(modelsDir, lib)
	def := chooseDefault(chosen)
	a := agentDef(agent)
	platforms := choosePlatforms(nil, a)
	proj := &Project{Agent: agent, Name: name, Default: def.Full(), Platforms: platforms}
	doGenerate(myPisDir, name, chosen, proj)
}

func flowOpen(myPisDir, modelsDir, agent string) {
	envs := printEnvList(myPisDir, agent)
	if len(envs) == 0 {
		return
	}
	var envName string
	for {
		n, err := strconv.Atoi(askOr(fmt.Sprintf("打开哪个环境 [1]: "), "1"))
		if err == nil && n >= 1 && n <= len(envs) {
			envName = envs[n-1]
			break
		}
		fmt.Println("  (无效序号，请重输)")
	}
	envDir := filepath.Join(envRoot(myPisDir, agent), envName)
	proj, err := loadSetup(envDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[向导] 错误: 读取 %s 失败: %v\n", setupPath(envDir), err)
		return
	}
	lib := loadModelLibrary(modelsDir)
	if len(lib) == 0 {
		fmt.Printf("[向导] %s 为空，无法解析环境定义。\n", filepath.ToSlash(modelsDir))
		return
	}

	fmt.Printf("\n环境 %s 的配置信息:\n", envName)
	fmt.Printf("  agent 类型: %s（命令 %s）\n", agentDef(proj.Agent).Label, agentDef(proj.Agent).Cmd)
	fmt.Printf("  缺省模型: %s\n", proj.Default)
	fmt.Printf("  纳入模型: %s\n", strings.Join(proj.Models, ", "))
	fmt.Printf("  目标平台: %s\n", strings.Join(proj.Platforms, ", "))

	// 解析引用，失效的剔除并警告
	var chosenModels []Model
	var missing []string
	for _, full := range proj.Models {
		if m, ok := findModel(lib, full); ok {
			chosenModels = append(chosenModels, m)
		} else {
			missing = append(missing, full)
		}
	}
	if len(missing) > 0 {
		fmt.Printf("  [警告] 以下引用在共享库 models/ 里已不存在: %s\n", strings.Join(missing, ", "))
	}
	if len(chosenModels) == 0 || yesNo("\n重新选择模型? (y/N): ", false) {
		chosenModels = chooseModels(modelsDir, lib)
	}
	if len(chosenModels) == 0 {
		fmt.Println("[向导] 没有模型，返回主菜单。")
		return
	}
	if yesNo("重新选择缺省模型? (y/N): ", false) {
		proj.Default = chooseDefault(chosenModels).Full()
	}

	// 导入必须指定目标平台（回车沿用上次的选择）
	platforms := choosePlatforms(proj.Platforms, agentDef(proj.Agent))
	proj.Platforms = platforms
	doGenerate(myPisDir, envName, chosenModels, proj)
}

func runWizard(myPisDir, modelsDir string) {
	fmt.Println("════════════════════════════════════════════════")
	fmt.Println(" pi_loc_env_wizard —— my-pis 统一管理向导")
	fmt.Println("════════════════════════════════════════════════")
	// 执行向导之初的二选一：只能 pi 或 oh-my-pi，本次会话固定
	agent := chooseAgent()
	a := agentDef(agent)
	fmt.Printf("\n[向导] 本次会话只管理 %s 环境；如需另一类型，退出后重新运行向导再选。\n", a.Label)
	for {
		fmt.Printf("\nmy-pis 根目录: %s   agent: %s\n", filepath.ToSlash(myPisDir), a.Label)
		fmt.Printf("环境工程目录: %s\n", filepath.ToSlash(envRoot(myPisDir, agent)))
		fmt.Printf("共享模型库: %s (exe 所在目录，与环境工程目录解耦)\n", filepath.ToSlash(modelsDir))
		fmt.Printf("  1) 新建环境 (在 %s\\ 下创建一个 %s 启动工程)\n", a.EnvRootName, a.Cmd)
		fmt.Println("  2) 打开环境 (编辑已有工程并重新生成)")
		fmt.Println("  3) 列出环境")
		fmt.Println("  q) 退出")
		switch strings.ToLower(askOr("选择 [1]: ", "1")) {
		case "1":
			flowNew(myPisDir, modelsDir, agent)
		case "2":
			flowOpen(myPisDir, modelsDir, agent)
		case "3":
			printEnvList(myPisDir, agent)
		case "q", "quit":
			return
		}
	}
}
