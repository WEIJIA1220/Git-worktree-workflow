# Protected Finish 候选契约与验收清单

Protected Finish F4 已通过本地合并提交 `3b47d4b` 进入 `main`。H2 同步主干文档。H2 的 Windows CLI 构建、106 条独立 smoke 和复核状态以最终验证报告为准。当前等待封板复核，本地 Tag、推送和公开发布尚未执行。写操作实测限于 Windows build 22631、AMD64、固定本地 NTFS。macOS/Linux 未实机测试，写入口关闭。

本文记录 Protected Finish 的设计、已实现行为及分阶段验收。Proposal 和 Open Question 仍保留各自的决策状态。文档仅同步候选状态，主干与 H2 证据见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

## 1. 基线与本步范围

- **[Confirmed，用户目标]** 用简短 CLI 命令减少“安全合并到 main，再安全清理单个旧 Worktree”的手工步骤，保留小而精、Local First、Deterministic Core、Safety First 和 Agent-ready 的方向。
- **[历史记录]** 主干路径为 `<项目主工作树>`；F0 开始时 main 为 `b5ab3709adb80bab89f540bbcde1185bc6a9ec0c`，工作区干净。F1 开始时 HEAD 未变，仅本草案未跟踪，保留并增量修订。聊天原 BA checkout 为历史工作区，不能作为后续功能基线。
- **[现状核对]** P0.1～P0.4 已完成本地验收与集成。本地主干的 F4 CLI 提供 `finish preview` 和 `finish execute`，并继续通过 `wtg operation FINISH_ID` 查询父记录。Core 的 `MergePort` 提供只读历史证据，合并写入由 Safety 编排并经独立 Git 适配器写入口执行。[CLI 接口契约](CLI_CONTRACT.md)
- **[历史记录]** F0 新增草案。F1 只审查源码和修订契约。F2 Journal 回归及 F3 六项契约与编码分别通过阶段审核或获得授权，F4 合并前候选与主干验收分别记录在 TASK.md。
- **[Confirmed，F0 审核]** A 先行、B 最终验收；采用 `finish preview/execute` 和唯一已检出 Target Worktree；项目自身测试由外部负责，Guardian 不自动运行仓库脚本。
- **[Confirmed，创建授权]** 用户选中“创建 `codex/p1-protected-finish` 分支及工作树”并回复“执行下一步”，当时确认该授权记录。2026-12-14 18:27:02（UTC+8）从 `b5ab370` 创建该分支及其工作树 `<worktrees>/p1-protected-finish/Git-worktree-workflow`，范围仅限这一分支及路径。
- **[Confirmed，F1 历史授权]** 此授权限于修订 F1 文档、单独提交 `FINISH_CONTRACT.md` 到 `main` 并快进同步上述现有工作树。后续 F2、F3 按各自授权推进，新增 Worktree 仍须另行授权。
- **[Proposal，F1 修改范围]** 仅细化本文件中的执行语义、Target ignored、rerere、锁与授权、记录/错误矩阵和开发任务；不修改 AGENTS、PRD、DECISIONS、AI_RULES、现有 Schema 或业务代码。
- **[Proposal]** 将 protected finish 作为增量能力单独开发、验收，不重开或虚减原 P0 MVP 的完成状态，也不以未批准的功能权重宣称精确的全项目完成百分比。

## 2. 首期方案比较

以下是新功能方案，不是恢复策略 A/B；已确认的恢复策略 B 保持不变。

| 方案 | 支持范围 | 优点 | 缺点与成本 | 判断 |
|---|---|---|---|---|
| A：仅 Fast-forward / 已包含 | 目标可快进到固定 Source，或 Target 已包含 Source；分叉拒绝 | 最小写入面，不创建合并提交；便于先验证闭环 | 不能覆盖常见的并行开发分叉；不能宣称通用安全合并目标完成 | [Confirmed] 先行子阶段 |
| B：A 加普通 Merge Commit | 明确选择模式，支持普通无冲突双父合并；冲突停止并保留现场 | 覆盖更多真实并行开发场景，合并后可保留祖先证明 | 需定义冲突、提交身份、签名/hooks、部分写入、测试失败与人工接管；成本高于 A | [Confirmed] 最终验收范围；具体实现仍待审核 |
| C：同时支持 Squash / Rebase | 重写或折叠历史后继续编排 | 可适配更多团队习惯 | 与现有祖先证明及自动清理边界不一致；显著扩大证明和恢复成本 | [Proposal] 首期不纳入 |

**[Confirmed]** A 先行，B 完成后才进入完整扩展验收。允许省略 `--merge-mode`，省略时默认为 `ff-only`。普通 Merge Commit 必须显式选择。

## 3. 候选 CLI 与授权

**[Confirmed]** 采用 `finish preview/execute` 两个主命令。**[Proposal]** 参数与父 ID 二次确认如下，保留预览与执行之间的明确授权边界：

```text
wtg finish preview --worktree PATH --target LOCAL_BRANCH [--merge-mode <ff-only|merge-commit>] [--repo PATH] [--json]
wtg finish execute FINISH_ID --confirm FINISH_ID [--repo PATH] [--json]
```

- 命令名称和缺省模式已确认。`preview` 将缺省模式解析为 `ff-only`，并绑定实际模式，`execute` 只读取父记录中的模式。F2 仅实现快进与已包含闭环，普通合并已由 F3 实现，行为见第 5.3.1 节。当前 CLI 没有 `finish execute --dry-run`。
- 预览绑定仓库身份、Source Worktree/分支/完整 OID、Target 分支/完整 OID、实际目标 Worktree、文件状态证据、模式、策略版本及授权范围。
- 显式确认只授权预览绑定的单个 Source、指定 Target、选定合并模式和满足条件后的清理；不授权任意目标变更、自动解决冲突、删除分支或覆盖本地文件。
- 父操作须返回关联的 cleanup_operation_id。确认父流程后创建的清理子操作，必须再次证明其 Source、实际合并结果和授权范围一致，不得任意替换为不相关的 Operation ID。
- `wtg operation ID` 按父 FINISH 与既有清理操作分别查询。F3 新增的冲突结果沿用此入口，查询语义见第 7 节。
- 当前 `wtg restore CLEANUP_ID --confirm CLEANUP_ID` 仍只用于实际 REMOVED 的清理操作。当前 finish 返回的父 ID 不能被误当作恢复 ID；restore 不撤销合并。

### 3.1 finish preview 的精确定义

以下为 **[Proposal，待 F1 审核]**：preview 评估“按记录的两端与模式合并，再在实际合并后满足条件时清理”的计划。它不执行合并、不模拟提交成功、不预约工作树，也不提前授权清理。

- 允许写入的是 CommonGitDir 外置于 Source 的 Guardian 父 Journal 和短时 Guardian 锁；Source、Target、CommonGitDir 的写平台检查必须先于持久化/加锁。未认证时拒绝，不以“preview”名称豁免。
- 不调用 git merge --no-commit 后再 abort 来模拟预览；不执行 merge、rerere、merge-tree 写对象、Backup Ref 创建、stash、hook/helper 或项目脚本，不修改两端分支、索引、工作文件、ORIG_HEAD、MERGE_HEAD 或 rr-cache。
- 获取完整事实，在同一仓库 Guardian 锁内复核并持久化父预览后释放。其他 Git 进程或编辑器仍可能并发写入，execute 必须独立重检。
- 正常完成的资格拒绝可以记录为父 INELIGIBLE；输入、对象、枚举、解析、能力或存储错误单独报错，不能以一个正常 false 掩盖检查未完成。
- 父预览有效期建议沿用 15 分钟，从成功持久化时计算，绑定策略版本和模式。执行在锁内消费预览前复查有效期。已失效或消费的父 ID 不可再次执行。第 5.4 节单独定义工作期限。

候选输出字段必须区分当前历史、计划资格和实际结果：

| 字段 | 语义 |
|---|---|
| operation_kind | FINISH，不能按清理 Snapshot 解码 |
| current_merge_status | 父预览时的 MV 三态，供后续查询回看。执行后的事实另用 post_merge_status |
| merge_plan | ALREADY_CONTAINED / FAST_FORWARD / MERGE_COMMIT_REQUIRED / UNDETERMINED，仅表示计划 |
| finish_eligible | 当前已完成的前置检查与当前已支持模式是否允许尝试执行；不是未来无冲突保证 |
| cleanup_eligibility_now | POST_MERGE_RECHECK_REQUIRED；未因父 preview 提供移除许可 |
| merge_outcome / cleanup_outcome | 预览时为 NOT_EXECUTED / NOT_ATTEMPTED |
| expected_target_after | 快进可为固定 Source OID；普通合并尚未生成的 OID 为 null，不能伪造 |
| cleanup_operation_id | 预览时 null；执行后按实际创建并核实的子记录填写 |
| project_tests | responsibility=EXTERNAL，execution=NOT_RUN；Guardian 不声称项目测试通过 |

