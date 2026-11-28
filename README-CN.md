# pi_loc_env_wizard —— pi / oh-my-pi × 面壁小模型 快速集成向导

这个工程只为做一件事：**快速建立 pi / oh-my-pi 与面壁（openbmb / MiniCPM）小模型的集成环境**。

它在本地建立了一个"虚拟目录"——脚本旁独立的 `.pi-agent\` / `.omp-agent\` 配置目录，
运行时通过 `PI_CODING_AGENT_DIR` 把工具"钉"在里面：工具只认这份配置，**不影响 pi /
oh-my-pi 的之前配置**（不读写全局 `~/.pi/agent`、`~/.omp/agent`，不改系统环境变量，
退出无残留），在哪个目录启动就在哪个目录干活。

向导启动之初先**二选一** agent 类型（`pi` 或 `oh-my-pi`），本次会话固定；环境分别归档在
`my-pis\.pi\` 与 `my-pis\.omp\` 下。**共享模型库固定在 exe 所在目录的 `models\` 下**，
与环境工程目录解耦：exe 拷到哪，模型库就带在哪；`my-pis` 参数只决定环境工程放哪。
纯 Go 标准库实现，生成是纯静态的，与向导运行平台无关（可在 Linux 上生成 Windows 产物）。

## 前置条件

使用前需先安装 pi 或 oh-my-pi（按向导启动时的选择安装其一）：

```bash
npm i -g @earendil-works/pi-coding-agent    # pi（bun install -g 亦可）
npm i -g @oh-my-pi/pi-coding-agent          # oh-my-pi，命令为 omp（bun install -g 亦可）
```

## 使用

```bat
build.cmd                     rem 构建: 向导 pi-env.exe + pi-env、启动器 pi-ui.exe + pi-ui
pi-loc-env-wizard my-pis      rem 运行；目录不存在会自动创建
```

主菜单: `1) 新建环境` `2) 打开环境`（可重选模型/平台后重新生成）`3) 列出环境` `q) 退出`。
新建即: 输入环境名 → 从共享库选模型 → 选缺省模型 → 选平台 → 生成产物。

## pi-ui —— 环境一键启动器

build 会一起生成 `pi-ui.exe`（Windows）与 `pi-ui`（本机平台，Linux/macOS 下构建）。
把 pi-ui 放到 my-pis 根目录（与 `.pi\` / `.omp\` 同级），命令行运行 `pi-ui`：

- 启动时按当前系统选平台子目录: Windows → `win\`、macOS → `mac\`、Linux → `linux\`
- 启动时先加载 **exe 所在目录**的 `.env`（`KEY=VALUE` 一行一个），逐条设置进进程环境，
  被启动的脚本自动继承——模型 toml 用 `apiKey = OPEN_BMB_API_KEY` 环境变量写法时，
  把 key 写进 `.env` 即可，不用再 setx / export。写法: 空行与 `#` 注释、可选 `export`
  前缀、值可加成对引号（含 `#` / 空格时用）；值原样使用不展开；加载成功只回显变量名
  （值不回显，避免密钥进终端），格式错的行打警告跳过
