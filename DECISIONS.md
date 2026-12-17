# Worktree Guardian 技术决策记录

> 建档日期：2026-12-10。本文记录已由用户明确确认的方向，不表示功能已经实现。
>
> `[Confirmed]`：用户已经明确确认；`[Proposal]`：推荐、尚待审核的具体方案；`[Open Question]`：仍未决定。

## 1. 用途、依据与维护方式

**[Confirmed]** `PRD.md` 继续作为产品需求基准；本文作为技术决策记录。P0.1 的候选数据结构、接口和测试契约见 [P0.1-CONTRACT.md](P0.1-CONTRACT.md)。技术契约不能扩大产品范围或绕过 Safety。

以下决策依据本次用户提供的《P0.1 Pre-Implementation Contract Refinement》任务，以及此前明确确认的产品边界。各条的日期是本次归档和重申日期，不推定为最早确认日期。不把助手的设计建议追认为用户决定。

**[Proposal]** 后续变更保留 Decision ID，在对应记录追加日期、用户授权依据、旧值、新值与影响。未经用户明确确认，不将新建议改为 `[Confirmed]`。

第 2 步已建立本文和 P0.1 契约，第 3 步已完成当时关联文档同步；启动准备亦已完成。当前仅按用户授权修正 RD 所需四份文档，不宣称已实现接口或已完成本轮全项目同步。

## 2. 已确认决策索引

| Decision ID | 已确认方向 | 主要阶段 |
| --- | --- | --- |
| WTG-D001 | Go、独立 CLI、本地优先、确定性核心 | 全阶段 |
| WTG-D002 | 系统 Git，通过 Git CLI Adapter 调用 | P0.1 起 |
| WTG-D003 | Core 组织事实；Safety 判断许可；Recovery 组合能力 | 全阶段 |
| WTG-D004 | 恢复方案 B，缺失分支只能显式授权重建 | P0.4 |
| WTG-D005 | Operation ID 对应的 Backup Ref | P0.3 提交保护、P0.4 恢复 |
| WTG-D006 | Windows 开发、三平台目标与危险能力安全门禁 | 全阶段 |
| WTG-D007 | 产品操作和测试均禁止强制移除 Worktree | 全阶段 |
| WTG-D008 | 四个 P0 里程碑；P0.1 串行 RD → WM → BA → MV | P0.1～P0.4 |
| WTG-D009 | P0.1 三个只读命令、元数据与文本输出 | P0.1、P0.2 |
| WTG-D010 | Merge Verifier 三态与明确历史判据 | P0.1 起 |
| WTG-D011 | 单个 Worktree 清理、有限恢复、分支操作分离 | P0.3、P0.4 |
| WTG-D012 | P0 严格拒绝 ignored 文件，P1 再评估白名单 | P0.2 起 |
| WTG-D013 | 小型项目结构、MCP/Skills 延后 | 全阶段 |

## 3. 决策详情

### WTG-D001 — 开发语言与产品形态

- **状态与内容：[Confirmed]** Go 为正式开发语言；交付独立、本地优先的 CLI。核心 Git 操作和安全判断由确定性代码完成，不依赖 LLM。
- **决策原因：** 为轻量 CLI、跨平台分发与可测试的本地操作建立统一实现方向；不据此声称已有性能或发布验证结果。
- **影响文档与模块：** PRD、README、PROJECT_CONTEXT、ARCHITECTURE、IMPLEMENTATION_PLAN；CLI、Core 和后续各模块。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 2026-12-10，用户确认启动基线并授权准备操作：Go `1.27.5` Windows AMD64、Module `github.com/WEIJIA1220/Git-worktree-workflow`，P0.1 优先标准库 `flag`、`testing`、`os/exec`，暂不引入第三方 Go 依赖。Go 已安装核验，Module 尚未初始化；CLI 参数随对应命令阶段审核，构建发布策略仍为 `[Open Question]`。

### WTG-D002 — System Git CLI Adapter

- **状态与内容：[Confirmed]** 使用用户本机系统 Git，由 Git CLI Adapter 调用并实现 Core 所需的 Git Port。Adapter 只调用命令、解析事实，不自行决定是否允许删除。
- **决策原因：** 复用 Git 的 Worktree、引用和提交图语义，将进程与解析边界集中管理，避免业务层散布 Shell 命令。
- **影响文档与模块：** PRD、ARCHITECTURE、AI_RULES、TEST_PLAN、IMPLEMENTATION_PLAN、P0.1-CONTRACT；Core、gitcli、测试辅助设施。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；最低 Git 版本和具体能力探测方案仍需审核，Invocation Policy 的实现建议见契约。

### WTG-D003 — 模块职责与依赖边界

