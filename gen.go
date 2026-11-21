package main

// 按目标平台 + agent 类型（向导启动时二选一: pi / oh-my-pi）生成可拷走即用的运行环境：
//   out/win/   runpi.cmd (CRLF) / runomp.cmd + .pi-agent\ 或 .omp-agent\ + README.txt
//   out/linux/ runpi.sh (LF, 可执行) / runomp.sh + .pi-agent/ 或 .omp-agent/ + README.txt
// 生成是纯静态的，与向导自身运行的平台无关——在 Linux 上也能生成 Windows 可用的产物。
//
// 两类 agent 的差异：
//   pi        命令 pi ，配置 .pi-agent/{models.json,settings.json}（JSON），
//             --models 接 glob（如 "openbmb/*"）
//   oh-my-pi  命令 omp，配置 .omp-agent/{models.yml,config.yml}（YAML），
//             --models 接逗号分隔的 provider/id 列表（非 glob）
// 隔离机制两者一致：PI_CODING_AGENT_DIR 在 pi 与 omp 中含义相同。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 目标平台定义：目录名 / 说明
// 产物落在环境工程目录下: <my-pis>/<env>/{win,mac,linux}/
type target struct {
	Name string // win / linux / mac
	Dir  string // 环境工程下的子目录名
	Desc string
}

var targets = map[string]target{
	"win":   {Name: "win", Dir: "win", Desc: "Windows"},
	"linux": {Name: "linux", Dir: "linux", Desc: "Linux"},
	"mac":   {Name: "mac", Dir: "mac", Desc: "macOS"},
}

// targetOrder 固定展示/遍历顺序（map 遍历无序）
var targetOrder = []string{"win", "linux", "mac"}

// pi / omp 进程内要清掉的其他 provider 密钥（与 mpi 同一套）
var piKeys = []string{
	"DEEPSEEK_API_KEY", "ZHIPU_API_KEY", "ANTHROPIC_API_KEY",
	"OPENAI_API_KEY", "GOOGLE_API_KEY", "GEMINI_API_KEY",
	"OPENROUTER_API_KEY", "GROQ_API_KEY", "MISTRAL_API_KEY",
	"XAI_API_KEY", "MOONSHOT_API_KEY", "DASHSCOPE_API_KEY",
}

// --- pi: models.json / settings.json 生成（pi 只认 JSON） ---

type provGroup struct {
	Provider  string
	BaseURL   string
	APIKey    string
	APIKeyEnv bool
	API       string
	Models    []Model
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
			APIKey: m.APIKey, APIKeyEnv: m.APIKeyEnv, API: m.API, Models: []Model{m},
		})
	}
	return groups
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// apiKeyEnvNames 本次生成中所有"apiKey 用环境变量"的变量名（去重，保持顺序）
func apiKeyEnvNames(models []Model) []string {
	seen := map[string]bool{}
	var names []string
	for _, m := range models {
		if m.APIKeyEnv && m.APIKey != "" && !seen[m.APIKey] {
			seen[m.APIKey] = true
			names = append(names, m.APIKey)
		}
	}
	return names
}

// envWarnCMD / envWarnSH 生成"缺环境变量"警告语句（输出到 stderr）。
// apiKey 走环境变量时，pi 侧缺变量会把模型标记为不可用（报错清晰），
// omp 侧则静默回退为字面量、实际请求才 401 —— 启动前提前提醒兜住这两种情形。
// 变量名已按 [A-Za-z_][A-Za-z0-9_]* 校验，.cmd 里的这些行天然纯 ASCII。
func envWarnCMD(names []string) string {
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "if not defined %s echo [WARN] env var %s not set: model auth will fail 1>&2\n", n, n)
	}
	return b.String()
}

func envWarnSH(names []string) string {
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "if [ -z \"${%s:-}\" ]; then echo \"[WARN] env var %s not set: model auth will fail\" >&2; fi\n", n, n)
	}
	return b.String()
}

