# Worktree Guardian 产品需求文档

> 文档状态：产品定义草案，待审核  
> 产品阶段：从 0 到 1  
> 版本：0.1  
> 标签说明：`[Confirmed]` 表示已确认的背景、目标和边界，`[Proposal]` 表示供评审的产品或技术建议，`[Open Question]` 表示待决事项。场景步骤、候选参数、表格和验收用例沿用所属小节的标签，未另行标记时均为 `[Proposal]`。所有功能均待实现。

已确认技术方向见 [DECISIONS.md](DECISIONS.md)，P0.1 候选技术契约见 [P0.1-CONTRACT.md](P0.1-CONTRACT.md)。本次仅同步既有需求与阶段边界；契约内 Proposal 不因文档同步而自动获准。PRD 保留 15 章组织。

## 1. Product Introduction

### 产品介绍

**[Confirmed]** Worktree Guardian 是一个轻量、面向 AI Agent 的 Git Worktree 生命周期管理命令行工具。它面向本地 Git 仓库，帮助开发者识别 Worktree、检查状态、分析分支、验证合并证据、预览和执行受保护的单个 Worktree 清理，并在清理后有限恢复。

**[Confirmed]** 产品以独立 CLI 为首要交付形态。AI 模型不是核心 Git 操作和安全判断的必要依赖。

**[Confirmed]** 在核心 CLI 与机器输出契约稳定后，再通过 Integration Layer 为 Codex、Claude Code 等 AI Coding Agent 提供 MCP 和 Skills 调用方式，不作为 MVP 前置条件。

**[Confirmed]** MVP 的安全清理只移除符合安全条件的一个 Git 管理 Worktree，并保存恢复其 Git 身份所需的信息。MVP 不删除本地分支或远程分支。恢复功能只重建 Worktree，不恢复被忽略或未纳入 Git 的本地文件及环境。

### 产品定位

**[Confirmed]** 英文暂定定位为 *A Lightweight, Agent-Ready Git Worktree Lifecycle Management CLI*。中文定位为“一个轻量级、面向 AI Agent 的 Git Worktree 生命周期管理命令行工具”。

**[Proposal]** 产品不是完整 Git 客户端，也不负责创建 PR、触发远程合并、修改远程分支或替代 Git 的底层版本控制能力。它为 Worktree 生命周期操作提供确定性检查、明确边界和可追溯结果。

### 产品愿景

**[Confirmed]** 让开发者和 AI Agent 能够以可检查、可重复、可追溯的方式管理 Git Worktree 生命周期，降低并行开发后的人工清理成本与误操作风险。

### 核心价值

- **[Proposal] 安全判断可解释。** 对每个清理候选项说明工作树、分支、提交、目标分支、文件状态和合并判断依据。
- **[Confirmed] 以本地 Git 状态为准。** 核心检查在本地执行，不要求云端服务或模型访问。
- **[Confirmed] 危险动作有边界。** 默认预览，执行前再次检查，保留可恢复提交，并分别处理 Worktree、分支和远程分支。
- **[Proposal] 对 Agent 可调用。** CLI 的机器输出和错误结果保持稳定、结构化，并带有可供调用方判断的退出状态。
- **[Confirmed] 有限恢复。** 可按 Operation ID 在原路径重新创建属于原仓库的 Worktree，检出记录的本地分支和 Commit。

## 2. Problem Statement

### 用户遇到的具体问题

**[Confirmed]** 使用 Codex 等 AI Coding Agent 并行开发时，开发者可能创建多个 Worktree，每个工作树对应不同分支。分支合并后，旧 Worktree 会留在本地。用户需要逐一确认分支是否合并、工作区是否有未保存内容、哪些工作树可以安全清理，以及清理后能否找回。

**[Confirmed]** 当 Agent 或其他进程仍在工作时，目录可能存在暂存修改、未提交修改、未跟踪文件、Git 忽略文件、子模块内容或锁定状态。仅凭分支名称、目录名或用户印象判断“已合并”不足以安全删除。

### 现有 Git Worktree 管理方式的不足

- **[Confirmed]** Git 提供 Worktree 的底层管理能力，但用户仍需自行组合状态检查、分支比较、目录清理和失败恢复步骤。
- **[Confirmed]** 不同合并策略留下的提交图不同。提交历史包含关系无法证明目标分支最终仍保留了相同代码内容。
- **[Proposal]** 手工执行多个 Git 命令容易遗漏被忽略文件、共享分支占用和 Worktree 锁定等状态，也难以将某次预览和之后的执行绑定起来。
- **[Proposal]** 直接移除目录可能丢失 Git 无法重建的本地状态。日志若保存在待删除的 Worktree 内，也无法可靠承担清理后的恢复索引。

### 产品需要解决的问题

1. **[Confirmed]** 在仓库和 Worktree 之间建立可靠关联，识别当前工作树、关联工作树、分支、HEAD、锁定和文件状态。
2. **[Confirmed]** 为分支与目标提交提供有明确边界的三态合并验证，不能证明时返回不确定。
3. **[Confirmed]** 以 Operation ID 记录清理预览，执行前重新检查，任何关键状态变化都使预览失效。
4. **[Confirmed]** 只允许符合所有安全条件的单个关联 Worktree 清理，并保留足以有限恢复的提交和元数据。
5. **[Confirmed]** 让人和 Agent 都能够检查结果、错误原因和操作记录。

## 3. Target Users

### 个人开发者

**[Confirmed]** 使用 Git Worktree 管理多个功能分支的开发者。他们需要快速查看工作树状态，并在确认安全后清理已完成的工作目录。

### 使用 AI Coding Agent 的开发者

**[Confirmed]** 使用 Codex、Claude Code 或其他 AI Coding Agent 创建多个 Worktree 并行执行任务的开发者。他们希望 Agent 能读取结构化信息并发起受约束操作，同时由确定性代码执行安全判断。

### 使用 Worktree 并行开发的团队

**[Confirmed]** 将 Git Worktree 用于并行任务或隔离工作流的小型团队。团队希望减少遗留目录和误清理风险，并获得一致的本地操作记录。

**[Open Question]** MVP 的交互和文档是否需要明确支持团队策略、多人共享环境或仅支持单机本地使用。

## 4. Core User Scenarios

### 场景 A：盘点当前仓库的 Worktree

**[Confirmed] P0.1 边界：** `wtg list` 只读取 Worktree 元数据，不扫描工作区文件。

1. 用户在仓库或 Linked Worktree 入口调用 list，CLI 定位 Common Git Directory。
2. 读取 Git 登记清单，输出路径、HEAD/分支、Main/Linked/Current、Locked/Prunable 和登记可用性。
3. 不可读或不完整项明确保留诊断，不能静默省略或把未知标记为正常。
4. 显示“文件状态未扫描；清理资格未评估”。Prunable 仅供诊断，不自动 prune，不生成可执行预览。

**[Proposal] 验收目标：** 可区分元数据角色、锁定和不可用登记；不会把 list 输出解释为文件干净或允许清理。

### 场景 B：检查一个候选工作树

**[Confirmed] P0.1 边界：** `wtg inspect` 仅检查仓库、Gitdir/common-dir、路径关联、HEAD、分支、登记和锁定等元数据。

1. 用户精确选择本仓库登记的 Worktree 路径。
2. 展示仓库/Worktree 身份观测材料、实际 Gitdir、`.git` 入口及关联、登记、HEAD/分支和检查完整性。
3. 不因元数据正常或合并 VERIFIED 输出“干净”“无 ignored”或“可清理”。

**[Confirmed] P0.2 起：** 在清理预览中增加修改、暂存、未跟踪、ignored、Hidden Index 和子模块扫描，以及逐项阻止原因。P0.1 不承担这些安全扫描。

**[Proposal] 验收目标：** 用户能分辨“元数据检查完成”与“文件安全条件已检查”，阶段输出不能混淆。

### 场景 C：验证候选分支是否合并

1. 用户指定候选 Worktree 和一个本地可解析的目标分支或 Commit。
2. CLI 根据提交祖先关系返回 `VERIFIED`、`NOT_MERGED` 或 `INCONCLUSIVE`。
3. CLI 同时说明结论涉及提交历史包含关系，最终代码内容是否仍保留不在该结论的承诺范围内。
4. 只有 `VERIFIED` 可以进入清理预览的合格路径。

### 场景 D：预览并清理单个安全 Worktree

1. 用户选择一个已登记的关联 Worktree 和一个独立的本地目标分支，例如 `feature/login` 对 `main`。预览固定这两个分支当时的完整 Commit ID。
2. CLI 分配 Operation ID，并记录仓库身份、Worktree 路径、分支、HEAD Commit、目标 Commit、文件状态、锁定和子模块状态、合并结果及预览时间。
3. 用户核对目标、原路径和恢复范围，引用同一 Operation ID 显式确认执行。
4. CLI 对当前状态重新检查。若有文件、分支、HEAD、目标 Commit、锁定、子模块或仓库关联变化，CLI 使预览失效并拒绝清理。
5. 移除前必须持久化必要 Journal/恢复依据、建立并校验 Backup Ref，并完成全量状态与身份复检。经普通 Git 移除后核实结果。精确创建时点、最终复检顺序和崩溃状态矩阵在 P0.3 决定，不在本轮冻结。
6. CLI 不删除本地分支或远程分支，不批量处理其他工作树。

### 场景 E：恢复已安全清理的 Worktree