- **初始化资源 `resource\`（按操作系统分目录）**：pi / omp 内置 find / grep 工具依赖
  `fd` 与 `rg`，找不到时会从 GitHub 下载到各自环境的 `.pi-agent\bin\`（环境间不共享，
  每个新环境都要下）。在 pi-ui 旁建 `resource\`，按平台放子目录，里面放该平台要用的
  工具文件（只认普通文件，不含子目录）：
  `resource\win\fd.exe`、`resource\win\rg.exe`（linux / mac 为无扩展名的 `fd` / `rg`
  且带可执行位）。pi-ui 启动时把**当前平台**的文件同步进每个可启动环境的隔离配置
  目录（`<环境>\<平台>\.pi-agent\bin\` / `.omp-agent\bin\`）——pi / omp 最先查自带
  缓存，就地复用不再联网下载；环境不经过 pi-ui 直接运行 runpi / runomp 也同样可用
  （拷走即用）。同步幂等：目标缺失或大小不同才写，已是最新则零拷贝、不刷屏；
  目录不存在时静默。fd / rg 只需准备一次：从任一已下载的环境拷
  （如 `<环境>\win\.pi-agent\bin\fd.exe`）、`winget install sharkdp.fd` /
  `winget install BurntSushi.ripgrep` 后取 exe、或 GitHub Releases 手动下载均可；
  注意二进制要匹配目标机器架构（x86_64 / arm64 分开放不同 pi-ui 的 resource 下）
- 在 **exe 所在目录**下扫描 `.pi\<环境>\` 与 `.omp\<环境>\`，只列出已生成对应平台
  产物（runpi / runomp）的环境；缺主脚本时退回 `*-loc` 纯隔离脚本
- 输入序号即直接执行该脚本：**工作目录保持 pi-ui 的当前目录（项目目录）**，脚本从不
  cd，隔离配置仍钉在脚本旁的 `.pi-agent\` / `.omp-agent\` —— 与自己在命令行里运行该
  脚本的行为完全一致。stdio 全透传（交互 TUI 直接可用），退出码即脚本的退出码；`q` 退出
- 列表同时展示 setup.toml 里记录的缺省模型（读不到则略过）

## 例子

以 oh-my-pi + MiniCPM5-15B 为例，完整走一遍：

```
$ pi-loc-env-wizard my-pis        # my-pis 不存在会自动创建
选择 agent: 2                     # oh-my-pi（命令 omp）
主菜单选 1 新建环境
环境名称: mini-15b
共享库为空 → 自动生成示例 exe旁 models/model_minicpm5.toml（apiKey 缺省引用环境变量 OPEN_BMB_API_KEY，可改成带引号明文或自己的变量名）
选择模型: 1                       # openbmb/MiniCPM5-15B-A2.5B
选择平台: 1                       # win
```

得到：

```
my-pis\.omp\mini-15b\win\
├── runomp.cmd          一键运行: 预置缺省模型，其余参数透传
├── runomp-loc.cmd      纯隔离启动: 不预置模型，omp 的参数/子命令原样透传
├── .omp-agent\         ← 虚拟目录（本环境的全部配置与会话都在这里）
│   ├── models.yml      面壁 provider + 模型定义
│   └── config.yml      缺省模型角色 openbmb/MiniCPM5-15B-A2.5B
└── README.txt
```

把整个 `win\` 拷到 Windows 机器任意目录，运行 `runomp.cmd` 即进入交互 TUI，
缺省模型 openbmb/MiniCPM5-15B-A2.5B；该目录之外的 omp / pi 一切照旧。

## model_*.toml —— 共享模型库（exe 所在目录 models\，一个文件一个模型，两类 agent 通用）

模型库永远在 **exe 所在目录**的 `models\` 下（不随 my-pis 参数或当前目录变化）。
例 `models/model_minicpm5.toml`（向导在共享库为空时会自动生成此示例，缺省即环境变量写法）：

```toml
# model_minicpm5.toml —— 模型库示例（一个文件只放一个模型）
# 文件名必须是 model_*.toml；所有字段见 pi_loc_env_wizard/README.md
# apiKey 两种写法（安全性由使用者自己控制）:
#   apiKey = OPEN_BMB_API_KEY    不带引号 → 环境变量名（须 [A-Za-z_][A-Za-z0-9_]*），
#                                生成配置引用该变量，运行前需设置（如 Windows: setx OPEN_BMB_API_KEY "你的key"）
#   apiKey = "xxxxxxxxxxxxx"     带引号  → 明文 key，原样写进生成的配置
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
```

`provider` / `id` / `baseUrl` 必填；`name` 缺省同 `id`；`api` 缺省 `openai-completions`；
`reasoning` 缺省 false；`input` 缺省 `["text"]`（图多模态 `["text","image"]`）；
`contextWindow` 缺省 128000；`maxTokens` 缺省 8192。**要接入其他模型，在 exe 旁的 `models\` 下再增加一份 `model_*.toml` 即可**，向导里就能多选。

### apiKey 两种写法（看引号）

| toml 写法 | 含义 | 生成的配置 |
|---|---|---|
| `apiKey = "xxxxxxxxxxxxx"` | 带引号 → 明文 key，原样写入 | pi/omp 配置里直接是这串值 |
| `apiKey = OPEN_BMB_API_KEY` | 不带引号 → **环境变量名**（须 `[A-Za-z_][A-Za-z0-9_]*`） | pi → `"apiKey": "$OPEN_BMB_API_KEY"`；omp → `apiKey: OPEN_BMB_API_KEY`（omp 按整值先查环境变量、未命中回退字面量） |

用环境变量写法时运行前需设好变量，例如 Windows `setx OPEN_BMB_API_KEY "你的key"`（新开终端生效）、
Linux/macOS `export OPEN_BMB_API_KEY="你的key"`。生成的 run 脚本启动时会检测变量并在缺失时打警告
（输出到 stderr，不影响参数透传）；产物 README.txt 也注明所需变量。缺变量时 pi 会把模型标记为
不可用（报错清晰），omp 会静默回退为字面量、实际请求才 401——所以别漏设。
裸值是本向导解析器的扩展约定（严格 TOML 不允许），故 `models\`、`.pi\`、`.omp\` 不要用其他
TOML 工具回写模型文件。本地无鉴权服务可留空：`apiKey = ""`。

## 生成的启动脚本（每个平台两个，任选）

| 脚本 | 行为 | 适用 |
|---|---|---|
| `runpi` / `runomp` | 预置 `--model <缺省模型> --models "..."`，其余参数透传 | 日常对话 / TUI / `-p` 问答 |
| `runpi-loc` / `runomp-loc` | 只设隔离路径，不预置模型，参数与子命令原样透传 | `pi config`、`omp models` 等子命令形态 |

pi / omp 产物差异: 配置为 `.pi-agent\{models.json,settings.json}`（JSON）/ 
`.omp-agent\{models.yml,config.yml}`（YAML）；`--models` 参数 pi 用 glob（`"openbmb/*"`）、
omp 用逗号分隔的全名列表。`.cmd` 全文纯 ASCII（cmd 中途 `chcp 65001` 切码页会拆行解析，
中文注释只放 `.sh` 与 README.txt）；模型 provider/id 请保持 ASCII。

注意: `apiKey` 用带引号写法时生成内容含明文密钥，`models\`、`.pi\`、`.omp\` 不要提交到公开仓库；
环境变量写法（不带引号）生成的配置不含密钥，可放心提交。
