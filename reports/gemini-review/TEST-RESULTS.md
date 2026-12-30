# 独立自动化测试与实验执行结果（TEST-RESULTS）

> 执行日期：2026-12-24 · 环境：macOS (darwin/arm64)，Go `.cache/go/bin/go`，Python 3.12.16 (`backend/.venv/bin/python`)
> 工作区保护声明：全部测试严格只读或仅输出至授权目录，未修改任何现有源码、数据库或存档。

---

## 一、总览统计

| 测试套件 | 文件路径 | 执行命令 | 总用例/子项数 | 通过 | 失败（已证实缺陷/环境受限） | 未运行 |
|---|---|---|---:|---:|---:|---:|
| 基线 Go `pitch` 测试 | `match-engine/internal/pitch/*_test.go` (原有) | `cd match-engine && ../.cache/go/bin/go test -v ./internal/pitch` | 11 (含 3 子项) | 11 | 0 | 0 |
| 基线 Go `broadcast` 测试 | `match-engine/internal/broadcast/host_test.go` (原有) | `cd match-engine && ../.cache/go/bin/go test -v ./internal/broadcast` | 3 | 2 | 1（沙箱禁 loopback TCP，非代码错） | 0 |
| **新增 Go `scorecard` 审计测试** | `match-engine/internal/scorecard/gemini_scorecard_test.go` | `cd match-engine && ../.cache/go/bin/go test -v -count=1 ./internal/scorecard` | 13 顶层（20 项） | 6 顶层（13 项） | **7 顶层（全部为已证实业务缺陷，按要求保留）** | 0 |
| **新增 Go `pitch` 仿真与平衡审计测试** | `match-engine/internal/pitch/gemini_simulation_audit_test.go` | `cd match-engine && ../.cache/go/bin/go test -v -count=1 -run '^TestGemini' ./internal/pitch -timeout 120s` | 7 组统计与物理测试（含 1,245+ 场模拟） | 7（全部运行完成并输出定量证据） | 0（注：测试以定量日志记录平衡漏洞与未接属性） | 0 |
| **新增 Python 100 季经济压力测试** | `research/gemini_review/economy_stress_audit.py` | `backend/.venv/bin/python research/gemini_review/economy_stress_audit.py` | 5 大实验（27 个 50–100 季世界 = 2,160 服季） | 5 组实验全部运行完毕 | 0 | 0 |
| 后端数据库/浏览器集成测试 | `backend/tests/` | 未运行（遵守不启库/不改环境规范） | — | — | — | 跳过（本轮纯只读审计） |

---

## 二、`scorecard` 独立自动化测试明细（`gemini_scorecard_test.go`）

| 测试名 | 覆盖场景 | 结果 | 关键证据与说明 |
|---|---|---|---|
| `TestGeminiScorecardFullSimulatedMatches` | 25 场真实模拟常规赛（胜/平、控球和 100%、未出场替补排除、球队个人和一致） | **PASS** (1.51s) | 17 胜 8 平全部通过 `scorecard.Build` 平衡校验 |
| `TestGeminiScorecardExtraTimeAndShootout` | 淘汰赛加时（70 分钟）+ 点球大战（不污染常规进球/点球统计） | **PASS** (0.38s) | 80 种子内命中加时与点球大战，点球大战未污染 `Goals` 与 `PenaltyGoals` |
| `TestGeminiScorecardCoreStatsAndCleanSheets` | 乌龙球、助攻、扑救后补射（清空助攻）、传球/传中/头球/抢断成功率、门将接传球不计扑救、上下半场换门将各自 `conceded_on_pitch` | **PASS** (0.00s) | 所有手算预期值与 `Build` 输出完全一致 |
| `TestGeminiScorecardSubReSubRedInjuryMinutes` | 换人（10 分钟）、替补登场后再离场（10 分钟）、红牌（15 分钟不计后续失球）、伤退（30 分钟+诊断）、未出场替补排除 | **PASS** (0.00s) | 正常路径下分钟数与在场失球计算正确 |
| `TestGeminiScorecardRejectsCorruptedArchives` (8 子项) | 输入摘要篡改、未终场、缺终场事件、重复 seq、倒退 tick、错误球队归属、比分不符、淘汰赛平局无胜者 | **PASS** (0.00s) | 8/8 篡改与损坏用例均被 `Build` 正确拒绝 |
| `TestGeminiScorecardJSONSchemaForPythonConsumer` | Go JSON 输出与 Python 后端字段核对 | **PASS** (0.11s) | 确认顶层/球员基础键存在，同时记录 `name` vs `player_name`、缺 `narratives` 等不兼容点 |
| **`TestGeminiScorecardBug_DribbleStateLeakAcrossPossessionLoss`** | 盘带后被拦截+中场休息，25 分钟后再传球不应算过人成功 | **FAIL（缺陷 MS-01）** | `DribblesWon=1`（预期 `0`） |
| **`TestGeminiScorecardBug_AddedTimeSubZeroMinutes`** | 补时阶段替补登场踢 85 秒 | **FAIL（缺陷 MS-02）** | `Played=0 ticks, Minutes=0`（预期 `>0`） |
| **`TestGeminiScorecardBug_AbandonedMatchRejected`** | `pitch` 产出的合法 `Result="abandoned"` 终场记录 | **FAIL（缺陷 MS-04/ME-03）** | `Build` 返回错误 `未定义的比赛裁决` |
| **`TestGeminiScorecardBug_RatingFormulaCapsHatTrickBelow8`** | 3 球 + 2 助超级表现评分应 ≥ 8.0 | **FAIL（缺陷 MS-03）** | 实际 `Rating=6.8`（误将增量微调当总分） |
| **`TestGeminiScorecardBug_DirectFreeKickShot`** | 直接任意球射门破门应计 `FreeKicks=1, FreeKickGoals=1` | **FAIL（缺陷 MS-04）** | 实际 `FreeKicks=0, FreeKickGoals=0` |
| **`TestGeminiScorecardBug_MissingLeaveEventNotDetected`** | 球员 `OutAt=10000` 但对应离场事件丢失 | **FAIL（缺陷 MS-04）** | `Build` 未报错并静默给出 `Minutes=50` |
| **`TestGeminiScorecardBug_ShootoutEventsNotValidatedAgainstPenaltyScore`** | `Penalties=[4,3]` 但 0 条 `penalty_result` 事件 | **FAIL（缺陷 MS-04）** | `Build` 未校验点球事件与点球比分一致性 |