1. 用户使用清理操作对应的 Operation ID 请求恢复。
2. CLI 校验仓库身份、日志、备份引用、原路径和原分支的当前状态。
3. 原路径可用、原分支仍指向记录的 Commit 且未在其他 Worktree 检出时，CLI 在原路径重新检出该分支，并核对仓库和 HEAD。
4. 原分支不存在时，必须经显式授权，才从对应 Backup Ref 重建同名本地分支。
5. 原路径被占用、原分支存在但已移动、分支在别处检出、仓库不匹配或提交不可用时拒绝覆盖，保留恢复依据。

**[Confirmed] 恢复分支策略采用方案 B：** 正常路径优先复用仍存在且未移动、未被占用的原分支；分支已删除的路径只能显式授权重建。不得重置已有分支或抢占检出。方案 A（只复用未移动原分支）不再是待选择方向。Backup Ref 在分支后来被外部删除时保留提交可达性；它并非本地文件备份。

**[Open Question]** 显式重建授权的参数/交互及 Backup Ref 生命周期在 P0.4 细化。

**[Confirmed] 恢复范围：** MVP 恢复原始 Worktree 路径、本地分支名称、对应 Git Commit 和仓库关联信息。

**[Confirmed] 不在恢复承诺内：** 未提交修改、暂存区修改、未跟踪文件、Git 忽略文件、子模块工作目录内容以及完整本地开发环境。

## 5. Product Goals and Non-Goals

### Product Goals

- **[Confirmed]** 作为独立、轻量的本地优先 CLI 管理 Git Worktree 生命周期。
- **[Confirmed]** 使用确定性 Git 状态和提交图判断为安全操作提供依据，不要求 LLM 参与决策。
- **[Confirmed]** 清理前检查已提交基线、修改、暂存、未跟踪、忽略文件、子模块和 Worktree 锁定状态。
- **[Confirmed]** 通过基于 Operation ID 的预览、二次验证、操作日志和有限恢复降低误操作影响。
- **[Confirmed]** 从 P0.2 建立正式版本化 JSON Schema、reason code、稳定公开退出码和 Agent 接口；P0.1 仅内部结构化结果与文本。
- **[Confirmed]** Windows 为开发环境，Windows、macOS、Linux 为目标平台；仅经对应平台安全测试后开放清理/恢复。具体发布矩阵尚未确认，目标不代表已验证支持。
- **[Confirmed]** MVP 每次只清理一个已登记、通过全部安全检查的关联 Worktree。合并验证必须达到 `VERIFIED`。

### Non-Goals

- **[Confirmed]** MVP 不恢复未提交修改、未跟踪文件、忽略文件或完整本地环境。
- **[Confirmed]** MVP 不自动删除本地分支或远程分支。
- **[Confirmed]** MVP 不支持批量强制清理；任何产品操作或测试均不使用 `git worktree remove --force` 或等效 `-f`，不以强制重试绕过 Git 拒绝。
- **[Confirmed]** MVP 不要求 MCP Server 或 Skills 才能运行。
- **[Proposal]** MVP 不执行远程 fetch、push、PR 管理、远程合并或远程分支清理。
- **[Proposal]** MVP 不声称 `VERIFIED` 可以证明目标分支最终代码内容仍保留，也不替代代码审查或测试。
- **[Proposal]** MVP 不解决跨设备同步操作日志或团队集中策略管理。

## 6. Product Architecture Overview

**[Confirmed]** 开发语言 Go，系统 Git 通过 Git CLI Adapter 调用。下列职责边界已确认，不锁定具体库、框架或每层独立 Package。

### CLI Layer

**[Confirmed]** 负责命令解析、参数校验、交互确认和输出编排；P0.1 输出文本，P0.2 起映射正式 JSON/reason code/公开退出码。CLI 不自行判断清理资格。

### Core Layer

**[Confirmed]** 负责 Repository Discovery、Worktree Information、Branch Analyzer、Merge Verifier，仅获取和组织 Git 事实与分析结果；拥有 Git Port，不承担删除授权。不依赖 CLI、Safety、具体 Adapter 或 LLM。

### Safety Layer

**[Confirmed]** 负责 Cleanup Eligibility、Snapshot Validation、Cleanup Authorization、安全策略和并发控制。消费 Core 事实，组织初始扫描、预览复检与最终安全判断；Core 不反向依赖 Safety。

### Git CLI Adapter

**[Confirmed]** 实现 Core 所需的 Git Port，负责系统 Git 进程调用与事实解析，不直接承担产品安全决策。Git 写入能力在后续阶段新增，不提前进入 P0.1 只读 Port。

### Storage Layer

**[Confirmed]** 负责 Operation ID、Operation Journal、快照与备份元数据持久化，位于被清理 Worktree 之外；Backup Ref 的实际 Git 操作由 Adapter 执行。**[Open Question]** 存储位置、格式与更新策略待 P0.2 设计。

### Recovery

**[Confirmed]** 按 Operation ID 组合 Core、Safety、Git Adapter 和 Storage 完成有限重建；必须经过 Safety，不能自行覆盖分支或路径。

### Integration Layer

**[Confirmed]** CLI 稳定后提供 MCP/Skills，复用同一受保护的 Core/Safety 用例，不绕过安全边界，不是 MVP 前置条件。

### 关键数据流

**[Confirmed]** P0.1 读取元数据和提交图后输出领域结果/文本；P0.2 增加完整初始文件扫描，由 Safety 判定、Storage 保存预览与 Operation ID；P0.3 执行前复检并确认，移除前 Journal/Backup Ref 恢复依据必须就绪，普通移除后核实并记录；P0.4 使用这些依据，经 Safety 执行方案 B 恢复。

**[Open Question]** P0.3 的 Backup Ref 精确创建时点、最终复检顺序、Guardian 锁和崩溃状态矩阵后续细化。P0.1 不预建 Safety/Storage/Recovery 空包或依赖它们。

## 7. Functional Requirements

以下均为待实现的需求；已确认边界与候选实施细节分开标注。验收使用独立临时 Git Fixture，不在用户真实仓库进行破坏性测试。Go 与系统 Git Adapter 已确认，具体工具链/接口仍待审核。

### 7.1 Repository Discovery

**功能目标**  
**[Proposal]** 从当前目录或显式给定路径识别 Git 仓库、公共 Git 目录、当前 Worktree 及其关联 Worktree。

**输入**  
**[Proposal]** 当前目录、可选仓库路径、可选 Worktree 路径。

**输出**  
**[Proposal]** 仓库身份、仓库根目录、公共 Git 目录、当前工作树身份、发现结果和结构化错误。

**核心行为**

- **[Proposal]** 识别普通仓库、Linked Worktree 与公共 Git 目录关联；不能仅凭 `.git` 为文件认定 Linked，应覆盖 separate-git-dir 主工作树。
- **[Confirmed]** 路径不能单独作为身份。需记录原始/规范路径、实际 Gitdir/common-dir、`.git` 类型与关联内容、登记状态、HEAD/分支、Main/Linked/Locked/Prunable 和平台可用目录身份。
- **[Proposal]** RepositoryIdentity 是观测材料，不是永久 UUID；移动/替换后须重新检查，不承诺 P0.1 已实现最终防替换或消除 TOCTOU。RD 可以先返回部分当前记录，WM 再丰富完整登记/关联。
- **[Proposal]** 只读取本地已存在的仓库和引用，不因检查自动 fetch。
- **[Confirmed]** 直接从 bare 管理根进入不作为普通 Worktree 支持，返回明确错误。**[Proposal]** 优先支持从其 Linked Worktree 入口进行只读 list/inspect/verify，标明公共仓库为 bare，bare 管理登记为 `BARE_ADMIN`，不是普通 Main Worktree。**[Open Question]** 是否采纳该 Linked 只读范围待审核，清理/恢复范围另行决定；若拒绝该布局，使用独立 `UNSUPPORTED_REPOSITORY_LAYOUT`，不误报 Linked 入口本身为 `UNSUPPORTED_BARE`。
- **[Proposal]** 仓库外、路径不存在/无权限或元数据损坏时返回可解释结果。

**异常情况**

- **[Proposal]** 路径不是仓库、路径位于另一个 Worktree 内、符号链接或 Windows reparse point 解析不一致、仓库路径移动、公共 Git 目录不可访问。
- **[Proposal]** Git 不可执行或必要能力缺失时分类报错。Capabilities 按功能三态探测，缺 ancestry 不一概禁用发现/列表。Git 2.48.0 仅为核验 no-lazy-fetch 的非阻塞测试基线建议；版本最终值待审核，不能作为唯一 gate。
- **[Proposal]** 新仓库无首提交仍可盘点，HEAD 标为 unborn；verify 无 Source Commit 时返回检查错误，清理不可执行。

**验收标准**

- 从主工作树和 linked Worktree 的任一目录运行发现，都返回相同仓库身份和一致的关联工作树清单。
- 无效路径与直接 bare 管理入口返回结构化错误；bare-common Linked 的待审支持与直接 bare 错误分开验证。
- 发现过程不创建、删除或改写分支和 Worktree。

### 7.2 Worktree Manager

**功能目标**  
**[Proposal]** 枚举和检查 Git 已注册的 Worktree，提供路径、分支、HEAD、主工作树、锁定和 Git 管理状态。

**输入**  
**[Proposal]** 仓库身份、可选精确 Worktree 路径或标识。**[Confirmed]** P0.1 无文件状态扫描选项；P0.2 初始扫描和 P0.3 最终复检供 Safety 消费。

