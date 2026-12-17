# Worktree Guardian 实施计划

> Protected Finish F4 已通过本地合并提交 `3b47d4b` 进入 `main`。H2 同步主干文档。H2 的 Windows CLI 构建、106 条独立 smoke 和复核状态以最终验证报告为准。当前等待封板复核，本地 Tag、推送和公开发布尚未执行。写操作实测限于 Windows build 22631、AMD64、固定本地 NTFS。macOS/Linux 未实机测试，写入口关闭。
>
> 下文保留 P0 开发顺序及阶段交付记录。Protected Finish 的范围见 [FINISH_CONTRACT.md](FINISH_CONTRACT.md)，当前验收证据见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

> 文档状态：实施计划与阶段状态；已完成部分以实际提交、TASK与测试证据为准，后续任务仍为规划，不代表已经实现。
>
> 标签说明：`[Confirmed]` 仅表示用户明确确认的要求，`[Proposal]` 表示推荐的规划方案，`[Open Question]` 表示实现前仍需决定的事项。

已确认方向以 [DECISIONS.md](DECISIONS.md) 为索引。P0.1 增量技术契约见 [P0.1-CONTRACT.md](P0.1-CONTRACT.md)。

**历史记录（2026-12-13）** RD/WM/BA 完成本地集成后，以 `15db16a` 准备 MV 工作树及编码前契约。P0.1 随后完成实现和验收，Git 2.48.1 与 2.55.0 各 427 条运行记录，无失败或跳过。P0.2～P0.4 的后续集成见 TASK 历史记录。

## 1. Development Overview

### 历史执行状态（2026-12-13）

用户已明确授权按既定顺序连续开发至首版MVP，各阶段先添加并通过有效测试，失败先定位修复，最终全量回归。旧停止点为历史授权记录；不重新设计产品或扩大范围。MV及完整P0.1双Git版本回归、代码复审均已通过，随后执行本地集成/主干核验并进入P0.2。30秒整体分析/10秒单命令预算不变，40分钟仅为新增用例后测试包期限。危险能力须逐平台实测，不Push、不清理真实项目Worktree。

**[Proposal，当前实现选择]** MV 保留 BA 的双轮完整观察与末尾历史复检；正向按实际原始提交父链证明，到 Source 即停，尊重 shallow 边界并核验对象哈希和连续 parent 段；未建立正向证据时的查询/必需对象错误仍报错。负向另以禁用 commit-graph 的枚举和原始批读核验完整闭包。批量32项、最多10000个不同节点、入队去重、取消与输出上限失败关闭。实现细节不升级为用户逐项 Confirmed 决策，不依赖未来 Safety/Storage。

### 开发阶段

- **[Confirmed] P0.1**。只读检查，包含 Repository Discovery、Worktree Manager、Branch Analyzer 和 Merge Verifier。
- **[Confirmed] P0.2**。清理预览、Operation ID、Operation Journal、Cleanup Analyzer、Snapshot、Preview Invalidation 和 JSON Output。
- **[Confirmed] P0.3**。单个 Worktree 安全清理，包含二次复检、确认、Dry Run、并发控制和结果核实。
- **[Confirmed] P0.4**。有限恢复，使用 P0.3 已建立的 Backup Ref/Journal，执行恢复 B、状态核实和冲突处理。

四个里程碑全部通过各自测试和验收条件，才算 P0 完成。

### 技术栈基线

- **[Confirmed]** 使用 Go 开发独立 CLI，启动基线为 Go `1.27.5` Windows AMD64、Module `github.com/WEIJIA1220/Git-worktree-workflow`，P0.1 优先标准库 `flag`、`testing`、`os/exec`，暂不引入第三方 Go 依赖。系统 Git 通过 Git CLI Adapter 调用。
- **[Confirmed]** 核心 Git 操作由确定性代码完成，不依赖 AI 模型、MCP 或云服务。
- **[Open Question]** 构建发布方式、最低 Git 最终值、具体 Adapter 实现及平台验收仍需确认/验证；上述工具链基线不再作为待决项。

### 总体路线

1. 先实现不主动改变工作文件、索引、Ref 或 Worktree 登记关系的 Git 事实读取和内部领域结果。
2. 在只读契约稳定后加入预览、Journal 和 JSON 机器输出。
3. 在预览快照和安全测试稳定后加入单个 Worktree 普通移除；P0.3 移除前必须建立并核验 Backup Ref 和持久化必要 Journal，作为恢复提交保护。
4. P0.4 使用上述依据完成受 Safety 约束的方案 B 有限恢复，不把提交保护拖到清理后。
5. MCP Server 和 Skills 延后到 CLI 契约稳定之后，不作为 MVP 前置条件。

### 里程碑依赖

```text
P0.1 Read-only Core
        │ 领域事实和三态合并契约
        ▼
P0.2 Cleanup Preview + Journal + JSON
        │ 可失效的操作快照和稳定 Operation ID
        ▼
P0.3 Safe Cleanup
        │ 已核实的移除结果和恢复依据
        ▼
P0.4 Recovery
```

P0.1 不依赖 Cleanup Manager、Operation Journal 写入或 Recovery。后续里程碑只能增量依赖前一里程碑已验收的契约。

**[Confirmed]** P0.1 按 `P0.1-RD → P0.1-WM → P0.1-BA → P0.1-MV` 串行推进。前置任务测试/审核、合并并验证 main 后再开始下一任务；不保留“接口冻结即可并行修改共享代码”的例外。P0.1 无工作区文件状态扫描，仅元数据、内部结构化结果和 list/inspect/verify 文本，不写 Journal/Backup Ref，不提供正式 JSON/reason code/稳定公开退出码。

