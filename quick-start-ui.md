# pi-ui — 环境一键启动器使用指南

## 简介

`pi-ui.exe`（Windows）或 `pi-ui`（本平台，Linux/macOS）是一键启动器。把它放在 `my-pis/` 根目录（与 `.pi\` / `.omp\` 同级），然后用命令行运行 `pi-ui`。它扫描已生成的环境产物，根据当前系统选平台子目录，并让你选择对应的启动脚本。

## 工作流程

1. **启动时** — 识别当前系统，选平台子目录：
   - Windows → `win\`
   - macOS → `mac\`
   - Linux → `linux\`

2. **扫描产物** — 在 exe 所在目录下扫描 `.pi\<环境>\` 和 `.omp\<环境>\`：
   - 只列出已生成对应平台的主脚本（`runpi` / `runomp`）
   - 缺主脚本时退回 `*-loc` 纯隔离脚本

3. **选择脚本** — 输入序号，直接执行对应脚本：
   - `1` → `runpi` 或 `runomp`
   - `2` → `runpi-loc` 或 `runomp-loc`

4. **执行** — 脚本以 `pi-ui` 的当前目录为工作目录（项目根目录），不执行 `cd`：
   - `runpi` / `runomp` — 预置默认模型 + 所有参数透传
   - `runpi-loc` / `runomp-loc` — 不预置模型，参数和子命令原样透传

## 与手动运行的区别

- 工作目录是 `pi-ui` 的当前目录（项目根目录），脚本从不 `cd`，隔离配置仍钉在脚本旁 `.pi-agent\` / `.omp-agent\` 下。
- 在命令行运行 `runpi.cmd` 的行为与 `pi-ui` 完全一致：stdio 全透传，退出码即脚本退出码，`q` 退出。
- 两者都支持交互 TUI（无需额外启动）。
- 列表也会展示 `setup.toml` 中记录的缺省模型（读不到则略过）。

## 完整示例

以 oh-my-pi + MiniCPM5-15B 为例：

```bash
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

把整个 `win\` 拷到 Windows 机器任意目录，运行 `runomp.cmd` 即进入交互 TUI，缺省模型 `openbmb/MiniCPM5-15B-A2.5B`；该目录之外的 omp / pi 一切照旧。

## 环境差异（pi vs omp）

| 产物 | 配置文件 | 语言 | `--models` 格式 |
|---|---|---|---|
| `runpi` | `.pi-agent\{models.json,settings.json}` | JSON | glob `"openbmb/*"` |
| `runomp` | `.omp-agent\{models.yml,config.yml}` | YAML | 逗号分隔全名 |
| `.cmd` | 全文纯 ASCII（cmd 中途 `chcp 65001` 切码页会拆行解析） |
| 注释 | 中文只放 `.sh` 与 README.txt |  |

## 注意事项

- `runpi` / `runomp` 预置缺省模型；`*-loc` 变体不预置。日常对话或 TUI 用预置的，配置检查或子命令查询用原样透传的。
- 无认证本地环境可用 `apiKey = ""` 免填密钥。
- 为避免密钥泄露，部署到公共仓库时推荐用环境变量写法 `apiKey = OPEN_BMB_API_KEY`（生成的配置不含密钥）。

## 生成启动脚本的说明

| 脚本 | 行为 | 适用场景 |
|---|---|---|
| `runpi` / `runomp` | 预置 `--model <缺省模型>` + `--models "..."`，其余参数透传 | 日常对话 / TUI / `-p` 问答 |
| `runpi-loc` / `runomp-loc` | 不预置模型，只设隔离路径，参数与子命令原样透传 | `pi config`、`omp models` 等子命令形态 |