Target 为 Source 的严格祖先且满足既有历史判据时，current_merge_status 可以是 NOT_MERGED，同时存在合格的 FAST_FORWARD 计划；这是两个不同问题。普通分叉可以提出 MERGE_COMMIT_REQUIRED 计划，但在 F2 模式尚不支持时 finish_eligible=false；F3 也不得用该计划伪造 VERIFIED 或承诺没有冲突。证据不足时不因为计划需要合并就绕过对象/历史限制。

F0 已确认项目测试由外部负责；Guardian 自身的单元、Fixture、CLI 和安全回归仍是开发验收的必要条件。preview/execute 不执行仓库提供的任意测试命令，也不将调用者确认解释为机器已核验测试通过。

## 4. 合并前检查与目标定位

**[Proposal]** Source 与 Target 两个 Worktree 均须取得完整证据，不把当前调用目录默认当作 main：

1. Source 必须是该仓库中精确登记的单个 Linked Worktree，具有可读的本地分支和完整 Commit；Source 与 Target 不同。
2. 通过完整 WM 登记定位实际检出 Target 分支的唯一 Worktree；目标可以是主工作树或符合范围的 Linked Worktree，不自动 switch、抢占或新建目标工作树。
3. 目标不存在检出、共享检出、登记不完整、身份不匹配、锁定、Prunable、detached/unborn 或活动 Git 操作时拒绝；不足证据不当正常成功。
4. 分别扫描 Source 和 Target 的当前文件、索引、ignored、隐藏索引、子模块、活动 Git 操作和可观察的转换限制，并检查各自的路径和平台条件。实际 Target 上下文中的额外 checkout 转换检查按第 5.3 节的计划分支执行。保持严格的 ignored 保护，发现不安全文件时停止。
5. 按既有规则采集固定 OID、可读对象和实际历史证据。三态定义保持不变；不能把 NOT_MERGED 或 INCONCLUSIVE 直接当作合并授权。
6. 合并资格由新的 Safety 判断；不能把现有 Cleanup Analyzer 的 MERGE_NOT_VERIFIED 拒绝直接作为合并前流程的最终结论，因为此时的目的正是执行尚未完成的合并。
7. 写前再次核对预览身份、两端完整 OID、分支检出、文件状态、模式及策略。任一关键变化使父预览失效，不能换成分支最新值继续。
8. 新合并写入口必须通过对应平台/文件系统能力认证。已有 Windows 清理/恢复认证不能自动成为新 merge 写入路径的认证；其他平台维持关闭。

F2-FACTS 的内部错误分类：Target 分支存在但无登记检出时返回 `TARGET_NOT_CHECKED_OUT`，共享检出返回 `TARGET_SHARED_BRANCH`。首次观察中，已有登记但 Prunable、路径缺失或关联不完整时，分别返回 `TARGET_WORKTREE_PRUNABLE`、`TARGET_PATH_UNAVAILABLE` 或 `TARGET_REGISTRATION_INCOMPLETE` 检查错误，停止文件和转换扫描。无法确认问题属于 Target 时保留底层检查错误。Source 的检查失败也保留底层错误，例如 Prunable 且路径缺失时的 `PATH_UNAVAILABLE`。若完整的 Source 观察缺少安全所需的登记证据，使用已有的 `INCOMPLETE_REGISTRATION`。已核实的 Target 在复检时变得不可用或端点证据不一致属于漂移，可返回 `PREVIEW_CHANGED` 或 Core 的 `STATE_CHANGED`。首次观察错误不生成可执行计划。

**[Proposal，路径角色区分]** Source 使用现有删除专用 ProtectPaths，拒绝删除包含调用进程当前目录或 CommonGitDir 的路径。Target 使用身份、祖先 link/reparse、受支持文件系统和工作树写入检查，不套用“待删除目录不能包含 cwd/common”的条件：包含 .git 的 main、调用目录位于该 Target 的正常场景应可通过相应写前检查。调用目录位于 Source 时仍拒绝整个 finish 计划，不先合并再尝试删除当前目录。建议从 Target 或 Source 之外的目录调用；--repo 选择仓库入口，不改变调用进程 cwd，也不解除删除保护。

**[Confirmed]** 使用“目标分支已经唯一检出”的定位规则。**[Open Question，后续增强]** 是否增加目标路径显式参数；不影响本次最小范围。

### 4.1 Target ignored 策略

**[Proposal，待 F1 审核]** F2/F3 首期对 Source 或 Target 中任一实际 ignored 文件均拒绝 finish，不只检查预计被覆盖的交集。Target 没有被删除，不构成免检理由：Git merge 默认可能覆盖 ignored 文件。

| 选项 | 成本与保护边界 | F1 建议 |
|---|---|---|
| T1：两个工作树 ignored 全拒绝 | 复用完整文件事实，规则明确；main 中 node_modules、构建产物、日志和外部测试产物也会阻止执行 | 推荐首期采用，仍为 Proposal |
| T2：Target 只拒绝可能冲突的 ignored | 使用方便，但须证明所有写入路径、目录覆盖/前缀、大小写、文件目录替换、转换与并发关系完整 | 推迟，不以只比较同名路径代替完整证明 |

- 分别调用现有 FileStatePort 获取两个工作树的完整事实，由 Safety 独立判断，不把 Source 的 Linked 角色限制错误套到 Target 主工作树。
- 保留正常 local/global/system ignore 来源；只排除已经核实的 Git 管理区域，不按目录名称随意豁免。检查不完整、权限错误或输出超限均拒绝；未知数量不能报 0 或完整总数。
- 候选拒绝原因区分 SOURCE_IGNORED_FILES / TARGET_IGNORED_FILES，给出有界路径、可靠数量与手工检查建议，不输出文件内容。
- 不自动 clean、stash、移动或删除 ignored，不默认放行 node_modules 等目录。该 Target 取舍是新增 Proposal，不追认为原 PRD 已确认要求。
- 预览后 Target 新增 ignored 会使 execute 失效。合并后及子清理写前还须复查 Target 的预期新 HEAD、登记和文件状态；发现变化保留 Source，报告合并成功但清理停止。
- 子清理路径必须携带有限、类型化的 `FinishTargetConstraint`。保留 `MetadataFence` 与其后的最后一次 Backup Ref 读取和对象核验，完成后全量复查 Target 的登记、身份、`TargetAfter` 和文件状态。随后执行 Source 最终全量扫描。Source 扫描之后、普通 `git worktree remove` 之前，再对 Target 做一次限时的只读元数据核对，至少核对路径和 Gitdir 身份、当前检出分支，以及该分支和 HEAD 是否仍指向 `TargetAfter`。发现变化、核对失败、超时或取消均阻止移除。末次核对仅取所需的本地证据，移除前只保留必要的路径保护和取消检查。独立 `cleanup` 保留现有行为。
- F3 在快进、已包含和普通合并三条路径上，都在 Source 最终扫描之后重新读取 Target 的登记、HEAD 和 Gitdir 身份，并检查活动合并标记及未合并索引。发现活动合并时记录 `MERGE_IN_PROGRESS`；无法可靠读取合并状态时记录 `CONFLICT_CHECK_FAILED`。合并结果已确认的这两条阻断路径均使子清理失效，父操作返回部分完成（退出 7）。完整 Target 文件及属性检查在 Source 最终扫描之前完成。此顺序覆盖 Source 扫描期间可观察到的 Target 元数据漂移。Target 全量扫描之后仅发生的工作文件变化，以及任一端最后检查之后的外部写入，仍可能漏检。F2 须测量末次核对耗时。无法在预算内可靠核实时停止清理。
- --no-overwrite-ignore 作为额外防线，不替代扫描与复检，不能承诺消除最后检查之后的外部写竞态。

## 5. 执行、后验与清理边界

**[Proposal]** 顺序编排如下，每一段均需要确定性证据：

1. 三处路径的平台检查通过后取得一个仓库 Guardian 锁，在锁内重读父记录、验证确认 ID/有效期/策略/两端证据，持久化 EXECUTING 以消费父预览；失败不开始 Git 写入。
2. 只有确需 Git merge 写入时，先成功持久化 MERGING 写前记录，再在已核实的 Target Worktree 上执行固定 Source OID 的受控操作。不能直接把使用 common git-dir 的现有 writeCommand 当作目标 Worktree 的 merge 调用。
3. 已包含时可以跳过 merge 写入，但仍验证端点和后续清理资格。ff-only 只能在可靠证明可快进时执行；分叉不偷偷降级到其他策略。
4. 普通 Merge Commit 属于已确认的最终范围，但具体写策略须在 F3 前审核，只处理明确模式。冲突、取消、进程失败或写后无法确认时停止，不自动提交冲突解决、abort、reset、stash 或重试。
5. 合并成功后固定实际 Target OID，核对其对应关系、分支/检出/工作文件和 Source 未变化，再运行现有 MV。只有 VERIFIED 可进入清理；内容保留仍为 NOT_EVALUATED，不因合并成功声称业务正确。
6. 先成功持久化 MERGED 和实际 TargetAfter 后验证据，再在同一锁域创建新的普通清理 Snapshot/Operation。不能使用合并前的清理快照：现有 ValidatePreview 会把 Target OID 变化视为失效，这是应保留的安全行为。
7. 子操作创建后，父 Journal 必须持久化并读回核实子 ID、初始 Snapshot 摘要及授权范围，再建立仅本次进程可用的受控清理授权。进入子写操作前还须成功持久化父 CLEANING。通过包内持锁执行部分复用 CleanupManager 算法，保留新清理预览、全部复检、Journal、Backup Ref 和写后核实。按第 4.1 节的双端检查顺序决定是否允许移除。
8. child 确认 REMOVED 后，父 FINISHED 持久化与锁释放均成功才报告可靠完成。保留源本地分支、远程分支和 Backup Ref。最终输出分别说明合并结果、清理结果、父 ID、子 ID 和是否需要人工核实。