### Git 分支与 Worktree 规划

- **[Confirmed]** `main` 作为稳定主干。
- **[Proposal]** 每个独立任务使用 `codex/<scope>` 格式的功能分支，并为该分支建立独立 Worktree。
- **[Confirmed]** 一个 Worktree 对应一个明确开发任务，不允许多个具有写入权限的 Agent 同时编辑同一个 Worktree。
- **[Confirmed]** 合并前完成测试和审核，合并后重新验证 `main`，再考虑清理旧 Worktree。
- **[Confirmed]** P0.1 任务分支按 `RD → WM → BA → MV` 串行开发、测试和合并。每个任务以前一任务已审核合并的主干为基线，避免多个 Worktree 同时修改相互依赖的共享接口文件。
- 本文只规划策略，不创建分支或 Worktree。

## 2. Project Initialization

工具链、初始文档提交、Go Module、RD/WM 源码均已就绪并集成本地 `main`。本节保留初始化规划作为历史基线，不重复初始化；BA 在现有包内增量实现。

### 计划内容

1. **[Confirmed] Go Module 基线**。已按 Go `1.27.5`、Module `github.com/WEIJIA1220/Git-worktree-workflow` 建立最小 Module；后续任务在此基线上增量实现。
2. **[Proposal] CLI 入口**。创建 `cmd/wtg/main.go`，只负责启动 CLI 组装和退出码返回。
3. **[Proposal] 基础目录**。初始仅建立 `cmd/wtg`、`internal/cli`、`internal/core`、`internal/gitcli`、`tests/fixtures`。**[Confirmed]** 不预建 safety/storage/recovery/integration 空包，未来随实际用例引入。
4. **[Confirmed] Git CLI Adapter 方向**。Core 拥有只读 Port，入口负责注入，Core 不依赖具体 Adapter。初始化阶段由 RD 先消费 DiscoveryPort；当前 Adapter 已增量实现 WorktreePort（含 ObserveWorktrees）。**[Proposal]** BA 仅增加 BranchPort，MV 方法留对应阶段，不以空实现、panic、stub 或聚合接口编译断言阻塞任务，不公开任意 Run/写命令。Invocation Policy 以契约 §8 为基线；已实现行为及验证边界见 TASK，不把剩余提案统一视为确认。
5. **[Proposal] 基础错误处理**。定义可分类的领域错误、Adapter 错误和用户输入错误，避免以字符串匹配安全结论。
6. **[Proposal] 日志与输出**。区分人类文本 stdout 与诊断 stderr。P0.1 只提供人类可读文本和内部结构化领域结果，不形成正式 JSON 契约。P0.2 再加入版本化 JSON stdout、reason code 和稳定退出码，不写入与待清理 Worktree 同处的 Journal。
7. **[Confirmed] 测试基线**。采用 Go 标准 `testing`；**[Proposal]** 独立临时 Git Fixture 辅助器保持 `tests/fixtures/`，具体 API 随当前任务实现，不提前补齐 BA/MV Builder。

**[Proposal]** Git 2.48.0 为核验 no-lazy-fetch 的非阻塞兼容测试基线，测试 Git for Windows 2.48 与当前版；版本不是唯一 gate，缺少历史能力不禁用无关且已验证的 RD/WM。最低版本最终值、能力矩阵和资源阈值仍待审核，不能因版本号未定阻止 RD 早期开发。

初始化、RD/WM 验收及 list/inspect 文本审核已完成，BA 首轮实现/Windows 验证完成并等待代码审核，实际结果和覆盖限制见 TASK；MV 和清理恢复尚未实现。Go/Module/标准库基线已明确，verify 文本接线留 MV；正式 JSON/reason code/稳定公开退出码在 P0.2，Journal/锁不作为 BA 前置。

## 3. P0.1 — Read-only Core

P0.1 的目标是形成可交给 Codex 的只读任务；用户审核候选契约并授权开发后执行。每项任务都使用独立临时 Git Fixture。下列文件名、步骤及具体接口为 **[Proposal]**，阶段范围/安全边界与串行顺序为 **[Confirmed]**；不修改用户真实仓库。

### P0.1-RD — Repository Discovery

1. **Task ID**：`P0.1-RD`
2. **开发目标**：从当前目录或显式路径识别普通仓库、Common Git Directory、当前 Worktree 和仓库身份。
3. **功能要求**：
   - 基础发现普通主工作树、Linked、separate-git-dir 主工作树及 common-dir；不能凭 `.git` 文件判断 Linked。
   - 组织仓库身份观测材料：原始/实际路径、CommonGitDir、平台可用目录身份、对象格式及当前基础 Gitdir/HEAD。RD 当前记录可 PARTIAL/NOT_CHECKED，不提前依赖 WM 完整登记。
   - **[Confirmed]** 直接 bare 根返回 UNSUPPORTED_BARE；bare-common Linked 采用方案 A，只读 Discover 成功并返回 CommonRepositoryKind=BARE_COMMON。RD 不实现 BARE_ADMIN、完整 Worktree 清单、清理或恢复；现有 WM 的 list/inspect 返回 UNSUPPORTED_REPOSITORY_LAYOUT，BA 透传，未来管理登记扩展另行审核。PRD/ARCHITECTURE/TEST_PLAN 的旧待审描述本轮按限制不改，不由 RD 发现成功扩大后续范围。
   - 支持仓库根目录、子目录和 Worktree 路径作为输入。
   - 对仓库外路径、无效路径、损坏元数据、权限失败和 Git 不可执行返回结构化结果。
   - 只读取本地信息，不 fetch、不创建或修改引用。
