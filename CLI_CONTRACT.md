# CLI 接口 v1

本文件记录 P0.2 起的 **[Proposal，当前实施选择]**。产品保护边界与三态判据沿用已确认需求，不把实现细节追认为用户逐项确认。正式 Schema 为 [output-v1.schema.json](schemas/output-v1.schema.json)。

> Protected Finish F4 已通过本地合并提交 `3b47d4b` 进入 `main`。H2 同步主干文档。H2 的 Windows CLI 构建、106 条独立 smoke 和复核状态以最终验证报告为准。当前等待封板复核，本地 Tag、推送和公开发布尚未执行。写操作实测限于 Windows build 22631、AMD64、固定本地 NTFS。macOS/Linux 未实机测试，写入口关闭。见 [TASK.md](TASK.md#f4-主干与-h2-封板复核)。

## 命令

```text
wtg list [--repo PATH] [--json]
wtg inspect PATH [--repo PATH] [--json]
wtg verify --worktree PATH (--target LOCAL_BRANCH | --target-commit FULL_OID) [--repo PATH] [--json]
wtg cleanup preview --worktree PATH --target LOCAL_BRANCH [--repo PATH] [--json]
wtg cleanup execute OPERATION_ID (--dry-run | --confirm OPERATION_ID) [--repo PATH] [--json]
wtg finish preview --worktree PATH --target LOCAL_BRANCH [--merge-mode <ff-only|merge-commit>] [--repo PATH] [--json]
wtg finish execute FINISH_ID --confirm FINISH_ID [--repo PATH] [--json]
wtg operation OPERATION_ID [--repo PATH] [--json]
wtg restore OPERATION_ID --confirm OPERATION_ID [--rebuild-branch] [--repo PATH] [--json]
```

上述命令均已在本地主干实现。`finish preview` 省略模式时使用 `ff-only`，普通合并须显式选择 `merge-commit`。`finish execute` 使用父预览绑定的模式，确认 ID 须与父 ID 相同。本地目标分支必须显式提供。预览写 common-dir 下的 Guardian 元数据，持久化前要求 Worktree 和 common-dir 通过平台写门禁，未认证返回 PLATFORM_NOT_CERTIFIED，不创建 Journal 或守护锁。预览保留工作文件、索引和分支。INELIGIBLE 是正常预览，必须查看 reason_codes，退出 0 不是清理许可。文本只读命令保留 P0.1 格式，仍不扫描文件。

`wtg operation FINISH_ID [--repo PATH] [--json]` 查询 finish 父记录。`restore` 使用已确认 `REMOVED` 的清理 ID，finish 返回的对应子 ID 位于 `cleanup_operation_id`。[Protected Finish 契约](FINISH_CONTRACT.md)

## 输出和兼容

JSON stdout 恰为一个 UTF-8 对象及换行；诊断只写 stderr。固定字段：schema_version、command、operation_id、status、data、errors、diagnostics；失败 data=null，错误只有 reason_code 和固定说明，绝不序列化内部 GitError.Result/stdout/stderr/环境值或用户文件内容。无效 UTF-8 拒绝输出，不做替换。路径中的 Unicode、空格及可表达控制字符由 JSON 无损转义。

list/inspect 的 data 包含 common_git_dir、object_format、worktrees、file_state=NOT_SCANNED、cleanup_eligibility=NOT_EVALUATED。Worktree 字段为 path、branch、head_commit、registration、metadata_state、is_main、is_linked、locked、prunable、diagnostics。

verify 的 data 包含 source_commit、target_commit、merge_status、evidence、content_retention=NOT_EVALUATED、cleanup_eligibility=NOT_EVALUATED。VERIFIED 仅证明历史包含，不能证明内容未被 revert。

清理预览及清理记录查询的 `data` 包含 operation_id、state、sequence、created_at、updated_at、backup_ref、reason_code、eligible、reason_codes、worktree、source_branch/source_commit、target_branch/target_commit、merge_status、content_retention、policy、files。files 只有路径数组：staged、content_mismatch、untracked、ignored、hidden_index、submodules、active_operations、unsupported。空数组可能为 null；布尔未知为 null，不得当 false。数据结果允许新增字段；已发布字段不得改名/类型/语义，破坏兼容须升级 schema_version。

`finish preview`、`finish execute` 和父记录查询的 JSON `command` 分别为 `finish.preview`、`finish.execute` 和 `finish.operation`。清理记录查询仍为 `operation`。父字段及父子绑定见 [Protected Finish 契约](FINISH_CONTRACT.md#7-operationjson-与兼容)。

## 退出码与原因

| 退出码 | 含义 |
|---|---|
|0|检查正常完成，包括三态任意结果和 INELIGIBLE 预览；消费方须检查 status/eligible|
|1|保留；P0.2 起文本与 JSON 使用同样分类|
|2|参数或 Operation ID 非法|
|3|安全/授权/平台/Guardian锁拒绝|
|4|预览失效、过期、已消费或观测变化|
|5|Git、对象、解析、存储、输出或其他检查错误|
|6|写入后结果不明确，需要人工核实|
|7|`finish.execute` 已确认合并结果（含已包含），并已确定清理未完成|
|8|F3 `finish.execute` 已确认普通合并冲突，父终态已核实且锁已释放，清理未尝试|
|130|变更前取消；变更后中断不得冒称无副作用|

**[Confirmed，Protected Finish F3 契约]** `finish.execute` 保留退出 7 表示已确认合并、清理未完成，新增退出 **8** 表示已确认普通合并冲突且父终态可靠。退出 8 返回 `status=CONFLICT`、`data.state=CONFLICT`、`merge_outcome=CONFLICT`、`cleanup_outcome=NOT_ATTEMPTED`。`target_after`、`post_merge_status` 与 `cleanup_operation_id` 均为 `null`。`MERGE_CONFLICT` 进入 `reason_codes` 和诊断，`errors=[]`。父终态或锁无法核实时仍返回 6。`wtg operation FINISH_ID` 查询成功返回 0，并报告记录中的冲突。冲突门禁按 CommonGitDir 对应的仓库身份生效。同仓库的 `finish preview/execute`、`cleanup preview/execute` 和 `restore` 在原 Target 仍处于冲突期间返回退出 3 和 `MERGE_IN_PROGRESS`，包括其他 Target、冲突前的预览和已有有效清理 ID 的恢复。原 Target 的登记移除、工作树/Gitdir 替换或其他现场证据无法核实时，继续阻止同仓库写入并返回 5 / `CONFLICT_CHECK_FAILED`。旧冲突父 ID 重放仍返回 4。F3 的 v1 Schema、公开退出映射和测试已同步到本地主干，既有退出码含义沿用。[Protected Finish F3 契约](FINISH_CONTRACT.md#531-f3-普通-merge-commit-的六项契约决定)

F3 身份、签名与 hooks 检查已证实不合格时，`finish.preview` 返回 0 和 `INELIGIBLE`。`finish.execute` 已证实绑定证据漂移时返回 4。检查无法完成时返回 5。

核心错误原因沿用 INVALID_ARGUMENT、PATH_UNAVAILABLE、NOT_REPOSITORY、UNSUPPORTED_BARE、UNSUPPORTED_REPOSITORY_LAYOUT、GIT_UNAVAILABLE、UNSUPPORTED_CAPABILITY、GIT_EXECUTION、TIMEOUT、CANCELED、PERMISSION_DENIED、OUTPUT_PARSE、OUTPUT_LIMIT、REF_UNRESOLVED、OBJECT_UNAVAILABLE、STATE_CHANGED、ENVIRONMENT_POLICY、WORKTREE_REGISTRATION。

资格原因包括 LINKED_WORKTREE_REQUIRED、INCOMPLETE_REGISTRATION、WORKTREE_LOCKED、WORKTREE_PRUNABLE、SOURCE_BRANCH_REQUIRED、DISTINCT_TARGET_BRANCH_REQUIRED、SHARED_BRANCH、MERGE_NOT_VERIFIED、FILE_SCAN_INCOMPLETE、EXTERNAL_OBJECT_STORAGE、STAGED_FILES、TRACKED_CONTENT_MISMATCH、UNTRACKED_FILES、IGNORED_FILES、HIDDEN_INDEX、SUBMODULES、ACTIVE_GIT_OPERATION、UNSUPPORTED_FILE_STATE、PROTECTED_PATH。原始字节差异不推断原因，Git报clean也不覆盖该拒绝。

Journal 错误包括 OPERATION_UNAVAILABLE、JOURNAL_CORRUPT/INVALID/CHANGED、STORAGE_PATH/READ/WRITE/EXISTS/LIMIT/ENCODING、RANDOM_FAILED、GUARDIAN_LOCKED、LOCK_OWNER_CHANGED、LOCK_RELEASE_FAILED。预览错误包括 PREVIEW_CHANGED/EXPIRED/CONSUMED、SAFETY_REFUSED、REPOSITORY_MISMATCH、POLICY_UNSUPPORTED、SNAPSHOT_ENCODING；未知关键错误拒绝。

Journal 状态 PREVIEWED / INELIGIBLE，校验不再成立则追加 INVALIDATED，不回退旧世代。缺世代、最新截断或摘要不符均拒绝；整个后缀文件完全丢失/回滚不能由链单独检测。P0.3 必须独占创建 Backup Ref，已有 Ref 即使同 Commit 也拒绝重放。预览不是锁定工作区的预约；Guardian锁只协调Guardian进程，不阻止其他Git/编辑器写入。File.Sync和摘要链不保证断电事务或同权限恶意进程防护。保留整个 wtg 元数据与未来 Backup Ref，不提供自动GC。

## P0.3 写操作契约

`wtg cleanup execute ID --confirm ID [--repo PATH] [--json]` 是显式第二次授权，两个 ID 必须相同，默认拒绝，非交互也不能省略。`--dry-run` 重扫并比较同一预览，失效仍永久记录。Dry Run 会获取守护锁并可能更新 Journal，因此同样在获取锁前执行平台写门禁。Backup Ref 创建和 Worktree 移除由已确认的正式执行触发。没有 force、自动确认、批量或分支删除选项。

状态为 PREVIEWED → PREPARING → REMOVING → REMOVED，关键证据变化则 INVALIDATED，写入后无法确认则 NEEDS_REVIEW/退出 6，保留现场供核实。PREPARING 前持久化原始快照，Backup Ref 为 `refs/wtg/backup/<operation-id>`，必须为直接 Ref，符号 Ref 和已有同 OID Ref 均拒绝。创建和每次读取都核验原始对象为 commit、正文可读、内容摘要与 OID 一致以及提交结构可解析。Ref 建立后再次完整观察，保留早一轮文件扫描及其后的 MetadataFence，核验登记、分支、目标、共享检出、相关历史和 Backup Ref 后再进行最终全量文件扫描并比较预览。最终扫描后复查保护路径和取消状态，然后普通 Git 移除。成功还须确认目录与登记消失、本地分支未移动及备份 commit 仍可读。

Guardian锁只协调Guardian，任何最后读取和Git移除之间仍可能有外部并发写入；多资源不是原子事务，完全丢失Journal后缀也不是摘要链能检测的。已有Ref阻止重放；出现失败/部分删除/核实或最终Journal失败时保留Ref与现场供人工核实。恢复只消费确认REMOVED的操作，不盲目重放不明状态。

首版仅 Windows build22631 AMD64、固定本地 NTFS 实测支持。preview、execute（含 Dry Run）和 restore 均在元数据持久化或获取守护锁前执行平台写门禁，其余平台返回 PLATFORM_NOT_CERTIFIED。macOS/Linux 仅交叉编译，未实机运行测试。性能候选值仍待审核，当前完整保护链可能数十秒至数分钟，未达到 PRD 候选预览 2 秒/P95 目标。
原始字节策略另拒绝会在普通checkout中转换内容的text/crlf/eol/ident/filter/working-tree-encoding属性、autocrlf转换，以及尚未支持的conditional/worktree特定配置。属性从固定Source Commit查询且保留普通info/global/system来源；检查不完整或输出超限不放行。不运行helper/转换来尝试证明安全。Windows对每个文件、目录、Worktree根和.git marker枚举NTFS命名流，有额外流或枚举失败均拒绝。对象存储有界遍历中的任一link/reparse均不得报可靠LOCAL。写操作范围不包含这些被拒绝布局。
P0的显式转换属性检查保守拒绝显式禁用值，避免Git的unset/unspecified保留字与用户字面值混淆；这些仓库可使用只读命令，后续版本再扩展。

## P0.4 有限恢复契约

`wtg restore ID --confirm ID [--rebuild-branch] [--repo PATH] [--json]`，恢复确认和缺失分支重建是两项独立授权。只接受REMOVED，重复RESTORED或不明状态拒绝；不继承预览有效期，也不要求旧Target仍在原Commit。只恢复原路径、本地分支、Commit和仓库关联；不是未提交/未跟踪/ignored/子模块内容或完整开发环境恢复。

**[Confirmed，Protected Finish F3 契约]** `restore` 在同一仓库锁内、写入 `RESTORING` 前检查退出码一节规定的冲突门禁。原 Target 仍有冲突证据时返回 3 / `MERGE_IN_PROGRESS`，无法核实时返回 5。受到门禁阻止时保留 `REMOVED` 和 Backup Ref。现场已核实解除后，可用原清理 ID 重新发起恢复，并通过现有恢复检查。

恢复要求原路径完全不存在（含空目录/普通文件/悬空链接均占用或不支持），父目录身份未变，仓库身份匹配，直接Backup Ref仍指向Source且实际本地tree/blob可读，当前转换/路径策略可安全支持。原分支存在时必须未移动且未被占用；不存在时无--rebuild-branch拒绝，授权后只用普通worktree add -b与固定OID，绝无-B/reset/覆盖。恢复禁hooks/fsmonitor/自动维护/递归子模块/远程猜测与协议。

写前RESTORING，完成新关联/分支/HEAD/实际文件/共享检出/Ref后置核实后RESTORED；任何写入后失败、取消、后置核实失败或最终日志失败均RESULT_UNCERTAIN，保留现场、分支和Ref；可记录则RESTORE_NEEDS_REVIEW，不自动回滚/删除或重试。相关reason包括RESTORE_STATE_REFUSED、RESTORE_PARENT_CHANGED、RESTORE_CHECKOUT_UNSUPPORTED、BRANCH_CHECKED_OUT、BRANCH_CONFLICT、BRANCH_REBUILD_AUTHORIZATION_REQUIRED、PATH_OCCUPIED、BACKUP_REF_INVALID、REPOSITORY_MISMATCH。恢复后的目录身份和Gitdir可以不同，未承诺恢复文件mtime/权限环境。跨资源/外部并发仍不是原子过程。
