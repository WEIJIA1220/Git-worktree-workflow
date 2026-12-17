# Worktree Guardian 技术架构

> Protected Finish F4 已通过本地合并提交 `3b47d4b` 进入 `main`。H2 同步主干文档。H2 的 Windows CLI 构建、106 条独立 smoke 和复核状态以最终验证报告为准。当前等待封板复核，本地 Tag、推送和公开发布尚未执行。写操作实测限于 Windows build 22631、AMD64、固定本地 NTFS。macOS/Linux 未实机测试，写入口关闭。 测试与构建证据见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

## 1. 架构目标

**[Confirmed]** Worktree Guardian 使用 Go 开发为独立 CLI，并通过 Git CLI Adapter 调用系统 Git。**[Confirmed]** 保持小型 CLI 的简单分层，不为未来模块预建空 Package。核心 Git 事实由确定性代码收集和组织，安全资格由独立 Safety Layer 判断，未来 MCP 和 Skills 只能复用现有安全边界。Go `1.27.5`、Module 与标准库基线已确认。

架构必须满足以下不变量：

- CLI 负责命令解析、参数校验、交互和输出编排，不承担 Git 安全判断。
- Core 负责仓库发现、Worktree 信息获取、分支分析和合并验证，输出可解释的领域事实。
- Safety 负责受保护合并、清理与恢复的编排，以及资格、快照验证、确认和并发控制。
- Git CLI Adapter 只负责调用系统 Git 和解析 Git 事实，不直接决定产品安全结论。
- Recovery 通过 Operation ID 执行有限恢复，并复用 Safety、Core、Git Adapter 和 Storage。
- Storage 负责 Operation Journal、Operation ID、预览元数据和 Backup Ref 元数据。
- Core 与 Safety 之间保持单向依赖，避免循环依赖。
- P0.1 只读核心不依赖清理、Journal 写入或 Recovery。

## 2. 建议项目结构

**[Proposal]** 下表保留 P0.1 初始结构。当前沿用这些目录，并按实际用例增加 `internal/safety`、`internal/storage`、`internal/localfs` 和 `schemas`。P0.1 端口与领域类型见 [P0.1-CONTRACT.md](P0.1-CONTRACT.md)。

```text
cmd/wtg/                   # 组装与进程入口
internal/cli/              # list、inspect、verify 和文本输出
internal/core/             # 领域类型、GitPort、RD/WM/BA/MV
internal/gitcli/           # 系统 Git 进程与解析
tests/fixtures/            # 独立临时 Git Fixture，仅测试使用
```

**[Confirmed]** P0.1 不依赖 Safety、Storage、Recovery 或 Integration。后续写操作沿用现有包边界。**[Open Question]** 未来扩展的包名与文件拆分仍随阶段审核。

## 3. 模块职责

### 3.1 CLI Layer

CLI Layer 负责：

- 解析子命令、参数、路径和输出模式。
- 校验用户输入的基本完整性，并将其转换为 Core 或 Safety 的请求对象。
- 处理人类交互、确认和非交互调用的确认参数。
- 选择人类可读文本或 P0.2 起提供的版本化 JSON 输出，保证 stdout 与 stderr 分离。
- P0.1 区分领域结果与执行错误，输出文本，不提供正式 JSON/reason code/稳定公开退出码契约；P0.2 起建立这些公开接口。

CLI 不应直接拼接 Git Shell 命令，也不应根据分支名称自行判断是否可以清理。

### 3.2 Core Layer

Core Layer 负责获取和组织 Git 事实：

- Repository Discovery。识别仓库、Common Git Directory、当前 Worktree 和仓库身份。
- Worktree Manager。读取主工作树、Linked Worktree、路径、分支、HEAD、锁定和不可用登记信息。
- Branch Analyzer。解析 Source Branch、Target Branch、Commit ID、ahead/behind 和共享检出关系。
- Merge Verifier。依据明确历史证据返回 `VERIFIED`、`NOT_MERGED` 或 `INCONCLUSIVE`。
- **[Confirmed]** `VERIFIED` 为 Source 等于 Target 或 Source 是 Target 祖先；`NOT_MERGED` 仅限 Target 是 Source 严格祖先、两端引用/提交可解析、提交对象完整、无影响判断的 shallow 限制及 replace refs/grafts。其他不能可靠证明的关系为 `INCONCLUSIVE`；执行/对象读取失败单独报错。
- **[Proposal]** 查询顺序按契约 §7：先可读端点相等，再检查非相等的特殊历史与正向祖先证据；shallow 下有效正向证据仍可 VERIFIED，负向受限则 INCONCLUSIVE。BA 不以预先完整遍历历史阻断相等/正向证明；内容保留始终为 `NOT_EVALUATED`。
- 领域快照和结果类型。表达事实、证据、检查失败和不确定原因。