- **状态与内容：[Confirmed]** Core 负责 Repository Discovery、Worktree Information、Branch Analyzer、Merge Verifier，仅获取和组织 Git 事实与分析结果。Safety 负责 Cleanup Eligibility、Snapshot Validation、Cleanup Authorization、安全策略和并发操作约束。Recovery 通过 Core 获取状态、经 Safety 检查条件、由 Git Adapter 执行 Git 操作、由 Storage 保存记录。Core 不反向依赖 Safety，Recovery 不绕过 Safety。
- **决策原因：** 将事实、许可判断、底层执行和持久化分开测试，避免循环依赖和恢复路径绕过保护。
- **影响文档与模块：** PRD §6、ARCHITECTURE、PROJECT_CONTEXT、AI_RULES、P0.1-CONTRACT；全部架构层。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；不要求为每个概念创建独立 Go Package。

### WTG-D004 — 有限恢复采用方案 B

- **状态与内容：[Confirmed]** 原本地分支存在、仍指向记录 Commit 且未被其他 Worktree 使用时，优先复用。原分支不存在时，只能在用户显式授权后从对应 Backup Ref 重建同名分支。原分支存在但指向其他 Commit 时拒绝覆盖，不重置、不抢占分支。
- **决策原因：** 清理时保留分支，兼顾正常复用与分支后来被外部删除的恢复情形，使 Backup Ref 有明确用途。
- **影响文档与模块：** PRD 恢复章节、PROJECT_CONTEXT、ARCHITECTURE、TEST_PLAN、IMPLEMENTATION_PLAN；Recovery、Safety、Storage、Git Adapter。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；授权命令、非交互确认和完整恢复流程留到 P0.4。

### WTG-D005 — Operation ID 关联 Backup Ref

- **状态与内容：[Confirmed]** 使用与 Operation ID 对应的 Backup Ref 保留原 HEAD Commit。执行清理移除前，必须已持久化必要 Journal/恢复依据，并建立、核验 Backup Ref。P0.3 必须提供恢复提交保护前置能力，P0.4 使用这些依据恢复。
- **决策原因：** 单独保存 Commit 字符串不能保证对象持续可达；本地分支后来被删除时仍需要保留恢复提交。
- **影响文档与模块：** PRD、ARCHITECTURE、AI_RULES、TEST_PLAN、IMPLEMENTATION_PLAN；Safety、Storage、Git Adapter、Recovery。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；不在本轮锁定 P0.3 内的精确创建时点、最终复检顺序或崩溃状态矩阵。Ref 命名、生命周期、清除和仓库移动后的恢复留到对应阶段。Ref 不备份未提交文件或完整环境。

### WTG-D006 — 开发和目标平台

- **状态与内容：[Confirmed]** Windows 为主要开发环境；Windows、macOS、Linux 为目标平台。只有通过对应平台安全测试的能力才开放清理和恢复，开发平台身份本身不构成放行依据。
- **决策原因：** 路径、目录身份、权限、文件句柄和进程行为存在平台差异，需要逐平台验证危险操作。
- **影响文档与模块：** PRD、README、PROJECT_CONTEXT、ARCHITECTURE、TEST_PLAN；路径处理、Adapter、后续 Safety/Recovery。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；具体 OS/CPU/文件系统和发布矩阵仍为 `[Open Question]`，目标平台不等于已验证发布支持。

### WTG-D007 — 禁止强制移除

- **状态与内容：[Confirmed]** 任何产品操作或测试都不得使用 `git worktree remove --force`，包括等效的 `-f`、重复 force 或失败后强制重试。不得以直接递归删除目录替代受保护的产品移除流程。
- **决策原因：** Git 的拒绝不能作为升级删除权限的理由，Fixture 也不能成为强制移除的例外。
- **影响文档与模块：** PRD、AI_RULES、TEST_PLAN、ARCHITECTURE、IMPLEMENTATION_PLAN；所有执行器和测试辅助方法。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 2026-12-10，用户已手动更新 AGENTS，现有规则与 AI_RULES 均明确任何产品操作和测试禁止强制移除；第 3 步同步已完成。本轮不修改这些用户维护/范围外文档。

### WTG-D008 — MVP 里程碑与串行开发

- **状态与内容：[Confirmed]** P0.1 只读核心 → P0.2 预览/Journal/JSON → P0.3 安全清理 → P0.4 有限恢复。四个里程碑全部验收才算 MVP 完成，P0.4 不得移出 MVP。P0.1 按 RD → WM → BA → MV 串行开发。
- **决策原因：** 先验证事实，再建立预览和执行契约，最后交付恢复；减少同时改动共享接口造成的不一致。
- **影响文档与模块：** PRD §12、TASK、ARCHITECTURE、TEST_PLAN、IMPLEMENTATION_PLAN；全部 P0 模块。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；任务分支建议以前一任务经测试审核合并的 main 为基线，不允许多个写 Agent 同时编辑同一 Worktree。本次不创建任何分支或 Worktree。

