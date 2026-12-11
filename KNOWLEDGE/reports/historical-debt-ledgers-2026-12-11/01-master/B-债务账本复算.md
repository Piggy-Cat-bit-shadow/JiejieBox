# B · 历史债务账本独立复算（只读取证）

- 审计员：`audit-b-debt`（独立账本审计员，只读；未修改源码仓、未做 git 写操作、未触发 CI、未改封包内文件）
- 审计时间：2026-12-05 17:2x–18:0x（Asia/Shanghai）
- 封包：`C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\`
- 主仓：`C:\Deepseek\JiejieBox` @ `testing` = `e63ffd175a5d35cd167003e120bfe253eda3355f`（`origin/testing` 同点），工作区 2 处未提交 gitlink（`clients/android`、`clients/desktop`）
- 工具链：`python 3.12.14`（`C:\Users\Jie\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\python\python.exe`）、`git`
- 全部脚本与真实输出留在 `audit\B-verify\`（写入仅限本目录）

**本阶段产物（绝对路径）**

| 产物 | 路径 |
| --- | --- |
| 本报告 | `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-债务账本复算.md` |
| 待处理队列 | `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-待处理队列.tsv`（244 数据行 + 表头，11 列） |
| 复跑脚本与原始输出 | `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-verify\`（8 个 .py + 7 个 .out.txt/.tsv） |

> 口径声明：本文严格区分**「账本声称」**与**「我实测」**。凡本机测不出的，写「未验证」，不写成通过。

---

## 0. 结论摘要

| # | 结论 | 强度 |
| --- | --- | --- |
| 1 | 封包完整：ZIP SHA256 与阈值一致；`SHA256SUMS.txt` **465/465** 逐条哈希与字节数全中；ZIP **466/466** 条目与解包目录**逐字节相同**。唯一差异是自指的 `2026-12-05-final.zip.sha256` 不进 ZIP（预期） | **实测通过** |
| 2 | 账本复算**逐项命中基线**：379 行 / 377 唯一 id / 244 needs_work / 10 个状态计数**全部 diff=0**。`owners.tsv` 与 `seeds-all.tsv` 的 379 个 `(group,id)` **完全 1:1**，244 条动作、244 条前置，零空值 | **实测通过** |
| 3 | 但**封包认证的不是当前仓**：终审候选 `eb5ce96c6` 之后仓里又进了 **26 个提交**（`e63ffd175`），其中 1 个改了 `NEW-DS-01` 的证据文件。封包的"通过"不覆盖当前树 | **实测** |
| 4 | 唯一 P1（`DS-02` 本地准入超时）**在 379 行账本里没有对应行**；其 3 个修复提交被账本**零引用**。该 P1 的闭环只存在于 `06-取证\impl-ds02\` 与终审链，无法在账本内追踪 | **实测** |
| 5 | `g11-dsrt/DS02`（URLTest 双栈）与旧审 P1 `DS-02`（准入超时）**确实是两个不同条目**，复合键本身没问题；但 `DS-02` 这个标签被**三方复用**，`06-取证\impl-ds02\` 直接用裸 `DS-02` 命名，违反包内自己定的「引用编号必须带来源前缀」规则 | **实测** |
| 6 | 6 类历史缺件：**2 类已补/已逐条列**（11-19 的 28、U08 证据与字段订正）、**3 类未补**（11-18 128、12-02 427、11-11 16 锚点），退役批 2 条仍 HOLD 且**无行** | **实测** |

---

## 1. 封包完整性校验（任务 1）

### 1.1 ZIP 实际 SHA256

```
9DAF56F3D746BFF7BAD27B3C65C47C03F5F96DEEB0DAB05EAE868AC185152421
```

与任务给定阈值 `9daf56f3…152421`、与包内 `2026-12-05-final.zip.sha256` 三方一致。ZIP 大小 2,071,911 B，`zipfile.testzip()` = `None`（CRC 自检无坏块）。

### 1.2 SHA256SUMS.txt 逐条核对（不是抽查，是全量）

```
SHA256SUMS.txt: utf-8 decode OK, bytes=53165, BOM=False
SHA256SUMS.txt 解析: 有效行=465, 语法异常=0
解包目录实际文件数（不含 .zip）= 467

== A. SHA256SUMS vs 解包目录 ==
  完全一致(哈希+字节数) = 465
  SHA256 不符        = 0
  字节数不符         = 0
  SUMS 列出但目录缺失 = 0
  目录存在但 SUMS 未列 = 2
    EXTRA 2026-12-05-final.zip.sha256
    EXTRA SHA256SUMS.txt
```

**465/465 全中**（任务要求"至少 40 个"，实际做了全量）。两个"未列"文件：`SHA256SUMS.txt` 自身与 ZIP 指纹旁证文件，均属自指，属预期。

> 注：`SHA256SUMS.txt` 是**合法 UTF-8 无 BOM**。用 PowerShell `Get-Content` 直接看会显示乱码（控制台按 ANSI 解码所致），这不是文件缺陷。本审所有文本读取走 Python `encoding="utf-8"`，避免该假象。

### 1.3 ZIP 内容 vs 解包目录

```
ZIP CRC 自检 testzip() = None
ZIP 文件条目数 = 466
ZIP∩目录 同名文件 = 466
内容不一致         = 0
仅 ZIP 有 / 仅目录有 = 0 / 1
  ONLY-ON-DISK  2026-12-05-final.zip.sha256