### 5.1 并发与锁

- 现有 persistPreview 与 CleanupManager.Execute 都自行获取 Guardian 锁。不能持有同一锁再直接调用这两个公开入口，也不能为避免自锁而绕过锁。
- **[Proposal，F1 首选]** 单锁贯穿 finish execute：从父预览复检、消费、merge、合并后子预览、父子绑定直到普通清理和最终记录，使用同一个仓库 Guardian 锁。阶段间只交接受控上下文，不释放再重取。
- 分阶段释放/重取虽然可直接复用现有公开入口，但会增加父执行器竞争、授权跨进程存续与子操作抢先消费的状态证明。F1 不推荐该方案；如以后更换，须另审契约与矩阵。
- **[Proposal]** 将现有预览持久化与执行的持锁部分抽为 Safety 包内 helper；现有独立命令保持公开确认、平台检查、加锁和全部安全行为不变。helper 要求可核实的锁所有权对象，绑定 CommonGitDir、仓库身份与本次锁 token；不得增加 --skip-lock、assumeLocked 布尔、全局锁状态或可伪造的 context 标记。
- 持锁时间会变长；取消/总预算到达时停止进一步写入，按实际副作用记录结果，再安全释放。锁不按 PID/年龄强制抢占；已有崩溃锁需明确人工核实。
- 锁所有权改变或释放失败时不冒称整体成功，也不在失去所有权后继续写 Journal/Git。单锁不构成跨资源事务或同权限恶意篡改防护。
- Guardian 锁不协调编辑器、其他 Git 或恶意进程。即使最终扫描移近删除，也不能承诺跨 Ref、索引、目录与 Journal 的绝对原子性。

父子记录关联失败时保留可读取的证据。父记录或其命名空间无法可靠读取时，按检查错误或写后结果不明处理。已有 ID 碰撞的判断及记录写入应在同一仓库锁内完成。

### 5.2 父授权到子清理的交接

以下均为 **[Proposal，待 F1 审核]**：

1. 仅未消费且合格的父 PREVIEWED 可接受匹配的 --confirm FINISH_ID；execute 不接受覆盖预览的模式、Source、Target 或任意子 ID。
2. 锁内持久化 EXECUTING 后父预览即消费。再次调用同一父 execute 一律拒绝，不跨进程续用授权，不因尚未观察到 merge 结果而猜测可以重试。
3. 合并后固定 Source 原 OID、实际 TargetAfter、路径/仓库身份和策略。普通合并只接受后验可证的所选模式结果；不能把任意推进的 Target 当作父授权预期变化。
4. 先创建普通 child PREVIEWED，再持久化父 CLEANUP_LINKED，绑定 child ID、初始 Snapshot 摘要、两端 OID/身份/路径与策略，并读回一致性核实。关联任一步失败，禁止 Backup Ref 创建和移除。
5. 创建一次性、包内 CleanupGrant，绑定本次 lease、父消费世代、父/子 ID 与摘要及 FinishTargetConstraint；验证后才可调用持锁清理 helper。它不是可序列化的通用权限令牌，不能用 Confirm:true 代替，不提供 CLI 参数或任意回调注入。
6. Grant 只在当前受控调用、有效锁和审核过的总预算内有效；子清理仍遵守自己的 TTL 与实际快照校验。父授权不等于接受任何新文件/引用变化，也不能无限续期。
7. 子先创建但父关联失败时，子只是孤立的普通预览，没有来自父流程的执行授权。之后如用户希望使用独立 cleanup，仍须显式确认有效子 ID，或重新 preview；父 execute 不自动恢复。
8. 正常合并成功但清理被阻止时，保留主干与 Source，后续通过新的显式 cleanup preview/execute 处理，不自动重放 finish 或回滚 main。

以上摘要/世代用于一致性与追溯，不是数字签名或针对同权限恶意进程的安全隔离。

### 5.3 Git 外部行为与快进写入