### WTG-D009 — P0.1 命令与输出边界

- **状态与内容：[Confirmed]** P0.1 仅提供 `wtg list`、`wtg inspect`、`wtg verify`，使用内部结构化领域结果和人类可读文本。list 仅 Worktree 元数据，inspect 仅仓库、Gitdir、HEAD、分支、登记、锁定等元数据；不扫描修改、暂存、未跟踪、ignored、子模块或 Hidden Index，不写 Journal，不提供正式公开 JSON Schema。
- **决策原因：** 避免将“元数据检查完成”误当成“文件干净”或“允许清理”；先稳定只读接口。
- **影响文档与模块：** PRD 场景/CLI/里程碑、README、AI_RULES、ARCHITECTURE、TEST_PLAN、IMPLEMENTATION_PLAN；CLI、Core、GitPort。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；正式版本化 JSON Schema、reason code、稳定公开退出码和 Agent 接口从 P0.2 建立。P0.1 仍必须正确区分 Git 子进程退出码和执行失败。

### WTG-D010 — Merge Verifier 三态

- **状态与内容：[Confirmed]** `VERIFIED`：Source Commit 等于 Target Commit，或是其祖先。`NOT_MERGED`：Target 是 Source 的严格祖先，且源/目标引用可解析、提交对象完整、无浅历史判断限制、无影响提交图判断的 replace refs/grafts。分叉、历史不足且无法证明所选关系、原提交无法证明的 Squash/Rebase 及其他证据不足情况为 `INCONCLUSIVE`。执行/输入失败单独报告，不伪造正常验证结果。
- **决策原因：** 区分提交历史包含证据与代码可能通过其他方式进入目标的事实；不能把一次祖先检查为 false 当作完整结论。
- **影响文档与模块：** PRD §7.4/§10、TEST_PLAN、IMPLEMENTATION_PLAN、ARCHITECTURE、P0.1-CONTRACT；BA、MV、Adapter。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；`NOT_MERGED` 不表示代码未通过 Cherry-pick/Squash/手工方式进入 Target。内容保留状态为 `NOT_EVALUATED`，Revert 不抹去历史包含证据。只有 `VERIFIED` 能进入后续清理资格分析，仍须通过所有 Safety 检查。

### WTG-D011 — 清理与恢复范围

- **状态与内容：[Confirmed]** MVP 只移除符合安全条件的单个关联 Worktree 目录，不自动删除本地或远程分支，不支持批量强制清理。三个删除动作独立设计。恢复只承诺原路径、本地分支名称、Commit 与仓库关联，不承诺未提交/暂存、未跟踪、忽略文件、子模块工作目录和完整本地环境。
- **决策原因：** 明确数据保护边界，不让 Worktree 清理隐式携带分支删除或完整数据恢复承诺。
- **影响文档与模块：** PRD、README、AI_RULES、PROJECT_CONTEXT、TEST_PLAN；Cleanup、Safety、Recovery。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；预览/复检仍不能消除外部写进程造成的全部竞态，不承诺绝对原子安全。

### WTG-D012 — Ignored Files 严格策略

- **状态与内容：[Confirmed]** P0 对存在 ignored 文件的候选 Worktree 保持拒绝清理，提供路径、数量和手动检查/清理建议；P1 再评估目录白名单。建议本身不授权自动删除用户文件。
- **决策原因：** Git 忽略并不代表文件可丢弃，有限恢复无法找回这些内容。
- **影响文档与模块：** PRD、AI_RULES、TEST_PLAN、IMPLEMENTATION_PLAN；P0.2 扫描与诊断、P0.3 完整扫描/复检、Safety。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；路径展示分页、计数是否完整和扫描资源限制留到 P0.2/P0.3；不能把截断的诊断数量表示成完整总数。

### WTG-D013 — 简单结构与延后集成

- **状态与内容：[Confirmed]** 不为模块完整性预建大量空 Package。P0.1 不依赖 Safety、Storage、Recovery。MCP/Skills 在核心 CLI 稳定后接入，必须经过同一 Core/Safety 边界，不是 MVP 前置条件。
- **决策原因：** 保持小型 CLI 的维护成本，按实际能力增长接口，避免为未来集成扩大当前实现范围。
- **影响文档与模块：** ARCHITECTURE、IMPLEMENTATION_PLAN、README、P0.1-CONTRACT；项目布局与后续 Integration。
- **决策日期：** 2026-12-10（归档与重申）。
- **后续修改记录：** 无；`cmd/wtg/`、`internal/cli/`、`internal/core/`、`internal/gitcli/`、`tests/fixtures/` 为 `[Proposal]` 的初始布局，审核前不创建目录或文件。

