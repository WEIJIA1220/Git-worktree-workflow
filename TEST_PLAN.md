# Worktree Guardian 测试规划

本计划保留 [DECISIONS.md](DECISIONS.md) 与 [P0.1-CONTRACT.md](P0.1-CONTRACT.md) 定义的 P0 测试边界，并纳入 Protected Finish 的 F4 验收。已确认产品边界标为 `[Confirmed]`，Fixture 实现与具体测试方案为 `[Proposal]`。Protected Finish F4 已通过本地合并提交 `3b47d4b` 进入 `main`。H2 同步主干文档。H2 的 Windows CLI 构建、106 条独立 smoke 和复核状态以最终验证报告为准。当前等待封板复核，本地 Tag、推送和公开发布尚未执行。 实际命令和结果见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

## 测试目标

测试需要验证 Worktree Guardian 的确定性判断、安全阻止条件、稳定输出和跨平台边界。所有破坏性场景使用独立、临时、可重复创建的 Git Fixture 仓库，不直接在用户真实项目仓库中执行清理、恢复、分支重置或远程写操作。

测试计划覆盖 P0.1～P0.4 和 Protected Finish。各里程碑保留可重复的验收结果。Go `1.27.5` 与标准库 `testing` 已确认，CI 服务仍为 **[Open Question]**。

## Fixture 仓库原则

- 每个测试创建独立临时目录和本地 Git 仓库。
- Fixture 的初始提交、分支、Worktree 和目标分支拓扑由测试代码或脚本确定性生成。
- 测试结束清理临时目录。清理失败时保留路径用于诊断，不触碰用户仓库。
- 破坏性测试必须显式标记为 Fixture 测试，并在执行前验证仓库路径确实位于测试临时目录。
- Fixture 使用受控环境/配置副本，不依赖真实用户配置、凭据、远程或当前项目 Worktree。另用受控 HOME/XDG/USERPROFILE、global/local 配置与 include 构造用例，验证产品保留正常配置/ignore，不能把测试隔离误作产品关闭全部配置。
- **[Confirmed]** 任何产品或测试都不调用 `git worktree remove --force` 或等效 `-f`，不因 Fixture 残留强制重试。仅在确认属于临时测试根后清理测试资源；失败保留诊断，不提升权限触碰用户路径。
- Git 命令通过 Git CLI Adapter 执行。测试验证参数、退出码、stdout、stderr、超时和取消处理。

## 测试分层

### 单元测试

覆盖路径和领域类型、状态转换、三态判断和快照比较的纯逻辑。正式 reason code、JSON 序列化和退出码测试归入 P0.2。单元测试不执行删除，也不依赖用户 Git 仓库。

### Git CLI Adapter 契约测试

**[Proposal]** 按契约 §8/§9 使用 Runner stub 和真实独立 Fixture 验证：