// buildPIModelsJSON 里 pi 的 apiKey 值: 环境变量约定 "$NAME"（pi 支持 $VAR/${VAR} 插值），明文原样
func piAPIKey(g provGroup) string {
	if g.APIKeyEnv {
		return "$" + g.APIKey
	}
	return g.APIKey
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
		fmt.Fprintf(&b, "      \"apiKey\": %s,\n", js(piAPIKey(g)))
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

// --- oh-my-pi: models.yml / config.yml 生成（omp 只认 YAML） ---
// models.yml 的 provider/models 字段与 pi 的 models.json 同义；
// 缺省 cost 时 omp 按零费率处理，故不写。
// apiKey 环境变量约定: omp 把整个值先按环境变量名查找、未命中回退为字面量，
// 因此裸变量名（不带 $ 前缀）即引用；明文 key 原样输出。

// yamlPlainOK 判断字符串能否作为 YAML plain scalar 直接输出
// （plain 标量不能有前后空白、不能含 " #" 或 ": "、不能以 ':' 结尾、
//
//	首字符不能是 YAML 指示符、也不能被误读成布尔/数字/null）
func yamlPlainOK(s string) bool {
	if s == "" || s != strings.TrimSpace(s) ||
		strings.Contains(s, " #") || strings.Contains(s, ": ") || strings.HasSuffix(s, ":") {
		return false
	}
	switch strings.ToLower(s) {
	case "true", "false", "yes", "no", "on", "off", "null", "~":
		return false
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return false
	}
	switch s[0] {
	case '-', '?', ':', ',', '[', ']', '{', '}', '#', '&', '*', '!', '|', '>', '\'', '"', '%', '@', '`':
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		// ASCII 安全字符 + 非 ASCII 可打印字符（中文等直接输出，保证可读性）
		if c < 0x20 || c == 0x7f {
			return false
		}
		if c < 0x80 && !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			c == '-' || c == '_' || c == '.' || c == '/' || c == ':' || c == '@' ||
			c == '+' || c == '~' || c == ' ') {
			return false
		}
	}
	return true
}

// yamlStr 把字符串写成 YAML 标量：安全时直接输出，否则双引号转义
// （strconv.Quote 的转义形式 \n/\t/\x../u../U../\"/\\ 均为合法 YAML 双引号标量转义）
func yamlStr(s string) string {
	if yamlPlainOK(s) {
		return s
	}
	return strconv.Quote(s)
}

func yamlList(ss []string) string {
	parts := make([]string, len(ss))
	for i, s := range ss {
		parts[i] = yamlStr(s)
	}
	return strings.Join(parts, ", ")
}

func buildOMPModelsYML(models []Model) []byte {
	var b bytes.Buffer
	b.WriteString("# models.yml —— 由 pi_loc_env_wizard 生成（oh-my-pi 自定义模型库）\n")
	b.WriteString("providers:\n")
	for _, g := range groupByProvider(models) {
		fmt.Fprintf(&b, "  %s:\n", yamlStr(g.Provider))
		fmt.Fprintf(&b, "    baseUrl: %s\n", yamlStr(g.BaseURL))
		fmt.Fprintf(&b, "    api: %s\n", yamlStr(g.API))
		fmt.Fprintf(&b, "    apiKey: %s\n", yamlStr(g.APIKey))
		b.WriteString("    models:\n")
		for _, m := range g.Models {
			fmt.Fprintf(&b, "      - id: %s\n", yamlStr(m.ID))
			fmt.Fprintf(&b, "        name: %s\n", yamlStr(m.Name))
			fmt.Fprintf(&b, "        reasoning: %t\n", m.Reasoning)
			fmt.Fprintf(&b, "        input: [%s]\n", yamlList(m.Input))
			fmt.Fprintf(&b, "        contextWindow: %d\n", m.ContextWindow)
			fmt.Fprintf(&b, "        maxTokens: %d\n", m.MaxTokens)
		}
	}
	return b.Bytes()
}

func buildOMPConfigYML(def Model) []byte {
	var b bytes.Buffer
	b.WriteString("# config.yml —— 由 pi_loc_env_wizard 生成（oh-my-pi 缺省模型角色）\n")
	fmt.Fprintf(&b, "modelRoles:\n  default: %s\n", yamlStr(def.Full()))
	return b.Bytes()
}

// --- 一键启动脚本生成 ---

// providerGlobs pi 的 --models 是 glob：每个 provider 一个 "provider/*"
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

// modelsFlagValue --models 的参数值：pi 用 glob，omp 用逗号分隔的 provider/id 全名列表
func modelsFlagValue(a AgentDef, models []Model) string {
	if a.Key == "omp" {
		fulls := make([]string, len(models))
		for i, m := range models {
			fulls[i] = m.Full()
		}
		return strings.Join(fulls, ",")
	}
	return providerGlobs(models)
}