Core 拥有抽象 GitPort，Adapter 实现它。P0.1 只获取元数据，不扫描修改、暂存、未跟踪、ignored、子模块或 Hidden Index，不输出“干净”或“可清理”。路径不是完整身份：同时组织实际 Gitdir/common-dir、`.git` 入口及 Linked backlink、登记/HEAD/分支、平台可用目录身份和检查完整性。身份是本次观测证据，不是永久 UUID 或原子快照。

**[Confirmed]** 直接 bare 根返回 `UNSUPPORTED_BARE`；bare-common Linked 的 RD Discover 只读成功并标 `BARE_COMMON`，WM list/inspect 返回 `UNSUPPORTED_REPOSITORY_LAYOUT`，BA 透传。不实现 `BARE_ADMIN`；未来管理登记表示和范围扩展属于 `[Open Question]`。`.git` 为文件不能单独证明 Linked，需覆盖 separate-git-dir 主工作树。Prunable 只列出诊断，不自动 prune，也不能创建可执行预览。

Core 不依赖 CLI、Safety、具体 gitcli 或存储文件格式，不决定删除权限。

### 3.3 Safety Layer

Safety Layer 负责把 Core 事实应用到产品安全策略：

- 检查已提交基线、修改、暂存、未跟踪、忽略文件、子模块和锁定状态。
- 限制对象必须是单个已登记的关联 Worktree。
- 将 `VERIFIED` 之外的合并结果阻止在清理资格之外。
- 生成和比较预览快照，检测路径、分支、HEAD、目标 Commit 和文件状态变化。
- 处理执行前二次复检、Dry Run、显式确认和 Guardian 并发控制。
- 将竞态、权限失败、状态不可读和结果不明转换为阻止清理的结果。

Safety 消费 Core 的事实，通过抽象端口调用 Git 适配器，并组合 Storage 的 Journal 和锁。P0.2 加入文件状态采集，P0.3 加入移除前全量复检、完整 ignored 扫描和目录身份核验。P0 对 ignored 严格拒绝，显示路径、数量及手动检查建议。F4 Protected Finish 对 Source 和 Target 都采用严格 ignored 门禁。未来白名单仍待评估。

### 3.4 Git CLI Adapter

Git CLI Adapter 负责：

- 发现并调用系统 Git 可执行程序。
- 使用结构化参数数组传递命令，不通过未经验证的 Shell 字符串拼接。
- 捕获退出码、stdout、stderr、超时和取消状态。
- 使用稳定的机器格式读取 Worktree、状态、引用和提交关系。
- 实现 Core 的只读 Git 端口，以及独立的受保护写操作端口。
- 为快进、显式普通合并、Worktree 移除、Backup Ref 和恢复提供受控的底层 Git 操作。

Adapter 不决定“已合并”“可清理”或“可恢复”。Git 命令成功也不代表产品操作成功，破坏性操作后必须由上层核实最终状态。

**[Proposal]** Invocation Policy 详见契约 §8：解析并核验绝对 Git 可执行路径，以 argv 调用、按命令防选项注入、NUL 严格解析、不依赖本地化文本；禁止隐式网络与 lazy fetch，控制超时/取消/输出上限，不使用截断证据。危险 `GIT_*` 剥离/重设或在无法保证语义时拒绝；未知项默认在子进程环境中剥离并仅诊断变量名，可提供严格策略模式。不禁用全部用户配置，不设置 `safe.directory=*`，保留正常配置/ignore 语义；helpers 按具体命令规避和验证。写操作的 hooks、转换、签名和其他外部行为限制以 [CLI 契约](CLI_CONTRACT.md) 和 [Protected Finish 契约](FINISH_CONTRACT.md) 为准。

**[Proposal]** Git 2.48.0 为非阻塞兼容测试基线建议，主要用于验证 no-lazy-fetch；以逐项 `SUPPORTED / UNSUPPORTED / UNVERIFIED` 能力及 Fixture 行为为门槛。缺失历史能力不一概禁用已验证的发现/列表；不能只凭版本或环境变量被接受就证明能力有效。

