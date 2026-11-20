# pi_loc_env_wizard —— my-pis 统一管理向导

为方便在 **pi / oh-my-pi** 中使用 **openbmb** 模型而写：以 `my-pis/` 为根目录统一管理多个
启动环境，运行向导之初先**二选一** agent 类型（`pi` 或 `oh-my-pi`），本次会话固定；
环境分别归档在 `my-pis/.pi\` 与 `my-pis/.omp\` 下。要接入其他模型，在 `my-pis/models/`
下增加对应的 `model_*.toml` 配置即可（格式见下文）。纯 Go 标准库实现，生成是纯静态的，
与向导运行平台无关（可在 Linux 上生成 Windows 产物）。

## 前置条件

使用前需先安装 pi 或 oh-my-pi（按向导启动时的选择安装其一）：

```bash
npm i -g @earendil-works/pi-coding-agent    # pi（bun install -g 亦可）
npm i -g @oh-my-pi/pi-coding-agent          # oh-my-pi，命令为 omp（bun install -g 亦可）
```

## 使用

```bat
build.cmd                     rem 构建: pi-loc-env-wizard.exe + pi-loc-env-wizard-linux-amd64
pi-loc-env-wizard my-pis      rem 运行；目录不存在会自动创建
```

1. 启动后二选一: `1) pi` 或 `2) oh-my-pi`（要操作另一类型，退出重进再选）
2. 主菜单: `1) 新建环境` `2) 打开环境`（可重选模型/平台后重新生成）`3) 列出环境` `q) 退出`
3. 新建: 输入环境名 → 从共享库选模型（`1,3-4` 区间写法）→ 选缺省模型 → 选平台
   → 生成 `<.pi|.omp>\<环境>\{win,mac,linux}\`

把 `<环境>\<平台>\` 整个目录拷到目标机器，运行其中的脚本即可（目标机器同样需已安装
对应工具，见前置条件）。

## 目录布局

```
my-pis\
├── models\                共享模型库（唯一模型来源，两类 agent 通用）
├── .pi\<环境>\            pi 环境: runpi.cmd/sh + runpi-loc.* + .pi-agent\ + README.txt
└── .omp\<环境>\           oh-my-pi 环境: runomp.cmd/sh + runomp-loc.* + .omp-agent\ + README.txt

<环境>\.pi-setup\setup.toml   环境定义: agent / name / default / models / platforms（下次打开编辑用）
<环境>\{win,mac,linux}\       各平台产物，整个目录拷走即用
```

旧版本把环境直接放在 my-pis 根目录下，手动挪进 `.pi\` 或 `.omp\` 即可，setup.toml 不用改。

## model_*.toml —— 共享模型库（一个文件一个模型，两类 agent 通用）

例 `models/model_minicpm5.toml`:

```toml
# model_minicpm5.toml —— 模型库示例（一个文件只放一个模型）
# 文件名必须是 model_*.toml；所有字段见 pi_loc_env_wizard/README.md
provider = "openbmb"
id = "MiniCPM5-15B-A2.5B"
name = "MiniCPM5-15B"
baseUrl = "https://api.modelbest.cn/v1"
apiKey = "xxxxxxxxxxxxx"
api = "openai-completions"
reasoning = true
input = ["text"]
contextWindow = 128000
maxTokens = 8192
```

`provider` / `id` / `baseUrl` 必填；`name` 缺省同 `id`；`api` 缺省 `openai-completions`；
`reasoning` 缺省 false；`input` 缺省 `["text"]`（图多模态 `["text","image"]`）；
`contextWindow` 缺省 128000；`maxTokens` 缺省 8192。`apiKey` 填明文实际值，本地服务可留空。

## 生成的启动脚本（每个平台两个，任选）

| 脚本 | 行为 | 适用 |
|---|---|---|
| `runpi` / `runomp` | 预置 `--model <缺省模型> --models "..."`，其余参数透传 | 日常对话 / TUI / `-p` 问答 |
| `runpi-loc` / `runomp-loc` | 只设隔离路径，不预置模型，参数与子命令原样透传 | `pi config`、`omp models` 等子命令形态 |

隔离机制: `PI_CODING_AGENT_DIR` 钉在脚本旁的 `.pi-agent\`（pi）/ `.omp-agent\`（omp），
进程内 unset 12 个其他 provider 的 API key 环境变量。只影响本目录，不碰全局
`~/.pi/agent`、`~/.omp/agent` 和系统环境变量，退出无残留。

pi / omp 产物差异: 配置为 `.pi-agent\{models.json,settings.json}`（JSON）/ 
`.omp-agent\{models.yml,config.yml}`（YAML）；`--models` 参数 pi 用 glob（`"openbmb/*"`）、
omp 用逗号分隔的全名列表。`.cmd` 全文纯 ASCII（cmd 中途 `chcp 65001` 切码页会拆行解析，
中文注释只放 `.sh` 与 README.txt）；模型 provider/id 请保持 ASCII。

注意: 生成内容含明文 apiKey，`models\`、`.pi\`、`.omp\` 不要提交到公开仓库。