// asciiSafe 去掉非 ASCII 字符。cmd 批处理文件必须保持纯 ASCII：
// 中文系统 cmd 默认 GBK 解码批处理，而批处理中途 chcp 65001 切换代码页
// 会让 cmd 的行解析错位，把中文注释行拆成碎片当命令执行（实测 Win11 复现）。
// 因此 .cmd 里一律不写中文；chcp 65001 仅用于让 pi/omp 自身的 UTF-8 输出正常显示。
func asciiSafe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// finishCMD 把 cmd 脚本内容转成 CRLF 并做纯 ASCII 防御检查
func finishCMD(s string) []byte {
	out := strings.ReplaceAll(s, "\n", "\r\n")
	for i := 0; i < len(out); i++ {
		if out[i] >= 0x80 {
			fmt.Fprintf(os.Stderr, "[向导] 警告: 生成的 .cmd 含非 ASCII 字符，cmd 解析可能出错，请检查模型 provider/id 是否为 ASCII\n")
			break
		}
	}
	return []byte(out)
}

func renderRunCMD(a AgentDef, def Model, models []Model, envNames []string) []byte {
	var b strings.Builder
	b.WriteString("@echo off\n")
	b.WriteString("chcp 65001 >nul\n")
	b.WriteString("setlocal\n")
	fmt.Fprintf(&b, "title %s - %s (%s)\n", a.Cmd, asciiSafe(def.Name), asciiSafe(def.Provider))
	b.WriteString("\nrem ============================================================\n")
	fmt.Fprintf(&b, "rem  Generated by pi_loc_env_wizard - run %s (Windows)\n", asciiSafe(a.Label))
	b.WriteString("rem  - Work dir = the dir you launch from (this script never cd's)\n")
	fmt.Fprintf(&b, "rem  - Config pinned to %s\\ next to this script (isolated, no global changes)\n", a.AgentDirName)
	b.WriteString("rem  - All other args are passed through as-is\n")
	b.WriteString("rem ============================================================\n\n")
	b.WriteString("set \"PI_CODING_AGENT_DIR=%~dp0")
	b.WriteString(a.AgentDirName)
	b.WriteString("\"\n\n")
	b.WriteString("rem ---- Clear other provider API keys (this process only, system env untouched) ----\n")
	for _, k := range piKeys {
		fmt.Fprintf(&b, "set \"%s=\"\n", k)
	}
	if len(envNames) > 0 {
		b.WriteString("\nrem ---- Model auth env vars: set them system-wide (setx) or before launch ----\n")
		b.WriteString(envWarnCMD(envNames))
	}
	fmt.Fprintf(&b, "\n%s --model %s --models \"%s\" %%*\n", a.Cmd, def.Full(), modelsFlagValue(a, models))
	b.WriteString("\nendlocal\n")
	return finishCMD(b.String())
}

func renderRunSH(a AgentDef, def Model, models []Model, envNames []string) []byte {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n")
	fmt.Fprintf(&b, "# 由 pi_loc_env_wizard 生成 —— 一键运行 %s (Linux / macOS / Git Bash)\n", a.Label)
	b.WriteString("# - 工作目录 = 启动目录（本脚本从不 cd）\n")
	fmt.Fprintf(&b, "# - 配置钉在本脚本旁的 %s/，只影响本目录，全局零改动\n", a.AgentDirName)
	b.WriteString("# - 其余参数原样透传\n\n")
	b.WriteString("SCRIPT_DIR=\"$(cd \"$(dirname \"${BASH_SOURCE[0]:-$0}\")\" && pwd)\"\n")
	fmt.Fprintf(&b, "export PI_CODING_AGENT_DIR=\"$SCRIPT_DIR/%s\"\n\n", a.AgentDirName)
	b.WriteString("# ---- 清除其他 provider 密钥（仅本进程，unset 是真删除） ----\n")
	fmt.Fprintf(&b, "unset %s\n\n", strings.Join(piKeys, " "))
	if len(envNames) > 0 {
		b.WriteString("# ---- 模型鉴权环境变量提醒：缺变量时 pi 标记模型不可用、omp 请求时才报 401 ----\n")
		b.WriteString(envWarnSH(envNames))
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "exec %s --model %s --models \"%s\" \"$@\"\n",
		a.Cmd, def.Full(), modelsFlagValue(a, models))
	return []byte(b.String())
}

// renderRunLocCMD / renderRunLocSH: 纯隔离启动脚本 —— 只设置隔离路径，
// 不预置 --model/--models，全部参数与子命令原样透传。
// 适合 pi config / omp models / 安装扩展 / 列表类子命令等不能带预置参数的命令形态。