## 4. 尚未确认的实施建议与阶段归属

| 归属 | 状态与待决事项 | 是否阻塞 P0.1 |
| --- | --- | --- |
| P0.1 开发准备 | `[Confirmed]` Go 1.27.5、Module、flag/testing/os/exec；工具链、初始提交与 RD Worktree 已就绪，尚无 go.mod/源码 | 不再重复安装/建基线；初始化和编码待对应授权 |
| P0.1 契约审核 | `[Proposal]` RD 仅 DiscoveryPort（Capabilities/Discover）、PathEvidence 分状态、SameRepository、五项必需能力、Fixture Options 与 Adapter Policy；完整 GitPort 嵌入小接口并后续增量实现 | RD 不要求六个后续方法，不补空实现/panic/stub |
| P0.1 Adapter | `[Proposal]` Git 2.48.0 为非阻塞基线建议，以能力探测和行为 Fixture 为准；`[Open Question]` 最低版本最终值与探测覆盖 | 版本号不是唯一 gate；缺失能力只阻止依赖该能力的命令/方法。RD 可先推进 |
| P0.1 / Bare common repo | `[Confirmed]` 按本轮用户指令采用方案 A：直接 bare 根 UNSUPPORTED_BARE，bare-common Linked 只读 Discover 成功且 BARE_COMMON；RD 不实现 BARE_ADMIN | 不再以 RD 范围待审阻塞发现；WM 管理登记/list/inspect 和清理/恢复另行审核 |
| P0.1 / 发布 | `[Proposal]` RD provisional 单命令10s/Discover30s、单命令 stdout+stderr 合计1MiB；`[Open Question]` 平台路径/身份能力、阈值行为及正式发布矩阵 | 在独立 Fixture 验证；不把临时预算视为已通过测试或发布承诺 |
| P0.2 | `[Open Question]` Operation ID 格式、Journal 存储/Schema、JSON、reason code、公开退出码、文件扫描 | 不阻塞 RD |
| P0.3 | `[Open Question]` Backup Ref 精确创建时点、最终复检顺序、Guardian 锁、崩溃状态矩阵、完整 ignored 扫描、最终目录身份验证 | 不阻塞 P0.1 |
| P0.4 | `[Open Question]` 完整恢复流程、Ref 生命周期、分支重建授权交互、仓库移动恢复 | 不重新打开已确认的方案 B；不阻塞 P0.1 |
| 后续 | `[Open Question]` MCP/Skills 的具体接口、部署和分发 | 本轮不设计 |

## 5. 当前交付状态

- 第 2 步契约建档、第 3 步同步、Go 安装验证及文档初始提交/RD 分支与 Worktree 准备均已完成，实际依据见 TASK。
- 本轮仅修正 P0.1-CONTRACT、DECISIONS、TASK、IMPLEMENTATION_PLAN；无 Go Module、业务代码、Fixture 测试执行或新增 Git 写操作。
- AGENTS 始终由用户维护。本次最新 RD Discover 范围替代旧的 bare-common Linked 待审描述；PRD、ARCHITECTURE、TEST_PLAN 等按授权保持不变，后续获准后再同步。该局部修正不确认 WM 的 BARE_ADMIN 方案，也不扩展危险操作范围。

## 6. 审查修订记录

**[Proposal] 2026-12-10（历史记录）：** 第 2 步曾根据用户转述的独立审查意见修订本文待决表和 P0.1 候选契约：版本基线不再作为唯一门槛；未知 GIT_* 默认剥离加诊断并提供严格策略模式建议；浅历史区分正向证明与负向不确定；Bare 派生 Linked 优先只读支持作为待审范围选择。当时未把审查机构建议自动升级为用户已确认决策，也未同步其他项目文档；后续第 3 步已完成关联文档同步，本轮 RD 范围修正见下述记录。

WTG-D010 仅校准“历史不足”的表述：它指不足以证明所选关系，不否定同一提交或已取得的正向祖先证据。具体查询顺序与特殊历史处理仍是候选契约建议；已确认的 NOT_MERGED 必要条件、清理 Safety 边界保持不变。

**2026-12-10，RD 候选契约修正：** 用户明确要求 bare-common Linked 采用方案 A，并允许在本轮审校建议。`[Confirmed]` 仅覆盖 RD Discover 只读范围及已有启动基线；`[Proposal]` 覆盖 DiscoveryPort 拆分、绝对路径能力、分层身份、Fixture Options 与临时资源预算，具体实现仍待审核。JSON/reason code/稳定公开退出码继续归 P0.2，不能由“留到 WM”前移；本轮未调整 WTG-D010 或其判断规则。