4. **输入与输出**：
   - 输入为起始路径和可选显式仓库路径。
   - 输出为 DiscoveryResult/RepositoryIdentity 与部分当前 WorktreeRecord、原始/规范/实际路径和检查完整性；候选类型按契约 §4。PathEvidence 的 AbsoluteState/ResolveState 独立表达，绝对路径有效不代表解析成功；SameRepository 返回 MATCH/PARTIAL/MISMATCH，不以空值冒充成功。
5. **依赖模块**：DiscoveryPort（Capabilities/Discover）、基础路径处理和错误类型。不得依赖完整 GitPort、WM、Safety、Storage、Cleanup 或 Recovery。
6. **预期修改或新增的文件**：
   - `cmd/wtg/main.go`，仅在需要接线时修改。
   - `internal/core/repository.go` 或等价 Core 文件。
   - `internal/core/types.go`、`internal/core/gitport.go` 或等价领域/Port 文件；RD 仅建立 DiscoveryPort 和已需类型，SameRepository 可放 repository.go，不另设 Package。
   - `internal/gitcli/adapter.go`、`internal/gitcli/repository.go` 及对应测试。
   - `tests/fixtures/repository_fixture.go` 与 `internal/core/repository_test.go`。
   - RD 不提前交付依赖 WM 的完整 list；CLI 接线在 WM 完成。
7. **实现步骤**：
   - 审核 DiscoveryPort、候选基础类型、内部错误分类和 Invocation Policy；产品只读 Port 与 Fixture Builder 分开，不实现后续六个方法的占位代码。
   - 必检 rev_parse、absolute_git_dir、path_format_absolute、show_object_format、bare_detection；缺失/未验证为 UNSUPPORTED_CAPABILITY。使用 rev-parse --absolute-git-dir 与 rev-parse --path-format=absolute --git-common-dir 分别取得绝对路径；公共 bare 用 git --git-dir=<common> rev-parse --is-bare-repository 单独查询，不只看入口。
   - 保留原始字节及两层路径状态，采集 Windows volume+fileID/POSIX dev+ino；SameRepository 仅在已知类型/对象格式及可比较完整目录身份均一致时 MATCH，明确冲突 MISMATCH，缺身份/不可比 PARTIAL。os.SameFile 只作辅助；仅两边均无身份时参考规范路径，仍为 PARTIAL。
   - 按契约 §8.6 的 Proposal 验证单命令10s、整体Discover30s、单命令stdout+stderr合计1MiB，遵守更短父期限；超时/超限不使用截断证据。
   - 处理 unborn、无权限/损坏/无效路径与 bare-common Linked；不修复、不 prune、不隐式联网，不扫描工作区。
   - 先通过 Core/Adapter Fixture 验收并保留部分当前记录，WM 再丰富登记及 CLI list/inspect。
8. **对应测试**：按契约 §6/§10/§12 及 TEST_PLAN 未冲突部分，覆盖普通根/子目录/Linked/separate-git-dir 的绝对路径、直接 bare 错误、bare-common Linked 成功、unborn；Fixture Options 包含 Bare/NoInitialCommit/SeparateGitDir，位于 tests/fixtures/。测试 SameRepository 全三态、同路径不同实体、别名同实体、一边/两边缺身份、类型/格式冲突、Scheme 不可比、两层路径状态、五项能力缺失/UNVERIFIED、受控 GIT_* 和资源边界。Windows 真实空格/Unicode、合成换行单路径；POSIX 另做真实特殊路径，不写用户仓库。
9. **验收标准**：
   - 普通/Linked/separate-git-dir 均返回绝对 Gitdir/CommonGitDir；直接 bare 错误与 bare-common Linked 的 BARE_COMMON 成功分别通过独立 Fixture 验证，unborn 不伪造 Commit。
   - SameRepository 的 MATCH 需要完整可比较身份，缺身份仍 PARTIAL；同路径实体冲突不得被字符串覆盖，解析失败不抹去有效 Absolute。
   - RD 可独立编译、测试，仅实现 DiscoveryPort，无后续方法占位、WM/list、Safety、Storage 或 Recovery 依赖；五项必需能力和资源失败有分类错误。
   - 无效路径不能被识别为有效普通仓库，阈值/副作用测试不宣称未验证平台已通过。
   - 不主动创建、删除或修改用户工作文件、索引、Ref 或 Worktree 登记关系；不承诺 Git 访问时间或管理文件 mtime 等非语义元数据零变化，按契约 §12 验证只读边界。
   - 内部领域结果能区分成功、不可用和结构化错误，并可转换为人类可读文本。
10. **Git 分支**：**[Confirmed]** 沿用已创建的 `codex/p0-1-repository-discovery` 和当前 RD Worktree，不重新创建。

### P0.1-WM — Worktree Manager