func renderRunLocCMD(a AgentDef, envNames []string) []byte {
	var b strings.Builder
	b.WriteString("@echo off\n")
	b.WriteString("chcp 65001 >nul\n")
	b.WriteString("setlocal\n")
	fmt.Fprintf(&b, "title %s (loc - no default model)\n", a.Cmd)
	b.WriteString("\nrem ============================================================\n")
	fmt.Fprintf(&b, "rem  Generated by pi_loc_env_wizard - run %s isolated (Windows)\n", asciiSafe(a.Label))
	fmt.Fprintf(&b, "rem  Difference from %s.cmd: no preset model, isolated paths only;\n", a.ScriptBase)
	fmt.Fprintf(&b, "rem  all %s args/subcommands pass through (%s config / %s install / %s models ...)\n",
		a.Cmd, a.Cmd, a.Cmd, a.Cmd)
	b.WriteString("rem ============================================================\n\n")
	b.WriteString("set \"PI_CODING_AGENT_DIR=%~dp0")
	b.WriteString(a.AgentDirName)
	b.WriteString("\"\n\n")
	b.WriteString("rem ---- Clear other provider API keys (this process only, system env untouched) ----\n")
	for _, k := range piKeys {
		fmt.Fprintf(&b, "set \"%s=\"\n", k)
	}
	if len(envNames) > 0 {
		b.WriteString("\nrem ---- Model auth env vars: set them system-wide (setx) or before launch ----\n")
		b.WriteString(envWarnCMD(envNames))
	}
	fmt.Fprintf(&b, "\n%s %%*\n", a.Cmd)
	b.WriteString("\nendlocal\n")
	return finishCMD(b.String())
}

func renderRunLocSH(a AgentDef, envNames []string) []byte {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n")
	fmt.Fprintf(&b, "# 由 pi_loc_env_wizard 生成 —— 本地隔离运行 %s (Linux / macOS / Git Bash)\n", a.Label)
	fmt.Fprintf(&b, "# 与 %s.sh 的区别: 只设置隔离路径，不预置模型，\n", a.ScriptBase)
	fmt.Fprintf(&b, "# %s 的全部参数与子命令原样透传 (%s config / %s install / %s models 等)\n",
		a.Cmd, a.Cmd, a.Cmd, a.Cmd)
	b.WriteString("\n")
	b.WriteString("SCRIPT_DIR=\"$(cd \"$(dirname \"${BASH_SOURCE[0]:-$0}\")\" && pwd)\"\n")
	fmt.Fprintf(&b, "export PI_CODING_AGENT_DIR=\"$SCRIPT_DIR/%s\"\n\n", a.AgentDirName)
	b.WriteString("# ---- 清除其他 provider 密钥（仅本进程，unset 是真删除） ----\n")
	fmt.Fprintf(&b, "unset %s\n\n", strings.Join(piKeys, " "))
	if len(envNames) > 0 {
		b.WriteString("# ---- 模型鉴权环境变量提醒：缺变量时 pi 标记模型不可用、omp 请求时才报 401 ----\n")
		b.WriteString(envWarnSH(envNames))
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "exec %s \"$@\"\n", a.Cmd)
	return []byte(b.String())
}

func renderOutReadme(a AgentDef, def Model, t target, envNames []string) []byte {
	ext := ".sh"
	if t.Name == "win" {
		ext = ".cmd"
	}
	mainScript, locScript := a.ScriptBase+ext, a.ScriptBase+"-loc"+ext
	var b strings.Builder
	fmt.Fprintf(&b, "%s 隔离运行环境（目标平台: %s %s）\n", a.Label, t.Desc, mainScript)
	fmt.Fprintf(&b, "=====================================\n\n")
	fmt.Fprintf(&b, "缺省模型: %s\n可用模型: 见 %s 里的模型定义\n\n", def.Full(), a.AgentDirName)
	if len(envNames) > 0 {
		fmt.Fprintf(&b, "模型 apiKey 使用环境变量: %s\n", strings.Join(envNames, ", "))
		b.WriteString("运行前需设置（缺失时 pi 会把模型标记为不可用；omp 会静默回退、实际请求才报 401）:\n")
		b.WriteString("  Windows:       setx 变量名 \"你的key\"  （新开终端生效；当前窗口可用 set 变量名=你的key）\n")
		b.WriteString("  Linux/macOS:   export 变量名=\"你的key\"\n\n")
	}
	fmt.Fprintf(&b, "用法: 把整个目录拷到目标机器任意位置。\n\n")
	fmt.Fprintf(&b, "%-16s 一键运行: 预置缺省模型，其余参数原样透传\n", mainScript)
	fmt.Fprintf(&b, "%-16s 纯隔离启动: 不预置模型，全部参数/子命令原样透传\n", locScript)
	fmt.Fprintf(&b, "               (适合 %s config / %s install / %s models 等命令形态)\n\n",
		a.Cmd, a.Cmd, a.Cmd)
	fmt.Fprintf(&b, "示例:\n")
	fmt.Fprintf(&b, "  %s                    交互 TUI（缺省模型）\n", mainScript)
	fmt.Fprintf(&b, "  %s -p \"问题\"         一次性问答\n", mainScript)
	if a.Key == "omp" {
		fmt.Fprintf(&b, "  %s --thinking high -p \"问题\"\n", mainScript)
		fmt.Fprintf(&b, "  %s models             列出已配模型（无预置参数）\n", locScript)
		fmt.Fprintf(&b, "  %s config path        显示生效配置目录（无预置参数）\n\n", locScript)
	} else {
		fmt.Fprintf(&b, "  %s --list-models     列出可用模型\n", mainScript)
		fmt.Fprintf(&b, "  %s --thinking high -p \"问题\"\n", mainScript)
		fmt.Fprintf(&b, "  %s list              查看已装扩展（无预置参数）\n", locScript)
		fmt.Fprintf(&b, "  %s config            打开扩展配置 TUI（无预置参数）\n\n", locScript)
	}
	fmt.Fprintf(&b, "前置条件: 目标机器已安装 %s 并在 PATH 中\n", a.Label)
	fmt.Fprintf(&b, "         (bun install -g %s)\n\n", a.Package)
	b.WriteString("隔离保证: 运行只影响本目录（配置/会话都在 " + a.AgentDirName + " 里），\n")
	fmt.Fprintf(&b, "         不读写全局 %s，不修改系统环境变量；\n", a.GlobalDir)
	b.WriteString("         你在其他场合使用的 " + a.Cmd + " 完全不受影响。\n")
	return []byte(b.String())
}

