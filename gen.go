package main

// 按 目标平台 生成可拷走即用的运行环境：
//   out/win/   runpi.cmd (CRLF) + .pi-agent/{models.json,settings.json} + README.txt
//   out/linux/ runpi.sh  (LF,  可执行) + .pi-agent/{...} + README.txt
// 生成是纯静态的，与向导自身运行的平台无关——在 Linux 上也能生成 Windows 可用的产物。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 目标平台定义：目录名 / 启动脚本 / 说明
// 产物落在环境工程目录下: <my-pis>/<env>/{win,mac,linux}/
type target struct {
	Name string // win / linux / mac
	Dir  string // 环境工程下的子目录名
	Desc string
}

var targets = map[string]target{
	"win":   {Name: "win", Dir: "win", Desc: "Windows (runpi.cmd)"},
	"linux": {Name: "linux", Dir: "linux", Desc: "Linux (runpi.sh)"},
	"mac":   {Name: "mac", Dir: "mac", Desc: "macOS (runpi.sh)"},
}

// targetOrder 固定展示/遍历顺序（map 遍历无序）
var targetOrder = []string{"win", "linux", "mac"}

// pi 进程内要清掉的其他 provider 密钥（与 mpi 同一套）
var piKeys = []string{
	"DEEPSEEK_API_KEY", "ZHIPU_API_KEY", "ANTHROPIC_API_KEY",
	"OPENAI_API_KEY", "GOOGLE_API_KEY", "GEMINI_API_KEY",
	"OPENROUTER_API_KEY", "GROQ_API_KEY", "MISTRAL_API_KEY",
	"XAI_API_KEY", "MOONSHOT_API_KEY", "DASHSCOPE_API_KEY",
}

// --- models.json / settings.json 生成（pi 只认 JSON） ---

type provGroup struct {
	Provider string
	BaseURL  string
	APIKey   string
	API      string
	Models   []Model
}

