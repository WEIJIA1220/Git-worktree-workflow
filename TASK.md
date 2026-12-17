# 开发记录

> 本文保留各开发阶段当时的记录。历史提交标识和验证目录来自原开发仓库。公开版本的构建与验收证据见 [v0.1.0 发布页](https://github.com/WEIJIA1220/Git-worktree-workflow/releases/tag/v0.1.0)。

> **Protected Finish F1 授权补记（2026-12-14，UTC+8）**　用户选中“创建 `codex/p1-protected-finish` 分支及工作树”并回复“执行下一步”，本轮确认该授权记录。Git 记录显示该分支于当日 18:27:02 从 `b5ab370` 创建，对应工作树为 `<worktrees>/p1-protected-finish/Git-worktree-workflow`。创建授权仅限该分支和工作树。本轮提交范围仅为 `FINISH_CONTRACT.md`，并获准快进同步上述现有工作树。F2 编码、普通 Merge Commit 实现和新增 Worktree 仍待单独授权。

> Protected Finish F4 已通过本地合并提交 `3b47d4b` 进入 `main`。H2 同步主干文档。H2 的 Windows CLI 构建、106 条独立 smoke 和复核状态以最终验证报告为准。当前等待封板复核，本地 Tag、推送和公开发布尚未执行。写操作实测限于 Windows build 22631、AMD64、固定本地 NTFS。macOS/Linux 未实机测试，写入口关闭。
>
> 当前任务和证据见本文末尾的 [F4 主干与 H2 封板复核](#f4-主干与-h2-封板复核)。上方 F1 授权补记及历史各节保留当时的授权范围。

## 当前阶段

F2～F4 已完成实现并进入本地主干。H2 将当前状态和历史候选记录同步到八份文档。H2 构建与 smoke 以仓库外的最终验证报告为准，返回复核后再等待本地 Tag 授权。

## P0.1 阶段历史记录

以下至主干与 H2 封板复核小节之前均为历史记录。各节中的“当前”“下一步”“本轮”“尚未”描述当时的状态和授权。


**最新结果：P0.1已完成实现与验收。** Git2.48.1及2.55.0均完整通过，各427条RUN记录（含子用例），无FAIL/SKIP；54份Go源码摘要无漂移。2.55.0为cli44.316秒、core0.264秒、gitcli1198.790秒，受保护Analyze24.4632016秒/178调用；2.48.1详见下方。两套命令/UTC/退出码与原始日志均已保存。独立静态复审通过，最终vet/格式/diff检查后按计划本地收尾集成、验证main，再建立P0.2独立任务。尚未提交/集成，P0.2～P0.4未开始，MVP未完成；下方“正在运行”等为过程中记录，当前结果以本段为准。

**当前授权与进度（2026-12-13，覆盖下面各历史阶段的停止点）：** 用户明确要求按既定计划连续开发至首版 MVP，阶段测试失败先修复，不删除/跳过测试或降低验收标准，最终执行全量测试。当前已在既有 MV Worktree 开始实现 P0.1-MV；四份准备文档的既有差异保留，受保护 AGENTS/PRD/DECISIONS 不改。按计划依次完成 MV、P0.2、P0.3、P0.4；平台未实际通过写操作安全矩阵不得开放清理/恢复。历史记录中的“仅准备/等待下一步”描述其当时授权，不再作为当前任务的停止条件。

**[Proposal，当前实现选择] MV：** 独立 MergePort；复用 BA 两轮完整观测，在其中插入祖先/闭包读取，公开 Analyze 路径不削减检查。相等直接历史包含；非相等特殊历史不下结论，shallow 有效正向仍成立。负向闭包采用禁用 commit-graph 的 rev-list 及受限 cat-file 原始批读，逐一验证 OID 和原始 parent，所有资源/对象/进程错误单独返回。正式 JSON 留 P0.2。实现选择属于本次开发范围，不追认为用户逐项确认的技术决策。

首轮新增 Core 单测误用非登记的字面路径 main，触发 WORKTREE_REGISTRATION；改为 Fixture 实际 RegisteredPath，保留完整断言。独立队列注入测试另因未初始化 Adapter.features 发生 panic，修正测试构造而非放宽生产检查。

MV 实际补测曾发现两项生产问题并保留失败日志：Git merge-base 读取 Source 之前无关旧父而错误阻断有效正向证据；原始提交中的后置 parent header 被误读为 Git 父边。已改为原始对象哈希校验后的严格连续 parent 段解析、尊重 shallow 的正向路径、入队去重/10000 distinct 节点上限/取消检查；只有独立正向证明成立时才可忽略显式 missing sibling，无证明时仍是对象错误，其他进程/解析/资源错误不吞。

2026-12-13 本轮首次完整回归：Git2.48.1.windows.1 通过，cli46.227秒、core0.267秒、gitcli1222.453秒；427条RUN记录（含子用例），无FAIL/SKIP；受保护Analyze24.6415744秒/178调用。完整命令 `go test -p 1 -mod=readonly ./... -count=1 -timeout=40m -failfast -v`；40分钟是测试包期限，产品30秒/10秒预算不变。Go1.27.5，GOTOOLCHAIN=local/GOPROXY=off/GOSUMDB=off，Git通过WTG_TEST_GIT绝对路径固定。Git2.55.0完整回归正在运行，源码54份Go文件已建立摘要并冻结；尚未提交/集成或进入P0.2。

证据目录：`历史本地验证资料`。包含首轮正向/伪parent失败、对应修复、独立边界测试、完整矩阵原始日志与命令/起止UTC/退出码、源码摘要。独立只读复审通过，不替代完整测试；当前仅Windows实机，不能宣称跨平台安全验证。

P0.1-RD/WM/BA已完成本地集成及相应主干验证，main当前基线为`15db16a899f2cf4c4eece862b772ef8f6308ffbb`，包含BA实现`65600d8`和收尾文档。用户授权下一步后，MV独立分支`codex/p0-1-merge-verifier`与Worktree `<worktrees>/p0-1-merge-verifier/Git-worktree-workflow`已从该基线创建并关联当前聊天。本步仅准备任务、工作区和编码前待审清单；尚未新增MV代码、冻结候选接口或执行MV Fixture。MV、verify及后续安全能力未实现，P0.1/MVP尚未完成。当前准备记录见文末，历史记录保留其当时状态。

2026-12-12 历史进展：提交前补测曾在既有只读安全 Fixture 触发30秒超时；随后完成隔离60秒诊断及三项小范围查询优化。该轮正式30秒安全路径、Git 2.55完整回归及Git 2.48.1定向矩阵通过，但2.48.1安全样本仅余约0.887秒。失败经过与后续改进均保留，不能将当时样本外推为稳定性能或跨平台验收。

2026-12-12 历史收尾门槛验证：用户要求Git 2.48.1完整安全Fixture连续3次，最大Analyze≤27秒。该轮三次安全断言均通过，但最大28.3816503秒，未达门槛，按约定停止。随后用户授权按原计划连续推进；本轮实施受限单轮发现复用，新的固定三次最大24.3544921秒、最小余量5.6455079秒，门槛已通过，P2/缓存补测及双版本全量均完成。未通过追加样本、跳过测试或放宽标准取得通过。

**[Confirmed]** 按原实施计划、原步骤推进，不新增“执行约定”；重要阶段汇报，测试失败先定位修复，不删减/跳过测试或降低标准。BA收尾后已按停止条件汇报；用户随后授权下一步，本轮只准备MV独立工作区和任务范围，完成后停止，下一步细化MV候选契约再审核，不直接开始编码。

## 历史记录：P0 准备与已完成事项

- PRD 已完成初步审核，保留 15 章产品定义与四个 P0 里程碑。
- 技术决策分析、项目规范、架构、测试规划和详细实施计划已建立。
- 第 2 步建立 [DECISIONS.md](DECISIONS.md) 与 [P0.1-CONTRACT.md](P0.1-CONTRACT.md)，并按独立审查意见修订候选契约。
- 第 3 步已同步 PRD、ARCHITECTURE、TEST_PLAN、IMPLEMENTATION_PLAN、PROJECT_CONTEXT、AI_RULES、TASK 和 README。此前完成 RD 候选契约及对应状态修正；本轮实现最小初始化与 RD，不把后续接口提案视为已批准。
- **[Confirmed]** Go、独立 CLI、系统 Git Adapter、恢复 B、Operation ID Backup Ref、Windows 开发与三平台安全门禁已确认，具体实现方案未全部确认。
- RD 阶段建立 go.mod、cmd/wtg 帮助入口、Core 的 DiscoveryPort/身份比较和 Git Adapter 的 RD 实现；WM 本轮添加 WorktreePort、列表/单项检查与 list/inspect 文本 CLI。测试复用 tests/fixtures/ 的独立仓库辅助器。无第三方依赖、无 go.sum；verify 和安全清理/恢复尚未实现。
- 已安装并验证 Go `1.27.5` Windows AMD64，路径为 `历史本地验证资料`；官方 ZIP 的 SHA256 与文件大小均匹配，用户 PATH 已保留原项并加入 Go bin，新终端生效。Git 为 `2.55.0.windows.3`。工具链验证不代表产品 Git 能力或 Fixture 已验收。
- 基线准备前，本地 main 无首提交，11 份 Markdown 未跟踪；origin 只读查询未发现远程分支。此次获准的初始提交仅纳入这 11 份现有文档，保留用户修改的 AGENTS.md。
- 文档初始提交已完成：`00f17333fe9a2146bdc7b83d14e5dfb9f7a4bf14`（`docs: establish Worktree Guardian planning baseline`），仅包含 11 份现有 Markdown 文档；源工作区保持 main，提交后干净，无 Push。
- 首个 RD 开发分支为 `codex/p0-1-repository-discovery`，基于上述 main 初始提交。Codex 管理 Worktree 路径为 `<worktrees>/p0-1-repository-discovery/Git-worktree-workflow`，已附加当前聊天；后续 RD 工作在此目录执行。
- 上一步启动准备的实际结果已随 RD 实现和状态记录纳入 `5e4ffce`；RD 已实现并完成本地集成。启动准备记录不代表 WM/BA/MV 已实现。

## 历史记录：MV 准备阶段约束

- AGENTS.md由用户维护。本轮只在新MV工作区同步TASK、IMPLEMENTATION_PLAN、README和PROJECT_CONTEXT的任务/状态记录；不修改生产代码、测试代码、PRD、AGENTS、DECISIONS、P0.1-CONTRACT、ARCHITECTURE、TEST_PLAN、AI_RULES或Go Module/依赖。候选接口和算法不因创建工作区自动确认。
- Go安装和RD/WM/BA本地集成已完成，不重复初始化或安装依赖。本轮已获新MV分支/Worktree准备授权，不Commit、合并、Push或清理旧Worktree；main、RD、WM、BA工作区保持原样，只有MV工作区开展后续任务写入。
- **[Confirmed]** 按此前用户契约修正指令，bare-common Linked 采用方案 A，仅 RD Discover 只读成功并标 BARE_COMMON；直接 bare 根 UNSUPPORTED_BARE。RD 不实现 BARE_ADMIN 或危险操作。现有 WM 对该布局的 list/inspect 返回 UNSUPPORTED_REPOSITORY_LAYOUT，BA 透传；未来管理登记表示另行审核，PRD/ARCH/TEST 的旧待审描述本轮不改。
- **[Confirmed]** 契约原第404行列出的 BA 类型/端口/查询/错误/能力/集合门禁/预算提案已由用户确认。本次不等于批准 MV、版本发布门槛或未来阶段的全部 Proposal。
- 产品与测试一律禁止 `git worktree remove --force` 或等效 `-f`，不得失败后强制重试。
- 一个 Worktree 一个任务，不允许多个写 Agent 同时编辑同一 Worktree；只读审校可并行。
- MCP/Skills 后置，不为模块完整性预建空 Package，不提前设计详细实现。

## 历史记录：P0 准备阶段待办

- 准备MV候选契约：祖先查询、负向闭包、结果/错误、最终复检、verify文本接口与平台测试范围。既有BranchPort仍只有ResolveCommit/InspectHistory/AheadBehind，不为MV添加空实现或占位；本步不冻结未来接口、不修改BA。
- **[Confirmed]** Go `1.27.5` Windows AMD64、Module `github.com/WEIJIA1220/Git-worktree-workflow` 和标准库 flag/testing/os/exec 基线沿用，现已有 go.mod。其余未来阶段 Proposal 不自动获准。
- **[Confirmed]** 启动准备步骤的 Go 安装、首次文档基线 Commit 和首个 RD 分支/Worktree 授权已执行完成；分支为 `codex/p0-1-repository-discovery`，Worktree 已由 Codex 管理工具创建并附加当前聊天。沿用上述实际路径，不重复建立隔离目录。
- **[Proposal]** RD 必检 rev_parse、absolute_git_dir、path_format_absolute、show_object_format、bare_detection；分别通过 --absolute-git-dir 与 --path-format=absolute --git-common-dir 取得绝对路径，公共 bare 另以绝对 common scope 查询。PathEvidence 分 AbsoluteState/ResolveState；SameRepository 缺身份/不可比为 PARTIAL，不能用路径升级为 MATCH。
- **[Proposal]** 单命令10s、Discover30s、每命令stdout+stderr合计1MiB，遵守更短父 context。**[Open Question]** 平台目录身份采集、路径编码及资源行为须在独立 tests/fixtures/ 中验证，不能由版本号或本机安装结果代替能力验收。
- **[Proposal]** Git 2.48.0 仅为便于验证 no-lazy-fetch 的非阻塞测试基线；测试 Git for Windows 2.48 与当前版，以行为能力而非单一版本号为准。
- P0.2 的 Journal/JSON/reason code/退出码、P0.3 的锁/精确执行顺序/崩溃矩阵、P0.4 的 Ref 生命周期/恢复交互在对应阶段确认，不阻塞 RD。
- 启动准备及历史集成记录保留；WM 原始分支基线为 `719c683`，实现提交 `2609c6a` 已进入 main，RD 分支保留 `5e4ffce`。WM 文本 CLI 与普通错误行为已通过阶段审核；正式 JSON/reason code/稳定公开退出码仍归 P0.2。

## 历史记录：P0.1 实现与验证说明

- Core 只消费 DiscoveryPort；SameRepository 仅比较本机进程内身份材料，缺身份或不可比为 PARTIAL，明确冲突为 MISMATCH。Windows 当前实现为 volume serial + 64-bit file index，POSIX 为 dev+ino；未声称支持所有文件系统。
- Capabilities 无仓库参数，首次只返回版本与 UNVERIFIED 快照；Discover 在实际 scope 执行严格解析的行为探测后记录五项能力，避免 UNVERIFIED 阻止自身探测。HEAD 的 show-ref --exists 额外能力区分确实缺 Ref 与读取错误；本地 commit 类型读取用 no-lazy-fetch，缺对象不标 unborn。
- Discover 处理普通/Linked/separate-git-dir、bare 根拒绝、bare-common Linked 成功、unborn/detached/SHA-256；PathEvidence 两层状态分开。最终重读 Gitdir、common-dir、顶层与 HeadState，发现可见变化即失败，不保证原子快照。
- 子进程固定绝对 Git 路径、argv、不经 Shell，拒绝脚本 wrapper；危险/未知 GIT_* 剥离，仅诊断名称，内部严格选项可拒绝未知项；正常配置/include 保留，不关闭 ownership 保护。单命令10s、Discover30s、stdout+stderr合计1MiB 为本轮内部默认值，不是公开 CLI 参数。
- 测试仅在拥有的临时 Fixture 内准备提交/分支/Worktree。覆盖状态不变性、损坏 HEAD/Ref/缺对象、能力回显、环境重定向、global include、helper/lazy-fetch 对照、可见并发变化及真实进程超时/取消/合计输出边界；不使用 force 移除。
- 验证通过：Windows 当前环境下 `go test ./... -count=1`、`go vet ./...`、`go run ./cmd/wtg --help`；`gofmt -l cmd internal tests` 无输出，`git diff --check` 通过。设置 `GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`，未下载依赖。Linux amd64 与 macOS arm64 的 `CGO_ENABLED=0 go build ./...` 通过，仅为交叉编译验证，未在这些平台运行测试。
- Windows 当前 Git `2.55.0.windows.3` 为本轮运行验证范围。Git for Windows 2.48、macOS/Linux 运行、UNC/网络盘/ReFS/长路径、真实权限失败及完整后代进程回收仍未验证；不能据交叉编译开放危险能力。外部进程仍可在最后检查后改变文件，OS 元数据 I/O 也不承诺可强制取消。

## 里程碑衔接

1. **[Confirmed] P0.1**：RD → WM → BA → MV 串行。list/inspect/verify 只读元数据、内部结构化结果和文本；无文件状态扫描、Journal/Backup Ref 写入、正式 JSON/reason code/稳定公开退出码。
2. **[Confirmed] P0.2**：初始文件状态/ignored/Hidden Index/子模块扫描，Cleanup Analyzer、Snapshot、预览失效、Operation ID/Journal 及公开机器契约；不移除 Worktree。
3. **[Confirmed] P0.3**：最终全量扫描和身份复查、确认、并发控制、普通移除与结果核实。删除前 Journal/Backup Ref 已持久化、建立和验证；精确顺序待本阶段设计。
4. **[Confirmed] P0.4**：使用上述恢复依据完成方案 B 有限恢复；原分支复用、缺失分支显式授权重建、移动分支不覆盖。

前一任务经测试审核并合并、验证 main 后再启动下一任务；P0.1 不保留共享接口冻结后并行写入的例外。四个里程碑全部通过才算 P0 完成。

## 历史记录：MV 准备阶段下一步

在已关联的MV工作区细化候选契约并提交用户审核，先明确内部祖先/闭包能力及复检边界，再实施MV与verify；本步完成任务准备后停止。RD/WM/BA工作区继续保留，不并行修改共享代码、不清理。bare-common的现有WM拒绝及相对backlink边界保持；BA的Windows验证不作为MV跨平台验收。P0.1仍缺MV及集成验收，四个P0里程碑尚未全部完成。

## RD 首轮修正验证（2026-12-11）

- 修正环境变量名在 Windows 与 Unix 的大小写语义，并扩展 HEAD 错误类别、`.git` 目录/文件 Target 与 Git marker I/O 错误处理。此轮只改 RD 代码和测试；未实现 WM/BA/MV 或清理、恢复、JSON、Journal。
- Windows Go 1.27.5 / Git for Windows 2.55.0 下，`go test -mod=readonly ./... -count=1`、`go vet -mod=readonly ./...`、`gofmt -l .`（无输出）、`git diff --check` 均通过；Go 命令设置 `GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`。
- `wsl.exe --status` 未成功且本机无可用 Linux 环境；Linux/macOS 实机测试本轮未运行。交叉编译不替代实机测试。本地权限分类使用注入测试验证映射，Windows ACL 拒绝访问的实际文件系统行为未验证。
- 本轮 RD 修正已纳入 `5e4ffce`，并已快进合并到 `main`；未 Push。Linux/macOS 实机测试和 Windows ACL 实际拒绝访问仍未验证。

## RD 集成收尾（2026-12-11）

- `codex/p0-1-repository-discovery` 提交 `5e4ffce` 已完成 RD 实现、测试和允许的状态文档更新。
- `main` 已从 `00f1733` 快进到 `5e4ffce`；RD Worktree 与源 `main` Worktree 均干净。
- 在 `main` 上使用 Go 1.27.5 绝对路径验证：`go test -mod=readonly ./... -count=1`、`go vet -mod=readonly ./...`、`gofmt -l .`（无输出）和 `git diff --check` 均通过。
- 本地 `go`/`gofmt` 未在当前 PATH 中，验证使用已安装工具链绝对路径；未安装依赖、未 Push。
- Linux/macOS 实机测试和 Windows ACL 实际拒绝访问未完成；交叉编译或注入测试不替代这两项实测。

## WM 首轮实现与验证（2026-12-11）

- 分支 `codex/p0-1-worktree-manager`，HEAD `719c683`，本轮开始时工作树干净；代码和必要状态文档保持未提交，暂存区无内容差异。
- Core 新增 WorktreePort 和 WorktreeManager，不提前声明完整 BA/MV GitPort；组织当前角色、共享分支和部分元数据诊断。Git Adapter 实现 ListWorktrees/InspectWorktree、严格 NUL porcelain 解析、Gitdir/common-dir/入口/backlink 交叉核验和可见变化拒绝，不作清理决策。
- CLI 实现 `wtg list [--repo <path>]`、`wtg inspect <worktree-path> [--repo <path>]` 的文本输出，支持路径前后 `--repo`；精确路径使用词法或实体匹配，不进行全路径小写或末级目录模糊选择。控制字符与非 UTF-8 字节安全转义，诊断写 stderr，失败不发布正常 stdout。普通 0/非零行为仍为内部开发状态，不是稳定公开退出码。
- 独立 Fixture 覆盖主/Linked/separate-git-dir、SHA-256、detached/unborn、锁定及理由、缺失/Prunable、损坏 HEAD、反向关联冲突、公共目录替换、读取期间锁变化；纯逻辑测试覆盖共享分支、当前目录替换和具体错误透传。全零 HEAD 仅为待核验值，不能伪造 Commit 或直接认定 unborn。
- 解析测试覆盖空格/Unicode/换行值、平台路径编码、未知属性、重复必需字段、冲突模式与截断 NUL；命令错误、能力退出 129、超时/取消/输出超限均不会返回伪成功空列表。主目录身份不可用也不能标 COMPLETE。
- 文件/索引/Refs/登记只读不变性通过；文件中存在修改、暂存、未跟踪和 ignored 内容不触发产品扫描或修改。测试不运行强制移除、自动 prune/repair 或真实项目破坏性操作。
- Windows Go `1.27.5` / Git for Windows `2.55.0.windows.3`：最终 `go test -mod=readonly ./... -count=1`、`go vet -mod=readonly ./...`、`gofmt -l .`（无输出）、`git diff --check` 均通过。Go 使用已安装工具链绝对路径，并设置 GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off，无依赖下载。既有 Go 文件仅统一到 gofmt 的 LF 表示；未修改其 RD 内容，已核对并刷新内容相同文件的 Git 索引状态，暂存差异为空。
- 实际只读烟测：`go run -mod=readonly ./cmd/wtg list --repo .` 正确列出当前三个登记项及 Main/Linked/Current；`go run -mod=readonly ./cmd/wtg inspect . --repo .` 成功核验当前 WM Worktree。输出明确“文件状态未扫描；清理资格未评估”。
- 边界：bare-common Linked 的 RD 发现继续支持，WM list/inspect 暂返回 UNSUPPORTED_REPOSITORY_LAYOUT，未擅自引入 BARE_ADMIN。从 Linked 入口不能可靠定位 separate 主根时保留 PARTIAL；相对管理 backlink 不支持完整 inspect。Git 可能省略损坏管理项，本轮不声称审计全部管理目录。
- 首轮实现修正前的限制：逐项检查重复全清单/RD 查询，清单规模增大时有 O(n²) 解析开销及 30s 内部整体预算限制；后续审核修正见下节。外部进程竞态、权限和不同文件系统身份能力仍需后续平台实测；Linux/macOS、Git 2.48、Windows ACL/长路径/UNC/ReFS 本轮未运行，不能宣称通过或开放危险能力。
- 下一步：用户审阅 WM 代码、范围及验证结果；获准后再提交、集成并验证 main，之后才规划 BA。本轮不将 WM 或 P0.1 标记为已集成完成。

## WM 审核修正与验证（2026-12-11）

- 本轮由用户授权修复审核问题，继续保留当前 WM Worktree 的既有修改；不创建开发分支或 Worktree，不提交/合并/Push，不进入 BA。
- 零 HEAD + detached 是 Git 可报告的异常登记，解析器保留 UNREADABLE/PARTIAL 和诊断；损坏 Linked 不再阻断健康 Main 的 inspect。
- Registration 回到候选 NOT_CHECKED/REGISTERED/PRUNABLE/INCONSISTENT；完整性由 MetadataState 单独表达。仅明确关联冲突设 INCONSISTENT；缺目录、缺身份、未知 separate 主根不伪造确定冲突。Main 的 AdminBacklink 为 NOT_APPLICABLE。
- prunable 测试使用 List 返回的 RegisteredPath，真正覆盖目录缺失的 PATH_UNAVAILABLE，避免 Windows 路径大小写导致提前登记匹配失败的假阳性。backlink 测试另直接验证关联实体冲突。
- WorktreeList 新增公共诊断，list/inspect 保留 ENV_STRIPPED 并只输出变量名一次，不复制 RD 的登记未评估提示；测试核实变量值不泄露。
- Capabilities 保持方法内实际行为探测，补充 UNVERIFIED → UNSUPPORTED（129）→ SUPPORTED 和快照 map 副本断言，不增加全局 gate。
- list 使用新增只读 ObserveWorktrees：一次入口 Discover、首尾两次原始清单，以及两轮本地 HEAD/入口/commondir/backlink/目录身份观测。各项仍标 PARTIAL；不自行解析 refs/packed-refs/reftable，不宣称对象可读。完整 Ref/对象及身份检查仍由 inspect 执行，成功为 COMPLETE。CLI 和 README 明示此边界，不用提高超时掩盖重复查询。
- 新增独立 Fixture 回归：10 个 Worktree、每树 1,000 文件和 Git 调用次数；两轮间修改 HEAD/.git/backlink/commondir 或替换根/Gitdir；Discover 后 unborn 首提交/切换分支；缺对象的完整 inspect。首轮定向规模观测为约 2.48s，完整 P95 基准尚未验收。
- Windows Go 1.27.5 / Git 2.55.0.windows.3 最终验证通过：`go test -mod=readonly ./... -count=1`（gitcli 209.848s）、`go vet -mod=readonly ./...`、`gofmt -l .`（无输出）、`git diff --check`。Go 使用已安装工具链绝对路径，设置 GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off，未安装或下载依赖。
- 在审核时同一个 10 树、每树 1,000 文件的 Fixture 上，修复后二进制连续三次 list 均退出 0，用时约 2.37s / 2.16s / 2.33s；仅为定向观测，不声称完成 30 次 P95 验收。实际项目只读烟测 list/inspect 成功，前者 PARTIAL、后者 COMPLETE，剥离诊断只含名称。
- 未修改 AGENTS、PRD、DECISIONS、P0.1-CONTRACT、ARCHITECTURE、TEST_PLAN、AI_RULES、IMPLEMENTATION_PLAN、Go Module 或 RD 实现。Linux/macOS 实机、Git 2.48、Windows ACL/UNC/ReFS/长路径仍未验证；外部进程在最终读取后写入的竞态与 OS I/O 取消限制仍存在。下一步等待用户审核修正，再按授权提交与集成，不自动进入 BA。

## WM 集成收尾（2026-12-11）

- 用户确认 DeepSeek 审核结束、修复完成并要求执行下一步；本轮按既定流程提交、快进合并并验证 main，不启动 BA。
- 提交 `2609c6ac5d65f4f2250edef91707931af1d58b57`（`feat: implement P0.1 worktree manager`）包含已审核的 17 个 WM 实现、测试和状态文档路径；未改受保护文档、Go Module 或既有 RD 实现。
- 本地 main 从 `719c683` 以 `git merge --ff-only codex/p0-1-worktree-manager` 快进到 `2609c6a`，无冲突；主干源码树与 WM 提交一致。
- 在 main 使用 Go 1.27.5 绝对路径，设置 GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off：`go test -mod=readonly ./... -count=1` 通过（gitcli 170.287s），`go vet -mod=readonly ./...` 通过；帮助、list 和 inspect 的只读烟测均成功。主树角色正确，list 为 PARTIAL、inspect 为 COMPLETE，诊断只显示变量名称。
- main 检出受本机 core.autocrlf=true 影响，最初 gofmt 报告 CRLF。逐文件核实仅换行不同后执行 gofmt 规范化为 LF，最终 `gofmt -l .` 无输出、`git diff --check` 通过；规范化后的 Git 内容差异与暂存差异均为空，未修改 Git 配置。
- README/PROJECT_CONTEXT/TASK 同步实际集成状态；收尾文档单独提交并快进同步。RD/WM 分支与 Worktree 保留，未创建 BA 分支或 Worktree，未 Push。Linux/macOS 实机、Git 2.48 和未覆盖 Windows 文件系统场景仍未运行；P0.1 尚未完成。

## BA 独立任务准备（2026-12-11）

### 任务与开发基线

- Task ID：`P0.1-BA`，依据 [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md#p01-ba--branch-analyzer) 的 Branch Analyzer 任务；继续 RD → WM → BA → MV 串行路线。
- 基线：本地 `main`，Commit `0a17c369d43242c600648ff035e5f8b17c69d168`；创建前 main 与 WM 工作区均干净。
- 分支：`codex/p0-1-branch-analyzer`；Worktree：`<worktrees>/p0-1-branch-analyzer/Git-worktree-workflow`。通过 Codex 管理工具创建并附加当前聊天，当前 HEAD 与基线一致，尚无 BA Commit。
- **[Confirmed]** 本步仅准备独立任务与开发 Worktree。仅本目录 TASK.md 记录任务，既有代码与其他工作区文件不变；不表示 BA 已实现或整个 P0.1 已完成。

### BA 候选工作范围

**[Proposal]** 沿用现有实施计划，待 BA 契约审核后实现：

- 输入为已选定、经完整元数据核验的 Worktree 与显式 Target；Source 固定为该 Worktree 的 HEAD，不能使用 Adapter 当前目录的 HEAD 替代。
- Target 暂限本地分支或完整 Commit ID，解析后固定端点与规范 Ref；不自行扩大到远程引用、tag 或任意 revision expression。
- 输出内部 BranchAnalysis：Source/Target 完整 OID、Source scope、分支及共享检出、ahead/behind 的 Known/值，以及 shallow、replace/grafts 等历史限制事实。
- 复用 RD/WM 与 Git CLI Adapter；按需求增量定义小接口，保留 ObserveWorktrees，不为完整 GitPort 增加空实现。
- 不以完整父历史闭包为 BA 前置，也不以计数推导合并三态。负向闭包证明与 IsAncestor 的具体实现留 MV 阶段审核。
- 本任务不实现 MV 三态、verify、文件状态扫描、正式 JSON/reason code/公开稳定退出码、Journal、Backup Ref、清理或恢复。

### 计划验收清单

**[Proposal]** BA 实现阶段至少验证：

1. Source 正确来自所选 Worktree；跨 Worktree HEAD 不混用，detached 可解析，unborn 明确返回无可解析 Source 的错误。
2. Target 本地分支/完整 OID 精确解析并验证为 Commit；非法语法、选项注入、任意 revision expression、错误 scope、缺失 Ref/对象均有分类结果。
3. 固定 OID、规范引用、共享检出与独立 Git Fixture 一致；查询期间可见的关键状态变化不会拼成正常结果。
4. ahead/behind 方向正确；历史不足时 Known=false 或分类错误，不伪造 0/0，不将计数当合并证据。
5. 历史限制元数据与执行/对象错误分开表达；辅助计数或非必要闭包不能阻断未来合法相等/正向证明。
6. 不 fetch、不修改 Ref、不扫描工作文件；RD/WM 回归通过。测试仅使用 tests/fixtures/ 的独立临时仓库。

### 下一步骤与待审事项

- **[Open Question]** RefInput、ResolvedCommit、CommitCounts、HistoryFacts、BranchAnalysis 的最小字段及错误分类；候选内容见 P0.1-CONTRACT §4～§6。
- **[Proposal]** 审核小型 BranchPort 与 ResolveCommit/InspectHistory/AheadBehind 的增量边界，不提前要求 MV 方法或固定未来包拆分。
- **[Open Question]** 计数失败/未知的处理、限制元数据读取、端点复检、逐方法能力和资源预算。CLI 是否扩展文本参数另行审核，本步保持现有 list/inspect 行为。
- 已核对分支、HEAD、main 基线、Git Worktree 登记与 Codex 附加信息。本步未运行代码或 Fixture 测试，不将既有 Windows 通过记录外推为 BA 已验证。
- 完成本步后停止等待审核；下一步为 BA 候选契约审阅与细化，不能直接进入编码。

## BA 候选契约细化（2026-12-11）

- 用户在独立任务准备后要求执行下一步；本轮复用既有 BA 分支/Worktree，起始 HEAD/main 均为 `0a17c36`，仅 TASK.md 带有上一步未提交准备修改，已保留。
- 核对现有 Core、WM、Git Adapter、实施/测试/产品文档及 Git 官方解析/计数说明；结合只读独立复核，只修改 P0.1-CONTRACT、IMPLEMENTATION_PLAN、TASK，不修改产品决策或现有代码。
- **[Proposal]** 新增仅三个查询方法的 BranchPort，不嵌入 WorktreePort；Core 分别复用 WM 和分支能力。Source 通过完整 inspect 选定，BranchAnalysis 带 Repository/SourceWorktree，不把 list 的 PARTIAL 当完整核验。
- **[Proposal]** Target 类型显式为本地分支或完整非零 OID；禁 DWIM、revision expression 和自动 tag peeling，验证原对象确为 Commit。Source 只取所选树的 HEAD，detached 可读、unborn 为引用错误。
- **[Proposal]** BranchQuery 按需请求历史/计数，零值不遍历；History.Checked 与 ObservationKey 区分未检查、限制事实和变化，CommitClosure 保持 NOT_CHECKED。计数 Known=false 有原因，已请求查询的真实失败独立报错，未来 MV 不依赖辅助计数。
- **[Proposal]** 前后复检端点、仓库/Worktree 关联、相关登记和已读取限制证据；变化与读取失败分开。候选整体30s/单命令10s/合计输出1MiB，不承诺绝对原子安全或跨平台已验收。
- BA 不实现 IsAncestor、负向闭包开关、MergeVerdict 或 verify；MV 三态/证明方向保持原义。契约中旧闭包参数引用仅改为 MV 阶段增量能力，避免 BA 接口放置 stub。
- 契约 §11.1 增加 BA-01～BA-15 定向验收矩阵；实施计划 BA 任务同步依赖、候选文件、步骤和验收，不提前展开 P0.2～P0.4 细节。
- **[Open Question]** 用户是否采纳小接口、BranchQuery 的按需查询、结果证据字段、严格 Target 类型、计数错误边界与临时预算；实现期间的私有辅助拆分/比较键编码再验证。verify 参数、最低 Git 最终值和发布矩阵仍未冻结。
- 文档验证通过：git diff --check、三份文档代码围栏配对、15 项 BA 候选用例及修改范围核对。只有这三份文档有差异，源码/测试/Module/受保护文档无差异，暂存区为空，HEAD/main 均仍为 0a17c36。
- 本步只做文档审阅与静态核对，未运行 Go、Fixture 或平台测试，未创建新分支/Worktree，未暂存、Commit、合并或 Push。完成后停止等待用户审核，不进入 BA 编码。

## BA 候选契约二次审查修正（2026-12-11）

- 用户提供独立审查结论，并补充 P1 第1～4项、P2 第5～8项与第9项原文。本轮结合现有源码和两项并行只读复核修正上述三份候选文档，保留进入本轮前的未提交修改；HEAD/main 仍以 `0a17c36` 为基线。
- 第1项采用方案 A：不新增错误类别。RD 的 bare-common Linked Discover 成功不变；WM 的 UNSUPPORTED_REPOSITORY_LAYOUT 拒绝、BA 透传按方法区分。另将 BA 新用户参数分类限定上下文，不改已有 RD/WM 的损坏 HEAD/对象等错误边界。
- 第2～3项：§8.4 命令矩阵纳入 check-ref-format、show-ref --exists；§5.1 补 0/1/2/129/其他、坏输出及 Runner 错误优先规则。§5.2 固定 BA 增量能力键、实际路径触发与状态转移，复用已有 ref_exists/no_lazy_fetch；grafts 作为有界 OS 读取，禁 commit-graph 作为固定 argv + Fixture 行为验收，不造效果无法由普通调用证明的全局能力 gate。
- 第4项作必要调整：WM 正常 List 项均为 PARTIAL，不能全部拒绝。**[Proposal]** 采用分支/关联证据的集合失败关闭门禁，不返回成功但可能漏项的数组；无法包含或排除潜在占用、OBSERVATION_FAILED/INCONSISTENT 为 WORKTREE_REGISTRATION，可比较变化为 STATE_CHANGED。WM 顶层错误透传，不解析诊断 Message，也不对全部邻树做完整对象 inspect。
- 第5～8项：纠正 WM 尚待完成/冻结的旧时态；构造候选为 NewBranchAnalyzer(*WorktreeManager, BranchPort)，IsAncestor 标为 MV-only；BA-14 补 bare-common、相对 backlink 与邻树证据不足；WorktreeRecord 片段补已有 BranchWorktrees，说明 BA 不能直接信任缓存集合。
- 第9项：Ahead/Behind 改为可达提交集合差的大小，完整计数 argv 明确 `-c core.commitGraph=false` 在 rev-list 之前。保留 BA-01～BA-15 主编号，增量补齐错误/能力/集合及复检子用例，不重写三态规则或后续阶段。
- 自主补充的 **[Proposal]**：嵌套符号分支暂拒绝，普通 HEAD→直接本地分支不受影响；通过只读 Git Ref API 区分别名，不把规范化输入名冒充已核对的终点。**[Open Question]** 该限制、集合门禁、构造接口、能力矩阵及既有 BA 查询/预算提案仍待用户审核，不标 Confirmed。
- 静态验证通过：`git diff --check`；三份文档代码围栏配对；BA-01～BA-15 恰好15个唯一主编号。修改范围仅 P0.1-CONTRACT、IMPLEMENTATION_PLAN、TASK，另外38个项目文件的 SHA256 与进入本轮时一致，源码/测试/Module/受保护文档无变化；暂存区为空，HEAD/main 均仍为 `0a17c369d43242c600648ff035e5f8b17c69d168`。
- 本轮只做文档审查和静态验证，不运行 Go/Fixture 测试；BA 的真实行为、Git 版本和平台能力须在获准编码后验证。未编写业务代码、安装依赖、创建分支/Worktree、暂存、Commit、合并或 Push；完成后停止等待审核。

## BA 首轮实现与验证（2026-12-11）

### 授权与实现范围

- 用户明确确认 P0.1-CONTRACT 原第404行的 BA Open Questions 并要求进入下一步骤。本轮沿用既有 BA 分支/Worktree、HEAD `0a17c369d43242c600648ff035e5f8b17c69d168`，保留进入本轮前 P0.1-CONTRACT、IMPLEMENTATION_PLAN、TASK 的未提交修改。
- Core 新增 `internal/core/branch.go` 与测试：BranchPort 仅 ResolveCommit/InspectHistory/AheadBehind，NewBranchAnalyzer 复用已有 WorktreeManager。Source 为完整 Inspect 所选树的 HEAD；Target 显式本地分支/完整 OID。内部结果包含固定端点、Source scope、共享检出、可选计数和历史限制，不提供合并结论或清理许可。
- Adapter 新增 `refs.go`、`history.go`：严格 Ref/原对象类型解析，逐方法能力状态，限制元数据的有界内容观测键及复检；计数使用固定完整 OID，禁 commit-graph，不做自动 peeling、fetch 或错误降级。未知计数仅用于未请求/已正常识别的限制；实际失败返回分类错误。
- 正常 WM List 项的 PARTIAL 标签不单独拒绝；每个报告项须能凭关联及本地 HEAD 证据被包含/排除，否则 WORKTREE_REGISTRATION。bare-common Linked 和相对 backlink 保持既有 WM 边界。Source/Target、目录身份、登记、邻树包含/排除依据及已请求历史均前后复检，可见变化不发布成功结果。
- 复用现有包，不增加新 Package。新增测试为 core/branch_test.go、gitcli/branch_test.go、refs_test.go、history_test.go、branch_policy_test.go；tests/fixtures/branch_fixture.go 仅添加当前所需的 CommitEmpty/OID 辅助方法。既有 Adapter 增加能力键；repository.go 仅复用已验证的固定 Git 安全开关识别结果，每次仍读 HEAD/Ref/对象，不缓存仓库事实。
- 未实现 IsAncestor、父历史闭包、MV 三态、verify 或新 CLI 命令；未扫描工作文件/索引/子模块，未实现正式 JSON、Journal、Backup Ref、清理或恢复。README、PROJECT_CONTEXT、契约和实施计划仅同步确认及当前交付状态；AGENTS、PRD、DECISIONS、AI_RULES、ARCHITECTURE、TEST_PLAN、Go Module/依赖未修改。

### 测试与审查结果

- 在独立临时 Git Fixture 验证第三 Linked 入口分析另一不同 HEAD 的树、3/1 及反向1/3计数、可读相等、SHA-1/SHA-256、完整 OID 大小写、branch/tag 同名、原 tag/tree/blob、缺 Ref/对象、detached/unborn/separate/bare-common、相对 backlink 和损坏邻树。补充 Source/邻树真实嵌套符号分支 Fixture，确认普通直接分支先成功，随后保留较早 WM 错误或 WORKTREE_REGISTRATION，不发布漏占用的成功集合。
- Runner 替身覆盖 Ref 查询退出矩阵与资源错误优先、损坏输出/计数溢出、能力初态/转移/快照副本/按需调用；Core 替身覆盖共享检出、查询选择、Source/Target/邻树/历史变化、具体错误透传、较短父期限与取消。错误测试分别抵达 History/Counts 阶段，不被前置 Resolve 截断。
- 历史 Fixture 覆盖 shallow、replace、grafts/纯注释、grafts bool 不变但内容变化、元数据读取故障、commit-graph 缓存存在且计数所需父 Commit 缺失。Git 可能在损坏 replace Ref 时 warning 后仍退出0；实现对非空 stderr 拒绝完整枚举成功，真实损坏 Ref 和注入测试均覆盖。
- 只读安全 Fixture 保留已修改/暂存/未跟踪/ignored 文件，比较工作内容、索引、Ref 和 Worktree 登记。promisor 缺对象与 TRACE2 证明无隐式 fetch/helper，独立负/正对照证明观察器有效；测试不在真实项目执行破坏性操作，不使用 force 移除。
- 两名只读审查员核对 Core/Adapter 与已确认 BA 契约；修正了跨 Linked Fixture、查询阶段错误覆盖和损坏 replace 枚举等问题。最终窄范围复核未发现确定实现阻塞；静态审查不代替测试或用户代码审核。
- 保持整体30s/单命令10s/每命令合计1MiB，不用放宽预算掩盖 Windows 进程开销。计数前后直接比较限制观测，避免嵌套重复；公共仓库的固定 bool/对象格式合并为严格两行查询，仍逐边界读身份与配置。组合查询129为 UNSUPPORTED_CAPABILITY，不据此猜测或更新单个能力键。优化后安全 Fixture 的 Analyze 在原预算内完成，未宣称完整性能验收。

### 实际验证命令与边界

- 环境：Windows AMD64、Go `1.27.5`、Git for Windows `2.55.0.windows.3`。使用已安装工具链绝对路径，设置 GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off；未安装或下载依赖，未改 PATH。
- `go test -mod=readonly ./... -count=1` 通过：cli 19.013s、core 0.157s、gitcli 395.192s；入口及 Fixture 包无独立测试。此后生产逻辑未变，仅补充上述 alias 测试。
- 补充 `go test -mod=readonly ./internal/gitcli -run '^TestBranchSourceAndNeighborAliasesFailClosed$' -count=1 -v` 通过（gitcli 41.187s），两个子用例均实际执行。
- `go vet -mod=readonly ./...` 通过；`gofmt -l .` 无输出；`git diff --check` 通过。Windows checkout 的27份既有 Go 文件最初为 CRLF，仅在逐一核实规范化 Git blob 与 HEAD 相同后转为 gofmt 的 LF，并刷新相同内容的索引 stat；没有将这些文件的内容暂存或改入差异。两处真实既有代码修改仅为上述 Adapter/repository.go。
- 暂存差异为空，HEAD/main 保持 `0a17c36`；未创建项目分支/Worktree、Commit、合并或 Push，未清理既有任务目录。
- 未运行 Linux/macOS 实机和 Git for Windows 2.48；Windows 真实 ACL 拒绝访问、UNC/ReFS/长路径及大历史/P95 矩阵未完成。元数据不可读用目录读取故障覆盖，不能称为实际 ACL 验证。BA-10 的 replace/shallow 在 bool 不变时真实内容变化组合仍可补强，现有 grafts 字节和 Core 键变化测试不冒充这些子用例。
- 外部写入及瞬时改回无法由前后读取原子排除；OS 元数据 I/O 和后代进程回收仍有平台限制。共享检出完整仅指 Git 实际报告范围，不承诺审计被 Git 省略的管理项；Windows Git 短进程较多，30s预算余量需继续观测。

### 下一步

本步停在 BA 代码审核。用户审核通过并授权后，再按原流程提交、集成和验证 main；之后另行准备 MV。P0.1 以及首版 MVP 均未标记完成。

## BA 提交前补测（2026-12-12）

### 授权、版本与修改边界

- 用户确认执行三项补测：BA-14 Prunable Source/邻树、Git 2.48 系列别名行为、30秒 Analyze 预算。保留进入本轮前的 BA 实现与文档差异；本轮不修改生产逻辑、不放宽预算、不提交/合并/Push，不进入 MV。
- Fixture 新增测试专用 `WTG_TEST_GIT` 绝对路径覆盖，非法覆盖不回退。Fixture 准备和 Adapter 都使用同一 `r.Git`，不修改系统 Git、用户/系统 PATH、真实仓库或全局 Git 配置，不增加 Go 依赖。
- 使用 [Git for Windows 官方 2.48.1 发布](https://github.com/git-for-windows/git/releases/tag/v2.48.1.windows.1) 的 `MinGit-2.48.1-64-bit.zip`（47,453,267字节）；从官方发布正文核对 SHA256 `11e8f462726827acccc7ecdad541f2544cbe5506d70fef4fa1ffac7c16288709`，下载后大小/摘要均匹配，检查 ZIP 路径后解压，没有执行安装程序。官方 Windows `v2.48.0.windows.1` 发布未找到；本轮实际测试版本为 `2.48.1.windows.1`，不冒称精确2.48.0验证。
- 隔离可执行程序：`历史本地验证资料`。当前版对照为 `C:\Program Files\Git\cmd\git.exe`（`2.55.0.windows.3`）；归档和测试日志保留于上述隔离目录，不纳入项目。

### 已完成定向结果

- Prunable 真实 Fixture 在两个 Git 版本均通过：仅将独立临时 Linked 目录改名，先核实真实 `Prunable=true`/`Registration=PRUNABLE` 并使用 Git 返回的 RegisteredPath。Source 为 `PATH_UNAVAILABLE` 且与 WM Inspect 的 Kind/Stage 相同；健康 Source 的匹配/不匹配 Target 邻树均为 `WORKTREE_REGISTRATION`，不返回正常或缺项 BranchAnalysis。Ref、登记及改名后文件内容保持不变。Core 门禁表另加 Prunable 项。
- Source/邻树别名在2.48.1和2.55的实际 Fixture 均通过：直接分支控制组先成功；原始 HEAD 为 `refs/heads/alias`，Git 清单为其解析终点 `refs/heads/main`，Source 保留既有 `WORKTREE_REGISTRATION/worktree_inspect`，邻树拒绝漏项成功。不将这些用例的通过外推为全量通过。
- 在三树/四提交 Fixture 中，每个版本分别对默认查询、计数查询、第三 Linked 入口计数各执行3次，总计18次 Analyze。每次使用新 Adapter、包含首次能力探测，仅计 Analyze wall time，排除 Fixture 准备和前后断言；不并发运行测试，不宣称冷 OS 缓存、P95 或大历史矩阵。

| Git版本 | 场景 | 三次 Analyze 秒数 | 最大秒数 |
| --- | --- | --- | --- |
| 2.48.1.windows.1 | 默认 | 14.601 / 14.655 / 14.701 | 14.701 |
| 2.48.1.windows.1 | 计数 | 17.018 / 16.912 / 17.004 | 17.018 |
| 2.48.1.windows.1 | 第三 Linked 入口计数 | 17.084 / 17.119 / 17.016 | 17.119 |
| 2.55.0.windows.3 | 默认 | 14.062 / 14.048 / 14.074 | 14.074 |
| 2.55.0.windows.3 | 计数 | 16.364 / 16.348 / 16.390 | 16.390 |
| 2.55.0.windows.3 | 第三 Linked 入口计数 | 16.561 / 16.522 / 16.547 | 16.561 |

### 完整回归发现的预算风险

- 当前版顺序完整回归已发现 `TestBranchReadOnlyPromisorAndHelpers` 返回 `TIMEOUT(shallow_detection)`，发生在 Analyze 历史复检阶段。Fixture 使用 TRACE2 观察隐式 fetch/helper，原30秒整体预算和全部安全检查保持不变。该次232次 Runner 耗时之和约29.92秒，仅为命令累计时间，不能冒充 Analyze 精确 wall time；36.14秒是含 Fixture 的测试总耗时。
- 该次超时后立即 Fatal，后续文件/索引/Ref/登记不变性、无 helper/fetch 及观察器控制组未执行；不得将该次安全用例写成通过。TRACE2 可能增加进程/文件写入开销，但目前不能认定为唯一根因或假阳性。
- 普通路径18个样本通过不覆盖上述失败；保留失败日志，不通过删 TRACE2、放宽30秒、跳过检查或反复重跑筛选成功结果来满足验收。完整运行结束后，只给原安全测试增加整体计时，并按原条件独立复现一次：Analyze为 **30.0181803秒**，返回 `TIMEOUT(worktree_porcelain_z)`，测试包用时37.216秒。两次均在后半段复检耗尽整体预算，具体被取消命令随时序变化，不代表该 Git 语义或能力不支持。两次失败的后续安全断言均未完成。

### 最终命令与结果

以下命令均使用已安装 Go `1.27.5`，设置 `GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`，无依赖下载；`WTG_TEST_GIT` 只设置于各次验证子进程，未修改持久环境。

- Core补项：`go test -mod=readonly ./internal/core -run '^TestBranchCheckoutEvidence$' -count=1` 通过。
- 当前版定向 Prunable：`go test -mod=readonly ./internal/gitcli -run '^TestBranchPrunableSourceAndNeighbor$' -count=1 -v` 通过（20.796秒）。
- 2.48.1定向矩阵：指定隔离可执行程序，运行 `go test -mod=readonly ./internal/gitcli -run '^TestBranch(SourceAndNeighborAliasesFailClosed|PrunableSourceAndNeighbor|AnalyzeBudgetMeasurements)$' -count=1 -timeout=10m -v` 通过（211.323秒）。这是该子集实际运行，不是2.48全量或精确2.48.0验收。
- 当前版完整回归：指定2.55系统 Git，运行 `go test -p 1 -mod=readonly ./... -count=1 -timeout=20m -v` **失败**。cli通过（19.330秒），core通过（0.172秒），gitcli失败（623.560秒）；唯一失败用例为上述 `TestBranchReadOnlyPromisorAndHelpers`。`-p 1` 顺序运行包避免测量互扰；20分钟仅是包含所有 Fixture 的测试包总期限，产品的单命令10秒和 Analyze整体30秒均未调整。
- 追加计时后的独立复现：`go test -mod=readonly ./internal/gitcli -run '^TestBranchReadOnlyPromisorAndHelpers$' -count=1 -v` **失败**（37.216秒），记录如上；未进一步重试或修改生产逻辑。完整回归发生于新增计时日志之前，两者的生产逻辑、安全步骤与参数相同。
- 完整失败日志保留于隔离目录的 `git255-full-test.log`，复现日志为 `git255-safety-repro.log`。本轮定向复核不替代用户代码审核，Linux/macOS及真实ACL/UNC/ReFS/长路径矩阵仍未运行。
- 最终 `go vet -mod=readonly ./...` 通过，`gofmt -l .` 无输出，`git diff --check` 通过；这些静态检查不抵消测试失败。与进入本轮时全部50个文件的SHA256逐一比较：仅TASK、core/branch_test.go、gitcli/branch_test.go、gitcli/branch_policy_test.go、fixtures/repository_fixture.go五个既有文件变化，新增gitcli/branch_supplement_test.go，无文件删除；所有生产逻辑、Module、受保护文档和其他既有文档差异均保持原样。暂存内容为空，HEAD/main均保持 `0a17c369d43242c600648ff035e5f8b17c69d168`。

### 跟进与停止点

- 当前问题是受保护只读路径的预算/可用性验收失败；它返回TIMEOUT而非伪成功，但不能据此宣称只读安全测试通过。下一步建议单独评审减少重复 Git 调用的方案，保持端点、登记、历史证据复检及防 fetch/helper 防护，再经授权修正与回归。
- `list.Diagnostics` 汇总及 InspectHistory 的端点前置条件仍为跟进项；当前没有证据证明二者导致本次超时或绕过检查，MV复用前应澄清其语义，不在本轮改动。
- 本轮停在补测报告与审核，不提交、合并或进入 MV；P0.1/MVP 未标记完成。

## BA 查询优化与正式预算回归（2026-12-12）

### 授权、诊断与修改范围

- 用户先确认隔离60秒诊断，再授权执行已审的三项小优化。诊断只通过临时编译 overlay 将 BA 整体期限改为60秒；工作区生产源码、WM/Discover单步30秒、Git单命令10秒、输出上限和安全检查不变。
- 原安全 Fixture 的诊断 Analyze 实测33.9115537秒、236次Runner调用；Runner累计33.8446729秒。统计在Analyze返回时冻结，完整安全断言及两个观察器控制组通过。它是诊断结果，不是正式30秒验收；源码、overlay摘要、阶段明细和日志保留在 `历史本地验证资料`。
- 本轮生产修改仅 `internal/gitcli/repository.go` 和 `internal/gitcli/worktree.go`；测试修改为 `adversarial_test.go`、`policy_test.go`、既有未跟踪的 `branch_policy_test.go`，新增 `query_optimization_test.go`；文档仅更新本文件。保留进入本轮前的所有其他差异，不修改 Core、Port、预算、Module、受保护文档或未来里程碑。

### 已实施行为

1. `repositoryScope` 的正常公共仓库 bare/对象格式查询合为一条固定标量查询；已知 bare-common 仍先执行原 bareQuery 并透传错误，再拒绝布局，保持既有错误顺序。
2. Discover 保留入口 bare 检查和直接 bare 根的提前拒绝，在公共 scope 合并 common bare/对象存储格式查询。所有路径查询仍独立解析，不拼接可能含换行的路径输出。
3. 每次 Discover 内仅复用同一规范 Ref 字节的成功 `check-ref-format` 证明。失败不缓存、不同 Ref 重验、跨调用不复用；HEAD、Ref存在性、OID、原对象类型、目录身份和关联仍按原流程重新读取。

组合查询仅在严格解析 bool和sha1/sha256双行后更新两项能力；非零、超时、取消、权限及超限优先，失败输出不能成为事实。组合129/选项回显拒绝当前路径，但不推断具体哪一项能力缺失，不错误降低单项能力状态。未缓存版本，未减少完整Source、登记集合、邻树、端点、历史证据和计数前后的复检。

### 测试修正与覆盖

- 新增11组顶层测试：组合输出/错误矩阵、能力快照隔离、单次语法证明及实时事实双读、HEAD合法/非法变化、校验失败与异常stdout不缓存、普通/Linked/separate/SHA256/bare-common/worktreeConfig布局、直接bare的拒绝顺序及已知bare-common的Runner错误优先。
- 原状态变化注入改为定位第二次 `rev-parse --verify`，避免依赖包括语法检查的总命令次数。安全测试只统计Analyze区间，返回即冻结，不将后续对象错误断言及控制组混入。
- 首轮当前版完整回归在 `TestDiscoveryCapabilityFailures/show_object_format` 失败并按 `-failfast` 停止（gitcli 414.091秒）。旧测试仍向已合并掉的独立命令注入故障，导致未命中；已仅将注入点映射到 `discover_common`，仍要求 `UNSUPPORTED_CAPABILITY`，另加“注入确实执行”断言。定向验证通过，生产逻辑没有因此变化；失败日志保留，没有将该轮改写为通过。

### 实际验证命令与结果

环境为Windows AMD64、已安装Go `1.27.5`；显式固定Git可执行路径，设置 `GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`，未下载依赖、修改PATH或持久环境。所有Fixture为独立临时仓库，测试顺序执行，不并发制造计时互扰。

- 当前版Git为 `C:\Program Files\Git\cmd\git.exe`（2.55.0.windows.3）；兼容版为前述隔离目录的2.48.1.windows.1，不冒称精确2.48.0已验证。
- 首轮组合查询/Discover/状态变化定向测试通过（gitcli 21.359秒）；补入的三项边界断言在后续全量和兼容矩阵中执行。修正后的 `go test -mod=readonly ./internal/gitcli -run '^TestDiscoveryCapabilityFailures$' -count=1 -v` 通过（2.393秒）。
- 正式安全测试 `go test -mod=readonly ./internal/gitcli -run '^TestBranchReadOnlyPromisorAndHelpers$' -count=1 -timeout=5m -v` 通过（包35.962秒，Analyze见下表）。5分钟仅是含Fixture和控制组的测试进程上限，产品仍为30秒。
- 修正旧注入测试后的完整命令：`go test -p 1 -mod=readonly ./... -count=1 -timeout=20m -failfast -v` 全部通过；cli 15.837秒、core 0.174秒、gitcli 609.048秒。该运行未使用overlay；20分钟不是产品预算。
- 2.48.1实际定向命令如下，全部通过（gitcli 260.335秒），范围为本轮查询及Discovery测试、BA安全路径、Source/邻树别名、Prunable及9次fresh Adapter计时，不是该版本的全套回归：

```powershell
go test -p 1 -mod=readonly ./internal/gitcli -run '^(TestCommonRepositoryFacts.*|TestDiscover.*|TestCommonFactsDiscoveryLayouts|TestKnownBareCommon.*|TestRefValidation.*|TestBranch(ReadOnlyPromisorAndHelpers|SourceAndNeighborAliasesFailClosed|PrunableSourceAndNeighbor|AnalyzeBudgetMeasurements))$' -count=1 -timeout=10m -failfast -v
```

以上两种Git的安全测试均保留TRACE2、promisor/helper配置、原文件/索引/Ref/登记不变性、无隐式fetch/helper断言及实际触发的观察器控制组。

| 正式30秒安全样本 | Analyze秒数 | Runner调用数 | 结果 |
| --- | --- | --- | --- |
| 2.55独立定向 | 28.5100375 | 210 | 全部断言与控制组通过 |
| 2.55首轮完整回归中的安全用例 | 28.7497311 | 210 | 安全用例通过；该轮随后因旧能力注入测试失败 |
| 2.55修正测试后的完整回归 | 27.8217567 | 210 | 全量通过 |
| 2.48.1定向矩阵 | 29.1133761 | 210 | 定向矩阵通过 |

相同安全Fixture路径的调用数由诊断236降为210，实测减少26次；不能把不同运行间所有耗时差都归因为优化。保留的实时查询次数未减少；语法查询和两组标量查询按计划合并。

| fresh Adapter普通路径 | 2.55三次Analyze秒数（最终全量） | 2.48.1三次Analyze秒数 |
| --- | --- | --- |
| 默认 | 12.556 / 12.531 / 12.656 | 13.658 / 13.683 / 13.638 |
| 计数 | 15.083 / 14.793 / 17.485 | 16.006 / 16.136 / 16.127 |
| 第三Linked入口计数 | 15.825 / 15.607 / 15.708 | 15.730 / 15.713 / 15.384 |

每个版本每场景3次，包含首次能力探测，排除Fixture准备；未宣称冷缓存、P95或大历史验收。2.48.1安全样本仅剩0.8866239秒，正式预算通过不代表余量稳定。若后续仍超时，应单独评审WM Inspect/List重复观察；不擅自扩大预算、跳过复检、移除TRACE2、反复重试筛选成功或提前重构WM。

### 静态检查、记录与停止点

- `go vet -mod=readonly ./...` 通过，`gofmt -l .` 无输出；最终 `git diff --check` 通过。
- 本轮日志保留于 `历史本地验证资料`，包含首轮失败、修正后全量、2.48.1定向、独立安全测试及静态检查记录。
- 本机只验证Windows；未运行Linux/macOS实机、2.48.1完整回归、精确2.48.0及完整平台/文件系统/大历史矩阵，不以交叉编译或现有样本替代。外部写入竞态限制不变。
- 本轮结束于代码与结果审核；未暂存、Commit、合并、Push、创建项目分支或开发Worktree，不进入MV。BA尚未集成，P0.1及MVP均未标记完成。

## Git 2.48.1 固定三次安全预算门槛（2026-12-12）

### 已确认范围

- **[Confirmed]** 用户采纳本轮复核建议，先执行原完整安全Fixture连续3次，以三次Analyze最大值不超过27秒作为当前验收环境的提交门槛；产品整体30秒、单命令10秒不变。这个小样本门槛不等同于P95、跨机器或跨平台保证。
- 沿用独立临时Fixture及每次重新建立的pre-inspected Adapter，保留TRACE2、promisor/helper配置、全部文件/索引/Ref/登记不变性断言、无fetch/helper断言和两个观察器控制组。计时仅覆盖Analyze，返回即冻结，不包括Fixture准备、后续断言和控制组；本轮未使用overlay或修改生产/测试源码。
- 用户同时采纳的P2选择为接受组合结果先完整解析的错误优先级：输入NORMAL、命令成功输出bare=true但format损坏时返回OUTPUT_PARSE；有效完整bare结果才用于布局拒绝。该repositoryScope级回归测试及缓存语义测试仍待执行，不能由方案确认声称已补齐。`no_lazy_fetch`复用的是Adapter内安全开关能力状态，版本字符串仍每次查询，实际对象命令仍显式携带开关；可执行文件替换后的能力失效范围仍未解决。

### 实际命令与结果

固定环境为Windows AMD64、Go `1.27.5`、隔离Git `2.48.1.windows.1`。设置 `GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`，`WTG_TEST_GIT`指向前述隔离2.48.1绝对路径；未安装依赖或修改持久环境。

```powershell
go test -p 1 -mod=readonly ./internal/gitcli -run '^TestBranchReadOnlyPromisorAndHelpers$' -count=3 -timeout=5m -v
```

一次命令固定三次，顺序执行，未并行其他测试，没有增加次数或失败后补跑。`-timeout=5m`是包含三套Fixture/控制组的测试进程上限，不改变产品30秒。Go测试退出0，包用时106.445秒；三次均完成全部安全断言及两个控制组，但这一PASS不代表通过独立27秒性能门槛。

| 固定次序 | Analyze秒数 | Runner调用数 | 剩余30秒预算 | 安全断言/控制组 | ≤27秒门槛 |
| --- | --- | --- | --- | --- | --- |
| 1 | 28.3816503 | 210 | 1.6183497秒 | 全部通过 | 未达标 |
| 2 | 27.7308824 | 210 | 2.2691176秒 | 全部通过 | 未达标 |
| 3 | 27.7732603 | 210 | 2.2267397秒 | 全部通过 | 未达标 |

三次最大值28.3816503秒，最小余量1.6183497秒，距“至少3秒余量”还差1.3816503秒；不把均值、最快样本或测试进程总耗时代替最大Analyze判断。每次新建Fixture/Adapter不代表冷OS缓存或独立新Go测试进程，不能外推稳定性能。

### 证据与停止点

- 日志、工具版本/摘要、执行前文件SHA256和结构化测量保留于 `历史本地验证资料`；三条Analyze、三次PASS和三组安全断言/控制组标记已逐一核对。
- 测试执行前后52个项目文件SHA256及Git工作区状态完全一致；之后仅更新本TASK记录，其他既有未提交修改保留。HEAD/main仍为 `0a17c369d43242c600648ff035e5f8b17c69d168`，暂存为空，`git diff --check`通过。
- **本步停止：新增提交门槛未通过。** 未继续P2/缓存语义补测、最终2.55/2.48.1双版本完整回归、收尾提交或合并；没有重复运行筛选成功结果，没有扩大预算或减少安全检查。
- **[Proposal]** 下一步单独只读评审WM Inspect/List重复观察的优化边界，在保留完整Source、登记/邻树、端点、历史复检和错误传播的前提下寻找额外余量；先评审方案，再经用户确认实施，不据此次测量自动重构。

## BA 单轮发现复用与最终回归（2026-12-12）

### 范围与实现

- 用户授权按计划连续推进，测试失败先修复，至MVP或需要新功能Worktree/分支时停止。沿用当前BA分支及全部既有未提交内容；没有提交、合并、Push、安装依赖或创建项目工作区。
- 评估通用缓存、合并整个WM观察流程和受限复用三种方向后，采用受限私有helper，不新增Port/Package，不改变公开List/Inspect或Resolve→List的顺序。仅当入口、当前树、选中Source的解析路径均一致，目录身份/HEAD/Gitdir一致，且实时EvalSymlinks与SameFile复核通过时，共享本轮Inspect已完成的入口Discover；否则重新执行完整List发现。下一轮重新发现，不跨轮保存Git事实或版本。
- 生产改动仅core/worktree.go的私有辅助拆分及core/branch.go接线。两轮完整Source Inspect、首尾清单、邻树双读、端点重新解析、历史证据双读/比较、单命令10秒、整体30秒和1MiB上限均保留。未减少任何清单查询；安全Fixture的Runner调用由210降至178。
- 新增core/gitcli两份branch_observation_test.go，覆盖复用/回退边界、登记变化、邻树不可读、Source身份变化、独立子目录入口消失，以及最后Target scope读取后将真实临时仓库根换成另一临时仓库：必须STATE_CHANGED、无正常结果，原仓库Ref保留。测试只重命名独立Fixture目录，不接触项目仓库。
- query_optimization_test.go补齐NORMAL scope的组合解析错误优先级、Capabilities每次查询版本及后续错误、缓存命中后Branch/HEAD对象查询仍携安全flag、128/129/超时不降级重试。接受已审P2规则：成功bare=true但format损坏为OUTPUT_PARSE，有效完整bare结果才返回布局错误；Runner错误优先。

### 首轮失败与修正

- 初次定向回归失败日志保留为observation-tests.log：身份不可用的Fake实际正确失败关闭，原新增测试却期待成功；已改为明确断言STATE_CHANGED/无成功，并验证入口重新发现。真实Windows Fixture因TEMP路径大小写不同而未命中复用（8次Discover而非预期6次）；改为解析路径比较并实时实体复核，不全盘小写、不删调用断言。
- 修正后的Core边界、复检及两项真实Fixture定向全部通过（core 1.180秒、gitcli 17.538秒）。P2/缓存与真实根替换定向通过（gitcli 6.673秒）。未删除、Skip或降低验收条件。

### 固定三次性能与安全门槛

Windows AMD64、Go1.27.5、Git2.48.1.windows.1；无overlay，TRACE2、promisor/helper、全部不变性断言与两个观察器控制组保持。一次固定命令，失败不追加次数：

```powershell
go test -p 1 -mod=readonly ./internal/gitcli -run '^TestBranchReadOnlyPromisorAndHelpers$' -count=3 -timeout=5m -v
```

| 次序 | Analyze秒数 | Runner调用 | 30秒预算余量 | 完整安全断言/控制组 |
| --- | --- | --- | --- | --- |
| 1 | 24.3544921 | 178 | 5.6455079秒 | 全部通过 |
| 2 | 24.2814478 | 178 | 5.7185522秒 | 全部通过 |
| 3 | 23.9825894 | 178 | 6.0174106秒 | 全部通过 |

三次最大24.3544921秒，≤27秒门槛通过；包用时97.060秒。仅计Analyze，排除Fixture和后续断言/控制组。每次新Fixture/Adapter不代表冷OS缓存、P95或跨机器保证。

### 最终完整回归与静态检查

固定WTG_TEST_GIT绝对路径分别选择隔离MinGit2.48.1与系统Git2.55.0；GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off。顺序执行，没有并行性能测试、-short、过滤最终套件或overlay：

```powershell
go test -p 1 -mod=readonly ./... -count=1 -timeout=20m -failfast -v
go vet -mod=readonly ./...
gofmt -l .
git diff --check
```

| Git实际版本 | cli包秒数 | core包秒数 | gitcli包秒数 | 完整回归结果 | 本轮完整套件中的安全Analyze |
| --- | --- | --- | --- | --- | --- |
| 2.48.1.windows.1 | 19.372 | 0.242 | 591.579 | 全部通过 | 24.2680608秒 / 178调用 |
| 2.55.0.windows.3 | 16.896 | 0.226 | 584.260 | 全部通过 | 22.9934451秒 / 178调用 |

两套完整日志无FAIL/SKIP；cmd/wtg和tests/fixtures为无独立测试文件的已编译包，不将其计为单元测试。20分钟是整个测试包期限，产品30秒/10秒未改变。vet通过，gofmt无输出，diff-check通过。两项独立只读审查未发现新增阻塞，不能替代用户审核。

证据目录：`历史本地验证资料`。包含初次失败及修正日志、固定三次原始输出与独立git248-gate.json、双版本完整日志/命令/起止时间、静态检查和工作区摘要记录。已有失败历史均保留。

### 边界与停止点

- 本轮仅Windows实机；Linux/macOS、精确Git2.48.0、真实junction重定向、完整ACL/UNC/ReFS/长路径及大历史/P95未验证。跨平台目标不等于发布验收。
- 外部瞬时写入/还原及读后变化仍无法原子排除。Adapter能力状态在同路径Git可执行文件被替换后不会主动失效；实际命令仍带防护flag，不声称解决了二进制替换风险。
- list.Diagnostics当前仅环境诊断，未发现丢失安全诊断的实证。InspectHistory只采限制事实，不验证端点或父历史完整性；当前Analyze已先Resolve对象，MV独立复用前必须澄清前置条件，不将Checked当作闭包证明。
- BA已达到本轮技术收尾门槛，但仍未提交、集成或通过用户最终审核。下一独立任务是P0.1-MV，需要`codex/p0-1-merge-verifier`及`<worktrees>/p0-1-merge-verifier/Git-worktree-workflow`。先审核/提交并集成BA、验证main，再由用户安排新工作区；本轮按停止条件不创建、不进入MV。
- P0.1尚缺MV/verify与集成验收；P0.2～P0.4仍为后续里程碑，首版MVP未完成。受保护文档、Module和其他既有改动保持原样。

## BA Linked 根入口补测与收尾（2026-12-13）

- 用户二次核审建议补齐Linked根入口复用测试后按计划提交/集成BA，生产代码不再修改，集成后再准备MV；本轮按该顺序执行，不创建MV分支/Worktree、不Push。
- 新增真实`TestBranchLinkedRootDiscoveryReuse`：显式设置Adapter工作目录为主工作树，而Analyze入口与Source均为Linked根；主/Linked分支各有独有提交，验证规范Ref/OID、ahead/behind=1/1、History键及端点、COMPLETE/REGISTERED、Linked/Main/Current角色、GitEntry/common-dir/backlink、Source/Target检出集合及Ref/登记不变性。
- 同时断言6次Discover/version、10次完整清单、12次HEAD对象读取，证明命中复用且未削减既有检查；HEAD对象查询必须在Linked根执行，仓库无关的version查询仍在显式配置的Adapter主工作目录执行。
- 初次基础补测通过（Git2.48.1包19.186秒）。随后增强目录断言时，误要求version也在Linked根执行，导致首轮完整回归失败（gitcli 38.763秒，日志git248-full.log）。定位到Capabilities的version按设计使用Adapter目录；同时发现wmAdapter辅助器实际默认Fixture父目录，已在新增测试显式使用New(WorkingDirectory=主树)并分别断言两类命令目录。仅修正测试假设，不修改生产行为、不删测试、不放宽预算或安全标准。失败日志/JSON保留，最终结果使用独立final文件。
- 最终Linked根补测在Git2.48.1.windows.1和2.55.0.windows.3均通过（包18.306/16.873秒）。独立只读代码审查未发现阻塞，审查不替代实际运行或其他平台验收。
- Git2.48.1最终完整命令为`go test -p 1 -mod=readonly ./... -count=1 -timeout=20m -failfast -v`，全部通过：cli20.811秒、core0.186秒、gitcli762.427秒，日志无FAIL/SKIP，含295条RUN记录（含子用例，不等于295个独立顶层测试）。完整安全Analyze为25.9288954秒/178调用，全部安全断言和观察器控制组通过；正式30秒/单命令10秒及此前固定三次≤27秒门槛不变，未追加重复预算样本筛选结果。
- 提交前`go vet -mod=readonly ./...`通过，`gofmt -l .`无输出，`git diff --check`通过。进入本轮的54个文件摘要逐一比较，仅gitcli/branch_observation_test.go变化，无缺失文件，全部生产代码和其他既有差异保留；随后只追加本TASK记录。
- 证据目录：`历史本地验证资料`。固定Go1.27.5、WTG_TEST_GIT绝对路径，GOTOOLCHAIN=local/GOPROXY=off/GOSUMDB=off，无依赖下载；所有Fixture在临时独立仓库内。
- 本记录形成时提交/集成尚待执行；下一步仅暂存既有BA范围、提交并快进集成至干净main，再在main执行Git2.55完整回归与只读CLI验证。实际提交和主干验证结果在后续收尾记录中补齐，不能将计划当作完成。
- 验证范围仍为Windows AMD64；Linux/macOS、精确Git2.48.0及完整平台/文件系统矩阵未运行。MV必须独立建立平台验收，不能继承本轮Windows-only结果为跨平台通过；MV开发、verify及后续安全能力仍未实现。

## BA 本地集成与主干验证（2026-12-13）

- 本地BA实现提交为`65600d8c3080362b57a8995672e7e4910225f52b`，父提交`0a17c36`。按核对过的显式路径暂存25个既有BA范围文件，未纳入无关文件；其中包含此前审核过但未提交的实现、契约和测试，以及本轮补测/TASK记录。此次补测没有新增生产代码改动，也未改变Go Module或依赖。
- 集成前main工作区/暂存区干净，分支/HEAD及快进前置条件逐一核对。通过`git -c core.autocrlf=false merge --ff-only codex/p0-1-branch-analyzer`将main从`0a17c36`快进至`65600d8`；autocrlf仅本次命令设置，不修改持久配置。没有强制覆盖、重置、改写历史或Push。
- 在实际main工作区`<项目主工作树>`固定Go1.27.5和Git2.55.0.windows.3，执行`go test -p 1 -mod=readonly ./... -count=1 -timeout=20m -failfast -v`，全量通过：cli21.410秒、core1.146秒、gitcli734.088秒；295条RUN记录（含子用例），无FAIL/SKIP。Linked根复用断言实际执行通过；完整安全Analyze为25.0357535秒/178调用，全部安全断言与观察器控制组完成。没有通过过滤套件、-short、overlay或放宽预算取得通过。
- main上`go vet -mod=readonly ./...`通过，`gofmt -l .`无输出，`git diff --check`通过；`go run -mod=readonly ./cmd/wtg --help`、`list --repo .`、`inspect . --repo .`均退出0。CLI仅只读元数据，不扫描文件状态、不输出清理许可。验证后main保持干净。
- 本节结果与上一节Git2.48.1完整回归共同构成本轮双版本验证。固定三次≤27秒性能门槛沿用前轮完整记录，不将本轮单次结果称为P95/稳定性能保证。证据目录仍为上一节目录，含feature Commit、main快进记录、main完整原始日志/JSON、静态与CLI结果；首次失败及修正过程未删除。
- 主干验证后仅同步README、PROJECT_CONTEXT、IMPLEMENTATION_PLAN和本TASK的当前状态；后续文档收尾提交只包含这四份Markdown，Go源码与已验证实现提交完全一致，不重新运行无新增代码变更的整套回归。最终HEAD与工作区核对记录保存在证据目录。
- Windows-only、真实junction/完整ACL/UNC/ReFS/长路径和大历史矩阵的未验证边界保持；Linux/macOS未实际运行。MV开始前需独立审核其接口、历史闭包前置条件和平台验证范围，不因BA集成而自动开放其他平台能力。
- 本轮停止：BA已集成并验证main，未创建MV分支/Worktree、未进入MV编码、未Push、未清理任何真实项目Worktree。下一任务建议`codex/p0-1-merge-verifier`与`<worktrees>/p0-1-merge-verifier/Git-worktree-workflow`，应从已验证main准备，等待用户安排新工作区。

## MV 独立任务与工作区准备（2026-12-13）

### 已完成的准备

- 用户授权执行下一步，范围为准备P0.1-MV独立任务/开发工作区，不包含直接开始MV编码、Commit或Push。
- 创建前核实main和BA均干净、HEAD均为`15db16a899f2cf4c4eece862b772ef8f6308ffbb`；MV分支和目标路径不存在，没有覆盖既有分支或目录。
- 使用`git -c core.autocrlf=false worktree add -b codex/p0-1-merge-verifier <MV绝对路径> main`创建分支/关联Worktree；仅本次命令指定换行行为，不修改持久配置。创建后分支/HEAD/登记和与main的树一致性均已核对。
- 实际路径：`<worktrees>/p0-1-merge-verifier/Git-worktree-workflow`。已通过Codex工作区关联工具附加当前聊天，返回attached成功；后续MV任务使用此目录，main/RD/WM/BA工作区保留。
- 新checkout的54个已跟踪文件建立SHA256基线；本步只更新四份状态文档，生产代码、测试代码、Module及受保护文档保持原样。

### P0.1-MV 独立任务范围

- **[Confirmed] 目标**：基于固定完整Source/Target提交和明确历史证据返回VERIFIED、NOT_MERGED或INCONCLUSIVE；内容保留固定NOT_EVALUATED，检查错误独立返回。不把NOT_MERGED作为所有非正向关系的兜底，也不把任何三态结果直接当作清理许可。
- **[Confirmed] 依赖**：复用已集成RD/WM的身份和完整Source检查、BA的固定端点/按需查询及错误分类、Git Adapter受控Runner和独立Fixture。P0.1不依赖Safety、Storage、Journal或Recovery。
- **[Proposal] 预计实现文件**：internal/core/merge.go、internal/gitcli/merge.go或等价Adapter文件、internal/cli/verify.go、对应测试和tests/fixtures/merge_fixture.go；必要类型/接线修改随契约审核。这里只记录候选落点，没有创建这些文件或Package。
- **[Proposal] 测试追踪**：沿用MV-01～MV-17及shallow/特殊历史子场景，覆盖相等、Merge/Fast-forward、分叉、Squash、Rebase、Revert、必需对象缺失、缓存掩盖缺父、0/1/error、查询期间变化及无隐式fetch/helper。具体Fixture和接口先审契约；本步没有执行或声称这些MV测试通过。
- 不新增文件状态/ignored/Hidden Index/子模块扫描、清理资格、Journal、Backup Ref、恢复、MCP或Skills；不扩大bare-common/相对backlink支持。

### 编码前最小待审清单

1. **[Open Question] 接口与复检**：MV专用祖先查询、负向闭包能力、MergeVerdict/证据/错误具体契约；图查询后如何复核仓库、端点、登记及历史证据。BranchPort不添加空实现；命令0=true、1=false、其他为错误，不混同公开退出码。
2. **[Open Question] 必需闭包与资源**：负向所需父提交范围、实际对象可读证明、防commit-graph掩盖缺对象的有效Fixture、能力与资源边界。InspectHistory.Checked仅表示限制元数据采集成功，既不验证端点对象，也不证明父闭包，CommitClosure仍为NOT_CHECKED。
3. **[Proposal，待审核] 判定顺序**：契约§7.2的相等优先、非相等replace/grafts保守处理、正向证据及满足闭包条件才反向的顺序继续待MV阶段审核；不重新定义已确认三态，不因创建工作区将其升级为Confirmed。
4. **[Open Question] CLI与平台**：verify的参数、文本结果、错误及组装方式；正式JSON/reason code/稳定公开退出码留P0.2。MV的Windows/macOS/Linux实际测试范围独立建立，BA的Windows通过不等于MV或其他平台通过。

独立只读审查认为可以准备工作区，但不足以直接冻结全部MV编码契约；未修改文件或运行测试。下一步先形成上述候选契约供用户审核，本步停在工作区/任务准备。

### 本步验证与停止点

- 新工作区实际工具链为Go1.27.5 Windows AMD64、系统Git2.55.0.windows.3。设置GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off后执行`go test -p 1 -mod=readonly ./internal/core -count=1`，通过（0.895秒）；`git diff --check`通过。这是既有Core的工作区冒烟检查，不是MV功能或跨平台验收，没有新增测试或声称MV Fixture已执行。
- 对新checkout初始54个文件逐一比较SHA256，仅TASK、IMPLEMENTATION_PLAN、README、PROJECT_CONTEXT变化，无缺失或新增未跟踪文件；生产代码、测试代码、Module及受保护文档均未改变。四份状态文档未暂存、未提交；MV HEAD仍为`15db16a`，main和BA工作区保持干净且HEAD未移动。
- 证据目录：`历史本地验证资料`，保存创建前后登记、worktree add输出、初始文件摘要、工具版本、Core测试与最终状态核对。没有安装依赖、编写业务代码、Commit、Push或清理旧Worktree。
- 本步完成任务/工作区准备后停止；下一步仅细化MV候选契约并审核，不自动将待审方案升级为已确认，不直接进入编码。全量回归沿用已记录的main结果，本步没有因文档状态修改重复执行整套回归。

## P0.2 验收结果（2026-12-13）

初始文件扫描/对象证明、Safety预览/持久化快照/实际复检、Journal/独占锁和JSON接口已实现。实际Windows定向验证：文件/保护扫描168.690秒；扫描策略54.210秒；checkout对象矩阵35.395秒；最终Safety全套191.526秒（含正常持久化复检、新文件永久失效、过期消费、扫描期间登记/锁变化）；CLI全套122.346秒、Storage0.220秒、Core1.587秒均通过。初始测试设置错误、配置/路径加固及从common目录复检导致的真实错误与修复日志均保留，没有删/跳过测试或降低断言。P0.1受保护源码和30秒/10秒/1MiB预算未削减。完整双Git全量回归将在最终MVP再次执行；当前P0.3/P0.4尚未实现，不是MVP完成。

本阶段只创建预览和Guardian元数据，未实现删除、Backup Ref写入或恢复。AGENTS/PRD/DECISIONS/AI_RULES未改，无依赖安装/Push/项目Worktree删除。公开接口与残余竞态、原始字节策略、尾部回滚/断电限制见CLI_CONTRACT.md。接着按计划本地集成P0.2并开启独立P0.3任务；不需要用户手动创建。
P0.3精化期间，Windows路径正反斜线在MetadataFence的checkout集合中误判，实际正常路径与写后故障Fixture暴露后已改用Git RegisteredPath；新增不变fence补测通过。NTFS独占句柄实际失败分类原为GIT_EXECUTION，已将共享/锁违例归PERMISSION_DENIED，释放后完整扫描通过。失败日志保留，不修改原断言。

另经独立隔离实验发现必须补齐的安全边界：NTFS命名流不会出现在Git状态/普通遍历中，普通移除会删除；已增加native FindFirst/NextStream枚举，逐文件/目录、Worktree根和.git marker有流均拒绝，枚举失败也拒绝，四个真实流Fixture通过。objects子目录Junction可能让Backup Ref无法控制对象位置；已增加有界完整objects元数据遍历，真实Junction判EXTERNAL通过。check-attr固定Source Commit查询text/crlf/eol/ident/filter/working-tree-encoding，active转换、autocrlf/conditional/worktree配置拒绝，不运行转换或helper；实际Git2.48.1/2.55上审查验证能力可用，本轮定向矩阵通过。上述为保守实施选择，不修改PRD的产品边界。
属性预检额外处理显式值与Git输出保留字unset/unspecified的歧义：六项固定查询之外再用--all确认显式存在，MVP保守拒绝所有显式转换属性（包括显式禁用值），不试图猜测转换语义。该边界降低支持范围，不放宽保护。已知reparse/symlink在读取stream或身份之前拒绝，避免先访问其目标。独立审查曾将编码错误误称为文件缺失，后已实际查证文件仍在；本项目不采用该错误推断，恢复仍以对象/实际文件后置核实为准。
## P0.3 阶段结果

单个Linked安全清理、显式ID确认、dry-run、Guardian并发锁、Ref保护、最终文件/元数据复检、普通移除与结果核实已实现。精化Safety矩阵1332.045秒全部通过（末轮target/lock/shared-source变化、写后观察/最后Journal失败、正常清理、失效、无重试、坏Journal、持久预览和过期等）；当前Scanner+NTFS流/属性策略的非空CLI端到端149.872秒通过，属性扩展矩阵48.636秒、流矩阵116.175秒、对象子目录Junction6.674秒通过。源码在长矩阵期间有独立扫描加固，已另外运行受影响定向/端到端测试，最终MVP仍将冻结源码后执行双Git全部测试。独立静态复审未发现剩余数据丢失阻塞项。候选Windows本机范围的本阶段检查通过；恢复仍未实现，不能标MVP完成或广泛平台认证。

下一步按顺序本地收尾P0.3、验证main后建立P0.4独立恢复任务。保留所有旧工作区、Backup Ref与故障日志，无Push；未修改AGENTS/PRD/DECISIONS/AI_RULES，无依赖安装。
P0.4首轮实际测试暴露：原分支复用路径错误传入--no-track，Git明确只允许新建分支使用；已改为仅-b重建路径带该参数，Adapter复用/重建/路径分支冲突测试通过14.091秒。非空二进制含CRLF完整CLI preview→dry-run→确认清理→restore→文件字节比对通过206.111秒，分支和Ref不变。完整Manager首轮包含修复前构建，保留失败记录并在源码冻结后重跑，不将其报告为通过。

缺对象测试原先隔离的是空tree loose文件；Git可按已知空tree合成有效对象，该Fixture并非有效缺对象案例，现改为非空提交树，不放宽OBJECT_UNAVAILABLE断言。恢复后末轮WM完整记录/共享检出比较已补强，扫描期间新增共享Source checkout的真实Fixture通过。恢复只核实Source与重建状态，不因旧Target移动/预览过期拒绝。副作用后核实/最后Journal异常的现场保留继续验证。
## P0.4 阶段验收与最终全量入口

P0.4有限恢复B已实现，未移动分支复用/目标后续移动不影响恢复、路径文件/空目录/分支占用/移动/Ref缺失移动符号化的实际组合测试203.132秒通过；独立授权重建及add/最终Journal失败保留现场351.113秒通过；非空tree缺失/转换配置拒绝/取消/Guardian锁121.392秒通过；共享检出扫描期间变化及父目录wrong-repo定向通过；非空二进制CRLF完整CLI206.111秒通过；Add路径/分支竞态与hooks矩阵26.488秒通过；JSON/schema定向86.665秒通过。所有失败与修复记录保留，不用删除/跳过测试/降低断言取得通过。独立只读复审未发现新的具体阻塞项。

四阶段功能均已实现，但尚未最终宣布MVP完成。现在冻结全部Go源码与Schema，Git2.48.1/2.55.0各实际执行完整go test -p 1 -mod=readonly ./... -count=1 -timeout=60m -v，保存真实退出码、起止UTC、原始日志和源码摘要。60m是扩展安全/恢复Fixture后单测试包期限，产品10秒Git/30秒只读和扫描阶段预算不变；不减少扫描或断言。全量不通过先修复、重新冻结并重跑。macOS/Linux实际测试未运行，不开放写操作；不把交叉编译当安全认证。全部通过后本地收尾集成/主干验证/构建交付，不Push、不删除任何旧开发Worktree。
## 最终全量回归：Git 2.48.1 结果

冻结 101 份 Go 源码及 JSON Schema 后实际执行 `go test -p 1 -mod=readonly ./... -count=1 -timeout=60m -v`，Git `2.48.1.windows.1`、Go `1.27.5 windows/amd64`，UTC 2026-12-13 14:39:24 至 15:46:16，退出 0。555 条 RUN 记录（含子用例），无 FAIL/SKIP；源码摘要无漂移。命令未过滤/缩减用例，60 分钟仅为单测试包期限，产品预算不变。

完整日志与命令/版本/起止时间/退出码记录保存在 `历史本地验证资料` 和同名 JSON；首次失败及修复日志均保留。Git2.55.0 同套全量已顺序启动，尚未最终宣布 MVP 完成。

本轮完整安全 Analyze 单样本为 27.5646728 秒、178 次 Git 调用，仍小于产品 30 秒预算，但余量约 2.44 秒；它不具备历史三次≤27秒门槛的余量，不能拿旧 24 秒样本宣传稳定性能。原三次门槛记录仅证明当轮固定 Fixture 的结果，当前完整保护链性能及规模风险仍保留。

## 首版 MVP 最终全量验收（2026-12-14）

P0.1 只读核心、P0.2 预览/Journal/JSON、P0.3 安全清理、P0.4 有限恢复均已通过阶段测试和同一冻结源码的最终双 Git 全量。完整命令为 `go test -p 1 -mod=readonly ./... -count=1 -timeout=60m -v`，Go1.27.5 windows/amd64、GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off、WTG_TEST_GIT 固定绝对可执行路径；无依赖安装。

| 实际 Git | RUN（含子用例） | FAIL / SKIP | cli / core / gitcli / safety / storage（秒） |
|---|---:|---|---|
|2.48.1.windows.1|555|0 / 0|326.449 / 1.814 / 1741.833 / 1934.674 / 1.382|
|2.55.0.windows.3|555|0 / 0|291.797 / 0.291 / 1549.579 / 1680.850 / 0.185|

第二轮 UTC 2026-12-13 15:46:17 至 16:45:04（北京时间 12 月 14 日 00:45 完成），实际 Go 退出码 0；双版本脚本返回 MVP_DUAL_FULL_MATRIX_PASSED。101 份 Go/Schema SHA256 无漂移。最终 `go vet -mod=readonly ./...`、`gofmt -l .`（无输出）、工作区与暂存区 `git diff --check` 均通过；AGENTS/PRD/DECISIONS/AI_RULES 与 HEAD 无差异。不删除测试、不使用 -short/overlay/过滤套件、不跳过或降低安全断言。

写操作实际验证范围仅 Windows build22631 AMD64、固定本地 NTFS。其他 Windows/macOS/Linux 不开放清理恢复；未实际运行 Linux/macOS 测试。完整保护链可能数十秒至数分钟；Analyze 安全样本为 27.5646728s（2.48.1）、26.0627163s（2.55.0），均符合 30s 产品预算但不能宣传稳定/P95保证，PRD候选2秒预览目标未达到。Journal/Ref/Git跨资源与外部写入不原子，完整日志后缀丢失不能仅靠摘要链检测；不明状态保留现场、Ref和日志供人工核实。

证据目录：`历史本地验证资料`，含 mvp-full-git2481/2550.log/.json、mvp-frozen-source-hashes.json、mvp-final-static.json，以及真实首次失败与修复日志。当前执行本地提交/快进集成与仓库外构建，交付后停止，不进入P1/P2，不Push或清理旧Worktree。

## 首版 MVP 本地交付完成（2026-12-14）

- [x] P0.1 RD/WM/BA/MV 及只读 CLI。
- [x] P0.2 文件事实、清理预览、Snapshot、失效、Operation Journal 与正式 JSON。
- [x] P0.3 受保护单个 Worktree 清理、Dry Run、显式确认、Backup Ref 与结果核实。
- [x] P0.4 方案 B 有限恢复、原分支复用、缺分支独立授权重建与冲突拒绝。
- [x] 同一冻结源码双 Git 全部测试，各 555 条 RUN、0 FAIL/SKIP；vet/gofmt/diff/保护文件检查。
- [x] 功能提交 `ff30e24e8339cf8df4eb67276b0a538bffadd67b` 快进集成 main，main 与 P0.4 工作区均干净；本段后续仅文档收尾，不改变已验证源码。

主干独立二进制 `--help`、`list --json`、`inspect --json`、`verify --target main --json` 均退出0，分别约0.20/1.89/4.59/12.31秒；verify=VERIFIED且内容保留NOT_EVALUATED。Core/Storage smoke分别1.112/1.295秒通过。没有对真实仓库执行产品清理或恢复。main与功能提交的Git树相同；与冻结文件逐一核对，63份字节相同，38份仅checkout换行不同，规范化内容全部相同，不是代码变化。

Windows独立CLI：`历史本地验证资料`，6,081,536字节，SHA256 `2D0ADDE07702D0356038501A99D3590E56CEA69398FDBA721CFF3E4965551160`；Go构建信息记录功能提交ff30e24及vcs.modified=false。后续文档收尾提交不改变该二进制对应的生产源码。构建/smoke与源码比对记录为证据目录下mvp-main-delivery.json、mvp-main-source-verification.json。

Linux amd64、macOS arm64交叉编译均通过，仅证明可编译；实际平台测试未运行，写操作关闭。对应构建记录为mvp-cross-compile-only.json，不把它们作为已验证发行包。

当前首版MVP本地交付完成，停止等待用户审核，不再自动开发P1/P2。无Push、无公开发布、无依赖安装、未修改AGENTS/PRD/DECISIONS/AI_RULES，全部历史开发Worktree保留。后续独立功能继续采用独立分支/Worktree，经测试审核后集成。

## 发布前安全修正（2026-12-14，双 Git 全量通过，待审核）

- 用户要求复核三项发布阻塞建议。沿用干净的 P0.4 Worktree，基线为 69ae3de，main 保持原版。
- 原版回归已复现：MetadataFence 期间新建 untracked 文件会进入一次移除尝试，新建 ignored 文件会实际被普通 Git 移除且记录 REMOVED。两者均只发生在独立临时 Fixture。首次测试因空模板未建立 info 目录而失败，修正 Fixture 后的真实缺陷日志另存，首轮记录保留。
- 保留早扫描与 MetadataFence，在慢 Backup Ref 核验后追加最终全量文件扫描及保护路径检查。备份创建和读取复用原始 commit 类型验证，增加正文读取、OID 摘要与提交结构验证，共享 BA/MV helper 未改变。
- Preview 在持久化前执行平台门禁。复核还发现 Dry Run 可更新 Journal、restore 原先在 Preflight 门禁前获取锁，一并补齐获取锁前的平台检查。原认证环境的完整安全断言保留，未认证环境明确测试拒绝和无副作用。
- SHA-1/SHA-256 缺失/非 commit/损坏/摘要不符对象、进程错误保留及平台门禁定向测试通过（Git 2.55.0，gitcli 16.335s、safety 6.980s）。4 项文件竞态、原元数据复检和备份前后失败集成测试及 9 项子用例全部通过，safety 953.189s，无 FAIL/SKIP。
- 证据目录为 `历史本地验证资料`，包含原版失败、修正版定向、双 Git 完整日志/真实退出码及源码摘要。修正版双 Git 全量均已通过，下面单独记录实际结果。最后读取后的外部并发写入仍不能原子排除。
- 保持 AGENTS/PRD/DECISIONS/AI_RULES 不变，不安装依赖，不创建分支或 Worktree，不提交、合并、Push、发布或清理真实项目 Worktree。

### 修正版最终全量结果

完整命令为 `go test -p 1 -mod=readonly ./... -count=1 -timeout=60m -v`，使用 Go1.27.5 windows/amd64，固定 WTG_TEST_GIT，GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off。两版顺序运行，一次完整执行各套件，无过滤、short、overlay、删测试、跳过或放宽产品预算。

| 实际 Git | RUN（含子用例） | FAIL / SKIP | cli / core / gitcli / safety / storage（秒） |
|---|---:|---|---|
|2.48.1.windows.1|589|0 / 0|262.900 / 1.311 / 1568.769 / 2518.604 / 1.428|
|2.55.0.windows.3|589|0 / 0|282.663 / 0.261 / 1628.556 / 2611.399 / 0.188|

两版 Go 退出码均为 0。2.48.1 实际 UTC 05:09:00 至 06:21:37，2.55.0 实际 UTC 06:22:06 至 07:37:34，均为 2026-12-14。105 份文件（104 Go + 1 Schema，含 4 份新增测试）前后 SHA256 完全一致，原始 full-git2481/2550.log、同名 JSON 和 source-consistency.json 已核对。两个完整安全 Analyze 样本为 23.5077499s / 25.0698414s、各 178 调用，安全断言和观察器控制组通过，只代表本机样本，不外推 P95。

最终 go vet -mod=readonly ./... 退出 0，gofmt -l . 退出 0 且无输出，git diff --check 退出 0。Git 仅提示当前修改文件未来 checkout 的 LF/CRLF 转换，没有空白错误。AGENTS/AI_RULES/PRD/DECISIONS/go.mod/go.sum 无差异，独立核对结果保存为证据目录下 root-final-static.json。全量之后仅更新文档，没有改变已验证 Go/Schema，也没有再次重复运行全量来筛选结果。

修复涉及 4 个生产文件、11 个测试文件及 4 份文档。main 仍为 69ae3de 且工作区干净，修正版留在 codex/p0-4-recovery 未提交，不把原版 main 或旧 ff30e24 Windows 二进制视为已包含修复。首版仅 Windows build22631 AMD64、固定本地 NTFS 实测支持，macOS/Linux 未实际运行测试，相关写入口关闭。待用户审核差异后再安排提交、集成、重新构建与发布。

## 修复集成与 Windows 发布候选最终验收（2026-12-14）

用户二次审核确认三项修复通过，并授权在 codex/p0-4-recovery 提交、集成 main、重建 Windows CLI、执行主干 smoke 和更新发布记录。本段记录当时的 P0 本地交付，上方待提交/集成/构建的描述保留更早阶段的停止点。

- 修复提交为 `df86dc33e3c36179b652d91717bc5cf058f31127`，标题为 `fix: close cleanup race and validate backup commits`，包含已审核的 19 份文件。main 从 69ae3de 快进到该提交。
- 提交前后功能工作区 105 份 Go/Schema 的原始 SHA256 全部匹配冻结摘要。集成后 main 为 73 份原始字节一致、32 份仅 CRLF/LF 签出差异，105 份规范化内容全部一致。主干与功能工作区在构建及 smoke 后均干净，源码和二进制摘要没有漂移。
- 从干净 main 执行 `go build -mod=readonly -trimpath -o artifacts/wtg-windows-amd64.exe ./cmd/wtg`，Go1.27.5、windows/amd64、CGO_ENABLED=0、离线依赖配置。构建退出 0，嵌入修复提交 df86dc33e3c36179b652d91717bc5cf058f31127，`vcs.modified=false`。新二进制为 6,087,680 字节，SHA256 为 `33612CAE1125F4C862501F57091F204F7270E4742B1A9BB1AE227D5E1952035B`，与旧版 2D0ADDE0… 明确不同。
- 新二进制的 12 项 CLI smoke 全部通过。真实 main 仅执行 help/list/inspect/verify，verify 返回 VERIFIED 且内容保留为 NOT_EVALUATED。独立 Fixture 完成预览、未确认拒绝、Operation 查询、Dry Run、正式清理、恢复及后续查询，Dry Run 没有 Backup Ref，清理保留原分支，恢复后文件逐字节一致、HEAD 一致且 Backup Ref 仍可读并为 commit。
- Smoke 的清理、恢复及测试 Git 写入仅发生在仓库外的独立 Fixture。未移除或创建真实项目开发 Worktree，原开发分支和工作区全部保留。
- 本轮采用已验证冻结源码的双 Git 全量结果（Git 2.48.1/2.55.0 各 589 条 RUN，0 FAIL/SKIP），提交和集成后以完整摘要对照、新二进制构建及真实 CLI smoke 复核，没有重新运行整套 go test。后续文档收尾只更新 README、PROJECT_CONTEXT 和本 TASK，不改变 Go/Schema。
- 当时的 P0 工程结论为“发布前最终审核通过”，该版本是历史本地候选，尚未 Push、创建发布 Tag 或公开发布。首版仅 Windows build22631 AMD64、固定本地 NTFS 实测支持，macOS/Linux 仍未实机测试，相关写入口关闭。外部并发窗口、断电与 Journal 完整后缀丢失等既有边界不变。

历史 P0 Windows CLI（历史产物）。构建及 smoke 证据保存在 `历史本地验证资料`，包括 feature-commit.log、source-before/after-commit.json、source-main-after-integration.json、windows-build.json、cli-smoke.json、smoke-postconditions.json。最终文档收尾 Commit 和主干状态另存同目录的 release-integration-final.json。

## 历史 F4 合并前候选验收（2026-12-17）

- 代码来自提交 `c412ef68b02dc8afa95b98bd0c8d8a22455a3b93`，位于 `codex/p1-protected-finish`。F2～F4 已实现 `finish preview/execute`、受保护的快进和显式普通合并、冲突阻塞、合并后清理及父记录查询。
- 当时的 Windows AMD64 CLI 从干净的候选代码提交构建，Go `1.27.5`，`vcs.modified=false`。旧产物和哈希见独立保存的候选验证报告。
- Git `2.48.1.windows.1` 与 `2.55.0.windows.3` 全量各 731 条运行记录（含子用例），0 失败、0 跳过。独立 Windows CLI 主 smoke 82 条、Backup Ref 分支重建 smoke 24 条，合计 106 条通过，smoke 仅使用 Git `2.55.0.windows.3`。
- 写操作仅在 Windows build 22631、AMD64、固定本地 NTFS 实测。macOS/Linux 未实机测试，相关写入口关闭。本段描述合并前的候选验收。
- 133 项源码与 Schema 逐项匹配测试前保存的清单。双 Git 成功日志包含实际 Git 版本及测试项，自身未嵌入源码哈希。源码与日志的对应关系由测试前清单、文件时间戳和测试覆盖交叉核对。
- 合并前的验证报告保存在证据目录的 `final-review-5b70c59f13/deepseek-review-verification.json`。`wtg-full-git248.log` 与 `wtg-full-git255.log` 保存原始全量日志。
- F1 授权补记由 `c16fe9f` 单独提交，随后与候选文档一起保留在合并结果中。授权背景见 [Protected Finish 契约](FINISH_CONTRACT.md#1-基线与本步范围)。

## F4 主干与 H2 封板复核

- `3b47d4b` 已将 F4 集成到本地 `main`。该合并提交的 Windows CLI 已通过主流程 82 条和 Backup Ref 分支重建 24 条独立 smoke，使用 Git `2.55.0.windows.3`。
- H2 是主干上独立的文档同步提交。以 H2 为来源用 Go `1.27.5` 构建 Windows AMD64 CLI，核对 `vcs.revision` 和 `vcs.modified=false`，再执行同一套 106 条 smoke。此前双 Git 各 731 条全量结果随未变的 133 项源码和 Schema 复用。
- 最终验证报告为 `历史本地验证资料`。H2 的完整提交、二进制哈希、106 条 smoke 结果和历史日志摘要由该报告记录。本地 Tag 等待复核后的单独授权。