1. **Task ID**：`P0.1-WM`
2. **开发目标**：枚举 Git 已登记的主工作树和 Linked Worktree，组织路径、分支、HEAD、锁定和可用状态。
3. **功能要求**：
   - 读取完整 `worktree list --porcelain -z` 登记，不通过目录名猜测；按 NUL/记录边界解析，整体损坏不当作完整成功。
   - 丰富实际 Gitdir/common-dir、`.git` 原始类型/内容、Linked 管理 backlink、可用目录身份与检查完整性；不可读的角色/锁定保留未知。
   - 标识主工作树、当前工作树、Linked Worktree、detached HEAD、锁定和登记不可用。
   - 记录分支被哪些 Worktree 检出。
   - 将缺失路径、prunable 登记、HEAD 不可解析和分支共享检出表达为结果状态。
   - 只读阶段不扫描修改/暂存/未跟踪/ignored/Hidden Index/子模块，不执行 prune/remove/repair。Prunable 保留诊断，不可生成执行预览。
   - 现有 WM 的 bare-common list/inspect 明确以 UNSUPPORTED_REPOSITORY_LAYOUT 拒绝，不伪装普通 Main；相对管理 backlink 不能完整 inspect。**[Open Question]** 未来管理登记表示（是否引入 BARE_ADMIN）及支持扩展仍单独审核，不是 BA 重做 WM 的任务。
4. **输入与输出**：
   - 输入为 RD 的 RepositoryIdentity，inspect 用本仓库精确登记路径；不支持跨仓库/末级目录名模糊选中。
   - 输出为 WorktreeRecord 列表或丰富单项记录，包含原始/规范路径、Gitdir/入口/backlink、HEAD/分支、角色/锁定/Prunable、目录身份与 MetadataState；不是清理 Snapshot。
5. **依赖模块**：P0.1-RD、Git CLI Adapter 的 `worktree list` 和引用读取能力。不得依赖 Cleanup Analyzer 或 Recovery。
6. **预期修改或新增的文件**：
   - `internal/core/worktree.go`。
   - `internal/core/types.go`。
   - `internal/gitcli/worktree.go`。
   - `internal/cli/list.go`、`internal/cli/inspect.go` 或等价文件。
   - `tests/fixtures/worktree_fixture.go`、`internal/core/worktree_test.go`、`internal/gitcli/worktree_test.go`。
7. **实现步骤**：
   - 按候选 ListWorktrees/InspectWorktree 方法组织登记和元数据，不加入文件扫描接口。
   - 严格解析 NUL 边界、字段冲突/未知扩展，路径不按行切分，异常项保留诊断。
   - 交叉核对登记路径、Gitdir/common-dir、`.git` 与 backlink，识别 separate-git-dir/Linked；读取期间变化明确报错。
   - 标记共享检出、Prunable/缺失路径、unborn/detached 和完整性；必要检查失败不能升级为正常。
   - 完成 list/inspect 接线与文本转义，明确文件未扫描、资格未评估。
8. **对应测试**：主/Linked/separate-git-dir、detached/unborn、锁定及理由、Prunable/缺失路径、关联/backlink 不一致、目录替换、共享分支、未知与重复字段/截断 NUL、特殊路径字节；bare 管理项按 WM 审核后的表示补充，不预先要求 RD 提供 BARE_ADMIN。使用合成输出覆盖平台不能创建的路径，不使用强制移除。
9. **验收标准**：
   - 所有 Git 登记项都被返回，异常项不会被静默忽略。
   - 元数据/身份材料可供后续 Safety 使用，未知字段不能表示 false；Prunable 不被自动 prune。
   - inspect 身份检查失败明确报错；list 整体解析失败不发布部分完整成功，不输出工作区干净/可清理。
   - 只读执行不改变 Worktree 登记或目录。
10. **Git 分支建议**：**[Proposal]** `codex/p0-1-worktree-manager`。

### P0.1-BA — Branch Analyzer

1. **Task ID**：`P0.1-BA`
2. **开发目标**：组织 Source Branch、Target Branch、HEAD Commit、ahead/behind 和共享检出关系。
3. **功能要求**：
   - 解析完整 Commit ID 和本地分支引用。
   - 支持显式 Commit ID 作为只读比较输入。
   - 识别 detached/unborn、目标引用不存在、对象缺失、shallow/特殊历史限制；Source HEAD 在选中 Worktree scope 解析。
    - 按候选 BranchQuery 选择是否读取历史限制或计数，零值仅固定端点/scope/共享检出；IncludeCounts 同时要求限制读取。已知限制为未知，已请求查询的实际失败返回分类错误，不吞成 Known=false。
    - 不为 MV 强制预先遍历历史；不请求计数的路径不受计数能力/遍历失败影响，不能用计数决定三态。
   - 返回引用名称与解析时 Commit，避免依赖分支名称猜测。
   - 不隐式 fetch、不修改引用、不删除分支。
4. **输入与输出**：
    - Analyze 输入为仓库入口、精确 Worktree 路径、类型化 Target 和 BranchQuery；复用 WM 完整 inspect 取得所选 Worktree，不能直接接受 PARTIAL 列表作为证明。Source 固定为该 Worktree 的 HEAD。
    - 输出为 BranchAnalysis，含 Repository、SourceWorktree、固定端点/规范 Ref、共享检出、Counts.Known/Diagnostics 和 History.Checked/ObservationKey/限制事实；不返回 MergeVerdict。共享检出成功只承诺 Git 报告范围内集合完整，不以 WM 的 BranchWorktrees 缓存代替检查；证据不足返回错误。