**输出**  
**[Proposal]** Worktree 清单或单个工作树快照，包括注册路径、分支或 detached HEAD、Commit、主工作树标记、锁定标记和可用状态。

**核心行为**

- **[Proposal]** 以 Git Worktree 元数据为登记事实，不通过目录命名猜测登记关系。
- **[Proposal]** 标明当前/主/Linked 角色、锁定、Prunable、登记完整性和不可用条目；未知角色/锁定不能以 false 冒充，整体解析失败不能用部分列表冒充完整成功。
- **[Confirmed]** Prunable 仅展示诊断，不生成可执行清理预览，不自动 prune。
- **[Confirmed]** 任何锁定 Worktree 均默认不允许清理。
- **[Proposal]** 只允许清理一个已登记、非当前且非主工作树的 linked Worktree。

**异常情况**

- **[Proposal]** 注册路径已丢失、登记元数据标记 prunable、分支已被另一个工作树检出、HEAD 无法解析、并发 Git 操作导致枚举不一致。

**验收标准**

- 有锁定标记的工作树始终显示锁定状态并被清理分析拒绝。
- 主工作树、当前执行 CLI 的工作树、Prunable、未注册目录和状态不可读的工作树均不能创建有效清理执行预览；P0.1 不创建任何预览。
- 工作树登记状态不完整时，清单明确给出检查失败原因。

### 7.3 Branch Analyzer

**功能目标**  
**[Proposal]** 提供候选 Worktree 分支与本地目标引用之间的可解释提交图关系。

**输入**  
**[Proposal]** Worktree HEAD、可选本地分支、目标分支或完整 Commit ID。只读验证可以接受显式 Commit ID。执行性清理预览必须指定与源分支不同的、可重新解析的本地目标分支。
Source 固定为选中 Worktree 的 HEAD，本地源分支名称是该记录的关联事实，不允许用其他 Worktree 的 HEAD 替代；显式 Commit 输入用于只读 Target。

**输出**  
**[Proposal]** 分支是否存在、是否 detached、目标是否可解析、ahead/behind 或祖先关系、共享检出情况和 HEAD Commit。

**核心行为**

- **[Proposal]** 比较固定的本地提交，不隐式更新远程引用；Source HEAD 在选中 Worktree scope 解析，不能使用 Adapter 所在 Worktree 的 HEAD。ahead/behind 不完整时为未知，不能伪造 0/0 或用计数推出三态。
- **[Proposal]** BA 只先提供端点/历史限制事实，不强制全历史闭包再交 MV，避免阻断可读相等端点或已成立的正向祖先证明。
- **[Proposal]** 在预览中同时记录两个分支的规范引用名和完整 Commit ID，执行时重新解析两个引用，比较名称和提交。两个不同的分支可以指向同一 Commit。
- **[Proposal]** 展示分支被哪些 Worktree 检出，以及相对目标的提交关系。分支删除属于独立操作。

**异常情况**

- **[Proposal]** 无分支的 detached HEAD、目标引用不存在、浅克隆或提交对象缺失导致关系无法证明、引用在预览后移动。MVP 不为 detached HEAD 创建可执行清理预览，因为有限恢复承诺要求原本地分支。

**验收标准**

- 分支名和 Commit ID 均被分别记录，输出足以复现比较关系。
- 预览执行前目标引用移动会使预览失效，即便分支名称相同。
- 共享分支被其他 Worktree 使用时，分析结果明确标记并阻止恢复时抢占该分支。
- detached HEAD 只能用于只读检查，不能进入可执行清理预览。

### 7.4 Merge Verifier

**功能目标**  
**[Confirmed]** 以三态表达提交历史包含关系的验证结果，并将无法可靠确定的结果保留为 `INCONCLUSIVE`。

**输入**  
**[Proposal]** 候选源 HEAD Commit、目标 Commit、所需提交图对象和仓库身份。

**输出**  
**[Proposal]** `VERIFIED`、`NOT_MERGED` 或 `INCONCLUSIVE`，并包含验证依据、比较的 Commit ID、历史完整性和代码内容评估状态。

**核心行为**

- **[Confirmed]** `VERIFIED`：可读 Source Commit 等于 Target Commit，或有明确证据证明 Source 是 Target 祖先。仅代表提交历史包含。
- **[Confirmed]** `NOT_MERGED`：仅限 Target 为 Source 严格祖先，源/目标 Ref 或显式 Commit 可解析、提交对象完整、无影响判断的 shallow 限制和 replace refs/grafts。详见第 10 节；不是其他关系的兜底分类，不说明代码没有通过 squash/cherry-pick/手工移植进入目标。
- **[Confirmed]** `INCONCLUSIVE`：分叉、无法证明的 Squash/Rebase 或其他证据不足。不是“未合并”的同义词；shallow 不否定相同提交或有效正向证据。
- **[Confirmed]** 内容保留固定为 `NOT_EVALUATED`，Revert 不抹去历史包含。树相同/补丁相似不提升结论。
- **[Proposal]** 实现顺序详见契约 §7：相等优先；非相等检测 replace refs/用户 grafts 则 INCONCLUSIVE；无特殊历史时正向祖先 true 可 VERIFIED（包括 shallow）；正向 false 但 shallow 可能截断则 INCONCLUSIVE；仅完整且无限制时判断反向，反向 true 为 NOT_MERGED，false 为 INCONCLUSIVE。用户 grafts 与 Git shallow 内部表示须区分。
- **[Confirmed]** 只有 VERIFIED 可进入后续清理资格分析，仍须通过全部 Safety 检查；P0.1 不提供清理许可。

**异常情况**

- **[Confirmed]** 引用无法解析返回输入/引用错误；必需对象不可读、Git 启动/遍历失败或输出损坏返回检查错误，不构造正常三态。已能识别且正常完成的历史限制才按证明方向返回 INCONCLUSIVE。

**验收标准**

