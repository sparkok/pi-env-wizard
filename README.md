# pi_loc_env_wizard —— my-pis 统一管理向导

以 **`my-pis/` 为根目录**统一管理多个 pi / oh-my-pi 启动环境（工程）。**运行向导之初必须
先二选一 agent 类型（`pi` 或 `oh-my-pi`），本次会话固定，只能二选一**；每个环境一个子目录，
win / mac / linux 各平台产物并列放在环境目录下；`.pi-setup/` 保存该环境的配置信息供下次
打开编辑。纯 Go 标准库实现，零第三方依赖；生成是纯静态的，**与向导自身运行的平台无关**
——可以在 Linux 上运行，生成 Windows 可用的完整产物。

两类 agent 的关键差异：

| | pi | oh-my-pi (omp) |
|---|---|---|
| 启动命令 | `pi` | `omp` |
| npm 包 | `@earendil-works/pi-coding-agent` | `@oh-my-pi/pi-coding-agent` |
| 产物配置目录 | `.pi-agent\`（JSON: models.json / settings.json） | `.omp-agent\`（YAML: models.yml / config.yml） |
| `--models` 参数 | glob（`"openbmb/*"`） | 逗号分隔全名列表（非 glob） |
| 缺省模型配置 | settings.json 的 `defaultModel` | config.yml 的 `modelRoles.default` |
| 隔离环境变量 | `PI_CODING_AGENT_DIR`（两者含义相同） | 同左 |

## 目录布局

```
my-pis\                        统一管理根目录（向导的运行参数，缺省当前目录，可自动创建）
├── models\                    共享模型库（所有环境共用，唯一模型来源，两类 agent 通用）
│   ├── model_minicpm5.toml    一个文件一个模型，含 apiKey
│   └── model_*.toml
└── test-15b\                  一个启动工程（名字任意：字母/数字/-/_/.）
    ├── .pi-setup\             该环境的配置信息
    │   ├── setup.toml         环境定义：agent / name / default / models / platforms
    │   └── models\            本次生成所用模型定义的快照（记录用途，不回读）
    ├── win\                   Windows 产物：runpi.cmd 或 runomp.cmd + 配置目录 + README.txt
    ├── mac\                   macOS 产物：runpi.sh  或 runomp.sh  + 配置目录 + README.txt
    └── linux\                 Linux 产物：runpi.sh  或 runomp.sh  + 配置目录 + README.txt
```

pi 类型产物内是 `.pi-agent\{models.json,settings.json}`；oh-my-pi 类型产物内是
`.omp-agent\{models.yml,config.yml}`。同一 my-pis 根目录下可以并存两种类型的工程，
向导会话按启动时的选择只列出/打开对应类型。

## 向导流程

```
pi_loc_env_wizard [my-pis目录]      # 缺省当前目录；根目录不存在会自动创建

选择 agent（二选一，本次会话固定）:
  1) pi        命令 pi   产物配置 .pi-agent   (@earendil-works/pi-coding-agent)
  2) oh-my-pi  命令 omp  产物配置 .omp-agent  (@oh-my-pi/pi-coding-agent)

主菜单: 1) 新建环境   2) 打开环境   3) 列出环境   q) 退出
        （只列出/打开本次所选类型的工程）

新建: 输入环境名(如 test-15b) → 从 my-pis/models/ 选模型(序号/区间,如 1,3-4)
      → 选缺省模型 → 选目标平台(win/linux/mac, 可多选)
      → 生成 <环境>/{win,mac,linux}/ → 保存 .pi-setup/setup.toml + 模型快照

打开: 列出该类型所有环境 → 选择 → 显示配置信息(引用失效会警告)
      → 可重选模型/缺省模型 → 指定目标平台(回车=上次) → 重新生成并更新 setup.toml