5. **依赖模块**：已集成 RD/WM。候选构造为 NewBranchAnalyzer(worktrees *WorktreeManager, branches BranchPort)，WM 自己持有 WorktreePort；Source 仅由完整 Inspect 证明，List 只作登记/轻量观测。BranchPort 仅 ResolveCommit/InspectHistory/AheadBehind，不嵌入 WorktreePort；IsAncestor 是 MV-only，不加第四个方法。复用同一 Adapter，不依赖 MV/Safety/Storage。
6. **预期修改或新增的文件**：
    - `internal/core/branch.go`、现有 `types.go`，按需要复用 `errors.go`。
    - `internal/gitcli/refs.go`、`history.go` 和现有 Adapter 能力键；按包内职责调整，不预建新包。
    - `internal/core/branch_test.go`、Adapter 的 `refs_test.go` / `history_test.go`。
    - `tests/fixtures/branch_fixture.go` 或对现有辅助器的最小扩展。
    - 本任务不要求修改 CLI；保持 list/inspect，verify 与额外文本参数留 MV 审核。上述路径为 Proposal，不提前创建文件。
7. **实现步骤**：
    - 审核契约 §5.1～§5.2 的候选类型、小接口、按需查询、命令矩阵/能力键及错误规则，再增量实现。新增 BA 用户输入错误不覆盖 RD/WM 已有分类。
    - 复用完整 WM inspect 核验 Source scope，解析类型化 Target；只接受本地 Ref/完整非零 OID，禁 DWIM、revision expression 与自动 tag peeling，确认原对象为 Commit。
    - 按 §5.1 的 check-ref-format、show-ref 退出矩阵处理，不把查询失败当缺 Ref；按 §5.2 实际方法路径探测能力，不形成全局 gate 或自举死锁。原对象类型、禁 lazy-fetch/replace、计数缓存策略分别验收；候选暂拒绝嵌套符号分支，普通 HEAD→直接分支支持。
    - 共享检出采用失败关闭：正常 List 的 PARTIAL 标签不单独拒绝；分支/关联证据须能包含或排除每个报告项，OBSERVATION_FAILED、INCONSISTENT 或身份未知不能静默漏项。顶层读取错误原样透传，不解析诊断 Message；不全量完整 inspect 邻树。
    - 未请求历史/计数不执行相关查询。InspectHistory 只读限制元数据并生成复检比较键，Closure=NOT_CHECKED；MV 的负向闭包接口留该阶段设计，不在 BA 放未实现开关或 stub。
    - 请求计数时按已固定 OID 求 Source-left/Target-right；Known=false 有明确原因，实际查询错误单独返回。计数缓存防护不等于闭包证明。
    - 完成 Source/Target、关联、相关登记/共享检出和已查询历史证据的前后复检；变化为 STATE_CHANGED，读取失败保留分类，不承诺原子快照。
    - 无隐式 fetch/Ref 写入；不实现 MV 三态、verify 或文件扫描。
8. **对应测试**：保留契约 §11.1 BA-01～BA-15，补齐 Ref 命令退出矩阵、逐键能力与副本、正常 PARTIAL/集合证据不足、bare-common WM 错误及相对 backlink 透传、排除依据变化；既有跨 Linked scope、原对象类型、计数、历史限制、缓存缺父、promisor/helper、复检及预算场景不重写。复用 RD/WM 回归，文档修订不表示已执行这些测试。
9. **验收标准**：
   - Source 和 Target 的完整 Commit ID 与 Git Fixture 一致。
   - 无法解析的引用或不完整历史不会被当作已合并。
   - 限制诊断、未知计数与执行/对象错误分别表达，不提前把一次 false/计数解释为 NOT_MERGED。
   - Source 取自选中 Worktree，不取 Adapter 当前 HEAD；BA 不阻断相等/有效正向关系的 MV。
    - 正常成功的共享检出不漏掉 Git 报告的可能相关项，未知关联不能当无占用；不因正常 PARTIAL 一律失败。bare-common WM scope 不返回正常 BranchAnalysis，沿用 UNSUPPORTED_REPOSITORY_LAYOUT；所选相对 backlink 的检查失败亦透传，不扩大已有范围。
    - 通过全部适用 BA Fixture、RD/WM 回归、vet/格式检查；未运行平台明确记录，不能宣称跨平台已通过。
10. **实际 Git 基线**：沿用分支 `codex/p0-1-branch-analyzer` 与独立 Worktree、基线 `0a17c36`。用户已确认契约原第404行的 BA 待审清单并授权首轮实现与验证；本轮不重复创建、不提交/集成，不进入 MV。真实测试与限制见 TASK。

### P0.1-MV — Merge Verifier

1. **Task ID**：`P0.1-MV`
2. **开发目标**：依据确定性提交祖先证据返回 `VERIFIED`、`NOT_MERGED` 或 `INCONCLUSIVE`。
3. **功能要求**：
   - **[Confirmed]** VERIFIED 为可读 S=T 或 S 是 T 的祖先。
   - **[Confirmed]** NOT_MERGED 仅 T 为 S 严格祖先，两端 Ref/Commit 可解析、提交对象完整、无影响判断的 shallow 限制及 replace/grafts。无需再等待“额外判据定义”。
   - **[Confirmed]** 其他不能证明的关系（分叉、原 Squash/Rebase 提交无法证明等）为 INCONCLUSIVE；输入、必需对象读取、Git 查询失败单独报错，不发布正常三态。
   - **[Proposal]** 按契约 §7 顺序先相等、再非相等特殊历史与正向查询、最后满足完整性才反向。shallow 相等/有效正向仍 VERIFIED，shallow 负向受限 INCONCLUSIVE；非相等遇 replace/grafts 统一 INCONCLUSIVE，用户 grafts 不等于 shallow 内部表示。
   - **[Confirmed]** Merge/Fast-forward 与改写后新 Source 可正向证明时 VERIFIED；Revert 不抹去祖先事实，内容保留始终 NOT_EVALUATED。树/补丁相似不升级结论。