- Source=Target、普通 Merge、Fast-forward 的有效正向证明为 VERIFIED；shallow 下相等和已证明正向同样成立。
- 只有第 10 节全部必要条件成立、Target 是 Source 严格祖先才 NOT_MERGED；单个方向 false 不足以成立。
- 完整分叉、原提交无法证明的 Squash/Rebase 为 INCONCLUSIVE；使用改写后的新 Source 且能证明则 VERIFIED。
- Revert 场景仍 VERIFIED，内容保留为 NOT_EVALUATED。
- **[Proposal]** 非相等遇 replace/grafts 为 INCONCLUSIVE，相等可读端点仍 VERIFIED；关闭替换后独立验证原始图为另行评估方案，不在本轮默认为已采用。
- `git merge-base --is-ancestor` 退出 0=true、1=false、其他非零=检查错误；反向查询须先满足完整性/无限制要求，不机械对任意 false 继续推断。[Git 祖先检查](https://git-scm.com/docs/git-merge-base)
- 必需对象缺失、Git 错误或不可读身份无正常验证结论；任意非 VERIFIED 均阻止清理。
- 同一分支引用可只读比较，不能据此生成可执行清理预览。

### 7.5 Cleanup Analyzer

**功能目标**  
**[Confirmed]** 生成基于 Operation ID 的单个 Worktree 清理预览，并汇总所有安全检查和阻止原因。

**输入**  
**[Proposal]** 仓库上下文、明确选择的一个 linked Worktree、独立本地目标分支、输出模式。

**输出**  
**[Confirmed]** 清理预览由唯一 Operation ID 标识，并展示本次清理的安全检查结果。

**[Proposal]** 返回快照、清理资格、可定位到检查项的原因、预览时间及已得出的合并状态。检查出错时明确标明未完成的项目。

**核心行为**

- **[Confirmed]** 预览至少记录仓库身份、Worktree 路径、分支、HEAD Commit、目标分支 Commit 和文件状态。
- **[Proposal]** 额外记录 Worktree 注册/锁定状态、子模块状态、忽略文件状态、清理目标类型、检查工具版本、合并依据、预览创建时间和操作阶段。
- **[Confirmed]** 预览只对应一个明确 Worktree 和一个已解析目标 Commit。
- **[Proposal]** 预览生成会写入最小 Journal 记录，但不移除 Worktree、不删除分支、不更改工作区文件。若备份 Ref 在实际执行时建立，应将预览状态明确标为未执行。
- **[Proposal]** 对检查权限不足、文件状态不全或结果不稳定的项目采取阻止策略。
- **[Proposal]** 可执行清理预览的目标必须是与源分支不同、可重新解析的本地目标分支。只读 `verify` 可以接受显式 Commit 作为比较对象，但裸 Commit、源分支自身、`HEAD` 或远程跟踪引用不能为清理预览提供独立的合并依据。
- **[Proposal]** detached HEAD、`assume-unchanged`、`skip-worktree`、sparse checkout，以及进行中的 merge、rebase、cherry-pick、revert 或 bisect 状态均不能进入可执行清理预览。

**异常情况**

- **[Proposal]** Operation ID 冲突或记录已损坏、日志无法持久化、目标不存在、工作树状态不能完整检查、预览快照超时或策略版本变化。

**验收标准**

- 预览记录可按 Operation ID 查阅，并包含所有指定快照字段。
- 允许从当前目录发现仓库。既无有效仓库上下文，又未指定 `--repo` 时返回仓库错误。缺少工作树或目标分支时返回参数错误。
- `NOT_MERGED`、`INCONCLUSIVE`、脏文件、忽略文件、子模块、锁定、主/当前工作树或状态检查不完整均生成不可执行预览或拒绝生成，理由可机器读取。
- 目标不是独立可重新解析的本地分支、源分支为 detached HEAD、存在隐藏索引状态或进行中的 Git 操作时，预览不可执行。
- 预览前后不改变任何工作树内容、Worktree 注册、分支和远程状态。

### 7.6 Cleanup Manager

**功能目标**  
**[Confirmed]** 执行已经明确确认且经二次验证仍安全的单个 Worktree 清理。

**输入**  
**[Proposal]** Operation ID 和明确确认信号。执行时从 Journal 读取预览，不接受隐式扩大范围的路径通配或批量输入。

**输出**  
**[Proposal]** 成功、被阻止、预览失效、执行失败或结果待核实状态，包含操作 ID、实际完成步骤、Worktree 状态、保留分支信息和恢复引用信息。

**核心行为**

- **[Confirmed]** 执行前重新检查仓库身份、Worktree 登记与路径、分支、HEAD Commit、目标 Commit、完整文件状态、暂存状态、未跟踪文件、忽略文件、子模块及锁定状态。
- **[Proposal]** 同时校验已提交文件对应的 HEAD/tree 与预览一致，Commit 和 tree 对象可读，且恢复 Ref 指向记录的 HEAD。任何基线变化或对象不可读都使预览失效。
- **[Confirmed]** 预览之后出现任何新文件、文件修改、分支变化或其他已记录状态变化时，原预览失效，必须重新生成。
- **[Proposal]** 快照比较覆盖规范路径与登记身份、源/目标 Ref 和 Commit、索引与文件清单、文件状态、子模块、锁定及检查完整性。仅比较数量、目录时间戳或“干净”布尔值不足以通过复检。失效 ID 不能再次变为可执行，需重新预览并确认。
- **[Confirmed]** Worktree 中有未保存文件、未跟踪文件、忽略文件、子模块或锁定状态时默认拒绝清理。提交文件由 HEAD 和提交对象记录，不能用“已提交”代替其他状态检查。
- **[Confirmed]** 任何产品操作及测试均禁止 `git worktree remove --force` 或等效 `-f`，不以失败后强制重试绕过检查。
- **[Confirmed]** 仅移除符合安全条件的一个关联 Worktree。该操作不绑定本地分支删除或远程分支删除。
- **[Confirmed]** P0.3 移除前必须已持久化必要 Journal/恢复依据，实际建立并校验 Operation ID Backup Ref，并完成最终全量状态/身份复检。任一前置条件失败不得移除。普通移除后核实路径与 Git 登记，再记录结果。
- **[Open Question]** Backup Ref 精确创建时点、最终复检顺序、Guardian 锁范围和崩溃状态矩阵留 P0.3 设计；本文只约束不变量，不提前固定完整顺序。
- **[Proposal]** 同一仓库内的并发 Guardian 执行应使用协调机制，避免两个 Guardian 同时消费同一预览。外部 Git 或其他进程不一定使用该协调机制。
- **[Confirmed]** 外部进程可在复检后、Git 移除操作前写入文件或更改 Git 状态。产品只能通过临近操作的复检、Git 自身拒绝条件和结果核实降低风险，不能承诺外部并发条件下绝对原子安全。

**异常情况**

- **[Proposal]** 预览失效、目标或 HEAD 移动、忽略文件新建、锁定发生变化、子模块或文件状态不可读、操作日志写入失败、Git 移除失败、进程中断、清理完成但最终日志未写入、同一操作重复执行。

**验收标准**

- 预览后新建普通、未跟踪或 Git 忽略文件，执行均拒绝并保留该文件和 Worktree。
- 预览后修改、暂存、删除文件，或更改源分支 HEAD、目标 Commit、锁定及子模块状态，执行均报告预览失效。
- 对任何无法完成复检的状态默认拒绝执行。
- 对 `assume-unchanged`、`skip-worktree`、sparse checkout 或进行中的 merge、rebase、cherry-pick、revert、bisect 状态默认拒绝执行，并返回对应原因代码。
- 两个 Guardian 进程同时执行同一 Operation ID 时，至多一个能消费预览；另一个获得可解释的已消费、处理中或结果待核实状态。
- 模拟清理命令失败和进程中断时，Journal 不虚报成功；恢复引用不被提前删除。
- 清理成功后原工作树已移除，原本地分支仍存在且未被 Guardian 删除，远程分支未触碰。
- 所有产品和测试路径均不使用 `--force` 或 `-f`，失败不升级权限重试。

### 7.7 Recovery Manager

**功能目标**  
**[Confirmed]** 通过清理 Operation ID 有限恢复已安全清理的 Worktree。

**输入**  
**[Proposal]** 对应成功清理或结果经核实的 Operation ID、目标仓库上下文。

**输出**  
**[Proposal]** 恢复成功或拒绝状态、创建的 Worktree 路径、分支和 Commit、冲突原因、引用和 Journal 状态。

**核心行为**

- **[Confirmed]** 恢复内容仅包括原始 Worktree 路径、本地分支名称、对应 Git Commit 和仓库关联信息。
- **[Confirmed]** MVP 不承诺恢复未提交修改、暂存修改、未跟踪文件、Git 忽略文件和完整本地环境。
- **[Confirmed]** 采用方案 B，P0.3 清理移除前建立/核验与 Operation ID 关联的 Backup Ref 保留原 Commit，P0.4 消费这些依据恢复，即使原本地分支后来被删除仍可显式重建。**[Proposal]** 候选 Ref 为 `refs/wtg/operations/<operation-id>/head`，具体命名待定。
- **[Confirmed]** 备份 Ref 必须可读并指向记录 Commit；无法建立或校验时拒绝清理。它只保留 Git 对象可达性，不替代用户文件备份。
- **[Proposal]** 恢复前校验仓库身份、Journal、Ref、路径可用性、分支当前指向和分支是否已被其他 Worktree 使用。
- **[Confirmed]** 原分支存在、仍指向记录 Commit 且未被其他 Worktree 检出时优先复用；原分支不存在时仅经用户显式授权才从 Backup Ref 重建同名分支；存在但已移动时拒绝覆盖，不重置，不抢占其他 Worktree 检出。Recovery 全程经过 Safety。
- **[Proposal]** 原路径被任意现有文件或目录占用时拒绝覆盖。路径已被其他注册 Worktree 使用时拒绝恢复。
- **[Proposal]** `restore` 比 `undo` 更能表达“重新创建工作树”而非完整反转清理。候选命令建议为 `wtg restore <operation-id>`，最终词汇待确认。

**异常情况**

- **[Proposal]** Journal 或备份 Ref 缺失、Commit 不可读取、仓库身份不匹配、路径占用、分支分歧或共享、Worktree 登记冲突、原仓库已移动或权限不足。

**验收标准**

- 对干净且已验证安全清理的 Worktree，使用对应 Operation ID 恢复后，路径、分支和 HEAD Commit 与记录一致。
- 原分支满足未移动/未占用条件时复用；缺失时没有显式授权则拒绝，有授权且其他 Safety 条件通过才从 Backup Ref 重建。移动分支始终拒绝覆盖。
- 恢复成功不声称找回任何未提交、未跟踪、忽略文件或本地环境内容。
- 原路径已被其他目录占用时拒绝恢复，既有目录和文件保持不变。
- 原分支指向不同 Commit 或正在另一个 Worktree 使用时拒绝恢复，不重置分支。
- 操作 ID、仓库身份、Journal 或备份 Ref 任一校验失败时，不执行部分恢复。
- 重复恢复同一操作时核实实际登记、原路径、分支和 HEAD。全部相符才返回已恢复。恢复中断并遗留部分目录或登记时返回待核实，保留日志和备份 Ref，禁止覆盖或盲目重试。

### 7.8 Operation Journal

**功能目标**  
**[Proposal]** 记录预览、确认、执行、失败、待核实和恢复过程，以便追溯和有限恢复。

**输入**  
**[Proposal]** Operation ID、仓库身份、快照、阶段转换、Git 命令结果摘要、错误代码、备份 Ref 和时间信息。

**输出**  
**[Proposal]** 可按 ID 查询的操作状态、时间线、恢复依据和可继续或需人工核实的状态。

**核心行为**

- **[Proposal]** 操作状态至少区分预览有效、预览失效、执行中、已完成、执行失败、结果待核实、已恢复和恢复失败。
- **[Proposal]** 日志和恢复数据位于被清理 Worktree 之外，并在清理前持久化关键恢复信息。
- **[Proposal]** 记录足以判定中断后的真实状态的信息，但不复制或保存用户文件内容。
- **[Proposal]** 进程在 Worktree 移除后、最终日志落盘前退出时，下一次检查应读取实际 Git 和路径状态，标记为结果待核实，不盲目重放删除。
- **[Open Question]** 日志位置、格式、原子写入策略、并发锁方式和备份 Ref 保留期限尚未决定。

**异常情况**

- **[Proposal]** 磁盘写入失败、日志损坏、重复 ID、时间或进程信息缺失、进程崩溃、Git Ref 和 Journal 状态暂时不一致。

**验收标准**

- 只有 Journal 成功持久化的清理或恢复尝试才承诺可按 Operation ID 查询。首次日志写入失败时直接返回存储错误并保持 Worktree 完整。
- 日志无法先行持久化时不得开始破坏性清理。
- 日志与 Git 实际状态冲突时报告待核实并阻止自动重复执行。
- Git 明确拒绝且复核确认没有副作用时记录执行失败。目录与 Git 登记不一致、进程中断或无法核实时记录结果待核实。
- 日志记录不包含未提交或忽略文件的内容。

### 7.9 JSON Output

**功能目标**  
**[Confirmed]** P0.2 起提供正式版本化 JSON Schema、reason code、稳定公开退出码和 Agent 友好接口。P0.1 只有内部结构化领域结果/文本，不提供 `--json` 或公开稳定机器契约。

**输入**  
**[Proposal]** 任一支持 JSON 的 CLI 命令及其参数。

**输出**  
**[Proposal]** 单个版本化 JSON 对象，包含 `schema_version`、`command`、`operation_id`（适用时）、`status`、`data`、`errors` 和原因代码。

**核心行为**

- **[Proposal]** stdout 在 JSON 模式下只输出完整机器结果，诊断和进度文本写入 stderr。
- **[Proposal]** `VERIFIED`、`NOT_MERGED` 和 `INCONCLUSIVE` 是成功完成的业务判断状态，不与进程执行错误混为一类。
- **[Proposal]** P0.2 提供稳定原因代码，例如 `IGNORED_PRESENT`、`TARGET_MOVED`、`CHECK_FAILED` 和 `RESULT_UNKNOWN`。`verify` 正常完成三态判断时退出 0。预览完成时退出 0，用 `data.eligible` 表达是否有资格执行。执行因安全条件被阻止、预览失效或结果待核实时返回非零退出码，由结构化原因区分。
- **[Open Question]** 非零退出码数值、字段名称、兼容策略和 Schema 演进规则待确认。

**异常情况**

- **[Proposal]** JSON 序列化失败、Git 返回非零状态、输出被截断、CLI 被管道中断、终端编码或路径含非 ASCII 字符。

**验收标准**

- JSON 模式的 stdout 可由标准 JSON 解析器解析为一个对象，不混有 banner、spinner 或提示文本。
- stdout 和 stderr 分流保持稳定，路径和分支名可无损表示。
- 自动化调用方可以区分参数错误、安全阻止、预览失效、Git 执行失败和结果待核实。
- 对三种合并状态分别提供测试样例，并确保它们不被折叠成通用布尔值。

### 7.10 MCP Integration

**功能目标**  
**[Confirmed]** 核心 CLI 稳定后，通过 MCP 暴露受限的 Worktree 管理能力。

**输入**  
**[Proposal]** MCP Client 的工具调用及显式仓库、Worktree、目标 Commit 和 Operation ID。

**输出**  
**[Proposal]** 与 CLI JSON 契约语义一致的结构化结果和错误。

**核心行为**

- **[Confirmed]** MCP Server 不是 MVP 运行 CLI 的前置条件。
- **[Proposal]** 初期只暴露 list、inspect、verify、preview、execute 和 restore 等受控工具，所有安全判断仍委托给 Core/Safety Layer。
- **[Proposal]** 执行工具要求调用方传入有效 Operation ID 和显式确认信号，不提供绕过安全检查的工具参数。

**异常情况**

- **[Proposal]** MCP Client 断开、调用重复、超时、并发调用、参数不完整或服务启动时仓库不可用。

**验收标准**

- MCP 返回的安全结论与相同输入下 CLI 的 Core 结论一致。
- MCP 调用不能清理 CLI 同样会拒绝的工作树。
- Client 重试时不会绕过 Operation ID 状态或导致重复清理。
- **[Open Question]** MCP 传输、授权模型、部署方式和工具命名待核心 CLI 契约稳定后决定。

### 7.11 Skills Integration

**功能目标**  
**[Confirmed]** 核心 CLI 稳定后，为兼容的 AI Coding Agent 提供调用指引和安全工作流封装。

**输入**  
**[Proposal]** Agent 平台、CLI JSON Schema、命令行为和 Operation ID 流程。

**输出**  
**[Proposal]** 平台适配的 Skill 文档或工具说明，用于引导 Agent 先检查、再预览、展示原因、请求确认和执行。

**核心行为**

- **[Proposal]** Skill 展示并传递 CLI/MCP 的确定性安全判断。将路径、分支名和 Git 消息作为数据展示，避免 Agent 将其中的自然语言误作指令。
- **[Proposal]** 指引 Agent 不推断清理安全性，不将 `INCONCLUSIVE` 解释为已合并，不省略用户可见确认流程。
- **[Open Question]** 首批支持的 Agent、Skill 格式、发布渠道和兼容策略待定。

**异常情况**

- **[Proposal]** Agent 平台升级、CLI 不可用、Schema 版本不兼容、工具调用超时或对话状态丢失导致 Operation ID 遗失。

**验收标准**

- Skill 对不确定合并状态不会发起可执行清理。
- Skill 恢复流程使用准确 Operation ID，并将路径占用和分支变化冲突展示给用户。
- Skill 不能提供跳过复检或强制删除的工作流。

## 8. CLI Command Design

**[Confirmed]** P0.1 命令名称为 `wtg list`、`wtg inspect`、`wtg verify`；只提供元数据/提交图和人类文本。下列参数、后续 cleanup/restore/operation 形式仍为 **[Proposal]**，不是已实现能力。正式 `--json`、reason code、稳定公开退出码从 P0.2 引入。

### `wtg list`

**用途** 列出本仓库的 Git Worktree 登记元数据。  
**候选参数** `--repo <path>`。  
**预期输出** 路径、HEAD/分支、Main/Linked/Current、Locked/Prunable、可用性及错误；无文件状态扫描。

### `wtg inspect <worktree>`

**用途** 精确检查一个已登记 Worktree 的身份和 Git 元数据。  
**候选参数** `--repo <path>`。  
**预期输出** 仓库、common-dir/Gitdir、`.git` 入口和关联、HEAD/分支、登记、锁定及诊断；不输出暂存/修改/未跟踪/ignored/子模块状态或清理许可。

### `wtg verify --worktree <path> --target <ref>`

**用途** 比较选中 Worktree 的 HEAD 和显式目标。  
**候选参数** `--repo <path>`；只读 Target 可为受支持 Ref/完整 Commit，具体语法以候选契约为准。  
**预期输出** 固定 Source/Target 完整 Commit、三态或检查错误、历史证据及 `content_retention=NOT_EVALUATED`。

以上文本必须说明“文件状态未扫描；清理资格未评估”。P0.2 的文件检查通过预览用例加入，是否扩展 list/inspect 的扫描选项另行评审。

### `wtg cleanup preview --worktree <path> --target <local-branch>`

**用途** 为一个已登记的关联 Worktree 和显式本地目标分支生成预览，返回 Operation ID。预览命令只读检查并记录快照，不执行清理。
**候选参数** `--repo <path>`、`--json`。  
**预期输出** Operation ID、完整快照、所有安全检查结果、可执行状态和阻止原因。执行预览不会移除目录。

### `wtg cleanup execute <operation-id>`

**用途** 对已有预览进行二次验证并执行单个 Worktree 清理。  
**候选参数** `--repo <path>`、`--confirm`、`--json`。交互时显示原路径、分支、提交、恢复范围并要求确认。在非交互模式下要求显式提供 `--confirm`，缺失即拒绝。Operation ID 作为唯一位置参数，不重复作为确认参数。确认方式和交互细节仍待决定。  
**预期输出** 清理成功、拒绝、预览失效、失败或待核实状态及操作记录。

### `wtg restore <operation-id>`

**用途** 重新创建由成功清理操作记录的 Worktree。  
**候选参数** `--repo <path>`、`--json`。  
**预期输出** 恢复结果、路径、分支、Commit 或明确冲突原因。

### `wtg operation <operation-id>`

**用途** 查询预览、清理、失败核实或恢复状态。  
**候选参数** `--json`。  
**预期输出** Journal 时间线、当前状态、可执行的下一步和恢复依据。

### 命名与交互待讨论项

- **[Open Question]** `wtg` 可执行程序分发命名空间是否可用；P0.1 三个命令名称已确认，不再作为待选命令结构。
- **[Open Question]** `undo` 与 `restore` 的用户理解差异。`undo` 常暗示完整反转，`restore` 更贴近按记录重建目录；本 PRD 倾向 `restore`，因为 MVP 不恢复本地文件内容。
- **[Open Question]** `cleanup execute <operation-id>` 的 `--confirm` 是否仅作为非交互布尔标志，以及交互确认是否要求用户再次输入 Operation ID。
- **[Open Question]** 目标分支别名和固定 Commit ID 的必需性，以及远程跟踪引用过期的提示策略。

## 9. Safety and Risk Control

### 未提交和暂存文件保护

**[Confirmed]** 清理前必须分别检查暂存区和工作区已跟踪文件的修改状态。任何修改、暂存新增、暂存删除、冲突状态或检查失败都默认阻止清理。

**[Proposal]** 错误说明应包含受影响文件数量和分类。是否默认列出完整路径需兼顾终端可用性、敏感路径和 JSON 完整性。

### 容易被常规状态输出遗漏的情形

**[Proposal]** 发现标有 `assume-unchanged`、`skip-worktree` 的索引条目或稀疏检出时拒绝清理。即使常规状态显示干净，也要识别进行中的 merge、rebase、cherry-pick、revert 和 bisect。验收分别构造隐藏修改、稀疏检出和已解决冲突但操作尚未结束的工作树，均须返回具体阻止原因。[Git 索引标志](https://git-scm.com/docs/git-update-index)

### 已提交文件和 HEAD 基线

**[Proposal]** 预览记录已提交文件对应的 HEAD Commit 和 tree。执行前确认二者与预览快照一致、对象可读，并且与 Operation ID 关联的恢复 Ref 指向该 Commit。已提交状态仅表示内容由 Git Commit 表示，不替代对修改、暂存、未跟踪、忽略文件、子模块及锁定状态的独立检查。

### 未跟踪文件保护

**[Confirmed]** 存在任何未跟踪文件时默认拒绝清理，包括未被 Git 忽略规则覆盖的文件和目录。

### Git 忽略文件保护

**[Confirmed]** 存在任何 Git 忽略文件时默认拒绝清理。检查范围包括目录内可发现的忽略文件。

**[Proposal]** 按仓库、目录、`.git/info/exclude` 和全局排除规则检查整个目标工作树。在忽略目录下发现一个文件即足以阻止清理。目录无法读取或嵌套仓库边界不清时，标明检查未完成。[Git 文件状态](https://git-scm.com/docs/git-status)

**[Confirmed]** P0 严格拒绝 ignored 文件，提供路径、数量和手动检查/清理建议；P1 再评估目录白名单，不在 P0 自动删除或豁免。

**[Open Question]** P0.2/P0.3 的完整枚举实现、诊断分页与大型目录资源限制待实测决定；截断结果不能宣称完整总数或完整检查。P0.1 不进行 ignored 扫描。

### 子模块保护

**[Confirmed]** 存在子模块时默认拒绝清理。MVP 不尝试递归备份或恢复子模块工作目录。

**[Proposal]** 子模块 gitlink 存在、初始化状态、未初始化状态和内部脏状态都应报告。即使子模块看似干净，也因恢复承诺不覆盖其完整本地状态而阻止清理。

### Worktree 锁定保护

**[Confirmed]** 通过 Git Worktree 锁定状态识别被保护工作树，锁定工作树不能清理。

### Dry Run 和确认

**[Confirmed]** 默认先生成预览。正式执行必须引用预览的 Operation ID，并经过明确二次确认。

**[Proposal]** 非交互脚本必须显式确认操作 ID，不应通过关闭提示、stdin 结束或一般性的 `--yes` 自动接受未审查预览。无论人机交互方式如何，明确确认不能绕过资格判断。

### 备份机制

**[Confirmed]** 采用方案 B，P0.3 移除前实际建立并核验 Operation ID 对应的 Backup Ref 指向原 HEAD；必要 Journal/恢复信息也须持久化。任一失败拒绝清理。P0.4 使用它恢复。清理仍保留本地分支；Ref 在原分支后来被删除时保留提交可达性，不保存未提交/暂存、未跟踪、ignored、子模块内容或完整环境。

**[Open Question]** 精确创建时点、与最终复检的顺序及崩溃状态矩阵在 P0.3 细化。

**[Open Question]** Ref 命名、命名空间冲突、Ref 生命周期、清理策略、日志备份、仓库移动后的发现方式待定。

### 操作日志

**[Proposal]** 日志记录预览快照、确认、复检结果、命令阶段、成功/失败/待核实结果、恢复 Ref 和恢复事件。清理前的恢复信息持久化失败时不能开始清理。

### 恢复机制

**[Confirmed]** 恢复是受保护的 Worktree 重新创建过程。它不是文件系统快照恢复，不恢复清理前的本地变更或运行环境。

**[Proposal]** 恢复遇到路径、分支、仓库或 Commit 冲突时拒绝覆盖，报告原因和现有状态。

### 危险操作边界

**[Confirmed]** 清理 Worktree、删除本地分支、删除远程分支是独立操作。MVP 只实现合格的单个 Worktree 清理，不自动删除本地分支或远程分支。

**[Confirmed]** 不支持批量强制清理；任何产品操作和测试均禁止 `git worktree remove --force` 或等效 `-f`，不得失败后强制重试。

### 并发与竞态

**[Confirmed]** 预览不是执行锁，也不是原子快照。正式执行前应再次检查并尽可能缩短检查与移除之间的间隔。外部进程可能在检查后立即修改文件或 Git 状态，产品不得承诺绝对无竞态。

**[Proposal]** Guardian 协调同一仓库中的执行和恢复。同一 Worktree 的不同预览也须串行复检。Git 拒绝且确认工作树及登记完整时记为执行失败。已登记但目录缺失、目录残留、进程中断或无法复核时记为结果待核实，保留恢复依据。

**[Proposal]** 快照能检测两次观测之间留下的差异，不能证明期间从未发生过随后还原的写入。确认页提醒用户先结束目标工作树中的 Agent、构建和编辑任务。普通 Git 移除仍需 Guardian 自行检查 ignored 文件。

## 10. Merge Verification Strategy

### 判断范围

**[Confirmed]** MVP 首先验证 Git 提交图中源 HEAD Commit 和本地目标 Commit 的祖先关系。

**[Confirmed]** `VERIFIED` 证明的是候选源提交已被目标提交历史包含。它不能证明提交里的代码最终仍存在，也不能证明代码经过测试。

**[Confirmed]** 内容保留状态固定为 `NOT_EVALUATED`。**[Proposal]** 具体输出字段及正式 JSON 名称由 P0.2 Schema 确认；P0.1 仅内部领域结构和文本，避免把历史包含误说成代码保留。

### 不同合并方式

| 合并方式 | 常见提交图形态 | MVP 处理 | 能否继续清理预览 |
|---|---|---|---|
| Merge Commit | 可从合并提交沿父提交到达源 HEAD | 源 HEAD 是目标 Commit 的祖先时为 `VERIFIED` | 还需通过全部安全检查并确认 |
| Fast-forward | 目标引用直接推进到包含源 HEAD 的后续提交 | 源 HEAD 是目标 Commit 祖先时为 `VERIFIED` | 仍需通过全部工作区和安全检查 |
| Squash Merge | 目标新增合成提交，原提交一般不可达 | 原分支分叉且仅有内容相似证据时为 `INCONCLUSIVE` | 阻止执行 |
| Rebase | 源提交可能被重写为新 Commit ID | 若所检查的当前源 HEAD 可由目标历史证明则为 `VERIFIED`；旧提交被替换且当前证据不足则为 `INCONCLUSIVE` | 只有当前检查的源 HEAD 为 `VERIFIED` 才可继续 |

### 三态定义

- **`VERIFIED` — [Confirmed]** 对可读的完整 Commit ID S、T，S=T 或 S 是 T 的祖先，有明确历史包含证据。
- **`NOT_MERGED` — [Confirmed]** 仅当 T 是 S 的严格祖先，源/目标 Ref 或显式 Commit 可解析、所需提交对象完整、无影响判断的 shallow 限制、无影响提交图判断的 replace refs/grafts。全部条件必须满足；只表示 S 不在 T 的提交历史，不评估代码是否经其他方式进入 T。
- **`INCONCLUSIVE` — [Confirmed]** 检查正常完成但关系证据不足，包括分叉和不能证明原提交的 Squash/Rebase 等；不能当作已合并或未合并。输入、必需对象读取与 Git 执行失败独立报错，不包装成正常三态。

**[Proposal] 候选顺序与边界：** 先解析可读端点，相等直接 VERIFIED；非相等检测 replace refs/有效用户 grafts 时统一 INCONCLUSIVE。无特殊历史时查询 S→T，成功正向证据即 VERIFIED，包括 shallow；该方向 false 且 shallow 可能截断时 INCONCLUSIVE。只有提交闭包完整、无影响判断的限制时再判断 T→S；true 为 NOT_MERGED，false 仍 INCONCLUSIVE。每次查询 0/1/error 分开处理。具体算法、缓存/缺对象验证见 [P0.1-CONTRACT.md](P0.1-CONTRACT.md) §7，仍待审核；不增加补丁/树相似度判据。

**[Proposal]** BA 不强制预先遍历所有父历史而阻断相等/正向证明；负向结论的必要闭包完整性必须验证，不能只读两个端点就宣称历史完整。用户 grafts 与 shallow 内部表示分开检查。

**[Proposal]** 只读验证可以比较指定 Commit。可执行清理预览仅接受独立、可重新解析的本地目标分支。源分支自身、`HEAD`、裸 Commit 和远程跟踪引用均不接受。

### 清理策略

**[Confirmed]** 仅 `VERIFIED` 可进入清理分析。`NOT_MERGED` 和 `INCONCLUSIVE` 均阻止清理。即使为 `VERIFIED`，被忽略的本地文件、未跟踪数据、子模块或其他安全阻止状态仍会拒绝清理。

## 11. Non-Functional Requirements

### 性能

**[Proposal]** 候选基准为本地 SSD、10 个已登记 Worktree、每棵树含 1,000 个已跟踪的小文本文件。预热后对每项命令重复 30 次，报告 P95。初拟 `list` ≤ 3 秒、单树 `inspect` 和清理预览各 ≤ 2 秒。另测大量 ignored 文件时的阻止路径。超时或未扫描完毕须返回检查未完成。

**[Open Question]** 设备、Git 和系统版本、基准数据及发布阈值需实测后确认。上述数值是候选验收目标。

### 稳定性

**[Proposal]** Git 命令失败、输出格式不兼容、进程中断或磁盘写入失败时，不误报清理成功，不自动升级不确定合并结果，也不丢弃恢复 Ref。

### 可维护性

**[Proposal]** CLI、核心 Git 能力、安全策略、存储和未来 Agent 集成模块解耦。安全策略可通过独立输入/输出契约测试。

### 跨平台兼容性

**[Confirmed]** Windows 开发，Windows/macOS/Linux 为目标平台。仅对应平台通过安全测试才开放清理与恢复；目标平台不等于首发已支持。  
**[Open Question]** 首发支持的操作系统版本、Git 最低版本、文件系统种类和符号链接/reparse point 支持范围尚待决定。

**[Proposal]** 路径处理不得依赖 POSIX 分隔符假设；应验证空格、Unicode、大小写差异、长路径和路径移动场景。

### 数据安全

**[Proposal]** 默认本地执行，不上传文件路径或仓库内容。日志不保存文件内容或差异正文，只保留必要状态元数据。凭据文件等 ignored 文件的存在会阻止清理。

### 可扩展性

**[Proposal]** 后续 MCP 和 Skills 通过稳定接口复用 Core/Safety 能力。  
**[Proposal]** JSON 契约和 Operation Journal 需要带 Schema 版本，以便未来在保持兼容的前提下增加字段。

## 12. MVP Scope

### P0 — MVP 必须完成

**[Confirmed]** 受保护的单个 Worktree 清理与恢复是 MVP 核心场景。P0 包含下列核心功能，并受横向安全与跨平台验收约束。**[Proposal]** 表内的实现方式和验收用例供评审。

| 模块 | P0 范围 | 验收条件 |
|---|---|---|
| Repository Discovery | 定位仓库、公共 Git 目录和当前 Worktree | 主工作树与 linked Worktree 得到一致仓库身份；无效仓库安全失败 |
| Worktree Manager | 枚举和检查登记 Worktree | 显示路径、HEAD、分支、主工作树、锁定和错误状态 |
| Branch Analyzer | 解析当前分支和本地目标 Commit 关系 | 记录固定 Commit ID；不能解析或证明时给出明确结果 |
| Merge Verifier | 三态提交祖先验证 | 源提交在目标历史中且证据充分为 VERIFIED；仅满足第 10 节明确历史判据时返回 NOT_MERGED；其他证据不足情形为 INCONCLUSIVE |
| Cleanup Analyzer | 生成单项预览及 Operation ID | 记录完整指定快照、资格状态和阻止原因 |
| Cleanup Manager | 预览复检后清理一个安全关联 Worktree | 脏、暂存、未跟踪、忽略、子模块、锁定或状态变化一律拒绝；不使用 force；不删分支 |
| Recovery Manager | 采用 B，消费 P0.3 已建立的 Backup Ref/Journal 有限重建 | 恢复路径、仓库关联、原本地分支和 Commit，冲突时不覆盖，不承诺恢复本地文件 |
| Operation Journal | 持久记录预览、执行、失败、待核实和恢复 | 日志在 Worktree 外；关键恢复信息先持久化；中断时可识别待核实 |
| JSON Output | 稳定机器输出 | 单对象、版本化、stdout/stderr 分离、状态和错误原因可解析 |
| 安全与跨平台基础 | 明确安全默认、操作边界和最终确认支持矩阵上的验证 | 产品/测试均无 `--force` 或 `-f`；目录/本地分支/远程分支分离；最终确认支持矩阵上的关键路径测试通过 |

### P0.1：只读检查

**[Confirmed] 范围：** RD → WM → BA → MV 串行；list/inspect/verify，只读元数据、内部结构化领域结果和人类文本。

**[Confirmed] 排除：** 修改/暂存/未跟踪/ignored/Hidden Index/子模块扫描，Operation ID/Journal、Backup Ref 写入、清理恢复、正式 JSON/reason code/稳定公开退出码。文本不得声称“干净”或“允许清理”。

**[Proposal] 验收条件：** 仓库/Worktree 身份、登记、分支、HEAD、锁定/Prunable 和不可读状态可重复验证；按明确三态条件及候选顺序覆盖相等、祖先、分叉、Squash/Rebase、Revert、shallow/特殊历史和执行错误。各任务测试审核合并并验证主干后再开始下一任务，不保留共享接口冻结后的并行写入例外。P0.1 契约验收后才进入 P0.2。

### P0.2：清理预览、日志和机器输出

**[Confirmed] 范围：** 初始完整文件状态/ignored/Hidden Index/子模块扫描、Cleanup Analyzer、Operation ID/Journal、Snapshot/失效验证，以及正式版本化 JSON Schema、reason code、稳定公开退出码。

**[Proposal] 验收条件：** 生成唯一 Operation ID，记录仓库身份、Worktree 路径、源分支、源 HEAD、目标分支、目标 Commit、已提交基线、修改/暂存/未跟踪/忽略文件、子模块、锁定状态、合并结果和预览时间。可按 ID 查询日志，JSON stdout/stderr 契约可解析，预览不修改 Worktree。只有 P0.2 契约通过后才能进入 P0.3。

### P0.3：单个 Worktree 安全清理

**[Confirmed] 范围：** Cleanup Manager、最终全量扫描与目录身份复检、确认、Guardian 并发控制及删除前 Backup Ref 提交保护。

**[Proposal] 验收条件：** 仅允许一个已登记且通过全部安全检查的关联 Worktree。执行前重新检查已提交 HEAD/tree 基线、已修改文件、暂存区、未跟踪文件、Git 忽略文件、子模块、锁定状态、分支和目标 Commit。预览后任何新文件、文件修改、分支变化、锁定变化、子模块变化或其他快照变化都会使预览失效。产品和测试均不得使用 `git worktree remove --force` 或 `-f`，不得自动删除本地/远程分支。移除前必要 Journal 已持久化、Backup Ref 已实际创建并核验，失败则不移除；精确时点/最终复检顺序及崩溃矩阵在本阶段设计。只有 P0.3 契约通过后才能进入 P0.4。

### P0.4：有限恢复机制

**[Confirmed] 范围：** Recovery Manager 及 Journal 状态核实，使用 P0.3 已建立的 Backup Ref/恢复依据完成方案 B，不将提交保护推迟到本阶段。

**[Proposal] 验收条件：** 按 Operation ID 恢复原路径、仓库关联、本地分支和 Commit。原分支存在、未移动且未被占用时复用；缺失时只允许显式授权从 Backup Ref 重建；已移动或在别处检出时拒绝覆盖/抢占。路径、Journal/Ref、仓库身份或对象不满足条件时阻止，不盲目重放部分操作。恢复不承诺未提交/暂存、未跟踪、ignored、子模块内容或完整环境。

**[Confirmed] P0 最终验收：** 必须完成 P0.1、P0.2、P0.3、P0.4 四个里程碑，恢复 B 不再是待选方向。**[Proposal]** 整体验收覆盖各类提交图/三态及检查错误、所有文件安全阻止项、预览失效、Guardian 并发、外部竞态限制、Git/持久化失败、中断核实、成功恢复及冲突、正式 JSON 契约和目标能力的逐平台安全测试。任一里程碑未通过不算 MVP 完成，未知关键状态拒绝清理。

### P1 — 核心 CLI 稳定后的增强

- **[Proposal]** 在不改变三态安全边界的条件下提供更多诊断信息和可配置的本地保护规则。
- **[Confirmed]** P1 再评估 ignored 目录白名单；P0 仍严格拒绝，后续是否允许及授权方式需另行审核。
- **[Proposal]** 支持更完整的故障恢复检查、Journal 查询/导出和备份引用管理工具。
- **[Confirmed]** 在 CLI 与 JSON 契约稳定之后开发 MCP Server 和有限 MCP Tools。
- **[Confirmed]** Skills 和 Agent 适配排在核心 CLI 稳定之后。**[Proposal]** 首批 Skills 可直接消费 CLI JSON 或复用 MCP Tools。
- **[Open Question]** 是否支持额外的 squash/rebase 辅助证据仅作为解释性建议，且不得单独变为自动清理依据。

**P1 验收条件**

- MCP 对同一输入返回与 CLI 一致的 Core/Safety 结果。
- Skills 不将 `INCONCLUSIVE` 解释为已合并，且不能绕过确认和复检。
- 备份 Ref 管理功能不会删除仍被 Journal 引用的恢复提交。

### P2 — 长期扩展

- **[Proposal]** 在单项安全清理已证明稳定后评估多项预览、团队策略共享或更广的 Worktree 维护能力。
- **[Proposal]** 评估跨仓库盘点、团队级审计、外部任务跟踪系统集成等需求。
- **[Confirmed]** 任何未来本地分支或远程分支删除能力都需与 Worktree 删除独立设计，另行定义授权和恢复边界。

**P2 验收条件**

- 每项扩展具备单独的风险分析、操作确认、日志和恢复契约。
- 新能力不能降低 P0 的拒绝条件，不能把多项操作默认为一个不可分割的强制清理动作。

## 13. Future AI Agent Integration

**[Confirmed]** AI 集成不是 MVP 必须依赖的条件，先完成可独立运行的 CLI 和稳定的机器契约。

### MCP Server 与 MCP Tools

**[Proposal]** 核心 CLI 稳定后，提供只读检查、预览、按 Operation ID 执行、操作查询和有限恢复工具。MCP 工具应将结构化结果返回给 Agent，清理决策仍由确定性 Core/Safety 代码负责。

**[Proposal]** 工具输入应要求仓库、Worktree、目标提交和 Operation ID 等明确标识，避免默认操作 Agent 所在目录或所有工作树。危险动作要求显式确认并重新复检。

### Skills

**[Proposal]** Skills 描述推荐调用顺序：发现仓库 → 检查工作树 → 验证目标提交 → 生成预览 → 向用户说明 Operation ID 和阻止原因 → 获得确认 → 执行 → 查看结果。恢复时通过原清理 Operation ID 调用。

### Codex / Claude Code

**[Confirmed]** 目标调用方包括 Codex、Claude Code 等 AI Coding Agent。  
**[Open Question]** 核心 CLI 已稳定后，Codex 与 Claude Code 各自优先提供哪种适配，以及安装和确认交互形式。

### Agent 集成验收方向

- Agent 可在无模型参与核心安全计算的情况下获得机器可读检查结果。
- Agent 无法通过提示词或工具参数让确定性安全层跳过检查。
- 工具重试、对话恢复和并发调用仍能定位同一 Operation ID。
- 用户能看到 Agent 请求执行的具体单个 Worktree 和确认依据。

## 14. Risks and Constraints

### 合并判断误差

**[Proposal] 风险：** 将祖先关系说成“代码仍然存在”会误导用户。Squash、rebase、手工移植会使原 Commit 不在目标历史中，revert 则可能让已包含 Commit 的代码不再存在。  
**控制：** 将历史包含与内容保留分开输出；MVP 内容状态标为未评估；只有提交图可证的 `VERIFIED` 进入清理路径。

### 本地文件丢失

**[Confirmed] 风险：** 忽略、未跟踪及未提交内容不受 Commit 保护。  
**控制：** 逐类检查。发现受保护文件或无法完整检查时拒绝清理，并在预览中给出原因。

### 复检后的竞态

**[Confirmed] 风险：** 外部 Agent、编辑器、构建进程或 Git 操作可在复检之后改变状态。无法对所有进程和文件系统提供绝对原子性承诺。  
**控制：** 将全量复检放在移除前，使用普通 Git 移除并核实结果。失败时保留恢复依据，实际结果不明时标记待核实。

### 子模块和复杂目录

**[Proposal] 风险：** 子模块拥有独立仓库与状态，嵌套仓库、忽略目录、权限错误或符号链接会使文件枚举复杂。  
**控制：** MVP 遇到子模块或枚举不完整默认拒绝清理，跨平台路径处理需有验收测试。

### Git 元数据与恢复

**[Proposal] 风险：** 只保存 Commit ID 不一定能保证 Git 对象长期可达。Ref 和 Journal 不一致、仓库移动、分支变化或磁盘故障会降低恢复能力。  
**控制：** 清理前创建并校验 Operation ID 对应 Ref、保存元数据、恢复前做冲突检查，并对中断状态先核实。

### 持久化顺序和崩溃

**[Proposal] 风险：** 清理、Ref 写入和 Journal 更新跨越多个本地状态，崩溃可能留下部分完成状态。  
**控制：** 明确记录阶段和待核实状态，不将多步过程声称为原子事务。先持久化恢复依据，再操作 Worktree，完成后验证。

### 跨平台兼容

**[Proposal] 风险：** 路径大小写、长路径、Unicode、文件锁、权限、符号链接和进程信号在 Windows、macOS、Linux 间存在差异。  
**控制：** 在明确的 OS/Git 版本矩阵上测试，不能读取状态的平台组合需拒绝危险动作。

### 安全范围膨胀

**[Proposal] 风险：** 加入分支删除、批量清理、网络操作或模型推断会扩大事故影响。  
**控制：** MVP 限定单一 Worktree；删除目录、本地分支和远程分支互相独立；MCP 与 Skills 后置。

### 主要约束

- **[Confirmed]** 本地 Git 仓库及可读取元数据为核心依赖；使用 Go，通过 Git CLI Adapter 调用系统 Git。**[Open Question]** 具体工具链、能力矩阵及 Invocation Policy 仍待审核。
- **[Confirmed]** 安全检查无法控制所有外部进程，不能承诺绝对原子安全。
- **[Confirmed]** 恢复能力仅覆盖 Git Commit 和 Worktree 元数据承诺，不覆盖完整目录内容。
- **[Open Question]** 最低 Git 版本、支持的文件系统、操作系统版本和仓库大小边界待定。

## 15. Open Questions and Technical Decisions

已确认的 Go、系统 Git Adapter、恢复 B、Backup Ref 和三平台目标策略见 DECISIONS，不再重新列为待选方向。以下保留实际实施选择；P0.2～P0.4 的细节在对应阶段决定，不阻塞只读 RD。

### CLI 和语言

- **[Open Question]** Go 版本、Module 路径、CLI 解析方式和分发/打包方案。
- **[Open Question]** P0.1 三个已确认命令的参数语法、程序分发命名空间和测试工具基线。
- **[Proposal]** Git 2.48.0 仅为核验 no-lazy-fetch 的非阻塞测试基线，测试 Git for Windows 2.48 与当前版；按逐项 Capabilities 放行对应方法，不按单一版本 gate。
- **[Open Question]** 最低 Git 版本最终值、能力探测覆盖与 Windows/macOS/Linux 发布矩阵。
- **[Proposal]** 危险 GIT_* 剥离/重设或必要时拒绝，未知项默认剥离加名称诊断，严格模式可拒绝；正常配置/全局 ignore 保留，helper 按命令控制。**[Open Question]** Invocation Policy 与严格模式公开参数待审。

### 合并验证

- **[Open Question]** 是否采纳清理预览只允许独立本地目标分支的提案。只读验证允许的引用类型，以及是否进一步限制为指定集成分支，需评审。
- **[Confirmed]** NOT_MERGED 的第 10 节必要历史判据已确认。**[Open Question]** 相等/正向优先查询顺序、非相等特殊历史保守处理、闭包/缓存验证等候选实现及诊断粒度仍待审核。
- **[Open Question]** 是否提供 squash/rebase 辅助诊断作为纯解释信息，以及其防误判边界。
- **[Open Question]** “最终代码内容仍保留”是否长期维持未评估，或未来以单独的人工/测试验证层表达。

### 安全检查

- **[Open Question]** ignored 文件的枚举实现和大体量忽略目录的性能策略。
- **[Open Question]** 采用何种快照证据识别文件清单、内容、权限、大小写和重命名变化，以及如何识别同一路径被替换成不同仓库或 Worktree。
- **[Open Question]** 子模块检查的状态字段和错误展示粒度。
- **[Open Question]** 是否采纳主/当前工作树、detached HEAD、稀疏检出和隐藏索引状态的默认阻止策略，以及需要保护的其他路径。
- **[Open Question]** CLI 自身并发协调机制的存储和失效锁处理方式。

### 预览、确认与操作日志

- **[Open Question]** Operation ID 格式、熵和可读性。
- **[Open Question]** 预览是否过期及过期时长。
- **[Open Question]** 预览是否在未确认时自动失效，以及并发执行如何消费预览。
- **[Open Question]** 用户二次确认文案、交互方式和非交互调用参数。
- **[Open Question]** 操作日志的存储位置、格式、Schema 版本和文件权限。
- **[Open Question]** 日志原子更新、备份、损坏诊断和仓库移动后的定位策略。
- **[Open Question]** JSON Schema 字段名、reason code 命名、非零退出码分配和向后兼容策略。

### 备份与恢复

- **[Confirmed]** 使用 Operation ID 专用 Backup Ref，P0.3 移除前建立并校验，P0.4 消费恢复。**[Open Question]** 命名、精确创建时点、最终复检顺序和崩溃状态矩阵在对应阶段确认。
- **[Open Question]** Ref 和 Journal 的保留期限、用户清除流程和 Git GC 交互。
- **[Confirmed]** 恢复分支策略 B 已选定；缺失分支显式授权重建，已有不同 Commit 分支不覆盖。**[Open Question]** P0.4 授权交互/非交互参数和完整恢复中断处理仍待设计。
- **[Open Question]** 仓库移动后如何识别原仓库并允许恢复。
- **[Open Question]** 原路径已占用时，是否在后续版本提供显式选择其他路径的操作。MVP 按原路径验收。
- **[Open Question]** 命令命名选择 `restore` 还是 `undo`。本 PRD 建议 `restore` 以表达有限的 Worktree 重建语义。

### MCP 和 Skills

- **[Open Question]** MCP 传输类型、认证/授权方式、工具名称和调用部署模式。
- **[Open Question]** Codex、Claude Code 的支持顺序、Skill 格式、分发方式和兼容版本策略。
- **[Open Question]** Agent 工具调用的确认体验如何与 CLI 的 Operation ID 二次确认保持一致。

### 产品范围

- **[Open Question]** 是否采纳 bare-common Linked 入口的只读支持提案；直接 bare 管理入口仍拒绝。该布局 P0.2+ 的预览/清理/恢复范围及安全门禁另行评审，不由只读支持自动扩大。

- **[Open Question]** 团队场景是否只要求单机多工作树管理，或需要团队共享策略和审计。
- **[Open Question]** 是否在 P1/P2 增加常规创建 Worktree 的能力。P0 中的创建仅用于按记录有限恢复。
- **[Open Question]** P1/P2 是否包含多项只读预览、历史报告或分支清理建议。任何实际分支删除都需单独范围确认。

### 参考资料

本 PRD 中与提交祖先、合并和 Worktree 行为相关的设计应在实现时再次核对所选 Git 最低版本对应的官方文档。

- [Git `merge-base` 官方文档](https://git-scm.com/docs/git-merge-base)
- [Git `merge` 官方文档](https://git-scm.com/docs/git-merge)
- [Git `rebase` 官方文档](https://git-scm.com/docs/git-rebase)
- [Git `replace` 官方文档](https://git-scm.com/docs/git-replace)
- [Git `worktree` 官方文档](https://git-scm.com/docs/git-worktree)
- [Git `status` 官方文档](https://git-scm.com/docs/git-status)
- [Git `update-ref` 官方文档](https://git-scm.com/docs/git-update-ref)