// generateAll 为 proj.Platforms 里的每个平台生成产物到 <envDir>/<平台>/，返回相对路径列表
// agent 类型取 proj.Agent（二选一: pi / omp）
func generateAll(envDir string, models []Model, proj *Project) ([]string, error) {
	def, ok := findModel(models, proj.Default)
	if !ok {
		if len(models) == 0 {
			return nil, fmt.Errorf("模型库为空")
		}
		def = models[0]
		proj.Default = def.Full()
	}
	a := agentDef(proj.Agent)
	envNames := apiKeyEnvNames(models)
	var written []string
	for _, p := range proj.Platforms {
		t, ok := targets[p]
		if !ok {
			return nil, fmt.Errorf("未知平台 %q（只支持 win / linux / mac）", p)
		}
		outDir := filepath.Join(envDir, t.Dir)
		agentDir := filepath.Join(outDir, a.AgentDirName)
		if err := os.MkdirAll(agentDir, 0o755); err != nil {
			return nil, err
		}
		var script, locScript string
		var data, locData []byte
		var perm, locPerm os.FileMode = 0o644, 0o644
		var cfgWrites []struct {
			name string
			data []byte
			perm os.FileMode
		}
		if t.Name == "win" {
			script, data = a.ScriptBase+".cmd", renderRunCMD(a, def, models, envNames)
			locScript, locData = a.ScriptBase+"-loc.cmd", renderRunLocCMD(a, envNames)
		} else {
			script, data, perm = a.ScriptBase+".sh", renderRunSH(a, def, models, envNames), 0o755
			locScript, locData, locPerm = a.ScriptBase+"-loc.sh", renderRunLocSH(a, envNames), 0o755
		}
		if a.Key == "omp" {
			cfgWrites = append(cfgWrites,
				struct {
					name string
					data []byte
					perm os.FileMode
				}{filepath.Join(a.AgentDirName, "models.yml"), buildOMPModelsYML(models), 0o644},
				struct {
					name string
					data []byte
					perm os.FileMode
				}{filepath.Join(a.AgentDirName, "config.yml"), buildOMPConfigYML(def), 0o644},
			)
		} else {
			cfgWrites = append(cfgWrites,
				struct {
					name string
					data []byte
					perm os.FileMode
				}{filepath.Join(a.AgentDirName, "models.json"), buildPIModelsJSON(models), 0o644},
				struct {
					name string
					data []byte
					perm os.FileMode
				}{filepath.Join(a.AgentDirName, "settings.json"), buildPISettingsJSON(def), 0o644},
			)
		}
		writes := append([]struct {
			name string
			data []byte
			perm os.FileMode
		}{
			{script, data, perm},
			{locScript, locData, locPerm},
		}, cfgWrites...)
		writes = append(writes, struct {
			name string
			data []byte
			perm os.FileMode
		}{"README.txt", renderOutReadme(a, def, t, envNames), 0o644})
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