4. **输入与输出**：
   - 输入为 Branch Analysis、Source Commit、Target Commit 和历史能力诊断。
   - 输出为内部 MergeVerdict/证据、固定 Source/Target、ContentRetention 和诊断；错误独立返回，不定义 P0.2 的公开 JSON/reason code。
5. **依赖模块**：P0.1-BA 和 Git CLI Adapter 的祖先关系查询。不得依赖 Cleanup Analyzer、Storage 或 Recovery。
6. **预期修改或新增的文件**：
   - `internal/core/merge.go`。
   - `internal/core/types.go`。
   - `internal/cli/verify.go` 或等价只读命令。
   - `tests/fixtures/merge_fixture.go`。
   - `internal/core/merge_test.go` 和 Fixture 集成测试。
7. **实现步骤**：
   - 固化三态枚举和证据字段。
   - 解析并读取端点，相等先判定；非相等按待审契约处理 replace/grafts，再查正向祖先。
   - 正向成功即 VERIFIED；false 时检查 shallow/历史限制，有限制则 INCONCLUSIVE；无影响限制才检查负向所需提交闭包并查询反向。
   - 验证实际所需提交对象，防 commit-graph 缓存掩盖缺失；正向不遍历无关全闭包，负向不能仅凭端点可读宣称完整。
   - 区分 IsAncestor 的 0=true、1=false、其他非零=错误，并在每个证明阶段保留证据。
   - 通过 CLI 输出结论和证据诊断，不让 CLI 自行重算关系。正式 reason code 在 P0.2 JSON 契约中定义。
8. **对应测试**：
   - 契约 §11 Golden MV-01～MV-17：相等/正向/严格反向/分叉、普通 Merge、Fast-forward、Squash、旧/新 Rebase Commit、Revert、引用错误/缺对象及进程异常。
   - MV-11a：shallow 中可证正向为 VERIFIED；MV-11b：负向可能截断为 INCONCLUSIVE；MV-11c：shallow 相等且可读为 VERIFIED。
   - MV-12：非相等 replace/grafts 按候选策略为 INCONCLUSIVE；MV-12b：特殊父历史下相等可读仍 VERIFIED。
   - 完整无特殊限制且 T 为 S 严格祖先为 NOT_MERGED；缺闭包对象为检查错误，不能以 false 冒充完整证据。
   - 计数未知不阻断合法相等/正向证明；所有正常状态内容保留均 NOT_EVALUATED。

9. **验收标准**：
   - 每个 Fixture 的结果稳定且可重复。
   - `NOT_MERGED` 不作为所有非祖先关系的兜底状态。
   - 任何不能可靠证明的情况不能进入清理资格路径。
   - Merge Verifier 不调用 LLM，不修改 Git 状态，不依赖后续清理模块。
10. **实际开发工作区**：分支`codex/p0-1-merge-verifier`与Worktree `<worktrees>/p0-1-merge-verifier/Git-worktree-workflow`已获本步授权从main的`15db16a`创建并关联聊天；本步只做任务/工作区准备。祖先查询、必要闭包、结果/错误、复检、verify和平台测试契约仍待本阶段审核，不直接编码或补占位。

### P0.1 集成验收

- CLI 可从主工作树和 Linked Worktree 执行只读检查。
- list/inspect/verify 仅内部结构化结果和文本；不扫描文件/Hidden Index/子模块、不写 Journal/Backup Ref，不提供正式 JSON/reason code/稳定公开退出码或清理许可。
- RD/WM 沿用已实现的 DiscoveryPort/WorktreePort（含 ObserveWorktrees），BA 增量消费候选 BranchPort；不以旧的“八方法”数量约束接口或补占位。MV 方法随该阶段审核；逐方法能力缺失不禁用无关已验证命令。
- 所有 P0.1 Fixture 测试通过，且不对用户真实项目执行破坏性操作。
- P0.1 完成后冻结 Repository、Worktree、Branch 和 Merge 领域契约，才进入 P0.2。

## 4. P0.2 — Cleanup Preview

P0.2 只规划模块级任务，不提前锁定文件格式或并发实现。

### 模块与依赖

- **Operation ID**。生成、解析、唯一性和命令引用。依赖基础错误处理，供 Journal、CLI 和 JSON 使用。
- **Operation Journal**。在 Worktree 外保存预览、阶段状态、结果和恢复元数据。依赖 P0.1 领域快照和 Storage 接口。
- **初始完整状态扫描**。P0.2 新增修改/暂存/未跟踪/ignored/Hidden Index/子模块及进行中操作检查，保留正常配置和全局 ignore 语义，按命令验证 helper 策略。
- **Cleanup Analyzer**。Core 提供事实，Safety 决定单项资格。NOT_MERGED、INCONCLUSIVE、检查错误、任一受保护文件/隐藏索引/子模块/锁定等状态均阻止；普通已提交文件本身不构成阻止项。
- **Snapshot**。记录仓库身份、Worktree 路径、分支、HEAD、目标 Commit、文件状态、锁定、子模块和合并结论。
- **Preview Invalidation**。比较执行前事实与预览快照，任何关键状态变化都使 Operation ID 失效。
- **JSON Output**。P0.2 建立正式版本化 JSON Schema、reason code、稳定公开退出码和 Agent 友好接口，区分正常业务三态、安全阻止和执行错误。

### 阶段验收目标