- **[Proposal]** 保留结构化 argv、固定 OID、严格环境、对象/能力检查、取消和输出限额，不隐式 fetch 或 lazy fetch。
- Merge 可能涉及 hooks、配置、过滤器、签名、编辑器和自定义驱动；这些必须逐项定义策略。不能把现有恢复时禁 hooks 的实现直接当成已经审核的合并策略，不能静默跳过用户必需的签名/校验。
- Git 对 ignored 文件的默认覆盖行为不能作为安全依据。候选 Adapter 应显式拒绝覆盖 ignored，同时保留完整前置扫描与复检；是否支持相应参数由能力测试证明。
- **[Proposal，F2 策略]** 在预览和锁内写前复检审查两端生效配置。在 Target 的真实 Worktree 上下文解析 Git 的默认 hooks 路径。首期拒绝显式配置的 core.hooksPath，以及默认目录中除普通模板 .sample 文件之外的条目。路径、条目类型或配置无法完整核实时拒绝。通过后只为本次进程指定经核实的受保护空 hooks 目录，防止检查之后新增的 hook 被执行。覆盖配置属于执行防线。发现已有 hook 时给出拒绝原因，由用户在 Guardian 外完成所需流程。快进可能触发 post-merge，引用更新也可能触发 reference-transaction，因此该检查适用于 finish 的快进和已包含路径。既有独立 cleanup 契约另行保留。[Git Hooks 官方文档](https://git-scm.com/docs/githooks)
- F2 对 `merge.ff=false`、要求签名验证或设置 `branch.<target>.mergeOptions` 的拒绝规则继续适用于 `ff-only`。F3 对显式普通 Merge Commit 按第 5.3.1 节独立判断。对无效或无法核实的生效配置返回检查错误，已核实的配置在预览后变化则使预览失效。[Git 配置文档](https://git-scm.com/docs/git-config/2.48.1)
- 沿用现有拒绝 checkout 转换和外部对象存储的规则。两种计划均保留 Source 与 Target 各自当前状态的文件扫描。额外的转换检查在实际 Target 上下文执行：`FAST_FORWARD` 核对 Target 当前树及将写入 Target 的固定 Source 树。`ALREADY_CONTAINED` 不写入新的目标树，因此额外检查只核对 Target 当前树。拒绝本流程会触发的外部 filter、驱动和签名程序。保留正常 Git 配置与忽略规则来源，将 Git 调用限制在已核对的绝对可执行文件、结构化参数、固定源 OID 和预期 Target 上下文。使用命令级配置关闭 fsmonitor、自动维护、子模块递归和 diffstat，停用分页、询问和协议访问。能力或参数无法验证时拒绝。若外部进程在最后检查后改变文件或配置，仍有剩余竞态。

#### rerere 与非交互写入

**[Proposal，F1 推荐]** 从 A 的第一个受控 merge 写入口起，同时关闭 rerere 自动复用与自动暂存，不能留到 F3：

```text
git -C TARGET_WORKTREE -c rerere.enabled=false -c rerere.autoupdate=false -c merge.autoStash=false merge --ff-only --no-squash --no-stat --no-autostash --no-rerere-autoupdate --no-overwrite-ignore -- FIXED_SOURCE_OID
```

这是 F2 语义示意，不是完整已批准 argv；实际还须叠加审核过的 Invocation Policy、环境、helper/hooks 和能力约束，以参数数组调用，所有 -c 位于子命令前，不在公共 common git-dir 上假定正确的工作树上下文。

- --no-rerere-autoupdate 只约束索引自动更新，不能单独保证工作文件不被 rerere 历史解决方案改写；因此必须有 rerere.enabled=false，autoupdate=false 与命令行防线同时保留。
- 即使配置未显式启用而 rr-cache 已存在，也不能依赖默认行为；在全局、本地配置和缓存组合下核实实际禁用。
- 只覆盖本次 Git 进程，不写 git config，不删除/改写用户 rr-cache；不主动清理 MERGE_RR。未结束 Git 操作/相关进行中元数据按事实拒绝，不能为继续执行而擦除。
- 冲突时保留实际现场、停止清理；不自动 add、commit、rerere、abort、reset、stash 或重放。真实冲突由 Git 产生的现场不应与“rerere 自动解决”混淆。
- 显式禁止 autostash；不自动拉取、维护、编辑器或凭据交互。缺失必要参数/配置能力时返回 UNSUPPORTED_CAPABILITY，不能移除防线继续。
- 两个 Git 版本均须以预置历史解决缓存、global/local enabled/autoupdate 组合与真实冲突 Fixture 证明行为；查询配置或发现参数名称并不构成验证。
- FF 后验要求 Target HEAD 和分支均等于固定 Source OID，Target 工作文件和索引通过校验。已包含路径的 Target OID 必须保持为父预览固定值。两条路径均须后验验证 Source 身份与 OID，以及现有 MV 的 VERIFIED 结果。

#### 5.3.1 F3 普通 Merge Commit 的六项契约决定

**[Confirmed]** F2 Journal 回归通过。以下六项及恢复冲突门禁经审核，用户已授权 F3 编码。

1. **完整 argv 与提交方式。** 只有显式 `merge-commit`、Source 与 Target 确实分叉、提交闭包完整且能核实唯一共同合并基准时，才允许尝试普通合并。Target 是 Source 的严格祖先时返回 `INELIGIBLE / MERGE_COMMIT_NOT_REQUIRED`，提示用 `ff-only`。Target 已包含 Source 时同样返回 `MERGE_COMMIT_NOT_REQUIRED`，可用 `ff-only` 走已包含检查。其他无法证明的关系保持不合格。F3 下，`merge.ff=false`、`true` 和缺省均允许继续检查；`merge.ff=only` 或存在 `branch.<target>.mergeOptions`（包括显式空值）时，预览返回退出 0 和 `INELIGIBLE`。配置值无效或无法可靠读取时返回退出 5；锁内证实已绑定的有效配置发生变化时返回退出 4。Git 在一次受控调用中直接生成正常合并提交。写前持久化 `MERGING`，复检第 2、3 项，再按以下 argv 执行。`MERGE_MESSAGE` 使用固定模板 `Merge <完整 Source OID>`，作为一个参数传入。首项是已核实的绝对 Git 路径，工作目录为 Target；换行仅供阅读。

   ```text
   GIT_EXE --no-pager --no-lazy-fetch --no-replace-objects
   --git-dir=TARGET_GIT_DIR --work-tree=TARGET_WORKTREE
   -c core.hooksPath=PROTECTED_EMPTY_HOOKS -c core.fsmonitor=false
   -c core.untrackedCache=false -c gc.auto=0 -c maintenance.auto=false
   -c core.commitGraph=false -c submodule.recurse=false -c protocol.allow=never
   -c rerere.enabled=false -c rerere.autoupdate=false -c merge.autoStash=false
   -c merge.renormalize=false -c user.useConfigOnly=true
   merge -s ort --no-ff --commit --no-squash --no-stat --no-autostash
   --no-rerere-autoupdate --no-overwrite-ignore --no-edit --no-log --no-progress
   --no-gpg-sign --no-verify-signatures --cleanup=verbatim -m MERGE_MESSAGE -- FIXED_SOURCE_OID
   ```

   使用 F2 的环境净化、参数数组、取消和输出预算。保留 `GIT_ALLOW_PROTOCOL=`、`GIT_MERGE_AUTOEDIT=no`、`GIT_TERMINAL_PROMPT=0`。必要参数或安全能力无法证实时拒绝，不能删旗标后重试。预览只给出计划，`expected_target_after=null`。

2. **属性与驱动检查。** 在实际 Target Worktree/GitDir 上下文，以只读树枚举获取固定 Source、TargetBefore 和唯一 merge base 三棵树的受跟踪文件路径并集。包含新增、删除、改名两端及仅基准树存在的路径，路径用 NUL 传输，gitlink 直接拒绝。对完整并集执行 `git check-attr -z --stdin merge`，再单独执行 `git check-attr -z --stdin --all` 核对显式属性，并分别以三个完整 OID 作为 `--source=<OID>` 重复查询。保留实际 Target 的工作树/索引属性、各固定树的 `.gitattributes` 和正常 `info/attributes`、全局、系统及 `core.attributesFile` 来源。固定树查询仍在 Target 上下文运行，不能只看 Source 配置。对每轮检查验证预期路径、属性覆盖和输出完整性。只允许生效 `merge` 状态为 Git 的 Unspecified（使用默认内建合并行为）。拒绝显式 `merge`、`-merge`、`merge=union` 和任何显式字符串值。内建 `binary` 宏生效时展开为 `-diff -merge -text`，其中生效的 `-merge` 同样拒绝。按属性计算后的结果判定，文件字节恰好为二进制本身不触发此项拒绝。用 `--all` 交叉核对，区分真正的 Unspecified 与显式 `merge=unspecified` 字符串。继续执行 checkout 转换检查。拒绝生效的 `merge.<driver>.driver`、`merge.default`、`merge.renormalize=true`、`submodule.recurse=true` 和外部 filter。预览中已确认的策略不合格返回 `INELIGIBLE`（退出 0），能力、读取、解析、权限或完整性错误返回退出 5。绑定生效配置及属性证据，在锁内重采。已核实的证据发生变化使父预览失效，退出 4；重采失败按检查错误处理。末次检查之后仍可能有外部并发变化。[Git 属性](https://git-scm.com/docs/gitattributes) · [git check-attr](https://git-scm.com/docs/git-check-attr)

3. **身份、签名与 hooks。** 在同一个 Target 上下文和写入环境下，以 `-c user.useConfigOnly=true` 核验有效 `user.name`、`user.email`，并分别运行 `git var GIT_AUTHOR_IDENT`、`git var GIT_COMMITTER_IDENT`。缺失、解析失败或与有效配置身份冲突均拒绝。锁内复核身份与消息策略，绑定时可用身份摘要，不在公开输出记录姓名、电邮或配置值。剥离或按 F2 策略拒绝 `GIT_CONFIG_*`、`GIT_AUTHOR_*`、`GIT_COMMITTER_*`，F3 也不得从 `EMAIL` 回退取值。`commit.gpgSign=true` 或 `merge.verifySignatures=true` 均拒绝，argv 的禁签名/验签选项只用于已经通过前置检查的仓库。拒绝任何显式 `core.hooksPath`，默认目录仅允许普通 `.sample` 模板。实际写入使用受保护的空 hooks 目录。两版 Git 的测试分别放置 `pre-merge-commit`、`prepare-commit-msg`、`commit-msg`、`post-merge` 与 `reference-transaction` 哨兵，覆盖可能的不同触发路径及预览后新增条目，要求 Guardian 写入路径的外部调用次数为零。既有 F2 门禁及外部项目测试责任继续适用。[git var](https://git-scm.com/docs/git-var) · [Git hooks](https://git-scm.com/docs/githooks)

   第 3 项按以下规则返回，均在调用 Git merge 前完成：

   | 退出码 | 条件 |
   |---:|---|
   | 0 | `finish preview` 成功完成检查，且核实身份缺失、无效或冲突，存在签名/验签要求、显式 `core.hooksPath`，或默认 hooks 目录含不允许的条目。返回 `INELIGIBLE`，不授予执行许可 |
   | 4 | `finish execute` 在锁内成功复检，证实绑定的有效身份、签名/验签、hooks 或消息策略与可执行预览不同。预览失效，包括执行前身份被删除或新出现禁止项 |
   | 5 | 任一阶段无法可靠完成检查，例如配置读取或解析失败、Git 能力缺失、`git var` 异常退出或输出不可解析、hooks 枚举权限错误，或无法建立并核验受控空 hooks 目录。只有独立证据能确认的身份缺失、无效或冲突，才按正常拒绝或已证实的漂移处理 |

4. **已确认冲突及后续操作。** 只有受控 Git merge 实际启动且正常结束，Git 退出码为 1，未发生取消、超时或输出截断，且有界后验同时确认 Target Worktree 身份、Target 分支与 HEAD 仍在 `TargetBefore`、`MERGE_HEAD` 精确为固定 Source OID、`git ls-files --unmerged -z` 返回可解析的非空记录，才能认定冲突。成功持久化并读回父 `CONFLICT` 世代且正常释放锁后，`finish execute` 退出 **8**，envelope `status=CONFLICT`、`data.state=CONFLICT`、`merge_outcome=CONFLICT`、`cleanup_outcome=NOT_ATTEMPTED`，`target_after`、`post_merge_status`、`cleanup_operation_id` 均为 `null`，`MERGE_CONFLICT` 进入 `reason_codes` 和诊断，`errors=[]`。成功的独立父查询按退出 0 返回记录中的冲突结果。后验证据、父收尾或锁所有权不足时退出 6，按第 7 节输出可信状态并保留现场。父冲突记录是终态，旧 ID 始终拒绝重放（退出 4）。冲突阻塞按 CommonGitDir 对应的仓库身份生效。已知的 F3 冲突 Target 仍有 `MERGE_HEAD`、未合并索引条目或活动合并时，同仓库从任何入口发起的 `finish preview/execute`、`cleanup preview/execute` 和 `restore` 均在写入前返回退出 3 和 `MERGE_IN_PROGRESS`。门禁覆盖其他 Target、冲突前创建的预览，以及使用独立、有效的 `REMOVED` 清理 ID 发起的恢复。锁内读取原 Target 的现场证据。无法读取、身份无法核实或证据不完整时返回退出 5（`CONFLICT_CHECK_FAILED`）并停止写入。原 Target 的登记被移除、路径不可用或工作树/Gitdir 被替换，即使此前已人工解决或中止冲突，也会使 Guardian 无法核实冲突已经解除。旧冲突父 ID 仍优先按重放返回退出 4。其他仓库及只读检查、父查询不受此冲突门禁影响。`restore` 会在同一仓库新增 Worktree 登记并可能重建分支，所以在现有仓库锁内、写入 `RESTORING` 和调用 Git 之前检查此门禁。被阻塞时保留 `REMOVED` 及 Backup Ref。冲突现场确认清除后，可使用原清理 ID 重新发起恢复，并通过现有恢复检查。保留 `AUTO_MERGE` 等 Git 已产生的冲突现场。Guardian 不自动解决、暂存、提交、abort、reset、revert、重试、创建清理子记录或 Backup Ref、移除 Source；父 ID 不能用于 `restore`。用户在 Guardian 外解决并提交或中止后，须先核实相关 Target 已无 `MERGE_HEAD`、未合并索引及活动合并，再生成新预览，仍须通过全部安全检查。历史冲突记录不因人工处理而改写。[Git merge](https://git-scm.com/docs/git-merge)

5. **成功后验与失败保护。** 写前按第 3 项核验提交身份，受控 argv 固定提交消息。验收 Fixture 读取实际创建的 Commit，核对其消息、作者和提交者。运行时的写后核验以提交结构、引用与工作树状态为依据。重新读取新 Commit 的原始对象，恰有两个直接父节点，顺序为 `[TargetBefore, SourceOID]`。必须确认 Target 原登记和分支未被替换，Target HEAD 与分支同指该新 Commit，`MERGE_HEAD` 消失，索引无未合并项，工作文件和索引通过现有检查，Source 的 Worktree、原分支及 HEAD 仍关联固定 Source OID，现有 MV 返回 `VERIFIED`。只有这些证据成立且父 `MERGED` 已落盘、读回确认，才可进入同一锁下的新子清理预览。成功 Git 退出后如发生父节点不符、引用或身份漂移、Source 移动、Target 新文件或 ignored 文件、后验失败或持久化失败，停止清理并按结果不明处理，能写入时记录 `NEEDS_REVIEW`，保留最新可靠世代。已经可靠记录 `MERGED` 后若新的安全变化阻止清理，沿用第 6 节的部分完成规则。任何异常均不自动 reset/revert。

6. **F3 测试与交付。** 第 8 节的 F3 用例覆盖正常与冲突分叉、两端漂移、可快进和已包含拒绝、身份/签名、配置与属性、hooks、rerere/autostash、公开状态、父查询、重放和恢复限制。成功和冲突须在 Git for Windows 2.48.1 与 2.55.0 的独立 Fixture 上实测。实现时同步交付 CLI 退出映射、v1 Schema、测试及 CLI 契约，既有命令与 `ff-only` 结果继续兼容。F3 完成后对同一源码和 Schema 跑双 Git 全量回归，重建 Windows CLI 并用独立二进制完成 smoke，再交 DeepSeek 核审。参数帮助与文档检查仅作为预检证据。

### 5.4 执行预算

**[Proposal，F2 初始测试值]** 仓库扫描、Git 和文件操作层沿用现有限额。对 finish 额外设置总工作期限，preview 为 180 秒，execute 为 600 秒，自命令开始计时，涵盖平台检查、锁内复核与所有子阶段。每个子调用使用其既有上限和总剩余时间中的较小值。

- 预览和首次受保护 Git 写入前收到取消或达到期限时停止受保护 Git 写入。主动取消按退出 130，超时按退出 5。已消费的父 ID 保持已消费。若父预览已经持久化，应如实保留记录。
- 进入受保护 Git 写入后，取消或超时停止后续合并、创建 Ref 与移除动作。另给最多 30 秒进行必要的事实核实、终态记录与释放锁。子清理后验共用该余量，禁止嵌套续期。只有充分证据证明结果确定时，才能报告已完成或明确部分完成。证据不足返回 6。
- 期限约束新动作及可取消的子进程。文件系统同步或系统调用阻塞时，实际返回可能超过期限。记录双 Git 阶段耗时、锁持有时间和超时测试，用户审核后再调整默认值。超时不得触发跳过检查、自动重试或降低验收标准。

## 6. 部分成功、重试与恢复

以下 **[Proposal]** 说明 F4 中父 Journal 的阶段状态，公开状态与输出契约见第 7 节。

| 情况 | 必须呈现的结果 | 后续动作 |
|---|---|---|
| 合并前预览变化/资格不足 | 未执行合并；说明拒绝原因 | 重新预览 |
| F3 已确认冲突 | 父 CONFLICT，退出 8，清理未尝试 | 保留现场。人工解决并提交或中止，随后重新预览 |
| 可能已写入但结果不明 | 退出 6，按可靠证据呈现父状态，停止清理 | 人工核实。禁止自动 reset、abort 或重放 |
| 合并已确认、清理被新文件/锁/变化阻止 | 明确部分成功，例如 MERGED_CLEANUP_BLOCKED | 保留 Target、Source 目录及分支；重新预览清理 |
| 删除已经尝试但最终状态不明 | 沿用现有 NEEDS_REVIEW/不明结果保护 | 保留证据和 Ref，不重放或自动恢复 |
| 合并与清理均通过后验 | 明确完成，提供 cleanup_operation_id | 可按该清理 ID 有限 restore |

- 重试不等于重新执行整个脚本。须先读取父子记录，核实固定 Source、记录的 Target 结果和实际历史，再决定只重新预览清理或要求人工处理。
- `restore` 只重建被确认安全清理的 Worktree；不回退 main，不恢复未提交/未跟踪/ignored 文件或完整开发环境。
- 不把“合并完成但清理失败”输出为完全成功，也不把已经写入的情况声称为“无副作用失败”。

### 6.1 持久化边界与中断矩阵

下列父状态名称与新父模型均为 **[Proposal]**，不是现有 cleanup Journal 状态的改名。

| 最新可靠父/子边界 | 失败或中断后的结论与动作 |
|---|---|
| 父 PREVIEWED，未消费 | 尚无受保护 Git 写入；只允许有效且重新确认的父 execute |
| 父 EXECUTING，未开始 merge | 授权已消费；持久化失败阻止写入；已消费 ID 不重试 |
| 父 MERGING，写前记录已落盘 | Git 结果可能不明；需要核实，不自动 merge/abort/reset，不清理 |
| 父 CONFLICT，冲突证据已核实 | 终态。保留 Target 冲突现场与 Source，不创建清理子操作。父记录或锁释放无法核实时本次执行返回 6 |
| 实际合并后父 MERGED 写入失败 | 即使观察到成功也不开始清理；保留现场，RESULT_UNCERTAIN |
| 父 MERGED，尚未创建 child | 合并已确认，清理未完成；后续独立显式 preview/execute |
| child 已创建，父 CLEANUP_LINKED 未成功 | 孤立预览保留；没有父清理授权，无 Backup Ref/remove 调用 |
| 父 CLEANUP_LINKED，未进入子写入 | 关联不等于跨进程持久授权；进程中断后停止，不自动接续 |
| 父 CLEANING，child PREPARING/REMOVING/NEEDS_REVIEW | 读取子真实证据，不能仅按父状态推断删除；不重放不明写入 |
| child REMOVED，父 FINISHED/释放锁失败 | 子结果可定位但整个 finish 仍未可靠收尾；返回不明结果，不重复删除；有效子 ID 可有限 restore |
| 父 FINISHED | 必须关联匹配且确认 REMOVED 的 child；重复父 execute 拒绝 |

父终态写入失败不能靠强行覆盖旧状态或删除日志来修复。若失去锁/Journal 损坏无法安全追加终态，保留最新可读记录，以结果不明报告；不宣称日志已记录无法持久化的结果。整段 Journal 后缀丢失与跨父子记录事务原子性仍不保证。

## 7. Operation、JSON 与兼容

- **[Proposal]** 使用可关联的父流程证据与既有 cleanup Operation，分别表达 merge 和 cleanup 进度。
- 当前 storage.Operation 与 CLI publicOperation 对 Snapshot 的解释是清理模型。不能无类型区分地塞入另一种快照、假装旧 operation 解码仍兼容。
- **[Proposal，父记录]** 使用独立 kind=FINISH、明确版本的父模型与 `CommonGitDir/wtg/finish-operations/<FINISH_ID>` 命名空间，复用现有有界摘要链/独占文件/路径保护原则及同一个仓库 Guardian 锁，不引入数据库或另一套互不协调的锁。
- 父初始计划 Snapshot 不变；MERGED 的 TargetAfter、child ID、绑定摘要与阶段结果放在父模型允许追加的事件/结果字段。现有清理 Journal 要求 Snapshot 各世代不变，不能把动态值写回该 Snapshot。
- child 使用原有清理记录、正常 Backup Ref 和恢复规则。父保存 child ID 与初始 Snapshot 摘要即可，不强行为关联改变现有 cleanup v1 Snapshot。
- 父/子 ID 创建时跨两命名空间检查冲突；如果一个 ID 在两边都存在，类型解析报错，不能任选一个。operation 查询按明确类型解码；cleanup execute/restore 接收父 ID 应明确拒绝 OPERATION_KIND_MISMATCH，不依赖状态字符串碰巧不匹配。
- 父子记录先后与故障结果以第 5/6 节为准；没有跨文件原子提交、自动 orphan GC 或自动恢复授权。
- **[Proposal，机器契约]** 沿用 envelope v1，在 Schema 为 finish.preview、finish.execute、finish.operation 添加父结果定义。用户仍通过 `wtg operation ID` 查询父和子。解析为 FINISH 父记录时，JSON 的 command 为 finish.operation；旧清理 ID 保留 command=operation 和原 data 结构。父记录类型明确前的错误沿用入口命令，遇到歧义返回明确错误。父内部 Journal 版本独立于公开 envelope。
- 父 data 必填 operation_kind=FINISH、operation_id、state、sequence、mode、created_at、updated_at、source_worktree、target_worktree、source_branch、target_branch、source_commit、target_before、target_after、post_merge_status、reason_codes 及第 3.1 节其余字段。父子 ID 为 32 位小写十六进制，分支用完整本地 Ref，OID 用完整小写 SHA-1/SHA-256。target_after、post_merge_status、expected_target_after、cleanup_operation_id 在没有相应证据时为 null。merge_outcome 至少区分 NOT_EXECUTED、ALREADY_CONTAINED、FAST_FORWARDED、MERGE_COMMIT_CREATED、CONFLICT 和 UNCERTAIN，cleanup_outcome 至少区分 NOT_ATTEMPTED、BLOCKED、REMOVED 和 UNCERTAIN。F2 实现 `ff-only`，F3 起实现显式 `merge-commit`。父状态、当前资格和结果不能由其中一个字段互相推断。
- 正常父预览状态为 PREVIEWED 或 INELIGIBLE。明确部分完成输出 `status=PARTIAL`，F3 确认冲突输出 `status=CONFLICT`，写后不明且有可靠父数据时输出 `status=NEEDS_REVIEW` 并保留 `data.state` 为实际可靠的 Journal 状态。上述带数据结果的 `errors` 为空，原因由 `reason_codes` 和 `diagnostics` 表示。无可靠父数据可输出时使用 `status=ERROR`、`data=null` 和明确错误。独立查询成功按退出 0，返回记录中的父子状态。

| 退出码 | finish.preview / finish.execute |
|---:|---|
| 0 | 正常完成 preview，包括 INELIGIBLE。execute 只有父操作可靠完成且匹配的子清理确认 REMOVED 时返回 0 |
| 2 | 参数、确认 ID 格式或模式值非法 |
| 3 | 安全、授权、类型、锁或平台拒绝。已知但当前未实现的模式归能力拒绝 |
| 4 | 预览已失效、过期或消费 |
| 5 | 配置、枚举、能力探测、对象、Git 执行或持久化错误，以及受保护 Git 写入前超时 |
| 6 | 写入后结果不明、父收尾或锁所有权无法核实。优先于部分完成 |
| 7 | 已确认本次合并结果或原先已包含，且已确定清理未完成。父记录中须有可核实的证据与原因 |
| 8 | 仅 F3 finish.execute，已确认普通合并冲突、父终态可靠且锁已释放。清理未尝试 |
| 130 | 调用方在首次受保护 Git 写入前主动取消 |

F3 新增公开状态与退出码同时受第 5.3.1 节和 [CLI 接口契约](CLI_CONTRACT.md) 约束。现有命令与旧 Journal 沿用 v1 已发布语义。

## 8. 测试与验收矩阵

下列是 **[Proposal，分阶段验收要求]**。F2 Journal 回归已确认通过。F3 的阶段验证及 F4 最终验证分别记录。全部写入/删除/故障测试只在独立临时 Git Fixture；不以用户真实仓库作破坏性验证，不删测试、不跳过、不降低标准。

| ID | Fixture / 注入场景 | 必须证明的结果 |
|---|---|---|
| FIN-01 | Target 严格祖先，文件满足策略 | 固定 Source 完成快进；重新预览后清理；分支/Ref 保留；有限恢复成功 |
| FIN-02 | Target 已包含 Source，包括历史上发生 Revert | 不重复 merge；继续安全资格检查；content_retention=NOT_EVALUATED |
| FIN-03 | 显式 `--merge-mode ff-only` 且两端分叉 | 拒绝执行，保留 Target 和 Source，不清理 |
| FIN-04 | 两端分叉，无冲突普通 Merge Commit | 恰好两个原始父节点且顺序为 [TargetBefore, SourceOID]。Target 分支、HEAD、索引、文件及 Source 后验通过，MV 为 VERIFIED 后才允许清理 |
| FIN-05 | 真实普通合并冲突、冲突后查询、后续调用与独立恢复 ID | 退出 8、父 CONFLICT、MERGE_CONFLICT、无 TargetAfter/post MV/子 ID。Target 未移动，MERGE_HEAD 与未合并索引可核对，零 Backup Ref/remove。查询 0、重放 4、父 ID 恢复拒绝。同 CommonGitDir 的其他入口及其他 Target 仍返回 3，包括冲突前创建的预览。另用同仓库已确认的独立 `REMOVED` ID 验证 `restore`，分别覆盖复用原分支和显式重建原分支。活动冲突返回 3 / `MERGE_IN_PROGRESS`，原 Target 现场无法核实（包括原登记已移除）时返回 5；两个拒绝路径均不追加 `RESTORING`、不新增 Worktree 或分支，Backup Ref 保持不变。独立仓库和只读查询正常。分别验证人工提交与中止后，已清除冲突证据才允许新预览及按原清理 ID 恢复，旧父 ID 继续返回 4 |
| FIN-06 | Source 或 Target 各类修改/暂存/未跟踪/ignored | 分别拒绝；不自动覆盖/删除文件；包含目标 ignored 会被合并结果覆盖的情形 |
| FIN-07 | 子模块、隐藏索引、转换/驱动、活动操作、Source/Target 锁定、Target 脏或 ignored 文件 | 拒绝或按已审核明确支持的策略处理。验证 Safety 返回两端各自的锁和文件原因，Target 实际转换产生 `TARGET_CHECKOUT_TRANSFORMATION` |
| FIN-08 | 目标未检出、共享检出、Prunable、路径不可用、关联不完整或身份错误。Target 为包含 .git 的 main 且 cwd 在 Target，或 cwd 在 Source | 稳定的目标不可用返回对应原因或检查错误，且文件/转换扫描均为零。已核实目标后续漂移单独分类。正常 main 可通过路径角色检查，cwd 在 Source 时拒绝 |
| FIN-09 | 预览后任一端 OID/分支/文件/登记/路径变化 | 父预览失效，受保护 Git 写调用（merge/Backup Ref/remove）为零；允许必要的 Journal 失效记录 |
| FIN-10 | 合并后、清理前加入 untracked/ignored 或加锁 | 记录合并成功、清理停止；不 reset main，不复用旧快照 |
| FIN-11 | MetadataFence/Backup Ref 检查期间新建文件 | 保留既有最终扫描回归；阻止删除，不减少复检 |
| FIN-12 | 两个 finish 并发及 finish 与既有 cleanup 并发 | 不双重消费授权、不自锁绕过、不重复 merge/remove；外部变化可拒绝 |
| FIN-13 | Journal/Ref/对象写读失败、删除失败、最终日志失败 | 写前失败不执行；写后不明保留证据，不报告整体成功 |
| FIN-14 | 在各持久化/写入边界中断，再次执行 | 已完成 merge 不被盲目重放；不明状态要求核实；关联记录可追踪 |
| FIN-15 | SHA-1/SHA-256、空格/Unicode、注入式 ref/路径 | 固定 OID、参数数组与路径身份有效；无 shell 执行 |
| FIN-16 | hook/helper/editor/过滤器/签名配置哨兵 | 策略明确且无意外执行；不静默绕过必需校验 |
| FIN-17 | Squash/Rebase/特殊或不完整历史 | 不改变现有三态；无法证明则不清理，不以树/补丁相同代替证明 |
| FIN-18 | 未认证平台/文件系统 | 新写入口在持久化/加锁前拒绝；不声称跨平台写入测试通过 |
| FIN-19 | 新旧 operation、JSON、reason code、退出码 | 旧命令兼容；部分成功可机器识别；父/子 ID 与 restore 边界正确 |
| FIN-20 | 独立 Windows CLI 完整流程与双 Git 全量 | 阶段测试后重新构建。用 Git 2.48.1 和 2.55.0 分别执行全量。独立 Windows CLI smoke 使用 Git 2.55.0。失败先修再继续 |
| FIN-21 | preview 正常/不合格/异常与平台拒绝 | 只允许 Guardian 元数据副作用；两端引用/索引/工作文件、Backup Ref、已有 rr-cache 无产品写入；平台拒绝零 Journal/加锁 |
| FIN-22 | 严格祖先与已包含/分叉的计划输出 | 当前 NOT_MERGED 可有合格 FF 计划；计划不伪造 VERIFIED；清理仍需合并后重新评估 |
| FIN-23 | F2 请求普通 merge 与 F3 普通计划 | F2 能力未实现即拒绝；F3 preview 不承诺无冲突；不存在 preview merge 后 abort 模拟 |
| FIN-24 | Target 不相关 ignored / 同名 tracked 引入 / 文件目录前缀 / Windows 大小写冲突 | T1 全部拒绝，原字节保留；不能只覆盖同名文件测试 |
| FIN-25 | Target 的 global/local/system ignore 与外部测试产物 | 保留正常 ignore 来源；无默认目录白名单，清楚说明保守限制 |
| FIN-26 | Target 在 preview 后、merge 后或最后一次 Backup Ref 核验期间增加 ignored/修改。Source 在全量复查 Target 时出现 ignored/未跟踪文件 | 预览失效或部分完成。验证 Backup Ref 核验→Target 全量复查→Source 最终扫描的顺序。对应变化均使移除调用次数为零 |
| FIN-27 | 两端 ignored 枚举权限/输出上限/完整性失败 | 检查错误单独分类，未知不报 0，不给执行许可 |
| FIN-28 | 预置可复用 rr-cache + global/local enabled/autoupdate=true 的普通冲突 | F3 保留真实冲突，不自动解冲突/暂存/提交/清理，既有缓存无 rerere 写入 |
| FIN-29 | enabled/autoupdate 的组合、无显式配置但 rr-cache 存在、无缓存 | A/B 的受控写入均固定禁 rerere；不修改持久配置；两版 Git 实测行为 |
| FIN-30 | 仓库脚本、hook/helper/editor 哨兵与外部测试声明 | 不运行项目脚本，不伪造测试通过；FF/普通写策略分别按审核边界验证 |
| FIN-31 | 完整父执行与并发 finish/cleanup/restore | execute 全链路一次仓库 Acquire、无中途释放和自锁；并发命令明确拒绝，无 skip-lock 后门 |
| FIN-32 | 错误父确认、跨仓库/失效 lease、替换 child ID/摘要、重复 grant | 相应受保护 Git 写调用（merge/Backup Ref/remove）为零，不以 Confirm:true 绕过父授权；不禁止必要的 Journal 诊断/失效记录 |
| FIN-33 | 父消费落盘失败、MERGING/MERGED 各边界中断 | 按第 6.1 节保守停止，已消费父 ID 不重放，不自动回滚 main |
| FIN-34 | child 已创建，父绑定写入/读回失败 | 保留孤立预览，零 Backup Ref/remove；再次父 execute 拒绝 |
| FIN-35 | CLEANUP_LINKED / PREPARING / REMOVING / 最终检查边界失败 | 不绕过原清理状态机，逐一核实副作用与父子记录，不自动重试 |
| FIN-36 | child REMOVED，父最终保存/锁释放失败 | 不报告整个流程可靠成功、不重复 merge/remove；保留可定位子 ID 及有限恢复 |
| FIN-37 | 同父 ID 双进程/同进程重入/中断后再执行 | 至多一个执行器尝试受保护流程；消费状态不可续用 |
| FIN-38 | 父 ID 用于 cleanup/restore、双命名空间同 ID、旧操作读取 | 明确类型/歧义拒绝；有效旧 REMOVED 子操作仍按恢复 B 工作 |
| FIN-39 | 父 TTL、执行总预算、子 TTL、取消与锁所有权变化 | 有界执行；不因父已确认忽略子失效；写后取消不冒称无副作用 |
| FIN-40 | F2 完整 argv 与能力缺失注入、Git 2.48.1/2.55.0 | 参数防线实际保留；能力不支持拒绝，不能删参数/降标准让测试通过 |
| FIN-41 | Target 默认 hook、global/local 自定义 hooksPath 与正常 .sample 模板 | 发现潜在 hook 即拒绝，不执行 post-merge 或 reference-transaction 哨兵；只有模板时可进行下一项安全检查 |
| FIN-42 | Target 要求签名/验签，或配置 merge.ff=false/only、branch.<target>.mergeOptions | 签名/验签要求和分支选项拒绝，哨兵零调用。merge.ff=false 拒绝 ff-only、允许显式普通分叉继续检查。merge.ff=only 拒绝普通合并。配置漂移使预览失效 |
| FIN-43 | 可快进和已包含两种计划中，Target 启用过滤器或转换，或有效配置发生变化 | 按实际 Target 上下文拒绝，外部程序调用为零。可快进检查 Target 当前树和固定 Source 树，已包含只额外检查 Target 当前树。两种计划仍扫描 Source 当前状态。完整检查失败与已知拒绝分别报告 |
| FIN-44 | 旧清理查询、新父查询、部分完成、冲突、不明与无可靠父数据 | v1 验证旧结果及新增带类型结果。退出 7 带可信父证据，退出 8 带冲突数据，结果不明按 6，正常查询按 0。注入冲突确认或终态写入/锁释放失败，不能返回 8 |
| FIN-45 | 双 Git 可测时序、写前超时与取消、写后共用核实余量 | 期限和实际调用次数可断言；不再启动受保护写入，不重置子后验计时；记录实际锁持有时长 |
| FIN-46 | FF 退出成功但 Target 最终不等于固定 Source。已包含路径中 Target 漂移。Source 最终扫描期间 Target 分支、OID、身份或合并状态变化，或末次核对失败、超时、取消 | 验证 Source 最终扫描后、移除前进行 Target 末次有界核对。快进路径覆盖 `MERGE_HEAD`，已包含路径覆盖 `MERGE_MODE`；状态层覆盖未合并索引和证据不可读。各异常路径移除调用次数为零。依据实际写入与核验证据报告预览变化、部分完成或结果不明 |
| FIN-47 | 省略 `--merge-mode`，分别使用可快进和分叉的独立 Fixture | 两种拓扑下均与显式 `ff-only` 的计划及资格一致，父记录的有效模式为 `ff-only`。分叉拒绝执行，不尝试普通 Merge Commit，不修改两端或移除 Source |
| FIN-48 | F3 显式模式的历史资格及 `merge.ff`、`branch.<target>.mergeOptions` | 可快进和已包含给出 `MERGE_COMMIT_NOT_REQUIRED`。无共同祖先、多基准及不可读历史不提供执行许可。用只有一项配置不同的无冲突分叉 Fixture 分别验证 `merge.ff=false`、`true` 和缺省均可预览并创建双父提交；`merge.ff=only`、`branch.<target>.mergeOptions` 的非空值及显式空值均返回 0 / `INELIGIBLE`。`merge.ff` 无法解析返回 5；执行前证实有效配置漂移返回 4。所有拒绝路径零 merge 写入 |
| FIN-49 | F3 身份缺失/冲突、环境注入、签名、hooks 与普通合并 argv | 读取实际生成的提交，核对固定消息以及作者、提交者各自的姓名和邮箱。已知身份缺失/无效/冲突、签名/验签开启、显式 hooksPath 或默认目录非模板条目在预览返回 0/INELIGIBLE。已核实的预览后身份、签名或 hooks 漂移返回 4。读取、解析、能力或受控空目录核验失败返回 5。各拒绝路径无 Git 合并写入、各哨兵零调用。两版 Git 验证全参数与 rerere/autostash 防线 |
| FIN-50 | F3 Target、Source、基准树和 info/global/system 的属性，显式 `merge.default` 和 `merge.<driver>.driver`，自定义 driver、union、`-merge`、`binary` 宏、renormalize、递归子模块、属性读取失败或漂移 | 包括仅一端或仅基准树可见的路径。分别覆盖显式 `merge`、显式 `-merge`、生效的 `binary` 宏、字面值 `merge=unspecified`，并以无生效 `merge` 属性的二进制文件作为属性门禁的对照。以无显式 `merge` 属性的 Fixture 单独验证，设置 `merge.default` 或 `merge.<driver>.driver` 任一项就返回 0 / `INELIGIBLE`。属性或配置检查错误返回 5，已证实的预览漂移返回 4。所有拒绝路径零 merge 写入，外部驱动哨兵零调用 |
| FIN-51 | F3 分支移动、Target 新文件或 ignored 文件、错误父节点数/顺序、MERGE_HEAD 遗留、MV 后验失败 | 停止清理，核对实际 Journal 和副作用。未确认合并时返回 6、零子清理、零 Backup Ref/remove，无自动回滚。已确认 MERGED 后新增变化按部分完成规则 |

**[Confirmed] 项目测试责任由外部承担。** Guardian 不自动执行仓库脚本。**[Proposal，验收表达]** finish 输出 EXTERNAL/NOT_RUN。A 执行 FIN-01～FIN-47 中的适用与拒绝路径，以及既有回归。F3 执行普通合并与冲突场景，包括 FIN-48～FIN-51。最终验收涵盖两阶段全部场景。

## 9. 串行实施建议与影响范围

本节记录 F0～F4 的实施顺序及各阶段当时的验收条件。

| 子阶段 | 内容 | 进入下一阶段条件 |
|---|---|---|
| F0：方向审核，已完成 | A 先行/B 最终、命令与唯一目标、外部测试责任已确认 | 不代表 F1 细节、编码或创建授权 |
| F1：文档审核通过 | 补齐 preview/ignored/rerere、状态/锁/父授权/父子记录/argv/错误与测试矩阵，准备独立任务清单 | 按当前授权提交契约并快进同步，核验已跟踪的 F1 基线 |
| F2：最小安全闭环 | 已包含与快进路径、双工作树检查、merge 后新清理快照、部分成功 | 对应有效单元/Fixture/CLI 测试通过，仍不宣称支持普通分叉 |
| F3：普通合并扩展 | 按第 5.3.1 节实现已获授权的六项契约决定 | 新增矩阵验证通过后进入 F4 全量与二进制验收 |
| F4：本地主干已集成 | JSON/恢复/兼容回归、双 Git 全量、Windows 重建与独立 smoke | 已有验收证据，H2 封板复核以最终验证报告为准 |

- **[Proposal]** 复用现有包：CLI 解析/输出，Core 提供事实，Safety 负责新许可与编排，Git Adapter 提供目标 Worktree 写端口，Storage 保存可追溯记录。无需预建新 Package、MCP 或 Skills。
- **[Proposal]** 后续预计涉及 internal/cli、core 端口、safety、gitcli、storage、schemas 及 tests/fixtures；具体新增文件和接口在 F1 冻结，不在本步修改。
- **[Confirmed]** 复用 `codex/p1-protected-finish` 的现有工作树。从 `b5ab370` 快进到 `main` 上单独提交的 F1 契约基线，核验 `FINISH_CONTRACT.md` 已跟踪且开发工作树干净。
- **[Proposal]** 一个写入 Agent 负责该功能 Worktree；其他 Agent 仅只读审查。按子阶段测试和审核，避免多个 Worktree 并行修改共享接口。

### 9.1 F1 契约任务与评审产物

以下为 **[Proposal，文档任务]**，不表示对应代码已存在：

| Task ID | 目标/依赖 | 文档产物与审核标准 |
|---|---|---|
| F1-SEM | 用户 F0 方向 → preview/执行语义 | 第 3.1 节区分历史事实、计划、执行资格、实际结果和外部测试责任；FIN-21～23/30 |
| F1-POLICY | F1-SEM → 两端保护 | 第 4.1/5.3 节规定 Target ignored、rerere、快进配置、hooks 和 helper 策略。FIN-24～30/40～43/46 |
| F1-AUTH | F1-SEM → 同一锁域与父消费 | 第 5/6.1 节定义 lease/grant、父子绑定次序、失效与崩溃；FIN-31～39 |
| F1-DATA | F1-AUTH → 记录/输出 | 第 7 节规定父模型、命名空间、不可变计划、父查询兼容与错误映射。FIN-19/38/44 |
| F1-TEST | 前四项 → 可重复验收 | 第 5.4 节规定候选预算。第 8 节列出 51 组分阶段验收场景，留待独立 Fixture 运行 |
| F1-GATE | 审核通过 → 基线核验 | 已补记现有工作树的创建授权。按授权提交并同步契约，核验跟踪状态。F2 编码仍须单独授权 |

### 9.2 F2 任务拆分记录

以下保留 F1 形成的 **[Proposal，未授权执行]** 历史任务拆分。F2 后续另获执行授权，F4 的实际完成状态见本节上表。

| Task ID | 依赖与影响模块 | 目标、输入/输出与验收 |
|---|---|---|
| F2-FACTS | F1 通过审核；core/gitcli/safety | 固定仓库/两端/模式 → 完整 Target 事实、只读计划与两端保护结果；preview 持久化留给后续父记录/CLI 接线；FIN-06～09/18/22～27 |
| F2-LEASE | F2-FACTS；storage/safety 与既有 Manager 测试 | 独立父记录、单锁 lease、受控包内复用。持久化合格预览前必须在锁内重新采集并比较 Source 和 Target 的登记、端点和文件证据。旧公开命令确认/加锁不变。FIN-12～14/31～39 与旧 cleanup/recovery 回归 |
| F2-FF | F2-LEASE；gitcli/core port | 受控 Target Worktree 和固定 Source OID → 已包含/FF 后验事实。验证 Git 调用及配置策略。FIN-01～03/15～17/29～30/40～43/46 |
| F2-FLOW | F2-FF；safety/storage | 父确认 → merge 后新子快照、绑定/grant、Target 末轮约束、正常清理与有限恢复；故障矩阵全部适用路径真实通过 |
| F2-CLI | F2-FLOW；cli/schemas/tests/fixtures | 两条命令、父查询、部分完成语义和预算验证。FIN-44/45/47、双 Git 完整回归、重新构建和独立 CLI smoke |

**[Proposal，接口边界]** Safety 接收已登记的 Target Worktree、固定 Source/TargetBefore OID、仓库身份与只读策略事实，负责是否放行及后验判定。Git Adapter 的窄写端口只接受该 Target 与固定 Source OID，返回类型化执行结果。锁所有权与子清理授权由 Safety 包内方法使用。Storage 维护父记录和同仓库锁，CLI 负责参数与公开输出。文件名和 Go 方法签名按这些依赖边界在 F2 内定稿。

## 10. 需要确认的决策

下列 F2 前待决事项保留原有标记。候选实现和测试结果不改变用户确认状态。

**[Confirmed]** A 先行、B 最终验收。采用 `finish preview/execute` 和唯一已检出的 Target，项目测试由外部负责。省略 `--merge-mode` 时默认为 `ff-only`，普通 Merge Commit 须显式选择。其余 F2 前待决事项不影响提交 F1 文档基线。

1. **[Open Question，F2 前]** 是否采纳本轮 preview 语义和 F2 暂无 `finish execute --dry-run` 的参数提案。
2. **[Open Question，F2 前]** 是否采纳 Target ignored 严格 T1、双端复检与晚期 Target 约束；是否接受 main 常见 ignored 构建/测试产物也会阻断的体验。
3. **[Open Question，F2 前]** 是否采纳第 5.3 节的快进配置、hooks/helper、rerere 和 autostash 策略。对应行为由双 Git Fixture 验收。
4. **[Open Question，F2 前]** 是否采纳单锁贯穿、一次性包内父授权、父子绑定/中断矩阵，以及有类型父记录的隔离命名空间。
5. **[Open Question，F2 前]** 是否采纳 v1 的父查询分派、退出 7、初始预算和类型化接口边界。预算先按第 5.4 节验证，再据测量决定发布值。
6. **[Confirmed]** F2 Journal 回归通过，用户在两轮契约收尾后授权 F3 编码。第 5.3.1 节明确 argv 与模式、属性与驱动、身份签名与 hooks、冲突退出 8 与后续限制、成功后验、测试与交付六项决定。FIN-05、FIN-48 和 FIN-50 纳入恢复门禁和 Git 配置补验。

现有分支和工作树的创建授权及 F1 基线沿用第 1 节记录。

## 参考

- 当前功能与限制：README.md、TASK.md、PROJECT_CONTEXT.md、CLI_CONTRACT.md。
- 需求与依赖方向：PRD.md、ARCHITECTURE.md、AI_RULES.md。
- 关键复用与限制：internal/core/merge.go、internal/safety/preview.go、validate.go、cleanup.go、recovery.go、internal/gitcli/write.go、internal/storage/journal.go、internal/cli/json.go。
- [Git 官方 merge 文档](https://git-scm.com/docs/git-merge)：ff-only、冲突、合并前本地修改、ignored 覆盖行为与 hooks/配置相关边界。本轮已在线核对；不以文档替代具体 Git 版本的 Fixture 测试。
- [Git 官方 rerere 文档](https://git-scm.com/docs/git-rerere)、[Git 配置文档](https://git-scm.com/docs/git-config)：自动复用与自动索引更新的区别、rr-cache 的默认启用边界。F1 已在线核对，具体 argv/行为仍待两版 Git Fixture 证明。