---

## 三、`pitch/2` 仿真与平衡审计实验明细（`gemini_simulation_audit_test.go`）

| 测试名 | 样本规模与实验设计 | 耗时 | 核心结论 |
|---|---|---:|---|
| `TestGeminiKinematicsAndClustering` | 5 场全 tick（281,210 活球 tick） | 0.77s | 无瞬移（max 0.491m/tick）、无穿人（minSep 0.500m）；最大急转 171.1°/tick；4 人 5m 内蜂群占比 14.6% |
| `TestGeminiGroundVsLoftedPhysics` | 同起终点低平球 vs 过顶球拦截对比 | 0.00s | 低平球（Z=0.11m）第 11 tick 被截；挑传（Z=2.91m）越过同一后卫 |
| `TestGeminiSymmetryAndRealismMetrics100` | N=100 同实力对称与微观分布 | 1.15s | H/D/A=39/24/37%；43.9 射门、33.5 扑救(90%)、190.6 抢断、186.1 拦截、0.37 盘带、0.11 角球、0.00 越位、0.70 点球 |
| `TestGeminiStrengthGapCurve` | 6 档实力差 × 40 对主客互换 = 480 场 | 6.56s | OVR +0/+5/+10/+15/+20 弱队胜率 38.8% / 22.5% / 15.0% / 2.5% / 2.5%（接近总纲目标） |
| `TestGeminiTacticsAndFormationMatrix` | 7 组战术/阵型 × 30 对互换 = 420 场 | 5.39s | **HighPress 90% 胜 Balanced、65% 胜 DeepCounter；F05+AllOut 100% (60-0-0) 碾压 F06+Deep** |
| `TestGeminiUnwiredAttributesAndSkillsAudit` | 属性 1→20 逐字节对照 + 技能对照（40 场） | 1.00s | **7/23 属性与 21/35 技能完全零影响**；已接入 9 项名人堂技能叠加胜率 85% |
| `TestGeminiMetaExploitVsStrongerTeam` | 4 档实力差 × 20 对互换 = 160 场 | 2.57s | **低 20 OVR 球队用 F05+高压快攻仍以 80.0% 胜率碾压高 20 OVR 均衡强队！** |

---

## 四、经济系统 100 季独立压测明细（`economy_stress_audit.py`）

- 执行耗时：`2m28s`（6 进程并行），退出码 `0`。
- 总模拟量：6 个 100 季场景 × 3 种子 + 极端策略 50 季 × 3 种子 + 迟到新经理（S20/S50）× 3 种子 = **2,160 个完整模拟服季（552,960 个队季）**。
- 产出文件：
  - `research/gemini_review/out/long_horizon_100s.csv`（144 行关键季节快照）
  - `research/gemini_review/out/economy_stress_summary.json`（完整 JSON 指标）