- 可创建一个只读清理预览并返回 Operation ID。
- Journal 写入失败、状态不完整或预览快照不满足安全条件时不能继续。
- 初始扫描不完整不能得到可执行预览；ignored 严格拒绝且显示路径/数量/手动检查建议，截断不能冒充完整计数。
- 预览后新增文件、文件修改、暂存变化、分支或目标 Commit 变化、锁定、子模块、隐藏索引或仓库身份变化都会失效。
- P0.2 不删除 Worktree、不删除分支、不创建恢复 Worktree。

### 主要技术问题

- **[Open Question]** Journal 存储位置、格式、Schema、权限和保留期。
- **[Open Question]** Operation ID 格式、重复写入和损坏恢复语义。
- **[Open Question]** JSON Schema、reason code 和退出码数值。
- **[Open Question]** 外部进程竞态下的快照比较阈值。

## 5. P0.3 — Safe Cleanup

### 模块与依赖

- **Snapshot Validator**。读取 P0.2 快照，执行前最终全量文件/ignored 扫描及文件系统身份复检，检查路径替换、Gitdir/登记关联及关键 Ref 状态。
- **Cleanup Manager**。组合 Snapshot Validator、Guardian 锁、Git Port、Storage 和结果核实，限制为单个关联 Worktree。
- **安全确认与 Dry Run**。CLI 负责交互，Safety 负责确认是否满足授权和快照条件。
- **Guardian 并发控制**。防止两个进程同时消费同一 Operation ID，处理租约、重复执行和中断语义。
- **恢复提交保护**。移除前持久化必要 Journal/恢复依据，实际建立并核验 Operation ID Backup Ref 指向原 HEAD、恢复所需对象可读，任一失败不移除。
- **Git Worktree Remove**。只用普通移除；产品及测试禁止 `git worktree remove --force` 或等效 `-f`，不升级权限重试；write policy 单独验证 hooks/filters 等副作用。
- **操作结果核实**。重新读取 Worktree 登记、路径和 Journal，失败或不明时进入失败/需要核实状态。

### 阶段验收目标

- 只有 `VERIFIED`、无阻止文件状态、未锁定、快照未失效的单个关联 Worktree 才能执行。
- Worktree 目录删除、本地分支删除和远程分支删除保持独立，MVP 不自动执行后两项。
- 必要 Journal/恢复依据在移除前持久化，Backup Ref 在移除前实际建立并校验，不能只记录计划中的 Ref 名称。
- Git 失败、权限失败、进程中断、部分完成和外部竞态均有结构化结果，不能虚报成功。

### 主要技术问题

- **[Open Question]** Guardian 锁使用文件锁、目录租约还是其他本地机制。
- **[Open Question]** 预览失效和重复执行的最终状态机。
- **[Open Question]** 不同平台的目录删除、文件句柄和锁行为。
- **[Open Question]** Backup Ref 精确创建时点、与最终复检的顺序、崩溃状态矩阵；本轮只固定“移除前保护已就绪”不变量。
- **[Confirmed]** 产品及测试不使用 `--force` 或 `-f` 移除，失败不强制重试。

## 6. P0.4 — Recovery

### 模块与依赖

- **[Confirmed] Backup Ref 消费与核验**。使用 P0.3 已建立/验证的 Operation ID 保护 Ref 与 Journal 恢复；本阶段不首次补做删除前提交保护。命名/生命周期等按对应阶段审核。
- **Journal 状态恢复**。读取清理完成、失败或需要核实的操作，不盲目重放未确定操作。
- **Recovery Manager**。使用 Core、Safety、Storage 和 Git Port 重新创建原 Worktree。
- **原分支复用**。原分支仍存在、未移动且未被其他 Worktree 检出时优先复用。
- **[Confirmed] 显式分支重建授权**。采用方案 B。原分支已删除时，只有用户明确授权后才可从 Backup Ref 重建同名本地分支。
- **冲突处理**。原分支指向其他 Commit、已在其他 Worktree 检出、原路径占用、仓库身份不匹配或 Commit 不可读时拒绝覆盖或恢复。
- **失败处理**。保留 Journal 和 Backup Ref，记录已完成阶段，避免自动重复造成更大破坏。

### 阶段验收目标

- 能按 Operation ID 恢复原路径、仓库、分支名称和记录的 Commit。
- 分支不存在时只在显式授权下重建。
- 分支存在但已移动时拒绝覆盖。
- 恢复不会声称找回未提交、未跟踪、忽略文件、子模块内容或完整本地环境。

### 主要技术问题

- **[Open Question]** 方案 B 的最终用户授权命令和非交互调用方式。
- **[Open Question]** Backup Ref 保留、清理、GC 和仓库移动后的定位策略。
- **[Open Question]** 恢复过程中断、路径占用和部分创建后的 Journal 状态。

## 7. Git Worktree Development Strategy

### 工作流规则

1. `main` 是稳定主干。
2. 每个独立开发任务使用一个功能分支。
3. 每个功能分支对应一个独立 Worktree。
4. 一个 Worktree 只服务一个明确任务。
5. 合并前必须完成相关测试和代码审核。
6. 合并后先验证 `main`，再清理旧 Worktree。
7. 不允许多个具有写入权限的 Agent 同时修改同一个 Worktree。
8. 本阶段只记录策略，不创建分支或 Worktree。

### 示例

```text
C:\dev\worktree-guardian\main                 # 稳定主干
C:\dev\worktree-guardian-wt\p0-1-repository-discovery # 首个 RD 任务
C:\dev\worktree-guardian-wt\p0-2-preview      # P0.2 任务 Worktree

main
codex/p0-1-repository-discovery
codex/p0-1-merge-verifier
codex/p0-2-cleanup-preview
```