```

共享库是唯一模型来源（只认 `my-pis/models/model_*.toml`）；
为空时向导可引导生成 openbmb/MiniCPM5-2B 示例。

## model_*.toml 格式（一个文件只放一个模型，两类 agent 通用）

```toml
provider = "openbmb"                        # 必填
id = "MiniCPM5-2B"                          # 必填
name = "MiniCPM5 2B"                        # 可选，缺省同 id
baseUrl = "https://api.modelbest.cn/v1"     # 必填（API 按此拼 /chat/completions）
apiKey = "sk-..."                           # 明文实际值；本地服务可留空
api = "openai-completions"                  # 可选，缺省 openai-completions
reasoning = true                            # 可选，缺省 false
input = ["text"]                            # 可选，缺省 ["text"]；图多模态 ["text","image"]
contextWindow = 128000                      # 可选，缺省 128000
maxTokens = 8192                            # 可选，缺省 8192
```

生成的配置里 apiKey 为明文——`models\`、`.pi-setup\` 和各平台产物都不要提交到公开仓库。

## 生成的启动脚本（每个平台两个，任选；`runpi` = pi 类型，`runomp` = oh-my-pi 类型）

| 脚本 | 行为 | 适用 |
|---|---|---|
| `runpi.cmd/.sh` 或 `runomp.cmd/.sh` | 预置 `--model <缺省模型> --models "..."`（pi 为 glob，omp 为全名列表），其余参数原样透传 | 日常对话/TUI/`-p` 问答 |
| `runpi-loc.cmd/.sh` 或 `runomp-loc.cmd/.sh` | **不预置模型**，只设隔离路径，全部参数与子命令原样透传 | `pi config`、`omp models`、`pi install <源>`、扩展列表等不能带预置参数的命令形态 |

> 为什么需要两个：`runpi.sh list` 里的 `list` 会被 pi 当成聊天消息发给模型；
> `runpi-loc.sh list` 才是"列出已装扩展"。无预置模型时工具读各自配置目录里的
> 缺省模型设置，仍默认落在配置的模型上。

两者共享同一套隔离机制（详见仓库 `doc/how-it-works.md`）：

1. `PI_CODING_AGENT_DIR` 钉在脚本旁的 `.pi-agent\` / `.omp-agent\`（脚本从不 `cd`，
   你在哪个目录运行，工具就在哪个目录干活；omp 同样认这个变量）
2. 进程内 unset 其他 provider 的 12 个 API key 环境变量（真删除，不是置空）

因此：**这样运行的工具只影响脚本所在目录，不影响全局 `~/.pi/agent`、`~/.omp/agent`、
系统环境变量，也不影响其他场合使用的 pi / omp**；退出后无任何残留。

编码说明：生成的 `runpi.cmd` / `runomp.cmd` 为 UTF-8 编码，第二行 `chcp 65001 >nul`
会先把控制台切到 UTF-8 代码页再解析后面的中文（中文系统 cmd 默认 GBK，不加这行
注释和标题会乱码）。因此**前两行 `@echo off` / `chcp 65001` 保持纯 ASCII，
编辑时不要引入中文或 BOM**。

## oh-my-pi 产物配置格式（向导自动生成，一般无需手改）

`.omp-agent/models.yml` —— 自定义模型库（与 pi 的 models.json 同义，cost 缺省零费率故不写）：

```yaml
providers:
  openbmb:
    baseUrl: https://api.modelbest.cn/v1
    api: openai-completions
    apiKey: sk-...
    models:
      - id: MiniCPM5-2B
        name: MiniCPM5 2B
        reasoning: true
        input: [text]
        contextWindow: 128000
        maxTokens: 8192
```

`.omp-agent/config.yml` —— 缺省模型角色：

```yaml
modelRoles:
  default: openbmb/MiniCPM5-2B
```

## 构建

直接跑一键脚本（自动定位 go 工具链，并交叉编译对方平台产物）：

```bat
build.cmd    rem Windows: pi-loc-env-wizard.exe + pi-loc-env-wizard-linux-amd64
```
```bash
./build.sh   # Linux/macOS/Git Bash: pi-loc-env-wizard + pi-loc-env-wizard.exe
```

或手动构建：

```bash
# 本机平台
go build -o pi-loc-env-wizard .

# 交叉编译（如在 Windows 上构建 Linux 版）
GOOS=linux GOARCH=amd64 go build -o pi-loc-env-wizard-linux-amd64 .
GOOS=darwin GOARCH=arm64 go build -o pi-loc-env-wizard-macos-arm64 .
```

## 典型场景：在 Linux 上为 Win11 生成

```bash
~/bin/pi-loc-env-wizard ~/my-pis        # 选 oh-my-pi → 新建环境 test-15b → 选模型 → 平台选 win
# 得到 ~/my-pis/test-15b/win/{runomp.cmd, .omp-agent/, README.txt}
# 把整个 win/ 目录拷到 Windows 机器任意位置，运行 runomp.cmd 即可
```