```

**466/466 逐字节相同，0 处内容差异**。ZIP 无包装层前缀，展开即为 12 个阶段目录。

### 1.4 关键文件专项（任务点名 + 索引六件）

| 文件 | 在 SUMS | 在目录 | 在 ZIP | SUMS 与实际一致 | SHA256（实测） |
| --- | :-: | :-: | :-: | :-: | --- |
| `README-审核入口.md` | ✔ | ✔ | ✔ | ✔ | `d9504999db91…b274949` |
| `轮次边界.md` | ✔ | ✔ | ✔ | ✔ | `b8ea9fe77d02…4ce95b` |
| `05-账本/seeds-all.tsv` | ✔ | ✔ | ✔ | ✔ | `2a96d81a8c0c…dbd35fc` |
| `05-账本/owners.tsv` | ✔ | ✔ | ✔ | ✔ | `2357ceff7f1f…eb9b43` |
| `05-账本/sources.tsv` | ✔ | ✔ | ✔ | ✔ | `4c0a2178d720…002f6` |
| `05-账本/batches.tsv` | ✔ | ✔ | ✔ | ✔ | `2c1cd7ae89e7…436aa4` |
| `05-账本/coverage-328.md` | ✔ | ✔ | ✔ | ✔ | `c8ba26f1d75f…eaade` |
| `05-账本/mapping-116-328.md` | ✔ | ✔ | ✔ | ✔ | `80500fedb566…47a47` |
| `05-账本/work-packages.md` | ✔ | ✔ | ✔ | ✔ | `d81d55f59e89…654e33` |
| `05-账本/evidence-index.md` | ✔ | ✔ | ✔ | ✔ | `a2170616d757…4a3680d` |
| `10-自审与终审/Codex终审-第7轮-回复.md` | ✔ | ✔ | ✔ | ✔ | `c9d0e13ec742…e7d82076` |

**六件索引实际位置**：任务说"索引还应在同目录"。实测**不在**封包根，全部在 `05-账本\` 下（`sources.tsv`、`batches.tsv`、`coverage-328.md`、`mapping-116-328.md`、`work-packages.md`、`evidence-index.md`）。内容齐备，仅位置与任务描述不符，且 `README-审核入口.md` 的目录表已正确指向 `05-账本`。**不构成缺件**。

### 1.5 校验结论

**封包完整性：通过，无一处不一致。** 唯一提示是 §4.4 与 §5 的**文档计数陈旧**（不是文件损坏）。

---

## 2. 账本独立复算（任务 2）

### 2.1 行数与唯一性

| 指标 | 实测 | 基线声称 | 差 |
| --- | ---: | ---: | ---: |
| 数据行数 | **379** | 379 | **0** |
| 唯一 `id`（不分 group） | **377** | 377 | **0** |
| 唯一 `(group,id)` 主键 | **379** | — | — |
| 重复 `(group,id)` | **0** | — | — |
| 完全相同 `title` 的重复组 | **0** | — | — |
| `_group` 数 | **16** | — | — |
| 列数 | **17** | — | — |

**`(group,id)` 主键干净：379 行 = 379 个唯一复合键**，无一行重复。`owners.tsv` 同为 379 行 379 键，与 `seeds-all.tsv` **双向零缺失、零孤儿**。

### 2.2 状态分布：实测 vs 基线（逐项 diff）

| status | 实测 | 声称 | diff |
| --- | ---: | ---: | ---: |
| FIXED_AND_VERIFIED | 117 | 117 | **0** |
| CONFIRMED_OPEN | 84 | 84 | **0** |
| PARTIAL | 56 | 56 | **0** |
| IMPLEMENTED_VERIFICATION_OWED | 40 | 40 | **0** |
| DESIGN_DECISION_REQUIRED | 32 | 32 | **0** |
| EQUIVALENT_IMPLEMENTATION | 21 | 21 | **0** |
| NOT_APPLICABLE | 11 | 11 | **0** |
| BLOCKED_BY_ENVIRONMENT | 9 | 9 | **0** |
| UNVERIFIED | 6 | 6 | **0** |
| SUPERSEDED | 3 | 3 | **0** |
| **合计** | **379** | **379** | **0** |

**10 个状态全部 diff=0，无未申报状态，无声称却缺失的状态。** 基线状态分布**完全属实**。

### 2.3 `needs_work` 分布

| 取值 | 行数 |
| --- | ---: |
| `NO` | 135 |
| `VERIFY` | 86 |
| `YES` | 85 |
| `DECIDE` | 73 |
| **`!= NO`（基线口径）** | **244** |

`244` 与基线声称**完全一致**（diff=0）。注意口径：若只取 `{YES, DECIDE}` 则仅 **158** 行——基线用的是 `!= NO`，包含 86 条 `VERIFY`。

### 2.4 `owners.tsv` 不变量（比基线自称更强）

| 不变量 | 实测 |
| --- | --- |
| owners 行数 | 379 |
| 唯一 `(group,id)` | 379（重复 0） |
| seeds 有键 / owners 缺 | **0** |
| owners 有键 / seeds 无 | **0** |
| `owner` 字段为空 | **0** |
| `acceptance_action` 非空 | **244**（恰等于 needs_work!=NO） |
| `required_condition` 非空 | **244** |
| needs_work==NO 却有 acceptance | **0** |

**这是一条强不变量：`acceptance`/`prerequisite` 的填充集与 `needs_work != NO` 的集合逐行相等，无一多、无一一少。** 据此"每一条 needs_work!=NO 的行都有 owner、验收动作与前置条件"**成立**。

owner 取值 12 种：`protocol` 149、`kernel` 40、`lifecycle` 30、`route` 29、`release` 25、`daemon` 25、`apple` 23、`runtime` 20、`client` 19、`deps` 11、`ci` 5、`adapter` 3。

### 2.5 差异逐项清单（复算得到的所有"不一致"）

复算本身**零差异**。以下 6 项是**文档层面**与实测不符，全部可定位、可修：

| # | 位置 | 文档声称 | 我实测 | 性质 |
| --- | --- | --- | --- | --- |
| D1 | `README-审核入口.md:13` | 表外新增 **46 条（45 `NEW-*` + G11）** | 表外 **49 条 = 46 `NEW-*` + 1 `G11` + 2 条 `fix-ledger-2` 十六进制 id**（`d0698c55a8c9`、`85a3914d5a`） | 陈旧：沿用 376 行快照 |
| D2 | `README-审核入口.md:13` 隐含算式 | 330 + 46 = 376 | 330 + 49 = **379** | 同上 |
| D3 | `05-账本\coverage-328.md:16` | seeds 总规模 **376 行 / 374 唯一 id** | **379 / 377** | 陈旧（页头自述 00:32 快照） |
| D4 | `05-账本\coverage-328.md:100` | `work_pkg` 268 个取值 / 267 具名 / **21 行空值 `—`** | **270 个取值 / 20 行空值 `—`** | 陈旧；包内 `audit-coverage-r2` 早在 376 行时就已指出该段应为"267/266/20" |
| D5 | `05-账本\coverage-328.md:128` | `needs_work` 仍为 YES 77 / VERIFY 76 / DECIDE 66 / NO 111 | YES 85 / VERIFY 86 / DECIDE 73 / NO 135 | 陈旧 |
| D6 | `05-账本\L1-ACCEPTANCE-FILL.md:109` | "恢复 **248** 条动作" | 最终 `owners.tsv` **244** 条 | 陈旧（终版已收敛到 244） |

`coverage-328.md` §6 的 330 行合计**不是错误**——它明确标的是"328 内的 330 行"，与全表 379 行是两个分母，文档已自行说明。

`coverage-328.md` 的核心结论**成立**：我独立按前缀复算，**328 个编号 100% 有行，命中 330 行（L02、L03 各占 2 行），未命中 0**。

### 2.6 账本内部逻辑一致性（"账本存疑"判定）

扫描 `status × needs_work` 的 20 种组合，其中 3 类形态可疑：

| 形态 | 行数 | 判定 |
| --- | ---: | --- |
| `FIXED_AND_VERIFIED` 但 `needs_work != NO` | **8** | **可解释**：7 条 `VERIFY`（修复已落地但缺更强用例）+ 1 条 `DECIDE`（`NEW-CT-02` 修完仍待裁决是否删 API）。`notes` 逐条写明原因，**不属矛盾** |
| `CONFIRMED_OPEN` 但 `needs_work == NO` | **0** | 干净 |
| `IMPLEMENTED_VERIFICATION_OWED` 但 `needs_work == NO` | **0** | 干净 |
| `NOT_APPLICABLE`/`SUPERSEDED` 但 `needs_work != NO` | **1** | **真矛盾**：`g5-apple/AP08` = tvOS 61 条历史记录，`status=NOT_APPLICABLE` 同时 `needs_work=DECIDE`，而 `notes` 自述"Makefile 仍把 SFT 放进 `build_all/release_tvos`"，即已声明不验证的产品仍随 `make release` 走 |

8 条 `FIXED+VERIFY` 明细（都在队列里，不构成账本错误）：

| 组/id | needs_work | 缺的是什么（摘自 notes） |
| --- | --- | --- |
| `g11-dsrt/DS02` | VERIFY | URLTest 无专属并行转发测试（`parallel_passthrough_test.go:63` 只测 Selector） |
| `g12-rspw/RS10` | VERIFY | 唤醒错峰需 fake clock 用例断言顺序 |
| `g12-rspw/PW07` | VERIFY | 映射表单测 + OEM 电平需 Android 真机 |
| `g12-rspw/PW09` | VERIFY | resync 退避/分片组装用例 |
| `g13-obct/CT07` | VERIFY | gRPC 分片矩阵用例 |
| `g13-obct/NEW-CT-02` | DECIDE | `Store.Rollback` 无生产调用者，删还是接 |
| `g14-dp/DP10` | VERIFY | 共享创建取消交错组合单测 |
| `g14-dp/DP11` | VERIFY | XMUX 池关闭竞态组合单测 |

---

## 3. 待处理队列（任务 3）

产物：`B-待处理队列.tsv`，**244 数据行 + 1 表头 = 245 物理行，11 列，0 空值，`audit_verdict` 全部落在 6 值枚举内**。

### 3.1 分类结果（244 行全覆盖）

按**约束瓶颈**分类（先命中先归，规则见 §3.4）：

| audit_verdict | 行数 | priority |
| --- | ---: | :-: |
| `需CI/宿主` | **80** | P4 |
| `需产品裁决` | **73** | P3 |
| `前置缺失` | **47** | P5 |
| `可立即修` | **31** | P2 |
| `证据齐待核销` | **12** | P1 |
| `账本存疑` | **1** | P0 |
| **合计** | **244** | |

与任务给的五个通俗类目对应：

| 任务类目 | 本表 verdict | 行数 |
| --- | --- | ---: |
| 可立即本机修 | `可立即修` | **31** |
| 需 CI 或宿主 | `需CI/宿主` | **80** |
| 需产品裁决 | `需产品裁决` | **73** |
| 已有证据但未核销 | `证据齐待核销`（本机可闭环部分） | **12** |
| 前置缺失 | `前置缺失` | **47** |
| （额外）账本自相矛盾 | `账本存疑` | **1** |

**另一视角（按状态看"证据待闭环"的 48 行）**：`IMPLEMENTED_VERIFICATION_OWED` 40 + `FIXED` 且 `needs_work=VERIFY` 8 = **48 行**，其中

- **12 行本机即可闭环**（`证据齐待核销`）
- **31 行受宿主/CI 约束**（需真机、Linux netns、macOS/Xcode、官方对端等）
- **3 行前置缺失**、**2 行需产品裁决**

即：**48 条"只差一次复跑"的条目里，只有 1/4 现在就能在本机核销。**

### 3.2 状态 × 判定交叉（诊断用）

| status | 前置缺失 | 可立即修 | 需CI/宿主 | 需产品裁决 | 证据齐待核销 | 账本存疑 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| CONFIRMED_OPEN (84) | 17 | 18 | 25 | 24 | – | – |
| PARTIAL (56) | 12 | 10 | 19 | 15 | – | – |
| IMPLEMENTED_VERIFICATION_OWED (40) | 3 | – | 29 | 1 | 7 | – |
| DESIGN_DECISION_REQUIRED (32) | – | – | – | 32 | – | – |
| EQUIVALENT_IMPLEMENTATION (21→8) | – | 3 | 5 | – | – | – |
| FIXED_AND_VERIFIED (8) | – | – | 2 | 1 | 5 | – |
| BLOCKED_BY_ENVIRONMENT (9) | 9 | – | – | – | – | – |
| UNVERIFIED (6) | 6 | – | – | – | – | – |
| NOT_APPLICABLE (1) | – | – | – | – | – | 1 |

### 3.3 声明状态与证据不符的条目（任务 3 尾项）

判定方法（可复跑、可反驳）：从每行的 `evidence_cmd`/`regression`/`notes`/`evidence_locs` 抽出 `Test[A-Za-z0-9_]{6,}` 用例名，再到 `07-原始日志` 全文检索。**关键前置**：先把 `07-原始日志` 里 56 个**账本/分析中间件**（如 `fix-l1\_rows185.txt` 914 行账本行转储、`audit-coverage*\*.txt`）从"原始日志"中剔除——否则会把账本工作文件当成测试日志，得出虚高的"有证据"率。

```
07-原始日志 分类：RAW（原始执行日志）220 文件 / 2,905,128 字符
                  ANALYSIS（分析中间件） 56 文件 /   558,818 字符
