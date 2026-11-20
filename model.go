package main

// 模型库（my-pis/models/model_*.toml，一个文件一个模型）
// 与环境定义（my-pis/<name>/.pi-setup/setup.toml）

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Model 对应一份 model_*.toml
type Model struct {
	Provider      string
	ID            string
	Name          string
	BaseURL       string
	APIKey        string // 直接存实际值（明文）
	API           string
	Reasoning     bool
	Input         []string // ["text"] / ["text","image"]
	ContextWindow int
	MaxTokens     int
	Source        string // 来源文件绝对路径
}

func (m Model) Full() string { return m.Provider + "/" + m.ID }

const (
	modelsDirName = "models"  // my-pis 下的共享模型库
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

// loadModelLibrary 扫描 <myPisDir>/models/model_*.toml（共享库，只认这个目录）
func loadModelLibrary(myPisDir string) []Model {
	var models []Model
	files, _ := filepath.Glob(filepath.Join(myPisDir, modelsDirName, "model_*.toml"))
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[向导] 警告: 无法读取 %s: %v\n", f, err)
			continue
		}
		m := parseTOML(data)
		mm := Model{
			Provider:      tStr(m, "provider"),
			ID:            tStr(m, "id"),
			Name:          tStr(m, "name"),
			BaseURL:       tStr(m, "baseurl", "base_url", "url"),
			APIKey:        tStr(m, "apikey", "api_key", "key"),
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
		Default:   tStr(m, "default"),
		Models:    tArr(m, "models"),
		Platforms: tArr(m, "platforms"),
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
	b.WriteString("# models 引用 <my-pis>/models/ 共享库里的 provider/id，不复制模型内容\n")
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("name", p.Name))
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("default", p.Default))
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("models", p.Models))
	fmt.Fprintf(&b, "%s\n", renderTOMLKV("platforms", p.Platforms))
	return os.WriteFile(setupPath(envDir), []byte(b.String()), 0o644)
}

// saveSnapshot 把本次生成所用的模型定义原样拷入 .pi-setup/models/，
// 作为配置记录（工程自描述）；再生成时以共享库的当前内容为准，快照不回读
func saveSnapshot(envDir string, chosen []Model) error {
	dir := filepath.Join(envDir, setupDirName, modelsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, m := range chosen {
		if m.Source == "" {
			continue
		}
		data, err := os.ReadFile(m.Source)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(m.Source)), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// listEnvs 列出 my-pis 下所有包含 .pi-setup/setup.toml 的环境工程
func listEnvs(myPisDir string) []string {
	entries, err := os.ReadDir(myPisDir)
	if err != nil {
		return nil
	}
	var envs []string
	for _, e := range entries {
		if !e.IsDir() || e.Name() == modelsDirName {
			continue
		}
		if _, err := os.Stat(setupPath(filepath.Join(myPisDir, e.Name()))); err == nil {
			envs = append(envs, e.Name())
		}
	}
	sort.Strings(envs)
	return envs
}

// 示例模型：共享模型库为空时可引导生成，让向导有可用起点
const exampleModelTOML = `# model_minicpm5.toml —— 模型库示例（一个文件只放一个模型）
# 文件名必须是 model_*.toml；所有字段见 pi_loc_env_wizard/README.md
provider = "openbmb"
id = "MiniCPM5-2B"
name = "MiniCPM5 2B"
baseUrl = "https://api.modelbest.cn/v1"
apiKey = "sk-live-o8_9kIV1Ntoqtw4tN1cNtG0kA_-MwHtdCZNbJ3Tan9c"
api = "openai-completions"
reasoning = true
input = ["text"]
contextWindow = 128000
maxTokens = 8192
`

func writeExampleModel(myPisDir string) error {
	dir := filepath.Join(myPisDir, modelsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "model_minicpm5.toml"), []byte(exampleModelTOML), 0o644)
}
