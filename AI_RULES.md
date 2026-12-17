# AI 操作规则

## 允许的工作

- 读取项目文件、分析需求、设计架构和建立测试计划。
- 在当前任务明确授权时创建或修改指定项目文档和业务代码。
- 使用临时、独立的 Git Fixture 仓库编写和运行测试。
- 通过确定性 Core 和 Safety 逻辑完成 Git 状态判断，不调用 LLM 代替安全结论。
- 在执行前报告影响范围、验证方式和未决风险。

## 文档与范围边界

- 修改 `AGENTS.md` 必须获得用户明确授权。该文件由用户审核后自行维护。
- 修改 `PRD.md`、技术决策、`PROJECT_CONTEXT.md` 或其他长期契约文档时，必须说明原因、范围和影响，并遵守当前任务授权。
- 不进行无关格式化、依赖安装、业务代码开发或文档重写。
- 不将候选结构、性能目标或实验结果写成已实现功能。

规则中已确认的产品/安全边界以 [DECISIONS.md](DECISIONS.md) 为索引；候选实现参见 [P0.1-CONTRACT.md](P0.1-CONTRACT.md)。候选签名、环境策略和版本建议不得自行升级为已确认决定。

## Git 与危险操作

- 未经用户明确授权，不创建或删除 Worktree，不创建或删除分支，不执行清理、恢复、`git reset`、`git clean`、Commit、Push 或远程写操作。
- **[Confirmed]** 任何产品操作和测试均禁止 `git worktree remove --force` 及等效 `-f`/重复 force/失败后强制重试，不以直接递归删除目录替代受保护的产品移除流程。Fixture 不是 force 例外。
- Worktree 目录删除、本地分支删除和远程分支删除始终是三个独立动作。
- MVP 不自动删除本地分支或远程分支，不支持批量强制清理。
- 破坏性测试只能在临时独立 Fixture 仓库中执行，不得直接对用户真实项目仓库做删除、分支重置或远程写操作。

## Git CLI Adapter 要求

- **[Confirmed]** Core 获取和组织 Git 事实，Safety 决定资格/授权/快照/并发，Adapter 只执行/解析，不作产品安全决策；Recovery 组合能力且不绕过 Safety。
- **[Proposal]** 按契约 §8 的 Invocation Policy 解析并核验绝对 Git 路径，以参数数组调用，不用 Shell 拼接；对 Ref/路径逐项校验及使用命令支持的分隔符，历史查询仅用固定完整 OID。
- **[Proposal]** 捕获退出码、stdout、stderr、超时/取消及输出上限；采用严格机器格式/NUL 解析，原始路径无损保留，文本安全转义。失败/超限不能把截断结果作为证据。
- **[Proposal]** 子进程环境对危险 GIT_* 剥离/重设或在无法保证语义时拒绝，未知 GIT_* 默认剥离并只诊断名称，严格策略模式可拒绝；不一律拒绝所有未知变量，不记录环境值。模式及公开参数仍待审核。
- **[Proposal]** 保留 HOME/XDG/USERPROFILE 等正常配置发现来源及系统/global/local 配置，不自动设置 `safe.directory=*`；后续扫描必须尊重正常全局 ignore。helper/alias/editor/credential/network 等风险按命令规避并用 Fixture 验证，不以关闭全部配置代替防护。P0.1 不扫描索引和工作文件，后续写命令的 hooks/filters 策略另行审核。
- **[Proposal]** 禁止隐式 fetch、lazy fetch、修复或维护；逐方法检测能力。Git 2.48.0 仅为非阻塞测试基线建议，缺少某项能力不禁用无关且已验证的只读命令。
- 记录命令阶段和 Git 版本等必要诊断信息，避免把原始命令中的敏感参数写入日志。
- Git 命令成功不代表 Worktree 清理成功。破坏性操作后必须核实路径、Worktree 登记和 HEAD 状态。
- 解析失败、对象缺失、权限失败或 Git 能力未验证时，返回结构化错误并阻止危险操作。

