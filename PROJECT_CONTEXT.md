# Worktree Guardian 项目上下文

> Protected Finish F4 已通过本地合并提交 `3b47d4b` 进入 `main`。H2 同步主干文档。H2 的 Windows CLI 构建、106 条独立 smoke 和复核状态以最终验证报告为准。当前等待封板复核，本地 Tag、推送和公开发布尚未执行。写操作实测限于 Windows build 22631、AMD64、固定本地 NTFS。macOS/Linux 未实机测试，写入口关闭。
>
> P0.1～P0.4 和 F4 合并前候选为历史记录。主干与 H2 证据见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

## 项目定位

**[Confirmed]** Worktree Guardian 是一个轻量、面向 AI Coding Agent 的 Git Worktree 生命周期管理 CLI。它帮助开发者识别 Worktree、检查 Git 和文件状态、分析分支、验证合并证据、预览并执行受保护的单个 Worktree 清理，并按 Operation ID 对已经安全清理的 Worktree 进行有限恢复。

**[Confirmed]** 产品首先作为可以独立运行的本地 CLI 提供。核心 Git 操作和安全判断由确定性代码完成，不依赖 LLM、云服务或 MCP。

技术决策记录见 [DECISIONS.md](DECISIONS.md)，P0.1 候选接口/算法/Fixture 契约见 [P0.1-CONTRACT.md](P0.1-CONTRACT.md)。候选契约与文档同步本身不代表技术方案已获批准。

## 产品原则

- **[Confirmed] CLI First**。CLI 是首要交付形态。
- **[Confirmed] Local First**。核心能力在用户本地 Git 环境中运行。
- **[Confirmed] Deterministic Core**。安全资格、提交关系和文件状态由可重复的规则判断。
- **[Confirmed] Safety First**。危险操作默认先预览，执行前重新检查并要求确认。
- **[Confirmed] Agent Ready**。机器输出、错误原因和退出码需要形成稳定契约。
- **[Confirmed] Modular Architecture**。CLI、Core、Safety、Git Adapter、Storage 和后续 Integration Layer 解耦。
- **[Confirmed] Lightweight**。MVP 保持单 Worktree、有限恢复和必要的审计能力。

## 已确认技术方向与规划基线

- **[Confirmed] 开发语言与启动基线**。使用 Go，开发工具链为 Go `1.27.5` Windows AMD64；Module 为 `github.com/WEIJIA1220/Git-worktree-workflow`；P0.1 优先标准库 `flag`、`testing`、`os/exec`，暂不引入第三方 Go 依赖。包内具体文件及构建发布方式仍待对应任务验证。
- **[Confirmed] 产品形态**。独立运行的 CLI。
- **[Confirmed] Git 调用**。通过 Git CLI Adapter 调用系统 Git 可执行程序。Core 通过端口或类型化接口使用适配器。
- **[Confirmed] 恢复机制**。采用方案 B。清理操作使用 Operation ID 关联的 Backup Ref 保留恢复所需的 Commit。原分支不存在时，恢复可以在显式授权边界内从 Backup Ref 重建。原分支存在但已经指向其他 Commit 时拒绝覆盖。
- **[Confirmed] 开发环境**。Windows。
- **[Confirmed] 目标平台**。Windows、macOS 和 Linux。只有通过安全测试矩阵的平台才开放清理和恢复。未验证的平台只能提供只读能力，或明确拒绝危险操作。
- **[Confirmed] Agent 集成**。MCP Server、MCP Tools 和 Skills 在核心 CLI 稳定后作为 Integration Layer 接入，不是 MVP 前置条件。
- **[Confirmed] MVP 里程碑**。P0.1 只读检查，P0.2 清理预览与 Operation Journal 和 JSON Output，P0.3 单个 Worktree 安全清理，P0.4 有限恢复。四个里程碑全部通过才算 P0 完成。

## MVP 保护边界

- **[Confirmed]** 每次只处理一个已经被 Git 登记且满足安全条件的关联 Worktree。
- **[Confirmed]** 清理前检查已提交基线、已修改文件、暂存区、未跟踪文件、Git 忽略文件、子模块和 Worktree 锁定状态。
- **[Confirmed]** 清理预览记录 Operation ID。执行前重新检查。任何关键状态变化都会使预览失效。
- **[Confirmed]** 只有 `VERIFIED` 合并结果可以进入清理资格路径。`NOT_MERGED` 和 `INCONCLUSIVE` 都阻止清理。
- **[Confirmed]** 恢复只承诺原始 Worktree 路径、本地分支名称、对应 Git Commit 和仓库关联信息。
- **[Confirmed]** 不恢复未提交修改、暂存修改、未跟踪文件、Git 忽略文件、子模块工作目录内容或完整本地环境。
- **[Confirmed]** 不自动删除本地分支或远程分支，也不支持批量强制清理。
- **[Confirmed]** 产品操作和测试一律禁止 `git worktree remove --force` 及等效 `-f`，不得失败后强制重试。

## 架构不变量