func groupByProvider(models []Model) []provGroup {
	var groups []provGroup
	idx := map[string]int{}
	for _, m := range models {
		if i, ok := idx[m.Provider]; ok {
			groups[i].Models = append(groups[i].Models, m)
			continue
		}
		idx[m.Provider] = len(groups)
		groups = append(groups, provGroup{
			Provider: m.Provider, BaseURL: m.BaseURL,
			APIKey: m.APIKey, API: m.API, Models: []Model{m},
		})
	}
	return groups
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func buildPIModelsJSON(models []Model) []byte {
	var b bytes.Buffer
	b.WriteString("{\n  \"providers\": {\n")
	groups := groupByProvider(models)
	for gi, g := range groups {
		fmt.Fprintf(&b, "    %s: {\n", js(g.Provider))
		fmt.Fprintf(&b, "      \"name\": %s,\n", js(g.Provider))
		fmt.Fprintf(&b, "      \"baseUrl\": %s,\n", js(g.BaseURL))
		fmt.Fprintf(&b, "      \"api\": %s,\n", js(g.API))
		fmt.Fprintf(&b, "      \"apiKey\": %s,\n", js(g.APIKey))
		b.WriteString("      \"compat\": {\n        \"supportsDeveloperRole\": false\n      },\n")
		b.WriteString("      \"models\": [\n")
		for mi, m := range g.Models {
			b.WriteString("        {\n")
			fmt.Fprintf(&b, "          \"id\": %s,\n", js(m.ID))
			fmt.Fprintf(&b, "          \"name\": %s,\n", js(m.Name))
			fmt.Fprintf(&b, "          \"reasoning\": %t,\n", m.Reasoning)
			fmt.Fprintf(&b, "          \"input\": %s,\n", js(m.Input))
			fmt.Fprintf(&b, "          \"contextWindow\": %d,\n", m.ContextWindow)
			fmt.Fprintf(&b, "          \"maxTokens\": %d,\n", m.MaxTokens)
			b.WriteString("          \"cost\": { \"input\": 0, \"output\": 0, \"cacheRead\": 0, \"cacheWrite\": 0 }\n")
			b.WriteString("        }")
			if mi < len(g.Models)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString("      ]\n    }")
		if gi < len(groups)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("  }\n}\n")
	return b.Bytes()
}

func buildPISettingsJSON(def Model) []byte {
	return []byte(fmt.Sprintf(`{
  "defaultModel": %s,
  "defaultProvider": %s,
  "defaultThinkingLevel": "low",
  "theme": "dark",
  "quietStartup": true
}
`, js(def.ID), js(def.Provider)))
}

// --- 一键启动脚本生成 ---

func providerGlobs(models []Model) string {
	seen := map[string]bool{}
	var globs []string
	for _, m := range models {
		if !seen[m.Provider] {
			seen[m.Provider] = true
			globs = append(globs, m.Provider+"/*")
		}
	}
	return strings.Join(globs, ",")
}

func renderRunpiCMD(def Model, models []Model) []byte {
	var b strings.Builder
	b.WriteString("@echo off\n")
	// 中文系统 cmd 默认 GBK(CP936) 解码批处理文件；必须在任何中文出现之前
	// 切到 UTF-8 代码页，否则后面的中文注释/标题会乱码（chcp 行本身是纯 ASCII）
	b.WriteString("chcp 65001 >nul\n")
	b.WriteString("setlocal\n")
	fmt.Fprintf(&b, "title pi - %s (%s)\n", def.Name, def.Provider)
	b.WriteString("\nrem ============================================================\n")
	b.WriteString("rem  由 pi_loc_env_wizard 生成 —— 一键运行 pi (Windows)\n")
	b.WriteString("rem  - 工作目录 = 启动目录（本脚本从不 cd）\n")
	b.WriteString("rem  - 配置钉在本脚本旁的 .pi-agent\\，只影响本目录，全局零改动\n")
	b.WriteString("rem  - 其余参数原样透传给 pi\n")
	b.WriteString("rem ============================================================\n\n")
	b.WriteString("set \"PI_CODING_AGENT_DIR=%~dp0.pi-agent\"\n\n")
	b.WriteString("rem ---- 清除其他 provider 密钥（仅本进程，系统环境变量不变） ----\n")
	for _, k := range piKeys {
		fmt.Fprintf(&b, "set \"%s=\"\n", k)
	}
	fmt.Fprintf(&b, "\npi --model %s --models \"%s\" %%*\n", def.Full(), providerGlobs(models))
	b.WriteString("\nendlocal\n")
	// Windows 批处理必须 CRLF
	return []byte(strings.ReplaceAll(b.String(), "\n", "\r\n"))
}

func renderRunpiSH(def Model, models []Model) []byte {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n")
	b.WriteString("# 由 pi_loc_env_wizard 生成 —— 一键运行 pi (Linux / macOS / Git Bash)\n")
	b.WriteString("# - 工作目录 = 启动目录（本脚本从不 cd）\n")
	b.WriteString("# - 配置钉在本脚本旁的 .pi-agent/，只影响本目录，全局零改动\n")
	b.WriteString("# - 其余参数原样透传给 pi\n\n")
	b.WriteString("SCRIPT_DIR=\"$(cd \"$(dirname \"${BASH_SOURCE[0]:-$0}\")\" && pwd)\"\n")
	b.WriteString("export PI_CODING_AGENT_DIR=\"$SCRIPT_DIR/.pi-agent\"\n\n")
	b.WriteString("# ---- 清除其他 provider 密钥（仅本进程，unset 是真删除） ----\n")
	fmt.Fprintf(&b, "unset %s\n\n", strings.Join(piKeys, " "))
	fmt.Fprintf(&b, "exec pi --model %s --models \"%s\" \"$@\"\n", def.Full(), providerGlobs(models))
	return []byte(b.String())
}

// renderRunpiLocCMD / renderRunpiLocSH: 纯隔离启动脚本 —— 只设置隔离路径，
// 不预置 --model/--models，pi 的全部参数与子命令原样透传。
// 适合 pi config / pi install <源> / pi list 等不能带预置参数的命令形态。

func renderRunpiLocCMD() []byte {
	var b strings.Builder
	b.WriteString("@echo off\n")
	b.WriteString("chcp 65001 >nul\n")
	b.WriteString("setlocal\n")
	b.WriteString("title pi (loc - 不预置模型)\n")
	b.WriteString("\nrem ============================================================\n")
	b.WriteString("rem  由 pi_loc_env_wizard 生成 —— 本地隔离运行 pi (Windows)\n")
	b.WriteString("rem  与 runpi.cmd 的区别: 只设置隔离路径，不预置模型，\n")
	b.WriteString("rem  pi 的全部参数与子命令原样透传 (pi config / pi install / pi list 等)\n")
	b.WriteString("rem ============================================================\n\n")
	b.WriteString("set \"PI_CODING_AGENT_DIR=%~dp0.pi-agent\"\n\n")
	b.WriteString("rem ---- 清除其他 provider 密钥（仅本进程，系统环境变量不变） ----\n")
	for _, k := range piKeys {
		fmt.Fprintf(&b, "set \"%s=\"\n", k)
	}
	b.WriteString("\npi %*\n")
	b.WriteString("\nendlocal\n")
	// Windows 批处理必须 CRLF
	return []byte(strings.ReplaceAll(b.String(), "\n", "\r\n"))
}

func renderRunpiLocSH() []byte {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n")
	b.WriteString("# 由 pi_loc_env_wizard 生成 —— 本地隔离运行 pi (Linux / macOS / Git Bash)\n")
	b.WriteString("# 与 runpi.sh 的区别: 只设置隔离路径，不预置模型，\n")
	b.WriteString("# pi 的全部参数与子命令原样透传 (pi config / pi install / pi list 等)\n\n")
	b.WriteString("SCRIPT_DIR=\"$(cd \"$(dirname \"${BASH_SOURCE[0]:-$0}\")\" && pwd)\"\n")
	b.WriteString("export PI_CODING_AGENT_DIR=\"$SCRIPT_DIR/.pi-agent\"\n\n")
	b.WriteString("# ---- 清除其他 provider 密钥（仅本进程，unset 是真删除） ----\n")
	fmt.Fprintf(&b, "unset %s\n\n", strings.Join(piKeys, " "))
	b.WriteString("exec pi \"$@\"\n")
	return []byte(b.String())
}

func renderOutReadme(def Model, t target) []byte {
	mainScript, locScript := "runpi.cmd", "runpi-loc.cmd"
	if t.Name != "win" {
		mainScript, locScript = "runpi.sh", "runpi-loc.sh"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "pi 隔离运行环境（目标平台: %s）\n", t.Desc)
	fmt.Fprintf(&b, "=====================================\n\n")
	fmt.Fprintf(&b, "缺省模型: %s\n可用模型: 见 .pi-agent 里的模型定义\n\n", def.Full())
	fmt.Fprintf(&b, "用法: 把整个目录拷到目标机器任意位置。\n\n")
	fmt.Fprintf(&b, "%-14s 一键运行: 预置缺省模型，其余参数原样透传\n", mainScript)
	fmt.Fprintf(&b, "%-14s 纯隔离启动: 不预置模型，pi 的全部参数/子命令原样透传\n", locScript)
	fmt.Fprintf(&b, "               (适合 pi config / pi install <源> / pi list 等命令形态)\n\n")
	fmt.Fprintf(&b, "示例:\n")
	fmt.Fprintf(&b, "  %s                    交互 TUI（缺省模型）\n", mainScript)
	fmt.Fprintf(&b, "  %s -p \"问题\"         一次性问答\n", mainScript)
	fmt.Fprintf(&b, "  %s --list-models     列出可用模型\n", mainScript)
	fmt.Fprintf(&b, "  %s --thinking high -p \"问题\"\n", mainScript)
	fmt.Fprintf(&b, "  %s list              查看已装扩展（无预置参数）\n", locScript)
	fmt.Fprintf(&b, "  %s config            打开扩展配置 TUI（无预置参数）\n\n", locScript)
	b.WriteString("前置条件: 目标机器已安装 pi 并在 PATH 中\n")
	b.WriteString("         (bun install -g @earendil-works/pi-coding-agent)\n\n")
	b.WriteString("隔离保证: 运行只影响本目录（配置/会话都在 .pi-agent 里），\n")
	b.WriteString("         不读写全局 ~/.pi/agent，不修改系统环境变量；\n")
	b.WriteString("         你在其他场合使用的 pi 完全不受影响。\n")
	return []byte(b.String())
}

// generateAll 为 proj.Platforms 里的每个平台生成产物到 <envDir>/<平台>/，返回相对路径列表
func generateAll(envDir string, models []Model, proj *Project) ([]string, error) {
	def, ok := findModel(models, proj.Default)
	if !ok {
		if len(models) == 0 {
			return nil, fmt.Errorf("模型库为空")
		}
		def = models[0]
		proj.Default = def.Full()
	}
	var written []string
	for _, p := range proj.Platforms {
		t, ok := targets[p]
		if !ok {
			return nil, fmt.Errorf("未知平台 %q（只支持 win / linux / mac）", p)
		}
		outDir := filepath.Join(envDir, t.Dir)
		agentDir := filepath.Join(outDir, ".pi-agent")
		if err := os.MkdirAll(agentDir, 0o755); err != nil {
			return nil, err
		}
		var script, locScript string
		var data, locData []byte
		var perm, locPerm os.FileMode = 0o644, 0o644
		if t.Name == "win" {
			script, data = "runpi.cmd", renderRunpiCMD(def, models)
			locScript, locData = "runpi-loc.cmd", renderRunpiLocCMD()
		} else {
			script, data, perm = "runpi.sh", renderRunpiSH(def, models), 0o755
			locScript, locData, locPerm = "runpi-loc.sh", renderRunpiLocSH(), 0o755
		}
		writes := []struct {
			name string
			data []byte
			perm os.FileMode
		}{
			{script, data, perm},
			{locScript, locData, locPerm},
			{filepath.Join(".pi-agent", "models.json"), buildPIModelsJSON(models), 0o644},
			{filepath.Join(".pi-agent", "settings.json"), buildPISettingsJSON(def), 0o644},
			{"README.txt", renderOutReadme(def, t), 0o644},
		}
		for _, w := range writes {
			path := filepath.Join(outDir, w.name)
			if err := os.WriteFile(path, w.data, w.perm); err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(envDir, path)
			if err != nil {
				rel = path
			}
			written = append(written, rel)
		}
	}
	return written, nil
}

func findModel(models []Model, full string) (Model, bool) {
	for _, m := range models {
		if m.Full() == full {
			return m, true
		}
	}
	return Model{}, false
}