## Worktree Guardian 安全边界

- **[Confirmed]** P0.1 仅 RD → WM → BA → MV 元数据检查，不扫描修改、暂存、未跟踪、ignored、Hidden Index、子模块，不写 Journal/Backup Ref，不输出“干净”或清理许可。元数据中的 Locked 不妨碍只读观察；Prunable 只展示，不能创建可执行预览或自动 prune。
- 清理前必须验证仓库身份、Worktree 登记、路径、分支、HEAD、目标 Commit、已修改文件、暂存区、未跟踪文件、忽略文件、子模块和锁定状态。初始扫描归 P0.2；最终全量扫描、完整 ignored 枚举和身份复查归 P0.3。
- **[Confirmed]** P0 对 ignored 文件严格拒绝，提供路径、数量和手动检查/清理建议，不自动删除；P1 再评估白名单。不完整计数不能宣称完整总数。
- 只有 `VERIFIED` 才能进入清理资格路径。`NOT_MERGED` 和 `INCONCLUSIVE` 都阻止清理。
- **[Confirmed]** P0.3 移除前必须成功持久化必要 Journal/恢复依据、实际建立并核验 Backup Ref；任一失败阻止移除。P0.4 消费恢复依据。**[Open Question]** 精确创建时点、最终复检顺序和崩溃状态矩阵在 P0.3 决定，本规则不提前锁定完整步骤。
- 清理执行必须绑定 Operation ID。执行前必须二次复检。外部进程竞态无法完全消除，结果不明时标记为需要核实并阻止后续危险动作。
- **[Confirmed]** 采用恢复 B：未移动且未被占用的原分支优先复用；原分支不存在时必须显式授权从 Backup Ref 重建；分支存在但指向其他 Commit 时绝不覆盖/重置，已检出的分支不抢占。路径占用、仓库不匹配、Backup Ref 缺失或对象不可读时拒绝覆盖。
- 恢复不承诺未提交、暂存、未跟踪、忽略文件、子模块工作目录内容和完整本地环境。
- 未来 MCP 和 Skills 只能调用 Core 和 Safety 的受保护能力，不能自行执行 Git 删除或绕过确认。

## 输出契约

- P0.1 在内部使用结构化领域结果，面向用户输出人类可读文本，不形成正式版本化 JSON 契约。
- 从 P0.2 开始，JSON 模式 stdout 才提供正式版本化的机器结果。stderr 用于诊断、进度和人类可读提示，不混入 JSON stdout。
- 路径、分支名和 Commit ID 必须无损表达。
- P0.1 已须区分内部领域结果和执行错误；P0.2 起将区分结果发布为稳定 reason code 与公开退出码。Git 祖先查询 0=true、1=false、其他非零=错误，与公开 CLI 数值不是同一契约。
- JSON Schema、字段兼容策略和退出码数值在实现前仍需确认。

## 不确定性处理

- 遇到无法解析、并发、权限、平台能力、Git 版本或对象完整性问题时，不凭猜测继续。
- **[Confirmed]** VERIFIED 为可读 Source=Target 或 Source 在 Target 历史中；NOT_MERGED 只限 Target 严格祖先、端点可解析、提交对象完整、无影响判断的 shallow/replace/grafts；正常完成但证据不足为 INCONCLUSIVE。输入/必需对象读取/进程失败单独报错，不能伪造正常三态；内容保留为 NOT_EVALUATED。
- **[Proposal]** 采用契约 §7 查询顺序：相等优先；非相等检测 replace/grafts 则 INCONCLUSIVE；实际正向祖先证明在 shallow 下仍有效，负向可能截断则 INCONCLUSIVE。不能对 shallow 一概降级，也不能只在 NOT_MERGED 检查特殊父关系。
- 预览、Journal、Backup Ref 或最终状态核实失败时，阻止清理并记录可追踪原因。