### 3.5 Storage Layer

Storage Layer 负责：

- 生成和校验 Operation ID。
- 持久化 Operation Journal、预览快照、执行阶段、结果和失败原因。清理记录在 `CommonGitDir/wtg/operations`，finish 父记录在 `CommonGitDir/wtg/finish-operations`，共用仓库级 Guardian 锁。
- 保存仓库身份、原路径、分支、HEAD、目标 Commit、文件状态和恢复边界。
- 记录 Backup Ref 名称、目标 Commit、创建结果和校验结果。
- 确保 Journal 和恢复元数据存放在待清理 Worktree 之外。

Journal 已采用版本化记录和摘要链。保留期、人工清除和损坏处理工具仍属于 `[Open Question]`。Storage 持久化事实和状态，操作资格由 Safety 决定。

### 3.6 Recovery Layer

Recovery Layer 负责按 Operation ID 重新创建已经安全清理的 Worktree：

- 读取并校验 Journal、仓库身份、原路径、原分支和 Backup Ref。
- 优先复用仍存在且仍指向原 Commit 的原分支。
- 在用户显式授权且原分支不存在时，从 Backup Ref 重建同名本地分支。
- 原分支存在但已移动到其他 Commit 时拒绝覆盖。
- 处理原路径占用、分支已在其他 Worktree 检出、仓库不匹配和 Commit 不可读。
- 通过 Safety 检查恢复前置条件和冲突，不绕过安全策略。

Recovery 不恢复未提交修改、未跟踪文件、忽略文件、子模块工作目录内容或完整本地环境。

### 3.7 Integration Layer

Integration Layer 未来提供 MCP Server、MCP Tools 和 Skills 适配。它只把外部请求转换为 CLI 同等的 Core、Safety、Storage 和输出契约，不直接执行 Git 删除或绕过确认。MCP 和 Skills 不属于 MVP 前置依赖。

## 4. 依赖方向

**[Proposal]** 当前实现的包依赖如下。CLI 组装 Adapter，并通过端口交给 Core 和 Safety。

```text
cmd/wtg → cli
cli     → core / safety / gitcli / storage
safety  → core / storage / localfs
gitcli  → core / localfs
storage → localfs
```

`FinishManager`、`CleanupManager` 和 `RecoveryManager` 均位于 `internal/safety`。Core 独立于 Safety、Git Adapter 和 Storage，Git 写入由 Adapter 实现。未来 Integration 复用这些受保护用例。

实现时应避免以下依赖：

- Core 导入 CLI。
- Core 直接导入具体 Storage 文件格式。
- Safety 导入 CLI 交互代码。
- Git CLI Adapter 导入产品安全策略。
- Recovery 直接绕过 Safety 调用 Worktree 删除。
- Core 与 Safety 互相导入形成循环。

## 5. 核心数据流

### 5.1 P0.1 只读检查

1. CLI 接收路径和目标引用。
2. Core 通过 Git Port 发现仓库和 Worktree。
3. Worktree Manager 获取登记/身份/HEAD/分支/锁定等元数据，Branch Analyzer 组织固定 Commit 和提交关系；不扫描文件状态。
4. Merge Verifier 根据提交图产生三态结论和证据。
5. CLI 将领域结果输出为人类可读文本。结构化领域结果保留在内部，不形成稳定 JSON 契约。

**[Confirmed]** P0.1 按 RD → WM → BA → MV 串行开发；命令为 list/inspect/verify。不扫描工作区文件、子模块或隐藏索引，不写 Journal/Backup Ref，不执行清理/恢复，不提供正式 JSON 或稳定公开 reason code/退出码。文本明确“文件状态未扫描；清理资格未评估”。

只读针对工作文件、索引、Ref 与登记关系，不承诺访问时间或 Git 访问相关管理元数据绝不变化；按契约 §12 观测语义状态，不能承诺所有文件系统副作用为零。

### 5.2 P0.2 预览

1. CLI 请求单个 Worktree 的清理预览。
2. Core 收集仓库、Worktree、分支和合并事实；该阶段新增的状态采集提供修改/暂存/未跟踪/ignored/Hidden Index/子模块事实。
3. Safety 判断清理资格并生成不可变快照。
4. Storage 写入 Operation ID 和 Journal。
5. CLI 返回预览和阻止原因。

### 5.3 P0.3 清理

以下为 **[Confirmed] 安全不变量**。当前执行顺序见文末的实施记录。

