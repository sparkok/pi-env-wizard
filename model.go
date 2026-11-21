package main

// 模型库（exe 所在目录/models/model_*.toml，一个文件一个模型，两类 agent 共享，
// 与环境工程目录解耦：无论 my-pis 参数指向哪、从哪个目录运行，用的都是同一份库）
// 与环境定义（my-pis/.pi/<name>/ 或 my-pis/.omp/<name>/ 下的 .pi-setup/setup.toml）

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AgentDef 描述向导支持的 agent 类型（启动时二选一，只能 pi 或 oh-my-pi）
type AgentDef struct {
	Key          string // setup.toml 里保存的标识: pi / omp
	Label        string // 展示名: pi / oh-my-pi
	Cmd          string // 启动命令: pi / omp
	Package      string // npm 包名（README 前置条件里用）
	AgentDirName string // 产物内的隔离配置目录: .pi-agent / .omp-agent
	ScriptBase   string // 启动脚本名前缀: runpi / runomp
	GlobalDir    string // 该工具的全局默认配置目录（README 隔离保证里用）
	EnvRootName  string // my-pis 下该类型环境工程的根目录名: .pi / .omp（与其全局配置目录约定对应）
}

var agentDefs = map[string]AgentDef{
	"pi": {Key: "pi", Label: "pi", Cmd: "pi", Package: "@earendil-works/pi-coding-agent",
		AgentDirName: ".pi-agent", ScriptBase: "runpi", GlobalDir: "~/.pi/agent", EnvRootName: ".pi"},
	"omp": {Key: "omp", Label: "oh-my-pi", Cmd: "omp", Package: "@oh-my-pi/pi-coding-agent",
		AgentDirName: ".omp-agent", ScriptBase: "runomp", GlobalDir: "~/.omp/agent", EnvRootName: ".omp"},
}

// agentOrder 固定展示/遍历顺序（map 遍历无序）
var agentOrder = []string{"pi", "omp"}

func agentDef(key string) AgentDef {
	if d, ok := agentDefs[key]; ok {
		return d
	}
	return agentDefs["pi"] // 旧 setup.toml 没有 agent 字段时按 pi 处理
}

// envRoot 某类 agent 的环境工程根目录：pi → <myPisDir>/.pi，oh-my-pi → <myPisDir>/.omp
func envRoot(myPisDir, agent string) string {
	return filepath.Join(myPisDir, agentDef(agent).EnvRootName)
}

// Model 对应一份 model_*.toml
type Model struct {
	Provider   string
	ID         string
	Name       string
	BaseURL    string
	APIKey     string // APIKeyEnv=false 时是明文 key；=true 时是环境变量名
	APIKeyEnv  bool   // apiKey 在 toml 里不带引号（裸词）→ 环境变量名
	API        string
	Reasoning  bool
	Input      []string // ["text"] / ["text","image"]
	ContextWindow int
	MaxTokens  int
	Source     string // 来源文件绝对路径
}

func (m Model) Full() string { return m.Provider + "/" + m.ID }