```

#### (a) 标 `FIXED` 但拿不出对应原始日志

117 条 `FIXED` 中：**104 条 `evidence_cmd` 里根本没有用例名**（证据形态是源码行号 / commit，`evidence_level = VERIFIED_SOURCE` 的 67 条 + `VERIFIED_UNIT` 32 条 + `GIT` 4 条 + `ARTIFACT` 1 条）。对这类行"无测试日志"是**预期**，与 `evidence_level` 自洽，**不算不符**。

真正可疑的是**自称跑了用例**的 13 条：

| 情形 | 行数 | 条目 |
| --- | ---: | --- |
| 用例名能在**RAW 原始日志**里找到 | **5** | `NEW-CI-XHTTP-PIPELINE`、`DS01`、`NEW-CT-01`、`NEW-CT-03`、`M05` |
| 用例名**只在账本/分析中间件里出现**，无原始执行日志 | **8** | `U13`、`CT07`、`DP10`、`DP11`、`H23`、`NEW-H-01`、`LX11`、`AM02` |

**这 8 条是"声明已验但证据只在我方账本工作文件里"**：`U13` 引 `TestSSHHandshakeIsBoundedWithoutADeadline`（3.00s FAIL→0.333s PASS）、`H23`/`NEW-H-01` 引 `TestPackagedServiceKeepsLeastPrivilege`、`DP10`/`DP11` 引共享创建/关闭竞态用例——**结论很可能是真的**（源码侧我已独立核到，见 §5），但**封包里没有那次运行的原始 stdout**。建议补归档或把 `evidence_level` 降为 `VERIFIED_SOURCE`。

#### (b) 标 `IMPLEMENTED_VERIFICATION_OWED` 但证据其实已在包内

40 条中，**3 条**其 `evidence_cmd` 指定的用例已能在 RAW 日志中检索到，说明"验证"其实已经发生过：

| 组/id | 证据文件 | 说明 |
| --- | --- | --- |
| `g13-obct/CT02` | `07-原始日志\fix-c1a\green-full-verbose.log` | `TestAConfigurationTheDiskRefusedIsReportedAsDegraded` 已在绿日志里 |
| `g13-obct/CT03` | `07-原始日志\fix-c1a\green-full-verbose.log` | `TestABuildFailureAfterAParseableCandidateRecoversToTheStoredDocument` 已在绿日志里 |
| `g14-dp/DP08` | `07-原始日志\impl-masque-admit\commands.log` | `TestMASQUESelfToSelf` 命中；且该行 `evidence_cmd` 已内联写 `→ PASS 0.80s（2026-12-04 Windows）`，`evidence_level` 已是 `VERIFIED_INTEGRATION` |

**`DP08` 最应改判**：证据等级已是 INTEGRATION、命令内联写了 PASS、日志在包内——却仍挂 `IMPLEMENTED_VERIFICATION_OWED`。

#### (c) 声称红→绿但日志里找不到该用例

6 条：`U13`、`DP07`、`H23`、`NEW-H-01`、`NEW-L-02`、`NEW-S-01`。其中 `DP07`/`NEW-L-02` 共用 `TestAPanickingCleanup`，`H23`/`NEW-H-01` 共用 `TestPackagedServiceKeepsLeastPrivilege`——**同一条红→绿证据被两行共用**，建议在账本里显式标注"共用同一次运行"，避免被读成两次独立验证。

#### (d) 封包范围内全部 379 行的 RAW 可指认率

| status | 总数 | 有 RAW 日志 | 占比 |
| --- | ---: | ---: | ---: |
| FIXED_AND_VERIFIED | 117 | 5 | 4.3% |
| BLOCKED_BY_ENVIRONMENT | 9 | 1 | 11.1% |
| UNVERIFIED | 6 | 1 | 16.7% |
| IMPLEMENTED_VERIFICATION_OWED | 40 | 3 | 7.5% |
| PARTIAL | 56 | 1 | 1.8% |
| 其余 5 类 | 151 | 0 | 0% |

低比例**不是缺陷**——多数 `FIXED` 是源码级核验，本就不产生运行日志。**但账本无法从"某行"导航到"某次运行"这一点是真实的**：379 行里只有 11 行能靠用例名直接落到包内某个 RAW 日志。

---

## 4. 源码实际状态交叉核对（任务 4）

### 4.1 核对方法

1. **全量 117 条 `FIXED_AND_VERIFIED`**：解析 `evidence_locs` 的每个仓库相对路径，`git cat-file -e HEAD:<path>` 判存在；引用行号与 `HEAD` 文件行数比较判"行号越界"；`evidence_cmd` 的字面量在 `HEAD` 上 `git grep -F` 判命中；`commit:<sha>` 用 `git cat-file -e <sha>^{commit}` 判存在。**方法：只读 git 命令，不改工作区。**
2. **抽样 26 条**覆盖 15 个组，逐条人工复核 token（区分"我的正则抽取不当"与"真不符"）。
3. **依赖仓**：`C:\Deepseek\sing-quic`、`sing-tun`、`sing`、`quic-go`、`sing-anytls`、`cronet-go`、`mieru`、`sing-box-dashboard` 内 `git grep` 核对。
4. **后续合并覆盖**：`git diff --name-only eb5ce96c6..HEAD` 取终审后被改的 32 个文件，与证据路径求交，交集项逐个复查修复是否仍在。

### 4.2 全量结果

| 检查 | 结果 |
| --- | --- |
| `evidence_locs` 引用的仓库内路径在 HEAD 缺失 | **2 条**（详见 4.3） |
| 引用行号超出 HEAD 文件行数（行号越界） | **3 条** |
| `commit:<sha>` 在本仓不存在 | **0 条** |
| `evidence_cmd` 可抽出字面量且命中 | 59 条 |
| `evidence_cmd` 无可抽字面量（形态为 `git show`/`go test`/`Get-Content`） | **48 条**（属我抽取器限制，**不计为不符**） |

**117 条 `FIXED` 的证据文件、提交、代码机制，无一条被证伪。** 0 个 `commit:` 悬空。

### 4.3 两处路径不符（真实缺陷）

**(1) `g15-h/H03`（auto_route=false 的 IPv6 接口规则）** — `evidence_locs` 含

```
transport/openvpn/device_system.go:108
transport/openconnect/device_system.go:108
```

`git log --all -- 'transport/openvpn/*'` 显示该路径**在本仓从未存在**；仓内实际是 `adapter/openvpn.go`、`adapter/openconnect.go`、`cmd/sing-box/cmd_api_openvpn*.go`。历史记录本身引的是 `transport/device/system.go:115-116`。**修复本身是真的**：`IPRoute2TableIndex` 在 `protocol/tun/inbound.go:48-51` 落地，并有 `protocol/tun/inbound_route_test.go:16 TestIPRoute2TableIndexWithoutAutoRoute` 断言。→ 仅证据路径写错。

**(2) `g6-cam/C05`（Dashboard 四处 CSS lint）** — `evidence_locs` 为

```
src/views/ProfileViews.module.css:3
stylelint.config.js:1
```

在 JiejieBox 仓内不存在（该仓 `clients/` 只有 android/apple/desktop 三个 submodule）。实际位于独立仓 `C:\Deepseek\sing-box-dashboard`（`src/views/ProfileViews.module.css` 337 行，`stylelint.config.js` 存在，工作区干净，`d828b13 style(dashboard): profile CSS uses the design tokens` 已提交）。**修复为真，但该仓不在 JiejieBox 的 15 仓 pin 集内**（`release/source-lock.json` 未记录它）→ 证据落在**未 pin 的工作副本**上，可追溯性弱。

### 4.4 三处行号越界（陈旧行号）

| 组/id | 引用 | HEAD 实际行数 |
| --- | --- | --- |
| `g10-fpv/PV10` | `daemon/provider_refresh_rpc.go:60` | 56 |
| `g15-h/H16` | `option/format_roundtrip_test.go:128` | 127 |
| `g4-llx/LX03` | `transport/v2raygrpclite/service_name.go:70` | 63 |

另有"行号在范围内但语义已漂移"的一类，抽样即命中：`g3-dm/D07` 引 `protocol/socks/guard.go:63`，而 `SyscallConn` 实际在 `:72/:74/:92/:93`。包内 `audit-coverage-r2\report.md:18,56` 早已独立指出 `D07/U11/P07/U13/NEW-CT-01/NEW-CT-02` 行号停在修复前位置——**与我的独立抽样互证**，说明这是系统性问题而非孤例。

### 4.5 抽样 26 条的实质核对（逐条）

| 组/id | 声称 | 我实测 | 判定 |
| --- | --- | --- | --- |
| `g1-tu/U08` | Netlink 溢出后邻居表刷新 | `route/neighbor_resolver_linux.go:110 subscribeNeighborUpdates` 在；`commit:e165914fc` 在；WSL 3/3 PASS + 变异 2 FAIL 日志在包内 | **真** |
| `g1-tu/U13` | SSH 握手超时 | `protocol/ssh/outbound.go:167 context.WithTimeout(ctx, sshHandshakeTimeout)` 在；`70904f132` 在 | **真**（日志缺，见 §3.3） |
| `g2-p/P01` | AnyTLS 真半关闭 | `route/conn.go:1252 duplexDst.CloseWrite()` 在 | **真** |
| `g2-p/P07` | VLESS Encryption 半关闭 | `protocol/vless/encryption/common.go:196 func (c *CommonConn) CloseWrite()` 在；`784f6d6aa` 在 | **真** |
| `g3-dm/D07` | SOCKS AddressGuard 暴露 SyscallConn | `guard.go:92 func (g *syscallConnAddressGuard) SyscallConn()` 在；`5c5fcaef0` 在 | **真**（行号陈旧） |
| `g3-dm/M05` | XHTTP H3 创建准入 | `transport/v2rayxhttp/client.go:122 guard.AdmitCreation(admitCtx, "xhttp/h3", create)` 在 | **真** |
| `g3-dm/M06` | MASQUE H3 创建准入 | `transport/http/client_h3.go:20` 已 import `resourceguard`，`:351` 引用 `resourceguard.IsLocalRejection` —— 正是账本 notes 指定的修复位置 | **真** |
| `g4-llx/L04` | URLTest 锁序 | `protocol/group/urltest.go:932 updateAccess sync.Mutex` 在 | **真** |
| `g4-llx/LX07` | DNS/Outbound 跨类型环 | `adapter/outbound/cross_kind_cycle.go:94 ValidateCrossKindCycles` 在 | **真** |
| `g10-fpv/PV10` | Provider 手动刷新 | `daemon/provider_refresh_rpc.go` 在（行号越界 60>56） | **真**（行号越界） |
| `g11-dsrt/DS02` | URLTest 双栈拨号 | `protocol/group/urltest.go:781 DialParallelNetwork`、`:806 ListenSerialNetworkPacket` 与账本行号**逐字吻合** | **真** |
| `g11-dsrt/NEW-DS-01` | 嵌套 penalty 归因 | `loadbalance_failover.go` 现存 `loadBalanceDialLeaf`、`:260-263` "must be the resolved leaf, not the group member"、`:1146-1153` 注释；该文件被终审后 `82851602a` 改过（+102/−3，纯增量），**修复未被覆盖** | **真** |
| `g12-rspw/RS01` | RuleSet 无锁读写 | `route/rule/rule_set_local.go` 在 | **真** |
| `g13-obct/NEW-CT-01` | 恢复后写回失败文档 | `daemon/started_service.go` 的 `persistRunningConfig` 路径在；但账本引的符号 `serviceConfigFileName` 在 `daemon/` **0 命中** | **真，证据符号写错**（与 §4.4 同类） |
| `g14-dp/DP10` | V2Ray QUIC 共享创建 | `transport/v2rayquic/client.go` 在 | **真** |
| `g14-dp/DP11` | XHTTP XMUX 池 | `transport/v2rayxhttp` 在 | **真** |
| `g15-h/H04` | Tailscale 默认路由 | `protocol/tailscale/system_binding.go:81 defaultRoute`、`:95`、`:159 DefaultRoute: b.defaultRoute`；`endpoint.go:343 DefaultRouteFunc` 与账本 `endpoint.go:338-343` 吻合 | **真** |
| `g15-h/H14` | DNS 变化清 resolved 缓存 | `adapter/network.go:60,278 FlushSystemDNSCache()`、`dns/router.go:2608`、`route/network.go:2000`、`protocol/tun/inbound.go:1631` 全在（账本写 `router.go:2553-2560`，实际 2608 → 行号漂移） | **真**（行号漂移） |
| `g15-h/H23` | systemd 最小权限 | `052ac3919` 在；`release/config` 下 fpm 映射在 | **真**（日志缺） |
| `fix-ledger-2/d0698c55a8c9` | JSON schema 地址校验 | `docs/schema.json` 的 `$defs.IPAddressOrPrefix` 路径在（字面量不在 `.go` 文件里，属我抽取范围问题） | **真** |

### 4.6 依赖仓核对（任务 4 的"依赖仓"部分）

**`g1-tu/U02`（Hysteria Brutal ACK pacing）** — 在 `C:\Deepseek\sing-quic`（HEAD `b1bdd25`）实测：
`hysteria/congestion/brutal.go:29 ackRate float64`、`:79 func (b *BrutalSender) OnPacketSent(...)`、`:140/:150/:158 ackRate` 赋值齐全；账本引用的 `072b3a8abeab` 经 `git merge-base --is-ancestor 072b3a8abeab HEAD` = **0（是祖先）**，`git cat-file -t` = commit。**修复真实存在且已 pin 进树。**

**`g1-tu/U03`（Gecko 超大报文）** — 同仓：`hysteria2/gecko.go:21 geckoMaxOnWireSize = 2048`、`:153 if packetLen > cap(b)`；`hysteria2/client.go:134` 与 `hysteria2/service.go:117` 均有 `"gecko: invalid packet size range"`。**修复真实存在。**（账本写 `gecko.go:149-155`，实际 153 → 行号轻微漂移。）

**`g6-cam/AM11`/`AM12`** — 分别落在 `quic-go` 与 `sing-quic`，队列中因"需宿主/依赖仓"归入 `需CI/宿主`/`前置缺失`，本轮未逐条复跑（**未验证**）。

### 4.7 终审之后仓已漂移（最重要的时点问题）

```
75be19db9..eb5ce96c6 = 51   （封包认证的候选）
75be19db9..HEAD      = 77
eb5ce96c6..HEAD      = 26   （终审之后新增）
```

`08-代码变更\candidate-identity.txt` 明确写着 `candidate: eb5ce96c6831…`，`Codex终审-第7轮-回复.md` 的判定也绑定 `eb5ce96c6`。而当前 `testing` = `e63ffd175`，**领先 26 个提交**，其中：

- `82851602a fix(group): let a group publish that it is currently unusable` —— 改了 `NEW-DS-01` 的证据文件 `protocol/group/loadbalance_failover.go`（+102/−3，纯增量，未覆盖修复）
- 其余触及 `dns/transport/https.go`、`adapter/group_unavailability.go`、`protocol/tailscale/taildrop*.go`、`experimental/boxdd/*`、`go.mod/go.sum`、`release/source-lock.json`、`clients/*` 等 32 个文件

**结论**：终审"通过"是对 `eb5ce96c6` 的快照结论，**不覆盖当前 `e63ffd175`**。本轮 26 个提交中至少 `82851602a` 触碰了账本证据文件，`source-lock.json`/`clients` 又被移动，因此 `05-账本` 的"云端身份"与 `09-CI` 需要重新回读。包内 `轮次边界.md` 自己规定的"云端 `testing` 只要再前进，`05-账本` 的「云端身份」与 `09-CI` 就需要重新回读"**已经触发但未执行**。

---

## 5. 六类历史缺件现状（任务 5）

| # | 缺件 | 当前是否已补 | 证据在封包哪个文件 | 我实测 |
| --- | --- | --- | --- | --- |
| 1 | **11-18 首批 128 条原始 MD/CSV** | **未补**（整批 UNVERIFIED） | `05-账本\batches.tsv` 行 `B-2026-11-18-ISSUE128`（`actual_count=0（原件未找到）`、`mapped_count=0`、`entered_ledger=0/128`）；`05-账本\sources.tsv` `S-042`（`exists=no`，路径是占位串 `…\debug\（11-18 首批 128 条原件）`）；搜索范围见 `06-取证\g8-s\batch-1118-1119.md:51-56`、`06-取证\audit-coverage\report.md:41`、`06-取证\audit-coverage-r2\report.md:58`；`04-阶段交接\执行状态.md:49` | 原件确实不在盘；恢复路径已写明"按第二批 URL 反查"，并**诚实地没有**把反查写成已恢复。**处理可接受，缺件仍在** |
| 2 | **11-19 第二批 28 未核验** | **已逐条列**（这是 128 条里的一档，不是另一批） | `05-账本\batch-1119-dispositions.tsv`：**128 行**，`disposition` = `mapped 53 / not_applicable 41 / superseded 6 / unverified 28`，合计 **128** | **复算精确命中**：53+41+6+28=128。28 条 `unverified` 的 `basis` 逐条写清原因（quic-go 依赖内部行为、无 macOS/Android/Windows 平台、triage 未给机制锚点等）。**这 28 条 `ledger_row` 全为空**，即确实还没有账本行 |
| 3 | **12-02 的 427 条逐提交覆盖缺口**（sing 22 / quic-go 396 / sing-anytls 1 / Cronet 8） | **未补，但已明确记录为最大缺口** | `06-取证\ledger-batches\report.md:33`（"683 逐 commit 台账只有 256 条，427 条无"）、`:53-54`（quic-go 396 是 **behind 计数**，`quic-go-adjudication.tsv` 只有 63 **文件级**行，两者不是同一分母）、`:64`（"需要重新按 `git log --first-parent` 生成，不在本轮范围"）；`05-账本\batches.tsv` 行 `…#quic-go`；`05-账本\REMEDIATION.md:112`；`04-阶段交接\执行状态.md:49` | 22+396+1+8 = **427** 复算成立；683 = 101+22+107+5+396+1+2+0+8+41 = **683** 复算成立。**未补，非本轮 8 项要求** |
| 4 | **11-11 的 16 个缺一一锚点** | **未补** | `05-账本\batches.tsv` 行 `B-2026-11-11-FINAL-AUDIT`（`mapped_count=15`）；`06-取证\audit-coverage-r2\report.md:61`（"11-11：31 条中 **15 条有旁证、16 条无 1:1 行**"）；`05-账本\REMEDIATION.md:112`（"11-11 的 31 条没有被本轮补成逐条表"） | 31 = 15 + **16** 复算成立。**未补** |
| 5 | **退役 HOLD** | **仍 HOLD，且 2 条无机制行** | `05-账本\batches.tsv` 行 `B-2026-11-RETIRE-B2`（`actual_count=30 行 SPEC`；`actual_evidence` 记 `disposition HOLD 23 / ANALYSIS 7`；`mapped_count=28`；`entered_ledger="30 SPEC 中 28 条有机制行（E02–E04 承接），**059/082 为 HOLD**"）；`05-账本\REMEDIATION.md:21` | 30 − 28 = **2** = `059`/`082`，算式自洽。这 2 条**既无机制行也无账本行**，属"退役批里仍悬挂"的最小集合 |
| 6 | **116→328 未对应项** | **已逐条列**（`不适用` 34 条） | `05-账本\mapping-116-328.md` §1（116 行逐条）+ §2 分布表 | **独立复算 116 行、116 个唯一 116 编号、0 重复**；去向 = `同机制328 76 / 新行 6 / 不适用 34`，与文档声称**逐项 diff=0**。34 条 `不适用` 全部列出（M04/M06/M09/P01/P02/P03/P05/P12/N04/N06/D01/D02/D09/D10/T03/T08/T09/T10/E01/E13/C02/C08/C09/C10/A04/A11/O03/O07/H02/H03/H04/H05/H09/H11） |

### 5.1 已整改项（应当记账的"已补"）

包内独立审查员 `audit-coverage-r2`（376 行快照）曾提 5 项条件，其中**4 项在终版已落实**，我逐项复核：

| 审查员条件 | 终版状态 | 我的核验 |
| --- | --- | --- |
| ① U08 证据归档 + 字段订正 | **已落实** | `07-原始日志\audit-coverage-r2\u08-wsl-run.log`（3/3 PASS）与 `u08-mutation-run.log`（2 FAIL + 负向 PASS）在包内；另有 `07-原始日志\integration\u08\u08-green-wsl.log`、`u08-mutant-wsl.log` 两份同内容；`05-账本\U08-EVIDENCE-CORRECTION.md` 记录订正；`seeds-all.tsv` 的 U08 现为 `VERIFIED_UNIT` / `needs_work=NO` |
| ② 补 10-09 #32、12-02 `85a3914d5a` 两处未入账 | **已落实** | 两者均已成行：`fix-ledger-2/d0698c55a8c9`（FIXED）、`fix-ledger-2/85a3914d5a`（DESIGN_DECISION_REQUIRED）——这正是"表外 49 条"里的那 2 条十六进制 id |
| ⑤ 20 行 `needs_work=YES` 但状态已 FIXED | **已收敛** | 终版 `FIXED` 的 `needs_work` = `NO 109 / VERIFY 7 / DECIDE 1`，**`YES` 为 0**。已从 20 条降到 0 条 |
| ③ B8（v2rayquic/httpclient）未闭环 | **未闭环，且已诚实披露** | `README-审核入口.md:56-64` 与 `07-原始日志\integration\b8\B8-ATTRIBUTION.md` 把三类失败分开写，`transport/v2rayquic` 的 flaky **明确标"归因未定，保留为开放项"**，既没写成"基线同错"也没写成"已确认回归"。**这是加分项** |
| ④ 行号与文档小修 | **未落实** | `coverage-328.md` §5 仍写 268/21（实测 270/20）、页头仍写 00:32；`D07` 等行号仍陈旧——与 §2.5、§4.4 独立互证 |

---

## 6. 特别核对：`DS02` vs `DS-02`，与 U08 证据（任务 6）

### 6.1 结论：是两个不同条目；复合键保留正确；但标签三方复用未收口

**`g11-dsrt/DS02`（328 编号体系）**

```
_group=g11-dsrt  id=DS02  status=FIXED_AND_VERIFIED  needs_work=VERIFY
title = URLTest 双栈拨号
wp    = WP-DS-GROUP-PARALLEL   owner=route
locs  = protocol/group/urltest.go:781;806;738
```

我实测 `urltest.go:781 func (s *URLTest) DialParallelNetwork(...)`、`:806 func (s *URLTest) ListenSerialNetworkPacket(...)`，与账本行号**逐字吻合**。该行 `notes` 自述缺陷是"URLTest 无专属并行转发测试"，所以 `needs_work=VERIFY` 是**正确**的。

**旧审 P1 `DS-02`（Codex 终审链）**

```
第4轮：P1 · DS-02，回收资格丢失第二次拨号的终止结果
第5轮：P1 · DS-02 已修（a33aad142 fix(group): let the decisive result of the alternate decide the recovery）
第6轮：P1 · DS-02 仍把 M06 的本地准入超时当成可重试拨号 — 已修（eb5ce96c6）
第7轮：P1 · DS-02 本地准入超时终止外层改选 — 关闭
```

证据在 `06-取证\impl-ds02\impl.md`（标题即"# DS-02（P1）：回收资格丢失第二次拨号的终止结果"），修复点是 `protocol/group/loadbalance_failover.go:985-989` 的 `cause := err; if !RetryThisFlow(alternateErr) { cause = alternateErr }`。

**两者机制完全不同**：一个是 URLTest 转发并行候选面（`urltest.go`），一个是嵌套 failover 耗尽时携带决定性错误（`loadbalance_failover.go`）。

### 6.2 复合键/别名保留：**正确**

- `(g11-dsrt, DS02)` 在 379 行里**唯一**，无重复。
- `L02`/`L03` 的"同名两行"实测为**跨组编号碰撞**（`g1-tu/L02`=tailscale v1.106.1 vs `g4-llx/L02`=网络监控器退出；`g1-tu/L03`=tailssh 同步 vs `g4-llx/L03`=网络代际收敛），因主键是 `(group,id)` 故**不冲突**。`coverage-328.md` §4 对此有专节说明，判定"不是别名而是编号碰撞"，**与实测一致**。
- `mapping-116-328.md` §0 专节写明 `116:T01` ≠ `328:T01` 并强制前缀，**规则本身是对的**。

### 6.3 但存在未收口的两个问题

**(1) `DS-02` 被三方复用，且 `06-取证` 用了裸标签。**
`DS-02` 这个字符串在包内有三种所指：

| 所指 | 出处 | 机制 |
| --- | --- | --- |
| 10-27 审计的 `DS-02` | `328:DS01` 的 `hist_status` 写"记为 BUG-006/DS-02"；`06-取证\g11-dsrt\report.md:112` | 组出站不转发并行候选面 |
| `328:DS02` | `g11-dsrt/DS02` 的 `hist_status` 写"历史: 未修(**DS-02 当前形态**)" | URLTest 双栈拨号 |
| 旧审 P1 `DS-02` | `06-取证\impl-ds02\`、Codex 第 4–7 轮 | 准入超时/决定性结果 |

`impl-ds02` 目录名直接用裸 `DS-02`，而包内规则要求"引用任何编号必须带来源前缀（如 `328:H01` / `116:T01`）"。**这是包内自定规则的一处违反**，且恰好落在最高优先级的 P1 上，最容易被后人误读成"328 的 DS02 被 P1 修过了"。

**(2) 旧审 P1 `DS-02` 在 379 行账本里没有行。**

```
引用 a33aad142 的账本行 = 0
引用 eb5ce96c6 的账本行 = 0
引用 41b4c62ef 的账本行 = 0
含 '决定性' 的账本行 = 0
含 'RetryThisFlow' 的账本行 = 0
```

离得最近的是 `g11-dsrt/NEW-DS-01`（嵌套 penalty 归因，`WP-RT-FAILURE-FACTS`），但 `impl.md` §4 明确把它当作**对照基线**（"保持 NEW-DS-01：外层 healthy 1 次"），说明二者是**不同机制**。

**后果**：本轮唯一的 P1，其闭环**在账本外**。因此"244 条 needs_work 全部有 owner/验收/前置"这句话虽为真，但**不覆盖 P1**；下一轮若按账本派工，这条 P1 不会出现在队列里。

### 6.4 U08 独立 WSL/变异证据：**已存在且内容对得上**

任务问"U08 独立 WSL/变异证据是否在 `07-原始日志\audit-coverage-r2\`"——**是，且在**：

```
07-原始日志\audit-coverage-r2\u08-wsl-run.log        356 B
07-原始日志\audit-coverage-r2\u08-mutation-run.log  1122 B
07-原始日志\integration\u08\u08-green-wsl.log        365 B   （与上者同内容）
07-原始日志\integration\u08\u08-mutant-wsl.log      1141 B   （与上者同内容）
```

我逐个打开核对原文：

- `u08-wsl-run.log`：`TestNetlinkOverrunRestoresTheNeighborTable` / `TestNetlinkOverrunReloadDebounceReopens` / `TestNetlinkReceiveErrorsThatAreNotOverrunsOnlyLog` **3/3 PASS**，结尾 `PASS`。
- `u08-mutation-run.log`：前两个恢复用例 **FAIL 各 5.0s**（断言文案与 `U08-EVIDENCE-CORRECTION.md` §变异对照逐字一致："a netlink receive overrun did not restore the neighbor table…"、"the second overrun did not reload after the debounce interval had elapsed"），第三个负向用例 `PASS`，结尾 `FAIL`。

与 `05-账本\U08-EVIDENCE-CORRECTION.md` 声称的"绿 3/3 PASS；变异 2 FAIL + 负向 PASS"**完全一致**。账本字段也已同步：`status=FIXED_AND_VERIFIED`、`evidence_level=VERIFIED_UNIT`、`needs_work=NO`、`regression` 写明红→绿与变异。

**判定：U08 是本包里证据链最完整的一条**（原始日志 + 变异对照 + 字段订正记录三者齐备）。

顺带一个观察：`u08-*.log` 被我的"原始日志"分类器判为 `ANALYSIS`（因目录名在 `audit-coverage-r2` 下），这是分类器的粗糙处，**不影响判定**——它们是真正的执行日志，只是放在了以审查轮次命名的目录里。

---

## 7. 建议下一批可核销清单（30 行）

选取原则：**P1（证据已在包内，12 行）** + **P2 中的 `CONFIRMED_OPEN`（真实缺陷且本机可修，18 行）**。这 30 行不需要新设备、不需要产品裁决、不需要依赖仓写权限。

| # | 组 | id | status | work_pkg | owner | 为什么现在能做 |
| ---: | --- | --- | --- | --- | --- | --- |
| 1 | g10-fpv | NEW-F-01 | IMPL | WP-UDP-NAT-CANCEL | protocol | 依赖 pin 已含，只差复跑归档 |
| 2 | g11-dsrt | DS02 | FIXED | WP-DS-GROUP-PARALLEL | route | 补 URLTest 专属并行转发用例（照 Selector 版改） |
| 3 | g11-dsrt | RT07 | IMPL | WP-RT-FAILOVER-COVERAGE | route | 强制重测速轮次用例可 fake |
| 4 | g11-dsrt | RT08 | IMPL | WP-DNS-GROUP | protocol | DNS Group 配置→运行路径，本机可构造 |
| 5 | g11-dsrt | RT09 | IMPL | WP-NET-EPOCH | route | MASQUE 代际恢复，fake 可测 |
| 6 | g12-rspw | PW09 | FIXED | WP-ION-CONNLIST-RESYNC | runtime | resync 退避/分片组装用例 |
| 7 | g13-obct | CT02 | IMPL | WP-CFG-TXN-PRODUCT | daemon | **绿日志已在 `fix-c1a\green-full-verbose.log`** |
| 8 | g13-obct | CT03 | IMPL | WP-CFG-TXN-PRODUCT | daemon | 同上，绿日志已有 |
| 9 | g13-obct | CT07 | FIXED | WP-CONN-FRAGMENT | daemon | 分片矩阵用例，本机可跑 |
| 10 | g14-dp | DP10 | FIXED | WP-DP-SHARED-CREATION | protocol | 两个用例名已定，跑通即核销 |
| 11 | g14-dp | DP11 | FIXED | WP-DP-SHARED-CREATION | protocol | 同上 |
| 12 | g9-stqmh | MH03 | IMPL | WP-FAKEIP-LEDGER | protocol | `go test ./dns/transport/fakeip` 可跑 |
| 13 | g10-fpv | NEW-PV-01 | OPEN | WP-PROVIDER-DOC | protocol | 前置自述"文本编辑 + 读源码" |
| 14 | g10-fpv | NEW-PV-02 | OPEN | WP-PROVIDER-DIAG | protocol | 前置自述"Go + 本地配置" |
| 15 | g11-dsrt | NEW-RT-01 | OPEN | WP-RT-FAILOVER-COVERAGE | route | 立论已被推翻，可直接拆除（本机可改） |
| 16 | g11-dsrt | RT03 | OPEN | WP-RT-FAILOVER-COVERAGE | route | 断言本地可构造 |
| 17 | g13-obct | NEW-OB-01 | OPEN | WP-CFG-PERF-GATE | daemon | perf 脚本 + 单测，本机可跑 |
| 18 | g13-obct | NEW-OB-03 | OPEN | WP-DOC-HYGIENE | daemon | "无外部条件" |
| 19 | g14-dp | DP09 | OPEN | WP-MASQUE-OUTER-MTU | protocol | **Windows 现可复现 FAIL**，最佳红证 |
| 20 | g14-dp | NEW-DP-01 | OPEN | WP-MASQUE-E2E-EVIDENCE | protocol | 仅改测试文件 |
| 21 | g15-h | NEW-H-02 | OPEN | WP-DOC-CONTRACT | kernel | "文本编辑 + 单测" |
| 22 | g3-dm | M09 | OPEN | WP-GUARD-PRESSURE-READONLY | protocol | "无外部条件" |
| 23 | g3-dm | M11 | OPEN | WP-RECLAIM-SERIALIZE | protocol | `-race` 需 cgo/mingw，BRIEF 工具链已含 |
| 24 | g4-llx | LX14 | OPEN | WP-RECLAIM-CLEANUP | lifecycle | 纯清理项 |
| 25 | g4-llx | NEW-L-01 | OPEN | WP-LIFE-ASYNC | lifecycle | "Go + $tags；无外部条件" |
| 26 | g4-llx | NEW-L-03 | OPEN | WP-IDLE-COVERAGE | lifecycle | mieru SDK 已在 mod-cache pin |
| 27 | g7-eg | E03 | OPEN | WP-SPEC-REGRESSION | release | 写测试 + 包级 `go test` |
| 28 | g7-eg | NEW-E-04 | OPEN | WP-MEM-ATTRIB | release | Go + perf 冒烟 |
| 29 | g7-eg | NEW-G-01 | OPEN | WP-SCOPE-CLOSE-ERR | adapter | "Go + $tags" |
| 30 | g7-eg | NEW-G-02 | OPEN | WP-PIN-TRUTH | deps | 本机可跑，只需确认 `check-round1-audit` 兼容 |

**批内建议顺序**：#7、#8 先做（证据已在包内，最省力、可立刻把 2 条 IMPL 转 FIXED）；#19 先做（Windows 上现成 FAIL，红证最强）；#2、#9、#10、#11 次之（用例名已定，跑通即核销）。

**另建议同步做的两件账本修订**（成本极低、影响后续所有轮次）：

1. 给旧审 P1 `DS-02` 在 `g11-dsrt` 下**补一行**（或新建 `fix-ledger-3` 组），带 `WP-DS-GROUP-PARALLEL`/`WP-RT-FAILURE-FACTS` 之外的独立 work_pkg、owner=`route`、验收=`impl-ds02\impl.md` 的命令，并把 `a33aad142`、`eb5ce96c6` 写进 `evidence_locs`。
2. 把 `06-取证\impl-ds02\` 重命名为 `impl-p1-ds02-admission`（或加 `328:`/`P1:` 前缀），并在 `coverage-328.md` §4 的碰撞表里补上第三种所指。

---

## 8. 复跑命令（全部只读）

```powershell
$py = 'C:\Users\Jie\.dsh\dsh-runtimes\dsh-primary-runtime\dependencies\python\python.exe'
$env:PYTHONIOENCODING = 'utf-8'
$V = 'C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-verify'

# 1) 封包完整性：ZIP SHA256 + SHA256SUMS 全量 + ZIP vs 目录逐字节
& $py "$V\01-zip-verify.py"

# 2) 账本复算：行数/唯一键/状态分布/needs_work/owners 不变量
& $py "$V\02-ledger-recompute.py"

# 3) 抽样 26 条到源码核（含终审后 26 提交是否覆盖修复）
& $py "$V\04-source-crosscheck.py"

# 4) 全量 117 条 FIXED 证据可复现性（路径/行号/commit）
& $py "$V\05-fixed-repro.py"

# 5) 状态 vs 证据（含分析中间件，作对照，说明为何不能直接采信）
& $py "$V\06-status-evidence.py"

# 6) 分离原始日志与分析中间件后的重判（本报告采信的口径）
& $py "$V\07-raw-vs-analysis.py"

# 7) 重建 244 行队列 TSV
& $py "$V\08-build-queue.py"
```

手工复核用的关键只读命令：

```powershell
# ZIP 指纹
(Get-FileHash -Algorithm SHA256 'C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\2026-12-05-final.zip').Hash

# 终审候选 vs 当前 HEAD 漂移
git -C C:\Deepseek\JiejieBox rev-list --count eb5ce96c6831..HEAD          # 26
git -C C:\Deepseek\JiejieBox diff --name-only eb5ce96c6831..HEAD           # 32 文件

# 行数 / 状态分布（Excel 之外的独立口径）
(Get-Content 'C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\05-账本\seeds-all.tsv').Count   # 380 = 379 数据行 + 表头

# 表外行复算（勿只用前缀判定：G11 会被 ^[A-Z]+\d+$ 误当成 328 的 G 系列）
& $py -c "import csv,re,sys; P=r'C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\05-账本\seeds-all.tsv'; rows=list(csv.DictReader(open(P,encoding='utf-8-sig',newline=''),delimiter='\t')); new=[r for r in rows if r['id'].startswith('NEW-')]; g11=[r for r in rows if r['id']=='G11']; hexid=[r for r in rows if re.match(r'^[0-9a-f]{8,16}$',r['id'])]; print('rows',len(rows),'NEW-*',len(new),'G11',len(g11),'hexid',len(hexid),'in328',len(rows)-len(new)-len(g11)-len(hexid))"
# 期望输出: rows 379 NEW-* 46 G11 1 hexid 2 in328 330

# 依赖仓核对（U02/U03）
git -C C:\Deepseek\sing-quic grep -n -E 'ackRate|OnPacketSent' -- hysteria/congestion/brutal.go
git -C C:\Deepseek\sing-quic grep -n -E 'geckoMaxOnWireSize|packetLen > cap' -- hysteria2/gecko.go
git -C C:\Deepseek\sing-quic merge-base --is-ancestor 072b3a8abeab HEAD; "ancestor_exit=$LASTEXITCODE"

# U08 原始日志原文
Get-Content 'C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\07-原始日志\audit-coverage-r2\u08-wsl-run.log'
Get-Content 'C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\07-原始日志\audit-coverage-r2\u08-mutation-run.log'
```

`B-verify\` 下留存的真实输出：`01-zip-verify.out.txt`、`02-ledger-recompute.out.txt`、`04-source-crosscheck.out.txt`、`05-fixed-repro.{out.txt,tsv}`、`06-status-evidence.{out.txt,tsv}`、`07-raw-vs-analysis.{out.txt,tsv}`。

---

## 9. 未验证 / 本轮不做

诚实列出本机测不出或不该由本审承担的：

1. **未见真机环境**：Apple 签名 NE、Android OEM 内存压力、iOS XPC 白名单——全部 `未验证`，只在账本中被标为设备项。
2. **未跑任何 `go test` / `go build`**：按"只读取证"约束，本审不执行构建（避免写 `GOCACHE`/`GOMODCACHE`、避免污染工作区）。因此"修复能编译通过"一律 `未验证`；§4 的"真"指**符号/机制在 HEAD 源码中存在**，不是"已通过测试"。
3. **依赖仓 `quic-go` / `cronet-go` / `mieru` 的逐条核对**：只做了 U02/U03（sing-quic）两条，其余 `未验证`。
4. **26 个终审后提交的语义审查**：只做了"是否触碰证据文件"与 `NEW-DS-01` 一处的 diff 复查，未逐提交审。
5. **`08-代码变更\candidate-range.patch`（489 KB）与真实 `git diff` 的字节比对**：未复核（包内 Codex 回执称"字节一致"，本审未独立重算）。
6. **11-18 首批 128 条能否按 URL 反查恢复**：未尝试（属总领裁决项，见 §5 第 1 行）。