- 固定合法绝对 Git 路径、argv、显式工作目录；拒绝当前目录隐式命中、Shell 包装器与用户 subcommand/config/选项注入。Windows 引号、反斜线、空格独立参数不被二次 Shell 解释。
- 拒绝非法 Ref、范围/reflog/revision expression、前导选项与 NUL；正确 scope 解析 HEAD，祖先查询只接收已解析完整 OID。
- NUL Porcelain 严格边界、未知字段、重复/冲突/截断；单路径查询只移除协议终止符，不 TrimSpace，不按多行切路径。Windows 以合成输出覆盖无法落盘的换行/特殊字节，POSIX 增加真实 Fixture。
- 危险 GIT_*（目录/索引/对象重定向、配置注入、历史覆盖、helper/trace/句柄）剥离/重设或必要时拒绝；未知项默认剥离并只输出变量名，严格策略模式（若采纳）拒绝。Windows 环境名大小写和重复键不能绕过策略，宿主环境不被改写。
- 正常 system/global/local/include 与合法配置来源保留；ownership 拒绝不能自动设置 `safe.directory=*`。P0.2 以受控全局 ignore 验证后续扫描不遗漏忽略文件。
- 各命令设置 sentinel helper，验证只读路径不触发 alias/editor/pager/credential/filter/fsmonitor 等；后续扫描、移除和恢复分别审核 write/helper policy，不能用 P0.1 测试替代。
- partial/promisor 缺对象时无 lazy fetch/联网/自动修复；未知/不支持能力明确报错。副作用测试用受控本地 sentinel/离线环境，不访问真实远程。
- `merge-base --is-ancestor` 的 0=true、1=false、其他非零=执行错误；symbolic-ref detached 与权限/损坏失败分开。Git 子进程状态与公开 CLI 退出码分别验证。[CLI 退出码与原因](CLI_CONTRACT.md#退出码与原因)
- 超时、取消、输出限额、进程/管道回收、对象不可读、解析损坏和状态读取期间变化，均无伪造成功或截断证据。Windows 子进程回收需真实验证。

**[Proposal] Capabilities 矩阵：** 每个功能返回 SUPPORTED/UNSUPPORTED/UNVERIFIED，只阻止依赖缺失能力的方法；模拟 ancestry/no-lazy-fetch 缺失时，不禁用已验证的 list/inspect。Git 2.48.0 只是便于验证 no-lazy-fetch 的非阻塞测试基线，覆盖 Git for Windows 2.48 与当前版，不能仅凭版本或“接受环境变量”宣称能力有效。最低版本和实际探测覆盖仍为 **[Open Question]**。

### Fixture 集成测试

验证真实 Git 提交图、Worktree 登记、文件状态和清理/恢复流程。每个场景独立创建和销毁 Fixture。

### 平台测试

F4 写操作仅在 Windows build 22631、AMD64、固定本地 NTFS 实测。macOS/Linux 未实机测试，写入口关闭。其他平台需在对应运行器通过写操作安全矩阵后才可开放。

### P0 端到端回归

按用户命令入口执行 P0.1～P0.4，验证各里程碑规定的 stdout 和 stderr。P0.2 起再验证正式 JSON、退出码、Journal、Backup Ref、预览失效和最终 Git 状态。

## P0.1 只读检查测试

**[Confirmed]** P0.1 仅 RD → WM → BA → MV 元数据和提交图、list/inspect/verify 文本与内部结构化结果。文件状态、Hidden Index、ignored、子模块扫描与 Journal/Backup Ref 写入均不属于本阶段。验证命令不调用这些扫描或写方法，输出明确“文件状态未扫描；清理资格未评估”，不提供正式 JSON/reason code/稳定公开退出码。

只读副作用验收比较 Fixture 工作文件、索引、Ref/HEAD 与登记关系；可由测试辅助器观测前后状态，不把扫描逻辑加入产品 P0.1。不要求访问时间/Git 访问相关管理元数据绝不变化，也不把这些变化误报成业务写操作。

### Repository Discovery

- 从仓库根目录、子目录和 Worktree 目录发现同一仓库。
- 普通主工作树、Linked、separate-git-dir 主工作树与 common-dir，不能把 `.git` 文件等同 Linked；无首提交可发现但 HEAD 为 unborn，verify 无 Commit 时错误。
- **[Confirmed]** 直接 bare 管理根返回 UNSUPPORTED_BARE；bare-common Linked 的 RD Discover 成功且为 BARE_COMMON，WM list/inspect 返回 UNSUPPORTED_REPOSITORY_LAYOUT，BA 透传。当前不实现 BARE_ADMIN，发现成功不能推导管理或危险操作许可。
- 拒绝非 Git 目录、不可读目录、路径位于另一个 Worktree 内的歧义情况。
- 验证原始/规范/实际路径、CommonGitDir 实体、对象格式与可用 OS 目录身份；入口/时间不同仍可比较，身份不可读不伪造。大小写不全局折叠，路径相同但实体被替换应有变化诊断。
- RD 当前记录可部分/未登记检查，不依赖完整 WM；元数据材料不是永久 UUID，P0.1 测试不声称已消除后续 TOCTOU。仓库移动仅诊断，恢复映射留 P0.4。

### Worktree Manager

- 列出主 Worktree 和关联 Worktree。
- 识别路径、HEAD/分支、detached/unborn、Locked/Prunable 及理由、角色和登记缺失；字段未知不可用 false/0/空串冒充成功。
- 验证 `.git` 类型/原始内容、Gitdir/common-dir、Linked 管理 backlink 与登记交叉核对；读取期间不一致则 STATE_CHANGED/登记错误，不自动 repair。
- 覆盖路径不存在、目录被替换、登记损坏和同一分支在其他 Worktree 检出的情况。
- 验证 Current/Main 角色元数据；Locked 不阻止只读观察，Prunable/路径缺失列出诊断但不自动 prune。只有后续 Safety 才判断清理资格。
- 模拟 NUL 边界/重复必需字段等整体解析失败，不能把部分列表当完整成功；身份检查失败的 inspect 不发布正常完整记录。

### Branch Analyzer

- 解析本地分支、目标分支、HEAD Commit 和祖先关系。
- 覆盖分支不存在、引用损坏、Commit 对象缺失、浅历史和分叉拓扑。
- 输出完整 Commit ID、规范引用和所选 Worktree 的 HEAD scope，不以 Adapter 当前目录 HEAD 代替。
- ahead/behind 方向正确，不完整保持 Known=false/错误而非 0/0；不能用计数推出三态。
- BA 不以全父历史闭包作为 MV 前置条件；相等和有效正向证明无需无关完整闭包，负向所需闭包由 MV 延后验证。

### Merge Verifier 三态

**[Confirmed]** 三态依据 DECISIONS WTG-D010：S=T 或 S 在 T 历史为 VERIFIED；仅 T 是 S 严格祖先、端点可解析、所需提交对象完整、无影响判断的 shallow 限制及 replace/grafts 才 NOT_MERGED。其他正常完成但无法证明的关系 INCONCLUSIVE；必需查询/对象错误独立报告，不构造正常三态。内容保留全部为 NOT_EVALUATED，任意非 VERIFIED 阻止后续清理。

**[Proposal]** 实现顺序和测试 API 按契约 §7/§10/§11。以下以相同 Golden ID 追踪，不为 Squash/Rebase 添加补丁相似度判断：

| Fixture / 场景 | 预期结果 | 验证要求 |
| --- | --- | --- |
| MV-01：可读 S=T | VERIFIED | 两个端点是同一 Commit，不要求更早父历史闭包 |
| MV-02：S 是 T 祖先 | VERIFIED | 真实正向包含证据 |
| MV-03：T 为 S 严格祖先，端点/必要闭包完整，无限制 | NOT_MERGED | 必要条件全部成立，仅历史判断，不承诺代码缺失 |
| MV-04：共同祖先后分叉 | INCONCLUSIVE | 不把“正向 false”作为未合并兜底 |
| MV-05 / MV-06：普通 Merge / Fast-forward | VERIFIED | Source 位于 Target 历史，包含相等 FF 终点 |
| MV-07：Squash，原 S 不可达且分叉 | INCONCLUSIVE | 树相同/补丁相似不提升 |
| MV-08：无法证明原提交的 Rebase | INCONCLUSIVE | 旧 Commit 被改写不猜测 |
| MV-09：Rebase 新 S 可证明在 T 历史 | VERIFIED | 以当前固定 Commit 为准 |
| MV-10：T 包含 S 后 Revert | VERIFIED，内容 NOT_EVALUATED | 历史包含不代表代码仍保留 |
| MV-11a：shallow 但真实正向路径可证明 | VERIFIED | 不一概拒绝 shallow；必要路径对象仍须可读 |
| MV-11b：正向 false 且 shallow 可能隐藏关系 | INCONCLUSIVE | 不靠反向或计数断言 NOT_MERGED |
| MV-11c：shallow 且可读 S=T | VERIFIED | 相等不需要父历史 |
| MV-12：非相等且有 replace refs/用户 grafts | INCONCLUSIVE（候选策略） | 正/反两个方向都受约束，不能只限制 NOT_MERGED |
| MV-12b：特殊父历史但可读 S=T | VERIFIED | 端点相等优先；shallow 内部表示与用户 grafts 分开 |
| MV-13：两个完整根历史无共同祖先 | INCONCLUSIVE | 双向 false 不等于 NOT_MERGED |
| MV-14：Cherry-pick/手工移植等价代码，两端分叉 | INCONCLUSIVE | 不使用 patch/tree equality 代替祖先证明 |
| MV-15：本地必需提交对象缺失/不可读 | 检查错误 OBJECT_UNAVAILABLE | 不隐式 fetch，不发布正常三态 |
| MV-16：缺失 Ref / unborn | 检查错误 REF_UNRESOLVED | 非法语法另测 INVALID_ARGUMENT |
| MV-17：启动/超时/权限/解析失败 | 对应分类检查错误 | 不能把非零/空输出变成 false 或正常三态 |

额外覆盖完整性：两个端点可读但负向所需祖先对象缺失（含已有 commit-graph）必须为检查错误，不能只凭 rev-list 成功宣称闭包完整；正向证明只检查所需路径，不因无关旧历史缺口阻断有效证据。祖先子进程 0/1/其他错误分别构造，输出损坏/超时/取消无正常 MergeVerdict。

## P0.2 预览、Journal 和 JSON 测试

- 首次加入完整初始状态扫描：修改/暂存/未跟踪/ignored/Hidden Index/子模块及进行中 Git 操作；不沿用 P0.1 元数据正常结果作为文件干净依据。
- 生成唯一 Operation ID，并验证同一操作重复写入和冲突处理。
- 预览记录仓库身份、Worktree 路径、分支、HEAD、目标分支和 Commit、文件状态、子模块、锁定状态和三态结果。
- Journal 位于待清理 Worktree 之外，写入失败时预览或执行不得继续。
- P0.2 建立正式版本化 JSON Schema、reason code、稳定公开退出码和 Agent 接口。测试区分业务三态、安全阻止和输入/执行错误，并验证 JSON stdout 只有一个机器对象。字段和数值以 [CLI 契约](CLI_CONTRACT.md) 为准。
- 字段、路径、分支名、Commit ID 和 reason code 可稳定解析。
- 操作状态包括预览、失效、执行中、完成、失败、需要核实和恢复等候选状态。
- 预览后出现新文件、文件修改、暂存变化、分支变化、目标 Commit 变化、锁定变化、子模块变化或仓库身份变化时必须失效。
- 预览过期、Operation ID 不存在、Journal 损坏和重复执行都必须有结构化结果。

## 安全文件状态测试

从 **P0.2 初始扫描** 开始覆盖，P0.3 做执行前全量复检；P0.1 不实施这些文件扫描。每个阻止状态都验证预览拒绝和最终复检拒绝。

- 已修改的已跟踪文件。
- 暂存修改、暂存新增、暂存删除和冲突状态。
- 未跟踪文件和目录。
- Git 忽略文件/目录内文件，覆盖 .gitignore、层级规则、.git/info/exclude、受控 core.excludesFile/global include；P0 严格拒绝，输出路径、数量和手动建议，P1 白名单仅评估。超限/权限不完整不能假装完整计数或放行。
- 子模块存在、子模块未初始化和子模块工作目录有修改。
- Worktree 锁定。
- 当前 Worktree 或主 Worktree。
- detached HEAD。
- `assume-unchanged`、`skip-worktree`、稀疏检出/隐藏索引和进行中 merge/rebase/cherry-pick/revert/bisect 的默认拒绝，即使常规 status 干净。
- 权限不足、文件枚举失败和路径在检查期间被替换。

已提交文件只能作为 HEAD 和 Commit 对象中的基线信息，不能替代其他状态检查。

## P0.3 清理测试

- 仅允许一个已登记、关联、未锁定、无阻止文件状态且合并结果为 `VERIFIED` 的 Worktree。
- 产品/Fixture helper/失败重试路径均验证不使用 `git worktree remove --force` 或等效 `-f`；不以目录递归删除替代产品受保护移除。
- 删除 Worktree 目录、删除本地分支和删除远程分支分别验证。MVP 清理不自动执行后两项。
- P0.3 验证移除前已持久化必要 Journal 和恢复依据，并实际创建 Backup Ref、核验其指向原 HEAD 且对象为可读 commit。任一失败均阻止移除。验证 `MetadataFence` 和移除前的 Backup Ref 复查之后仍会做最终文件扫描。中断和后验核实按现行清理契约验证。[清理写操作契约](CLI_CONTRACT.md#p03-写操作契约)
- 预览后新增/修改任意普通/ignored 文件、修改索引/分支/目标 Commit、锁定、隐藏索引/子模块变化或目录被替换时拒绝，验证完整 ignored 枚举、最终文件系统身份和 Gitdir/登记关联复查。
- 模拟两个 Guardian 进程同时执行同一 Operation ID，验证锁、重复执行和租约失效语义。
- 模拟 Git 命令失败、进程中断、权限拒绝、目录删除部分完成和结果核实失败。
- 清理成功后重新读取 Worktree 登记和路径，确认结果并写入 Journal。
- 用可控时序模拟可观测的复检后并发变化，若 Git 拒绝/核实不符则记录失败或待核实；另记录无法检测/阻止的窗口，不能承诺每一次外部竞态均能被发现，更不能将测试通过解释为绝对原子安全。

## P0.4 恢复测试

- **[Confirmed]** 恢复策略 B；使用 Operation ID 消费 P0.3 已建立的 Journal/Backup Ref，先经 Core 读取与 Safety 检查，验证 Recovery 无绕过路径。
- Backup Ref 指向原 HEAD 且对象可读时，恢复原路径、仓库、分支和 Commit。
- 原分支仍存在且未移动时复用原分支。
- 原分支不存在时，无授权拒绝；显式授权且其他条件满足才从 Backup Ref 重建同名分支。模拟分支被删后仍有 Backup Ref 的对象可达性，以及 Ref 被外部删除/移动时的拒绝。
- 原分支存在但指向其他 Commit 时拒绝覆盖。
- 分支已在其他 Worktree 检出时拒绝抢占。
- 原路径已占用、仓库身份不匹配、Backup Ref 缺失、Ref 被改写或 Commit 对象不可读时拒绝恢复。
- 恢复只承诺路径/分支/Commit/仓库关联，不尝试还原原未提交/暂存、未跟踪、ignored、子模块状态或完整环境。checkout 自身的 hooks/filters 可能有副作用，按 P0.4 write policy 验证，不能宣称任意配置下不会生成额外文件。
- 进程在创建 Worktree 前后中断时可通过 Journal 判断状态，不盲目重放。
- 验证恢复后的 Worktree 登记、路径、分支和 HEAD。

## Windows 平台测试

- Windows 路径分隔符、盘符、UNC 路径、空格、Unicode、大小写和尾随点空格边界。
- 长路径策略和超出平台限制时的结构化错误。
- 编辑器、Git 进程和其他进程持有文件句柄时的 Worktree 锁和删除失败。
- reparse point、符号链接和目录替换风险。
- 权限不足、只读文件和防病毒软件暂时占用导致的失败。
- 控制台交互确认、编码和 stderr/stdout 分离。

## macOS 和 Linux 平台测试

- 路径、权限、符号链接、大小写敏感文件系统和进程信号。
- 文件锁和 Git Worktree 锁行为。
- Git 可执行程序发现、版本差异和用户配置隔离。
- 各平台实际运行安全测试矩阵后，分别记录只读、受保护合并、清理和恢复的开放范围。

## 验收与回归

- P0.1 通过前不得执行清理或恢复测试。
- P0.2 通过前不得执行依赖 Operation ID 的正式清理。
- P0.3 通过前不得宣称清理安全条件已经满足。
- P0.4 通过前不得宣称恢复能力可用。
- 每次变更都运行受影响层级的测试，并在 P0 里程碑完成时运行完整回归。
- 测试报告记录 Git 版本、平台、文件系统类型、Fixture 版本、命令结果和失败原因。

## 待确认测试决策

- **[Confirmed]** Go `1.27.5` 与标准库 `testing` 已确定；Fixture 和逐方法能力测试已有实现。**[Open Question]** 最低 Git 的正式兼容承诺与后续 Fixture 扩展。
- **[Proposal]** Git for Windows 2.48 与当前版对照；2.48.0 不阻塞早期 RD，不等于发布 gate。
- **[Proposal，当前实施选择]** 环境剥离/严格模式、历史判定、10s/30s/1MiB 上限已有实际测试；bare-common RD/WM 范围按上述已确认边界。更多平台上的真实运行仍待验证。
- **[Open Question]** Windows、macOS、Linux 的具体版本和 CPU 架构矩阵。
- **[Open Question]** 长路径、符号链接、reparse point、大小写敏感文件系统和容器环境的支持边界。
- **[Proposal，当前实施选择]** 独占锁、15 分钟预览、进程中断、不明结果和故障注入矩阵已有实现；不自动抢锁或重试写操作。
- **[Proposal，当前实施选择]** JSON Schema v1、reason code、退出码及双 Git 回归已建立。**[Open Question]** 公开发布后的长期跨版本兼容策略。

## P0.2/P0.3 实际新增验证记录

P0.2已通过文件扫描、对象可读性/哈希、配置与helper哨兵、隐藏索引/子模块/ignored、扫描内变化、Snapshot持久化复检/过期、Journal损坏/并发/所有者、正式JSON/错误隐私测试；实际日志与耗时见TASK。没有把交叉编译当作跨平台通过。

P0.3新增真实Fixture：Backup Ref SHA1/SHA256 CAS与同OID重放拒绝，符号/悬空符号Ref拒绝，hooks禁止，显式确认、dry-run无Ref、Guardian冲突、完整清理/分支保留/Ref保留/登记消失、未跟踪新增失效、失败不重试、末轮扫描期间目标/锁/共享检出变化、删除后核实失败与最终Journal损坏、实际Manager读取坏Journal时零写调用。本阶段精化矩阵与冻结源码后的最终双Git全量均已通过。未认证平台执行实际Manager拒绝及零写断言，已认证候选才运行成功移除路径；不使用t.Skip，也不对未实测平台宣称写成功。

所有Worktree/分支变动均在独立临时Fixture中执行，产品与Fixture都无worktree remove --force/-f。真实项目只按授权本地集成和新建后续开发Worktree，既有开发Worktree全部保留。所有阶段结束后再执行完整双Git回归，不以定向结果替代最终全量。
## P0.4 新增Fixture范围

真实CLI非空二进制/CRLF文件完成预览、清理、恢复并逐字节验证；原分支复用、显式授权后重建、移动/占用/符号分支、路径文件/空目录、直接Backup Ref缺失/移动/符号化、实际非空tree缺失、转换配置拒绝、wrong repo/父目录身份、扫描期间共享检出、取消/Guardian锁、add失败不重试、后置核实和最后Journal损坏。Adapter额外注入分支/路径竞态，post-checkout哨兵验证hooks未执行，没有-B/force/reset。

P0.4阶段测试及最终全量验收已通过；冻结101份Go源码和Schema后，Git2.48.1和2.55.0各实际完整运行go test ./...，各555条RUN、无FAIL/SKIP，源码摘要无漂移，命令/退出码/原始日志已保存。平台未实测不冒称通过，不以交叉编译代替运行。

## 历史 P0 全量回归（2026-12-14）

同一冻结的101份Go源码及Schema，在Windows build22631 AMD64固定本地NTFS上，Git2.48.1.windows.1和2.55.0.windows.3分别实际完整运行 `go test -p 1 -mod=readonly ./... -count=1 -timeout=60m -v`，各555条RUN（含子用例）、无FAIL/SKIP，真实退出0，源码摘要无漂移。vet、gofmt及diff检查通过。逐阶段失败/修复、命令、版本与原始日志见TASK及其证据目录；未实际运行macOS/Linux，不以交叉编译替代安全认证。60m仅为测试包期限，产品预算不变。

## 历史 P0 发布前安全回归（2026-12-14）

- 在 MetadataFence 和移除前第二次 Backup Ref 读取期间分别创建 untracked/ignored 文件，最终扫描必须阻止 RemoveWorktree，记录 INVALIDATED，文件、Worktree 和恢复依据均保留。原有扫描后目标、锁与共享检出变化断言继续执行。
- SHA-1/SHA-256 备份创建与读取覆盖正常 commit、缺失对象、blob/tree/tag、压缩损坏和正文摘要不符。失败不创建新 Ref，读取不返回成功 OID。
- 备份正文检查的 128/129、超时、取消与输出上限保持对应错误分类与安全开关，不隐式 fetch 或重试。移除前读取失败时 Remove=0，移除后失败时 NEEDS_REVIEW，不能记录 REMOVED。
- preview 的 Worktree/common-dir 任一路径未认证则拒绝持久化，execute 含 Dry Run 及 restore 均在获取 Guardian 锁前检查平台。认证环境完整运行生命周期测试，其他环境验证明确拒绝与无副作用，不能记为执行过删除或恢复回归。
- 破坏性测试只使用独立临时 Git Fixture。冻结修正源码后顺序运行 Git 2.48.1/2.55.0 各自完整 go test，保存真实退出码与全部原始日志。实际结果见 TASK.md。

## Protected Finish F4 回归与 H2 复核

FIN-01～FIN-51 的要求和预期见 [Protected Finish 测试与验收矩阵](FINISH_CONTRACT.md#8-测试与验收矩阵)。以下为双 Git 全量日志中的代表性回归：

| 覆盖 | 代表性测试 |
|---|---|
| 快进写前 Target 换分支或同分支 HEAD 漂移，拒绝合并且保持引用原样 | `TestFinishFastForwardRejectsTargetDriftDuringPolicyCheck` |
| 快进和已包含路径中，Source 最终扫描期间 Target 开始合并，阻止移除 | `TestF3CleanupPreservesSourceWhenTargetStartsMerge` |
| 普通合并写策略、冲突后仓库级门禁、手工处置后重新预览 | `TestFinishCommitPolicyRefusesConfigurationAndAttributes`、`TestFinishCLIConflictBlocksRepository`、`TestF3ConflictBlocksRestoreAndPreservesRecovery` |
| finish 与 cleanup 共用仓库锁，父子绑定和父终态写入失败 | `TestFinishSharesCleanupLock`、`TestFinishCLIJournalWriteFailures` |

历史候选代码提交 `c412ef6` 对应的 133 项源码和 Schema 与本地主干的 Git 对象一致。原始全量日志记录 Git `2.48.1.windows.1` 和 `2.55.0.windows.3` 各 731 条通过，0 失败、0 跳过。H2 复核复用这些日志，并从 H2 提交重建 Windows CLI，使用 Git `2.55.0.windows.3` 在独立 Fixture 中重跑主流程 82 条和 Backup Ref 分支重建 24 条。H2 的实际结果见最终验证报告。证据入口见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。