- 执行绑定有效 Operation ID 和明确确认，Safety 检查身份、资格、快照、授权与 Guardian 并发冲突。
- 移除前必须持久化必要 Journal/恢复依据，实际建立并核验 Backup Ref 指向原 HEAD；任一失败不得移除。此能力在 P0.3 建立，不能等到 P0.4。
- 移除前完成全量文件状态与最终身份复检；任何变化/未知都阻止操作。
- 经 Adapter 普通移除后，复查路径、Git 登记和实际结果，记录完成、失败或待核实。
- 产品和测试均禁止 `git worktree remove --force` 或等效 `-f`，不得失败后升级强制权限。Worktree、本地分支、远程分支删除独立，MVP 仅第一项。

**[Proposal，当前实施选择]** Backup Ref 创建顺序、最终复检、锁范围和故障状态已在 P0.3 实现，详见文末及 CLI 契约。外部进程不受 Guardian 锁约束，不能承诺绝对原子安全。

### 5.4 P0.4 恢复

1. CLI 接收 Operation ID 和恢复确认。
2. Recovery 读取 Journal、Backup Ref 和仓库身份。
3. Safety 检查分支、路径、Worktree 登记和并发冲突。
4. Git Adapter 按允许的分支策略重建 Worktree。
5. Core 核实仓库、路径、分支和 HEAD，Storage 写入恢复结果。

### 5.5 Protected Finish（F2～F4）

1. `finish preview` 定位同仓库唯一已检出的 Target，绑定 Source 和 Target 的登记、固定提交、文件及策略证据。可以持久化的预览先经过平台门禁，再在仓库锁内重采和比对证据。默认 `ff-only`，普通合并需显式选择 `merge-commit`。
2. `finish execute` 核对父 ID 和显式确认，在同一把仓库锁内重新验证并消费预览。Safety 通过适配器执行受保护的快进或普通合并。已包含时保留 Target，无合并写入。写前核对 Target 的检出分支和 HEAD，写后核实合并结果并取得 `VERIFIED` 证据。
3. Safety 为单个 Source 建立新的清理子预览，校验父子绑定后复用 `CleanupManager` 与同一把锁。移除前依次核验 Backup Ref、复查 Target 文件、最终扫描 Source、复查 Target 登记/HEAD 和活动合并状态。恢复消费确认 `REMOVED` 的清理子 ID，可用 `wtg operation FINISH_ID` 查询父记录。
4. 确认普通合并冲突时保留现场，跳过清理。同仓库的 `finish`、`cleanup` 写入口和 `restore` 受冲突门禁约束。手工处置并核实现场后使用新预览。部分完成和写后不明分别记录，保留证据供核实。[Protected Finish 契约](FINISH_CONTRACT.md)

## 6. JSON 输出与错误处理

**[Confirmed]** P0.1 使用内部结构化领域结果和人类可读文本；P0.2 建立正式版本化 JSON Schema、reason code、稳定公开退出码和 Agent 接口。

**[Proposal，当前实施选择]** 已实现的 v1 契约以 [CLI_CONTRACT.md](CLI_CONTRACT.md) 和 [output-v1.schema.json](schemas/output-v1.schema.json) 为准。JSON stdout 恰为一个 UTF-8 对象及换行，固定 envelope 为 `schema_version / command / operation_id / status / data / errors / diagnostics`；人类可读诊断写 stderr，机器诊断写入 `diagnostics`，均不输出内部 Git 命令结果、环境值或用户文件内容。无可靠结果时 `data=null`，未知布尔为 null，破坏兼容须升级 Schema。