// validEnvVarName 环境变量名规则（与 pi 的 ENV_VAR_NAME_RE 一致）: [A-Za-z_][A-Za-z0-9_]*
func validEnvVarName(s string) bool {
	if s == "" {
		return false
	}
	if !('A' <= s[0] && s[0] <= 'Z' || 'a' <= s[0] && s[0] <= 'z' || s[0] == '_') {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !('A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

const (
	modelsDirName = "models"    // my-pis 下的共享模型库
	setupDirName  = ".pi-setup" // 每个环境工程内保存配置信息的目录
	setupFile     = "setup.toml"
)

// 默认值兜底：库文件里可以省略这些字段
func normalizeModel(m *Model, src string) {
	if m.Name == "" {
		m.Name = m.ID
	}
	if m.API == "" {
		m.API = "openai-completions"
	}
	if len(m.Input) == 0 {
		m.Input = []string{"text"}
	}
	if m.ContextWindow <= 0 {
		m.ContextWindow = 128000
	}
	if m.MaxTokens <= 0 {
		m.MaxTokens = 8192
	}
	m.Source = src
}

// loadModelLibrary 扫描 <exe所在目录>/models/model_*.toml（共享库，只认这个目录）
func loadModelLibrary(modelsDir string) []Model {
	var models []Model
	files, _ := filepath.Glob(filepath.Join(modelsDir, "model_*.toml"))
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[向导] 警告: 无法读取 %s: %v\n", f, err)
			continue
		}
		m := parseTOML(data)
		apiKey, keyIsBare := tStrKind(m, "apikey", "api_key", "key")
		mm := Model{
			Provider:      tStr(m, "provider"),
			ID:            tStr(m, "id"),
			Name:          tStr(m, "name"),
			BaseURL:       tStr(m, "baseurl", "base_url", "url"),
			APIKey:        apiKey,
			APIKeyEnv:     keyIsBare,
			API:           tStr(m, "api"),
			Reasoning:     tBool(m, "reasoning", "thinking"),
			Input:         tArr(m, "input"),
			ContextWindow: tInt(m, "contextwindow", "context_window", "context"),
			MaxTokens:     tInt(m, "maxtokens", "max_tokens", "maxoutput"),
		}
		if mm.Provider == "" || mm.ID == "" || mm.BaseURL == "" {
			fmt.Fprintf(os.Stderr, "[向导] 警告: %s 缺少 provider/id/baseUrl，已跳过\n", f)
			continue
		}
		if mm.APIKeyEnv && !validEnvVarName(mm.APIKey) {
			fmt.Fprintf(os.Stderr, "[向导] 警告: %s 的 apiKey 不带引号，按环境变量名 %q 处理，但它不是合法变量名（规则 [A-Za-z_][A-Za-z0-9_]*）；请改掉名字或加引号写明文\n", f, mm.APIKey)
		}
		normalizeModel(&mm, f)
		if mm.APIKey == "" {
			fmt.Fprintf(os.Stderr, "[向导] 警告: %s 未填 apiKey，生成的环境将无法鉴权\n", f)
		}
		models = append(models, mm)
	}
	return models
}

// Project 是一个环境工程的配置信息（.pi-setup/setup.toml）
type Project struct {
	Name      string   // 环境名（= 工程目录名，如 test-15b）
	Agent     string   // agent 类型（二选一）: pi / omp
	Default   string   // 缺省模型 "provider/id"
	Models    []string // 纳入的模型 "provider/id"（引用共享库，不复制内容）
	Platforms []string // 已生成/要生成的目标平台: win / linux / mac
}

func setupPath(envDir string) string {
	return filepath.Join(envDir, setupDirName, setupFile)
}

func loadSetup(envDir string) (*Project, error) {
	data, err := os.ReadFile(setupPath(envDir))
	if err != nil {
		return nil, err
	}
	m := parseTOML(data)
	p := &Project{
		Name:      filepath.Base(envDir),
		Agent:     tStr(m, "agent"),
		Default:   tStr(m, "default"),
		Models:    tArr(m, "models"),
		Platforms: tArr(m, "platforms"),
	}
	if p.Agent == "" {
		p.Agent = "pi" // 旧版 setup.toml 没有 agent 字段，按 pi 处理
	}
	if p.Default == "" && len(p.Models) > 0 {
		p.Default = p.Models[0]
	}
	return p, nil
}

func saveSetup(envDir string, p *Project) error {
	if err := os.MkdirAll(filepath.Join(envDir, setupDirName), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# setup.toml —— 由 pi_loc_env_wizard 写入，保存该 pi 环境的配置信息\n")
	b.WriteString("# agent 为二选一的 agent 类型: pi / omp（oh-my-pi）\n")
	b.WriteString("# models 引用 <my-pis>/models/ 共享库里的 provider/id，不复制模型内容\n")
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("agent", p.Agent))
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("name", p.Name))
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("default", p.Default))
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("models", p.Models))
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("platforms", p.Platforms))
	return os.WriteFile(setupPath(envDir), []byte(b.String()), 0o644)
}

// saveSnapshot 把本次生成所用的模型定义原样拷入 .pi-setup/models/，
// 作为配置记录（工程自描述）；再生成时以共享库的当前内容为准，快照不回读。
// 同时清掉不在本次生成集合里的 model_*.toml（库文件改名/删除后的旧快照残留）
func saveSnapshot(envDir string, chosen []Model) error {
	dir := filepath.Join(envDir, setupDirName, modelsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, m := range chosen {
		if m.Source == "" {
			continue
		}
		data, err := os.ReadFile(m.Source)
		if err != nil {
			return err
		}
		name := filepath.Base(m.Source)
		keep[name] = true
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	stale, _ := filepath.Glob(filepath.Join(dir, "model_*.toml"))
	for _, f := range stale {
		if !keep[filepath.Base(f)] {
			os.Remove(f)
		}
	}
	return nil
}

// listEnvs 列出某类 agent 环境根目录（<myPisDir>/.pi 或 .omp）下的全部环境工程
// （读取各工程的 .pi-setup/setup.toml，agent 字段须与本次会话的选择一致）
func listEnvs(myPisDir, agent string) []string {
	entries, err := os.ReadDir(envRoot(myPisDir, agent))
	if err != nil {
		return nil
	}
	var envs []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		envDir := filepath.Join(envRoot(myPisDir, agent), e.Name())
		if _, err := os.Stat(setupPath(envDir)); err != nil {
			continue
		}
		p, err := loadSetup(envDir)
		if err != nil || p.Agent != agent {
			continue
		}
		envs = append(envs, e.Name())
	}
	sort.Strings(envs)
	return envs
}

// 示例模型：共享模型库为空时可引导生成，让向导有可用起点。
// apiKey 缺省用环境变量写法（生成配置不含明文密钥）；要写明文的用户自己改成带引号。
// 注释里不放引号占位符样例，避免被误认成生效值（两种写法的完整说明见 README.md）
const exampleModelTOML = `# model_minicpm5.toml —— 模型库示例（一个文件只放一个模型）
# 文件名必须是 model_*.toml；所有字段见 pi_loc_env_wizard/README.md
# apiKey 两种写法（安全性由使用者自己控制）:
#   不带引号 → 环境变量名（须 [A-Za-z_][A-Za-z0-9_]*），生成配置引用该变量，
#              运行前需设置，如 Windows: setx OPEN_BMB_API_KEY "你的key"
#   带引号   → 明文 key，原样写进生成的配置
provider = "openbmb"
id = "MiniCPM5-15B-A2.5B"
name = "MiniCPM5-15B"
baseUrl = "https://api.modelbest.cn/v1"
apiKey = OPEN_BMB_API_KEY
api = "openai-completions"
reasoning = true
input = ["text"]
contextWindow = 128000
maxTokens = 8192
`

func writeExampleModel(modelsDir string) error {
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(modelsDir, "model_minicpm5.toml"), []byte(exampleModelTOML), 0o644)
}