- CLI 负责参数解析、交互确认和输出编排，不承载 Git 安全判断。
- Core 负责 RD/WM/BA/MV 的 Git 事实和分析，拥有抽象 GitPort；不决定清理许可，不依赖 CLI、Safety、具体 Adapter、Storage 或 LLM。
- Safety 负责清理资格、Snapshot Validation、Cleanup Authorization、安全策略和并发控制，消费 Core 事实，Core 不反向依赖 Safety。
- Recovery 组合 Core、Safety、Git Adapter 和 Storage；恢复写操作不能绕过 Safety。
- Git CLI Adapter 负责系统 Git 进程的参数化调用、退出码、stderr、超时和机器格式解析。
- Storage 负责 Operation Journal、预览快照和恢复元数据的持久化。
- P0.3 移除前必须持久化必要 Journal/恢复依据并实际建立、校验 Backup Ref，P0.4 消费它们恢复；精确创建时点、最终复检顺序和崩溃状态矩阵后置到 P0.3 设计。
- 未来 Integration Layer 只能复用 Core、Safety、Storage 和 Output 契约，不能绕过安全策略。
- P0.1 串行 RD → WM → BA → MV，仅元数据、内部结构化结果及 list/inspect/verify 文本；不扫描修改/暂存/未跟踪/ignored/Hidden Index/子模块，不写 Journal/Backup Ref，不提供正式 JSON、reason code、稳定公开退出码，也不输出清理许可。
- P0.2 增加初始文件扫描、预览、Operation ID/Journal 和公开机器契约；P0.3 补全移除前全量扫描、身份复检和提交保护；P0.4 实现方案 B 恢复。P0.1 不依赖后续模块，不预建空 Package。
- P0 对 ignored 文件严格拒绝清理，提供路径、数量和手动检查建议；P1 再评估白名单。

## 当前项目状态

P0.1～P0.4 已完成并集成到主干。Protected Finish 的快进、普通合并与冲突处理已随 F4 集成。H2 复核和发布授权状态见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

历史 P0 集成记录包括 RD `5e4ffce`、WM `2609c6a`、BA `65600d8`、MV `28587a3`、清理预览 `78ded0a`、安全清理 `3bb7795` 和有限恢复 `ff30e24`；P0.4 在独立恢复 Worktree 完成后集成。全部历史开发 Worktree 保留，不 Push、不公开发布，未对真实项目执行产品清理。P0.1 双 Git 全量各 427 条 RUN 是当时的历史结果，不能代替新增 Safety/Storage/Recovery 后的最终回归。

当前实际模块为 cmd/wtg、cli、core、gitcli、safety、storage、localfs 和独立 tests/fixtures。Core 事实读取不依赖 Safety/Storage；RecoveryManager 位于 Safety，复用 Core、Git Adapter 和 Journal，不绕过安全条件。未来 MCP/Skills 尚未开发。

BA 的单轮 Source 根发现复用保留全部完整 Inspect、邻树、端点和历史复检，不跨轮缓存可变 Git 事实。NOT_MERGED 的明确历史必要条件已确认，历史包含与最终内容保留分开；内容保留始终 NOT_EVALUATED。

未认证的平台拒绝 Protected Finish、清理与恢复写操作。外部写入、断电、同权限恶意篡改及完整 Journal 后缀丢失不具备原子或绝对检测保证。

## 实施选择与持续开放的技术决策

以下实施细节作为 `[Proposal，当前实施选择]` 已实现和测试，不追认为用户逐项 Confirmed 的技术决策。已确认的产品边界仍以 DECISIONS/PRD 为准。

- **[Proposal，当前实施选择]** 逐方法 Git 能力检查、严格机器解析、危险/未知 GIT_* 剥离、结构化 argv、单命令 10 秒和只读分析 30 秒；保留正常配置/ignore，不执行 helper 来证明文件安全。
- **[Proposal，当前实施选择]** 文件状态采用原始字节与本地提交对象核验，严格拒绝 ignored、隐藏索引、子模块、转换属性、reparse/符号路径、命名流和外部对象存储。不把 Git clean 当作无数据丢失证明。
- **[Proposal，当前实施选择]** 随机 128 位 Operation ID、CommonGitDir/wtg/operations 的独占世代摘要链 Journal、15 分钟预览与永久失效、Guardian 独占锁。无 PID/年龄抢占；摘要链不能检测完整后缀丢失，保留日志和 Ref。
- **[Proposal，当前实施选择]** 正式 v1 JSON、reason code、退出码、确认参数与恢复写入顺序见 CLI_CONTRACT.md / schemas/output-v1.schema.json。清理前创建并核验 refs/wtg/backup/<id>；恢复使用 --confirm ID，缺分支另需 --rebuild-branch。结果不明不自动回滚或重放。
- **[Confirmed]** bare-common Linked 的 RD Discover 采用方案 A，返回 BARE_COMMON；直接 bare 根拒绝，WM list/inspect 返回 UNSUPPORTED_REPOSITORY_LAYOUT，BA 透传。**[Open Question]** 未来管理登记表示与范围扩展。
- **[Open Question]** 最低 Git 正式兼容承诺。Git2.48.0 仍为测试基线 Proposal，本轮实际版本为 2.48.1.windows.1 与 2.55.0.windows.3，不以版本号代替能力检查。
- **[Open Question]** 扩展 OS/CPU/文件系统、长路径与复杂转换支持的安全认证；当前写 gate 仅 Windows build22631 AMD64、固定本地 NTFS。
- **[Open Question]** 公开发布、签名和分发流程；Journal/Backup Ref 保留、GC、人工清除、故障状态处理和仓库迁移。
- **[Open Question]** 性能目标与规模矩阵；当前保护链可能数十秒至数分钟，PRD 候选 2 秒/P95 目标未达到，不降低安全门槛。
- **[Open Question]** 后续 MCP 传输、授权、工具命名与 Skills 分发；均不属于本次 MVP。
