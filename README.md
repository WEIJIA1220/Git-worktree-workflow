# Worktree Guardian

Worktree Guardian 是一个轻量、面向 AI Coding Agent 的 Git Worktree 生命周期管理命令行工具。

项目目标是帮助开发者识别 Worktree、检查 Git 和文件状态、分析分支、验证合并证据、预览并执行受保护的单个 Worktree 清理，并按 Operation ID 对已经安全清理的 Worktree 进行有限恢复。

## 与 Windows 常用命令的对比

在 Windows 上，`git merge` 和 `git worktree remove` 由 Git for Windows 提供。PowerShell 的 `Remove-Item` 可以移除文件和目录，Git Worktree 登记仍由 Git 管理。Worktree Guardian 调用系统 Git，把合并、核验和清理串成一次预览和一次确认执行。[Git Worktree 文档](https://git-scm.com/docs/git-worktree) · [PowerShell `Remove-Item` 文档](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.management/remove-item)

| 场景 | 直接使用 Git for Windows | 使用 Worktree Guardian |
| --- | --- | --- |
| 合入 `main` 并移除旧 Worktree | 在目标 Worktree 合并，自行核对目标历史和源目录状态，再运行 `git worktree remove`。 | `finish preview` 绑定源、目标和提交，`finish execute` 按同一 Operation ID 确认并复检。合并结果和清理资格均通过核验后，才移除源 Worktree，源分支保留。 |
| 保护本地文件 | `git worktree remove` 默认检查未提交修改和常规未跟踪文件。被 `.gitignore` 忽略的 `.env` 仍可能随目录一起移除。[Git for Windows 移除实现](https://github.com/git-for-windows/git/blob/v2.55.0.windows.3/builtin/worktree.c#L1240-L1285) | 预览和清理会检查 ignored 文件。发现这类文件会报告原因并阻止清理。 |
| 查询和恢复 | 可以自行建立备份引用，并记录原路径、分支和提交。 | 移除前建立并核验 Backup Ref。可用 `operation` 查结果，并按已确认移除的清理 ID 恢复原工作树及已提交内容。 |
| 脚本和 Agent | 可以读取 `git worktree list --porcelain`，自行组合各命令的输出和退出码。 | `--json` 提供版本化结构、原因码和公开退出码，可区分完整成功、已合并但清理未完成，以及冲突保留现场。 |

日常查看或新建 Worktree 可直接用 `git worktree list` 或 `git worktree add`。需要反复执行「合并到目标分支，再清理旧 Worktree」时，Guardian 能减少需要手动核对和编排的步骤，额外复检会增加执行时间。写操作适用范围和命令示例见下方[快速入门](#快速入门)，状态与恢复规则见 [CLI 契约](CLI_CONTRACT.md)。

## 快速入门

### 1. 下载并检查环境

从 [v0.1.0 发布页](https://github.com/WEIJIA1220/Git-worktree-workflow/releases/tag/v0.1.0) 下载 [Windows AMD64 CLI](https://github.com/WEIJIA1220/Git-worktree-workflow/releases/download/v0.1.0/wtg-windows-amd64.exe) 和 [SHA256SUMS](https://github.com/WEIJIA1220/Git-worktree-workflow/releases/download/v0.1.0/SHA256SUMS)，放在工作树之外。使用预编译版只需要 Git for Windows，无需安装 Go 或配置 AI 服务。建议使用已通过验证的 Git 2.55.0，Git 2.48.1 也通过了全量回归。

在下载目录打开 PowerShell，核对 EXE 的哈希与 `SHA256SUMS` 中同名条目一致，再运行帮助。

```powershell
$wtg = (Resolve-Path .\wtg-windows-amd64.exe).Path
Get-FileHash -Algorithm SHA256 -LiteralPath $wtg
Get-Content -LiteralPath .\SHA256SUMS
```

```powershell
git --version
& $wtg --help
```

Windows 写操作要求 **build 22631、AMD64、固定本地 NTFS**。合并、清理、恢复、预览和清理 Dry Run 都受此限制。其他 Windows build 或卷可先使用只读命令。此版未提供 macOS 或 Linux 预编译包。

### 2. 找到要操作的工作树

把示例路径改成自己的路径。`$repo` 是仓库入口，本例使用已检出 `main` 的主工作树。`$source` 是同一仓库中待合并和清理的 Linked Worktree，须检出另一个本地分支。

```powershell
$repo = 'C:\dev\repo'
$source = 'C:\dev\repo-feature'
$target = 'main'

& $wtg list --repo $repo
& $wtg inspect $source --repo $repo
```

如果不知道 Source 的准确位置，先运行 `list` 并从结果复制路径。`list` 和 `inspect` 不扫描工作文件，也不会给出清理许可。

### 3. 预览合并，再确认执行

先运行项目自己的测试，结束 Source 和 Target 上的编辑或构建进程。Guardian 不会代你运行测试。目标本地分支必须已在**同一仓库的唯一一个工作树**中检出。预览会保存操作记录。

```powershell
$preview = & $wtg finish preview --worktree $source --target $target --repo $repo --json | ConvertFrom-Json
$preview | ConvertTo-Json -Depth 8
```

默认模式是 `ff-only`。分支已分叉、且确实需要生成普通合并提交时，在预览命令的 `--json` 前加 `--merge-mode merge-commit`。先核对 Source、Target 及计划，确认 `status` 为 `PREVIEWED` 且 `data.finish_eligible` 为 `true`。若返回 `INELIGIBLE`，查看 `data.reason_codes`，处理后重新预览。

**下面的命令会实际执行合并，并在复检通过后移除 Source Worktree 目录。** 确认准备执行后，单独运行这一段。Source 分支会保留。

```powershell
if ($preview.status -ne 'PREVIEWED' -or $preview.data.finish_eligible -ne $true -or
    -not $preview.operation_id) {
    throw '请先生成并核对可执行的 finish 预览。'
}
$finishId = $preview.operation_id
& $wtg finish execute $finishId --confirm $finishId --repo $repo --json
$finishExit = $LASTEXITCODE
& $wtg operation $finishId --repo $repo --json
"finish execute 退出码：$finishExit"
```

查看查询结果里的 `merge_outcome` 和 `cleanup_outcome`。退出码 `4` 表示旧预览已失效或已消费，需重新核对状态。退出码 `6` 需要先人工核实现场。`7` 表示合并结果已确认、清理未完成。退出码 `8` 表示冲突，先在 Target 工作树手工解决或中止，再重新预览。[完整退出码和诊断](CLI_CONTRACT.md#退出码与原因)

### 4. 已合并时只清理，误清理时恢复

如果 Source 已通过其他方式合并，用 `cleanup preview` 预览单独清理，具体命令见 [清理和恢复示例](#清理和恢复示例)。确认预览合格后，可以先用 `--dry-run` 复查，再用相同 ID 确认执行。

用 `operation` 查询清理状态。只有 `REMOVED` 的清理记录可以交给 `restore`。从 `finish` 查询结果中取 `data.cleanup_operation_id`，作为恢复用的清理 ID。恢复依赖 Backup Ref，范围限于已经提交的内容。原分支缺失时，需要另行授权 `--rebuild-branch`。

### 常用配置

| 想做什么 | 在哪里设置 |
| --- | --- |
| 指定仓库、工作树和目标分支 | 用 `--repo PATH` 指定入口，省略时为当前目录。用 `--worktree PATH` 和 `--target LOCAL_BRANCH` 为预览指定两端。 |
| 选择 Git | Guardian 从当前 PowerShell 的 `PATH` 查找实际的 `git.exe`。找不到时，把 Git 安装目录下包含 `git.exe` 的绝对目录（例如 `C:\Program Files\Git\cmd`）加入 `PATH`，用 `(Get-Command git.exe).Source` 检查实际路径，再用 `git --version` 确认。 |
| 配置普通合并的提交身份 | 在 Target 工作树中用 `git var GIT_AUTHOR_IDENT` 和 `git var GIT_COMMITTER_IDENT` 检查。Guardian 从 Git 配置读取提交身份。缺少身份时，在该仓库填入自己的姓名和邮箱，例如 `git config --local user.name "你的名字"` 和 `git config --local user.email "you@example.com"`。 |
| 给脚本或 Agent 使用 | 加 `--json`。读取 `status`、资格字段和原因码，再决定是否执行。 |

若预览拒绝，先看 `data.reason_codes` 或 `errors[].reason_code`。暂存、未跟踪和 ignored 文件都可能阻止写入。即使 `git status` 干净，换行转换也可能触发拒绝。保留需要的文件，检查仓库配置和 Git 要求，再预览。

## 当前状态

> `v0.1.0` 是首个公开预发行版本，采用 [MIT 许可证](LICENSE)。它支持受保护的 Worktree 合并、清理和有限恢复。写操作仅在 Windows build 22631、AMD64、固定本地 NTFS 上实测。macOS 和 Linux 尚未实机验收，写入口关闭。下载、校验和测试摘要见 [v0.1.0 发布页](https://github.com/WEIJIA1220/Git-worktree-workflow/releases/tag/v0.1.0)。

P0.1～P0.4 是首版 MVP 的历史交付。F4 在此基础上加入 `finish preview/execute`，支持受保护的快进、已包含路径和显式普通合并，并在确认合并结果、重新检查后执行单个 Source Worktree 清理。构建、原始日志与验证范围见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

只读检查通过不表示工作文件安全或允许清理，`VERIFIED` 只证明提交历史包含，不证明最终代码内容仍保留。

## 已确认方向

- **[Confirmed]** 使用 Go 开发独立 CLI，当前开发工具链为 Go `1.27.5` Windows AMD64；Module 确认为 `github.com/WEIJIA1220/Git-worktree-workflow`。
- **[Confirmed]** 通过 Git CLI Adapter 调用系统 Git。**[Proposal，当前实施选择]** 固定绝对可执行路径、结构化 argv、严格输出解析及逐方法能力检查；单 Git 进程 10 秒、只读分析 30 秒。实际兼容范围见下方验证记录。
- **[Confirmed]** 核心 Git 操作和安全判断由确定性代码完成，不依赖 AI 模型。
- **[Confirmed]** 清理采用单个 Worktree 的受保护流程，默认先预览，执行前重新检查。
- **[Confirmed]** 恢复采用方案 B：原分支未移动且未被占用时复用；缺失时显式授权从 Backup Ref 重建；已移动则不覆盖。P0.3 移除前建立并核验 Operation ID 对应的 Backup Ref，P0.4 使用它恢复。**[Proposal，当前实施选择]** Ref 命名、写入顺序和确认参数见 [CLI_CONTRACT.md](CLI_CONTRACT.md)；不自动回收恢复依据。
- **[Confirmed]** MVP 按 P0.1、P0.2、P0.3、P0.4 四个里程碑推进。
- **[Confirmed]** 当前开发环境为 Windows。
- **[Confirmed]** 目标平台为 Windows、macOS 和 Linux。只有通过安全测试矩阵的平台才开放清理和恢复能力。具体 OS 版本、CPU 架构和文件系统范围仍待确认。
- **[Confirmed]** MCP 和 Skills 在核心 CLI 稳定后接入，不是 MVP 的运行前置条件。

## MVP 边界

**[Confirmed]** P0.1 按 RD → WM → BA → MV 串行实现，只交付元数据、内部结构化结果及人类文本，不扫描工作文件、不写 Journal/Backup Ref、不输出清理许可。正式 JSON Schema、reason code 与退出码从 P0.2 建立，现已实现；P0 命令另包括 `cleanup preview/execute`、`operation`、`restore`。阶段边界描述开发顺序，不表示这些后续功能仍未开发。

P0.2 才增加文件扫描、清理预览、Operation ID/Journal、正式版本化 JSON Schema、reason code 和稳定公开退出码。P0.3 交付单个 Worktree 安全清理及删除前恢复依据；P0.4 完成有限恢复。四阶段全部通过才算 MVP 完成。

**[Confirmed]** 产品及测试均禁止 `git worktree remove --force` 或等效 `-f`。P0 遇 ignored 文件严格拒绝清理，给出路径、数量及手动检查建议；P1 再评估白名单。

MVP 不承诺恢复未提交修改、暂存修改、未跟踪文件、Git 忽略文件、子模块工作目录内容或完整本地开发环境。MVP 不自动删除本地分支或远程分支，也不支持批量强制清理。

## 文档索引

- [PRD.md](PRD.md) 产品需求定义。
- [DECISIONS.md](DECISIONS.md) 已确认技术决策与阶段待决事项。
- [P0.1-CONTRACT.md](P0.1-CONTRACT.md) 增量领域接口、调用策略和 Fixture 契约；BA 基线已确认，未来阶段提案仍待审核。
- [PROJECT_CONTEXT.md](PROJECT_CONTEXT.md) 长期背景、架构不变量和已确认技术方向。
- [AI_RULES.md](AI_RULES.md) AI 操作权限与安全边界。
- [ARCHITECTURE.md](ARCHITECTURE.md) 技术架构和模块依赖设计。
- [TEST_PLAN.md](TEST_PLAN.md) 独立 Git Fixture 测试规划。
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) 分阶段开发任务和验收计划。
- [TASK.md](TASK.md) 当前阶段、约束和后续任务。
- [CLI_CONTRACT.md](CLI_CONTRACT.md) 命令、JSON 和退出码。
- [FINISH_CONTRACT.md](FINISH_CONTRACT.md) 受保护的合并、清理及冲突处理。
- [AGENTS.md](AGENTS.md) 项目开发规则，由用户审核后自行维护。

## 开发环境说明

当前开发环境是 Windows，Go `1.27.5` 已安装并验证，bin 已加入用户 PATH，新终端生效。已有 go.mod，使用标准库 `flag`、`testing`、`os/exec`，无第三方 Go 依赖；系统 Git 当前为 `2.55.0.windows.3`。具体本机路径和验证记录见 TASK。

工具链、Module 和标准库基线已确认。具体实施方案保留 Proposal 标记，平台支持以实际安全测试范围为准。

**[Proposal]** Git 2.48.0 仍是兼容测试基线建议。实际已在 Windows AMD64 上运行 Git `2.48.1.windows.1` 与 `2.55.0.windows.3` 的完整回归；不代表精确 2.48.0 或其他平台已验证。RD 在实际仓库 scope 探测必要行为；初次 Capabilities 返回版本及 UNVERIFIED 快照，Discover 严格解析成功后记录能力，不凭版本放行。HEAD 读取还要求 show-ref --exists 和 no-lazy-fetch 行为，缺失时明确拒绝。WM 使用严格 NUL porcelain，必要行为无法验证或输出损坏时拒绝。bare-common Linked 仅支持内部 Discover；WM 返回 UNSUPPORTED_REPOSITORY_LAYOUT，管理登记表示仍待审核，直接 bare 根继续拒绝。

WM 保留 Git 报告的异常登记、Locked/Prunable 理由和共享检出信息，不自动 prune/repair。普通和 separate-git-dir 主工作树、Linked、detached/unborn 均有 Fixture 覆盖；从 Linked 入口无法证明 separate 主工作区根时保留部分记录。相对管理 backlink 布局尚不支持。清单只承诺 Git 实际报告的可解析项，不代表审计了被 Git 省略的损坏管理目录。

`list` 使用一次入口发现、首尾两次 Git 清单及两轮本地关联观测，避免对每项执行完整 `inspect`。列表的 `MetadataState=PARTIAL` 明确表示尚未逐项解析 Ref 或读取 Commit 对象；完整核验需使用 `inspect`，成功后才为 `COMPLETE`。`Registration` 使用 `NOT_CHECKED / REGISTERED / PRUNABLE / INCONSISTENT`，与完整性、合并三态分开；只有明确冲突才标 `INCONSISTENT`。缺失目录的精确登记路径检查返回 `PATH_UNAVAILABLE`；未知 `GIT_*` 的剥离诊断仅输出变量名。

BA 在单轮观测内仅对已解析为同一 Source 根目录、身份/HEAD/Gitdir 一致且实时路径实体复核通过的入口复用发现结果；其他入口仍重新发现。两轮完整 Source Inspect、清单首尾读取、邻树双读、端点与历史复检保留，不跨轮缓存 Git 事实。正式 30 秒预算不变；固定三次安全测试最大 24.3544921 秒的结果仅适用于本机 Fixture，不是跨平台或 P95 保证。

macOS 和 Linux 是目标平台，尚未实机验证。各平台的写操作须通过独立的安全测试矩阵后才开放。

## 本地开发验证

```powershell
go test -p 1 -mod=readonly ./... -count=1 -timeout=120m
go vet -mod=readonly ./...
go run ./cmd/wtg --help
go run ./cmd/wtg list --repo .
go run ./cmd/wtg inspect . --repo .
go run ./cmd/wtg verify --worktree . --target main --repo .
```

测试在独立临时 Git Fixture 中准备仓库、提交与 Linked Worktree，不对当前项目执行清理。完整安全矩阵包含多轮真实 Git 操作，按包串行运行；示例中的 120 分钟为单包测试期限，产品 Git 单命令 10 秒、只读分析/扫描阶段 30 秒预算不变。需要固定兼容 Git 时设置 `WTG_TEST_GIT` 为其绝对可执行路径。RD 产品代码不扫描文件状态或索引、不写 Ref/Journal，不授予清理许可。Git 和文件系统读取期间的外部竞态仍无法完全消除。

源码范围为cmd/wtg、internal/cli（帮助、只读检查、清理、恢复和 finish 入口）、internal/core（DiscoveryPort、WorktreePort、BranchPort、独立MergePort和RD/WM/BA/MV编排）、internal/gitcli及tests/fixtures。verify使用`--target <本地分支>`或互斥的`--target-commit <完整OID>`，返回三态、固定端点和`Content retention: NOT_EVALUATED`。正向证明读取实际父链；负向另核验原始提交闭包；最终复检端点/登记/历史。P0.1不扫描工作文件，不写Journal/Backup Ref，不输出正式JSON或清理许可。Safety与Storage已按实际用例建立，RecoveryManager复用Safety/Core/Git/Storage；Integration尚未开发。

## Windows CLI 命令与本地构建

详细机器契约见 [CLI_CONTRACT.md](CLI_CONTRACT.md)、[Protected Finish 契约](FINISH_CONTRACT.md) 和 [JSON Schema v1](schemas/output-v1.schema.json)。本地构建需要 Go `1.27.5` 和系统 Git。

```powershell
go build -mod=readonly -o wtg.exe ./cmd/wtg
.\wtg.exe list --repo C:\dev\repo --json
```

### 受保护的合并示例

先查看 `finish preview` 的 `status`、`finish_eligible` 和 `reason_codes`。只有预览符合资格且准备执行时，才将返回的父 Operation ID 填入 `$finishId`。

```powershell
.\wtg.exe finish preview --worktree C:\dev\repo-feature --target main --repo C:\dev\repo --json
$finishId = '替换为已核对的父 Operation ID'
.\wtg.exe operation $finishId --repo C:\dev\repo --json
.\wtg.exe finish execute $finishId --confirm $finishId --repo C:\dev\repo --json
.\wtg.exe operation $finishId --repo C:\dev\repo --json
```

省略 `--merge-mode` 时使用 `ff-only`。需要普通合并提交时，在预览命令中显式加 `--merge-mode merge-commit`。`main` 是示例，目标分支必须在同仓库唯一检出。`finish execute` 可能实际合并并移除 Source。确认冲突后保留现场，退出 `8`，同仓库写命令受冲突门禁约束。人工解决或中止并核实现场后，重新预览。

### 清理和恢复示例

沿用[快速入门](#快速入门)中的 `$wtg`、`$repo` 和 `$target`。这里以同一仓库中另一个已合并的 Linked Worktree 为例，把 `$cleanupSource` 改为实际路径。

```powershell
$cleanupSource = 'C:\dev\repo-cleanup'
$cleanupPreview = & $wtg cleanup preview --worktree $cleanupSource --target $target --repo $repo --json | ConvertFrom-Json
$cleanupPreview | ConvertTo-Json -Depth 8
```

核对 `PREVIEWED` 和 `data.eligible = true`，再运行 Dry Run 检查预览是否仍有效。

```powershell
if ($cleanupPreview.status -ne 'PREVIEWED' -or $cleanupPreview.data.eligible -ne $true -or
    -not $cleanupPreview.operation_id) {
    throw '请先生成并核对可执行的清理预览。'
}
$cleanupId = $cleanupPreview.operation_id
& $wtg cleanup execute $cleanupId --dry-run --repo $repo --json
```

**只有准备移除目录时，才执行清理。** 如果之后要恢复，在查询结果确认 `REMOVED` 后单独运行恢复命令。

```powershell
& $wtg cleanup execute $cleanupId --confirm $cleanupId --repo $repo --json
& $wtg operation $cleanupId --repo $repo --json
```

```powershell
& $wtg restore $cleanupId --confirm $cleanupId --repo $repo --json
```

恢复只接受已确认 `REMOVED` 的清理记录。恢复由 `finish` 清理的 Worktree 时，使用父结果的 `cleanup_operation_id`。原分支缺失时需要单独显式授权 `--rebuild-branch`。退出 `0` 或 `VERIFIED` 单独都无法授予清理许可。

守护记录保存在CommonGitDir/wtg/operations，Ref为refs/wtg/backup/<id>。保留它们；不要手动删除Journal/Ref或自动清理Guardian锁。锁不按年龄/PID抢占，崩溃遗留应先核实活动进程和操作日志。RESULT_UNCERTAIN/NEEDS_REVIEW/RESTORE_NEEDS_REVIEW需人工核实，工具不自动回滚/强制重试。

MVP保守拒绝未提交、暂存、未跟踪、ignored、隐藏索引、子模块、locked、复杂属性转换、符号/reparse路径、NTFS命名流和外部对象存储；即使Git status看似干净也可能拒绝。实际磁盘字节须对应提交blob；不运行filter/helper进行清洁验证，也不自动规范化/丢弃文件。可手动处理阻止项后重新生成预览。

外部并发、断电及同权限篡改仍可能影响多步写入和日志核实。

性能：本机完整保护链可能需要数十秒至数分钟，未达到PRD的候选2秒预览/P95目标；资源上限失败会拒绝，不缩减安全扫描。单Git进程10秒、只读Analyze/Verify30秒，文件扫描单阶段30秒，输出上限保持；多阶段清理/恢复不承诺30秒总时长。

预览会持久化 Journal，清理 Dry Run 会获取锁并可能记录失效。它们与合并、清理和恢复一样受平台写门禁约束。