上述通用目录示例是 **[Proposal]**，不替代实际路径。文档初始提交为 `00f1733`；RD/WM 已集成，当前 BA Worktree 为 `<worktrees>/p0-1-branch-analyzer/Git-worktree-workflow`，分支 `codex/p0-1-branch-analyzer`，基于 `0a17c36`；本步复用而不新建。

P0.1 同一时刻仅当前任务的 Worktree 开展写入；已有 RD/WM Worktree 可以保留但不并行开发共享类型。BA 测试审核、集成并验证 main 后，另行获准准备 MV。当时的 BA 步骤仅在已有 BA Worktree 实现和验证。新增提交、分支、Worktree 和推送均不在当时授权范围。

## 8. Testing Strategy

- **单元测试**。验证领域类型、路径规范化、三态转换、快照比较、Operation ID 和错误映射，不执行删除。
- **Git CLI Adapter 契约测试**。在临时 Fixture 中验证参数数组、机器格式、退出码、stderr、超时和取消。
- **Git Fixture 集成测试**。独立创建普通仓库、主工作树、Linked Worktree、Merge、Fast-forward、Squash、Rebase、Revert、浅历史和异常提交图。
- **安全测试**。覆盖修改、暂存、未跟踪、忽略、子模块、锁定、预览失效、并发、Backup Ref、分支冲突和路径占用。
- **跨平台测试**。Windows 优先验证，macOS 和 Linux 通过相同 Fixture 与安全矩阵验证。未经平台安全测试的平台只能开放已定义只读能力。
- **端到端回归**。按 CLI 命令入口检查 stdout、stderr、退出码、Journal、Backup Ref 和最终 Git 状态。

所有破坏性测试必须在独立临时 Git Fixture 仓库中执行，不得直接对用户真实项目仓库进行删除、重置或远程写操作。详细场景以 `TEST_PLAN.md` 为准。

## 9. Development Acceptance Criteria

### P0.1

- Repository Discovery、Worktree Manager、Branch Analyzer、Merge Verifier 的只读契约完成。
- Merge Verifier 三态和明确历史 Fixture 全部通过。
- 主工作树、Linked Worktree、无效仓库、detached HEAD、锁定和异常对象均有可验证结果。
- CLI 只读输出和内部领域结果可重复，未写入 Journal，也不承诺正式 JSON Schema。

### P0.2

- 能创建和读取 Operation ID 对应的清理预览。
- Journal 位于待清理 Worktree 外，写入失败会阻止后续操作。
- 所有关键状态变化能使预览失效。
- JSON stdout 与 stderr 分离，reason code 和退出码契约通过审核。

### P0.3

- 只允许一个满足安全条件的关联 Worktree 清理。
- 执行前完成确认、Guardian 并发控制和全量复检。
- 不使用 `--force`，不自动删除本地或远程分支。
- 移除前必要 Journal/Backup Ref 已持久化、实际建立并核验，失败不删除；精确流程通过本阶段审核。
- Git 失败、竞态和核实失败均被记录并可诊断。

### P0.4

- Operation ID、Journal 和 Backup Ref 可支持有限恢复。
- 原分支正常复用，删除分支的重建需要显式授权，移动分支拒绝覆盖。
- 路径、仓库、Commit 和分支冲突有安全阻止结果。
- 恢复范围和不承诺内容在输出中清楚表达。

四个里程碑全部通过，才允许将 MVP P0 标记为完成。

## 10. Next Steps

P0.1～P0.4 已实现并集成。Protected Finish 在独立的 `codex/p1-protected-finish` 完成 F2～F4 实现和分支验收，随后合并到本地 `main`。

1. 复核 H2 文档提交、从该提交构建的 Windows CLI 和独立 smoke 证据。本地 Tag 等待用户授权，公开发布仍待最终审核。
2. macOS/Linux 未实机测试。后续独立运行对应平台安全矩阵，再决定写操作开放范围。
3. 后续独立任务从经过验证的 `main` 建立各自的 `codex/` 分支与 Worktree。完成测试和审核后再决定集成。旧开发 Worktree 的清理另行授权。

## 11. 实施选择与仍需确认的技术决策

- **[Confirmed]** Go1.27.5、Module、标准库 flag/testing/os/exec、系统 Git Adapter、恢复 B 与四里程碑已确定。bare-common 的 RD 支持/WM 拒绝/BA 透传边界保持。
- **[Proposal，当前实施选择]** 已实现的 Git 逐方法能力、MV/verify、路径身份、10s/30s 预算、Journal/锁、预览失效、Backup Ref、v1 JSON 与明确确认参数见源码及 CLI_CONTRACT.md。原始任务表的候选方案按实际实施记录解释，不追认为用户逐项确认。
- **[Open Question]** 最低 Git 正式兼容值、公开发布/签名/分发流程与长期跨版本策略。精确 Git2.48.0 未实测，不以版本号代替能力。
- **[Open Question]** Windows/macOS/Linux 更多版本、CPU、文件系统、长路径/复杂路径的安全认证；当前写 gate 仅实际 Windows build22631 AMD64 固定本地 NTFS。
- **[Open Question]** Journal/Backup Ref 保留期限、人工清除、GC、故障状态恢复工具与仓库迁移。
- **[Open Question]** 性能目标及规模矩阵、更多 checkout 转换支持；未达到候选 2 秒/P95 目标，不削减安全检查。

以上未决项不扩大 F4 的写操作范围。当前等待 H2 封板复核。