公开退出码包含 0（正常检查，含任意三态或不合格预览）、2（参数）、3（安全/授权/平台/锁拒绝）、4（预览失效或观测变化）、5（检查/存储错误）、6（写后结果不明）和 130（变更前取消），1 保留。`finish execute` 的 7 表示合并结果已确认但清理未完成，8 表示普通合并冲突已确认且父终态与锁释放均已核实。是否可执行由业务状态、资格字段和 `reason_codes` 共同表示。[CLI 退出码与原因](CLI_CONTRACT.md#退出码与原因)

## 7. 错误处理原则

- Git 不可执行、退出码异常、输出不可解析、对象缺失和超时必须结构化返回。
- 检查正常完成但无法证明关系时返回 `INCONCLUSIVE`；Git 执行、输入、解析或必需对象读取失败单独报错，不伪造正常三态。祖先查询 0=true、1=false、其他非零=错误，不等同公开 CLI 退出码。
- 预览快照、Journal、Backup Ref 或最终状态无法核实时，阻止危险操作。
- 外部进程可能在复检后写入文件或改变引用。系统不承诺绝对原子安全，发现结果不明时记录为失败或需要核实。
- 错误信息需要包含操作阶段和可执行的诊断上下文，但不把未经处理的 Shell 字符串作为安全判断依据。

## 8. 里程碑边界

- P0.1 只包含 RD → WM → BA → MV、元数据、内部结构化领域结果和人类可读文本，无工作区文件状态扫描。
- P0.2 增加初始完整文件状态/ignored/Hidden Index/子模块扫描、Operation ID、Journal、Cleanup Analyzer、Snapshot、预览失效及正式 JSON/reason code/公开退出码。
- P0.3 增加 Snapshot Validator、最终全量扫描与身份核验、Cleanup Manager、确认、Dry Run、并发控制、删除前 Backup Ref 提交保护及普通 Worktree 移除。
- P0.4 使用 P0.3 已建立的 Backup Ref/Journal，增加 Recovery Manager、分支复用、显式分支重建授权和冲突处理。方案 B 已确认；当前实施选择为 `--confirm ID`，缺失分支另需 `--rebuild-branch`。

每个里程碑先完成对应测试和接口契约。四个里程碑全部验收通过后完成 P0 MVP。Protected Finish 在 P0 之后按 F1～F4 推进，F4 已在本地集成，H2 进入封板复核。

## 9. 实施选择与待确认架构决策

- **[Confirmed]** Go `1.27.5`、Module 和标准库 `flag/testing/os/exec` 基线已确定。
- **[Proposal，当前实施选择]** 逐方法能力、Invocation Policy、身份材料和资源限额已有实现与测试；随机 128 位 Operation ID、CommonGitDir/wtg 的摘要链 Journal、专用直接 Backup Ref、独占 Guardian 锁、v1 JSON 与显式确认详见当前契约。没有自动锁抢占、自动 Ref/Journal GC 或不明状态重放。
- **[Open Question]** 最低 Git 的正式兼容承诺与公开发布/签名/分发流程。精确 Git 2.48.0 未实测，不能以版本号单独放行。
- **[Open Question]** 额外 OS/CPU/文件系统认证、长路径、符号/reparse 路径与 bare-common WM 管理范围扩展。
- **[Open Question]** Journal/Backup Ref 保留期限、用户清除流程、GC 交互、仓库迁移定位，以及故障状态的人工处理工具。
- **[Open Question]** 后续性能目标与支持更复杂 checkout 转换的方案；不通过减少安全检查来达标。

## 当前增量架构（P0.2～P0.4 实施记录）

P0.1 Core继续独立于Safety/Storage；新增FileStatePort只提供文件/对象事实。CLI通过Safety.Engine获取预览，通过CleanupManager执行；Git Adapter只提供受控写Port和事实读取。Journal存CommonGitDir/wtg/operations，不位于被移除的Linked目录；所有持久数据仅元数据/摘要。localfs集中共享路径/reparse检查，没有预建Integration或空模块。

P0.3 当前实施顺序为持锁重扫预览，持久化 `PREPARING`，独占创建并核验指向原 HEAD 的 Backup Ref，重新完整观测，持久化 `REMOVING`。保留早一轮文件扫描及随后的 `MetadataFence`，再次核验备份 commit 后完成最终文件扫描，再执行普通 Git 移除。后验检查确认路径和登记消失、分支未移动、备份仍有效后记录 `REMOVED`。副作用无法确认时保留现场并记录 `NEEDS_REVIEW`。Guardian 锁只协调 Guardian 进程，跨资源写入与断电风险仍存在。[清理写操作契约](CLI_CONTRACT.md#p03-写操作契约)
P0.4实现RecoveryManager位于internal/safety/recovery.go，复用Core事实、Storage和RecoveryPort；不为对称性新建空Package。恢复不依赖旧Target/预览TTL/旧目录身份，保持原父目录身份与路径完全空缺的保守门禁。普通Git add后再次扫描实际文件与完整Worktree记录，失败保留现场和Ref；不会自动删除部分恢复目录/重置分支。公开契约CLI_CONTRACT.md；阶段测试及最终双Git全量验收已通过，不将实现方案追认为用户逐项确认。
