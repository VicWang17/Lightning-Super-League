# 比赛权威结算与统计正确性审计（MATCH-SETTLEMENT-AUDIT）

> 审计日期：2026-12-24 · 审计范围：`match-engine/internal/scorecard/result.go`、`backend/app/services/match_engine_client.py`、`backend/app/services/match_simulator.py`、`backend/app/services/season_service.py`、`backend/app/routers/matches.py`、`backend/app/routers/internal.py`
> 关联 TODO：`ENG-10`、`MAT-03`、`MAT-04`、`MAT-09`、`RUN-03`、`RUN-05`、`MED-07`

---

## 一、单场比赛权威结果：数据流与风险全景图

### 1.1 现有数据流（双轨并存 + 潜在竞争）

```
[正式联赛主路径]                              [人工/内部单场触发路径]                  [新 3D 空间试赛路径 (仅 dev)]
EventQueue: MATCH_DAY                        POST /api/v1/matches/{id}/simulate       scripts/pitch_trial.py
  │ (Redis lock: lock:matchday:{s}:{d})        │ (Redis lock: lock:fixture:{id})        │ (MySQL READ ONLY)
  ▼                                            ▼                                        ▼
season_service._process_match_day()          matches.simulate_match()                 Go cmd/pitch (UDS)
  │ SELECT Fixture FOR UPDATE + flush()        │ (无 DB FOR UPDATE 锁!)                 │ 20Hz pitch/2 模拟
  ▼ (长事务持行锁跨 HTTP!)                     ▼                                        ▼
match_engine_client.simulate_fixtures()      match_engine_client.simulate_fixture()   .json checkpoint (CRC32)
  │ ──► 旧 Go 引擎 cmd/server (engine)         │ ──► 旧 Go 引擎 cmd/server (engine)     │ (未接入联赛结算)
  │ ──[若失败且 FALLBACK_RANDOM=True]──►       ▼                                        ▼
  │     MatchSimulator.simulate() (纯随机!)  MatchSimulator.apply_result()            scorecard.Build()
  ▼                                            │ (无状态幂等守卫!)                      (当前仅库函数，无调用方)
MatchSimulator.apply_result()                  │ (缺少 settle_match_finance!)
  │ (无状态幂等守卫!)                          │ (缺少 MATCH_RESULT_NOTIFICATION!)
  ▼                                            ▼
FinanceService.settle_match_finance()        db.commit()
  ▼
db.commit() (由外层 runner 提交)
```

### 1.2 理想权威数据流（单一真相源 Single Source of Truth）

```
19:45 锁阵快照冻结 (MatchLineupSnapshot 写入 DB，含双方首发/替补/阵型/战术/seed/input_digest)
  │
  ▼ 20:00 开球
Go 权威推演服务 (pitch/2, 唯一仿真源，按 fixture_id 唯一实例)
  ├── 实时 SSE 帧 + 不可变事件流 ──► 电脑 3D 画面 & 手机文字直播（严格同源）
  ├── 临场指令 WAL（带幂等 key 与 revision）
  └── 终场冻结存档 (Finished + input_digest 校验)
        │
        ▼ scorecard.Build(match, spec) ──► 不可变权威赛果 JSON (含唯一 settlement_digest)
        │
        ▼ Python 唯一结算入口 settle_fixture(fixture_id, scorecard_result)
          ├─ DB 行锁: SELECT Fixture WHERE id=? FOR UPDATE
          ├─ 强幂等检查: 若 fixture.status == FINISHED (或 match_results 已存在)，直接幂等返回
          ├─ 校验 input_digest 与锁阵快照一致（防窜场/防重算）
          ├─ 原子事务写入:
          │    1) Fixture (比分/胜者/FINISHED) + MatchResult (含 match_setup 快照)
          │    2) Standings / CupGroup (仅当本次从非 FINISHED 迁移至 FINISHED)
          │    3) PlayerSeasonStats (直接使用 actual minutes_played / *_succ / conceded_on_pitch)
          │    4) 纪律停赛 + 疲劳/磨损/伤病 + 比赛成长 + 纪录/MVP
          │    5) 比赛财务 (门票/杯赛奖/绩效赞助，带唯一约束幂等键)
          │    6) 异步通知事件入队
          └─ 禁止任何失败回退到另一套引擎或随机模拟！失败只重试同一份权威赛果的入库。
```

### 1.3 迁移期风险矩阵（明确区分现状缺陷、未接入项与未来风险）

| 风险场景 | 当前状态 | 分类 | 证据与代码位置 |
|---|---|---|---|
| 同一场比赛被两个引擎分别模拟 | **高危（已存在路径冲突）** | 已有缺陷 | `MATCH_DAY` 用 `lock:matchday:{s}:{d}` + DB `FOR UPDATE`，`POST /matches/{id}/simulate` 用 `lock:fixture:{id}` 且无 `FOR UPDATE`，两锁互不互斥；正式迁移 `pitch/2` 时若并存将双引擎模拟同一场 |
| 文字直播与三维画面比分不一致 | **低危（试赛内已同源）** | 设计良好 | `LiveMatch.tsx` 3D 与文字共用 `useBroadcast` 的同一个 SSE `packet.frame` 和 `packet.events`；但**试赛 vs 正式联赛**目前仍是两套引擎 |
| 赛后统计与真实比赛事件不一致 | **已复现 7 项缺陷** | 已有缺陷 | 见第二节 `MS-01` ~ `MS-07`（已由独立 Go 测试复现） |
| 比赛结束后因服务重启被重复结算 | **高危（无幂等守卫）** | 已有缺陷 | `MatchSimulator.apply_result()` (`match_simulator.py:129`) 自身无 `FINISHED` 检查；直接重调用会重复累加积分、进球、红黄牌、停赛、疲劳和成长 |
| 结算失败后静默调用另一套模拟引擎 | **中危（配置开关存在）** | 已有隐患 | `season_service.py:928-931, 942-945` 保留 `MATCH_ENGINE_FALLBACK_RANDOM`（默认 `False`，但一旦开启会静默退化到 11 人纯随机比分 `MatchSimulator.simulate`） |
| 同一场比赛被重复计入积分榜 | **高危（竞态/重入可触发）** | 已有缺陷 | `StandingService.update_from_fixture` 与 `CupGroup.standings` 无“该 fixture 已计入”的去重表，完全依赖调用方不重复调用 `apply_result` |
| 单场触发跳过比赛财务结算 | **确定存在** | 已有缺陷 | `matches.py:172-199` (`POST /matches/{id}/simulate`) 调用 `apply_result` 后直接 `commit`，**完全未调用 `finance_service.settle_match_finance`**，后续 `MATCH_DAY` 又会跳过 `FINISHED` 场次导致永久漏账 |
| 实时比赛与加速比赛产生差异 | **已验证一致（无指令时）** | 架构达标 | `pitch` 不读墙上时钟，`verify_pitch.py` 可逐字节比对；但若存在真人指令，指令提交的 `m.Tick` 依赖真实响应时刻，倍速下无法与原速人工时刻一致（属预期） |
| Python 消费 Go `scorecard` 字段丢失/重算 | **已证实严重不兼容** | 迁移阻断 | `match_simulator.py:568,592-621` 忽略 `minutes_played`、`conceded_on_pitch` 和 5 项 `*_succ` 整数，且 `season_service.py:827,831` 错读 `player_name` |

---

## 二、`scorecard/result.go` 自动化测试与缺陷清单

我们在 `match-engine/internal/scorecard/gemini_scorecard_test.go` 独立开发了 **13 组自动化测试（20 个子测试）**，覆盖正常/平局/加时/点球/乌龙/助攻/补射/换人/二次离场/红牌/伤病/零封/篡改输入等全部 24 类场景。运行命令：

```sh
cd match-engine && ../.cache/go/bin/go test -v -count=1 ./internal/scorecard
```

**结果：6 组（13 子项）通过，7 组精准暴露真实缺陷并按要求保留失败用例。**

---

### [MS-01] `scorecard.Build` 盘带状态 `s.dribbler` 在丢球、拦截、中场休息后未清空，跨半场误计盘带成功
- **严重程度**：`P1`
- **证据等级**：`A`（`TestGeminiScorecardBug_DribbleStateLeakAcrossPossessionLoss` 稳定复现）
- **涉及位置**：`match-engine/internal/scorecard/result.go:85-92, 212-216, 242-284, 336-355` (`apply`)
- **现有实际行为**：`s.dribbler` 在 `dribble` 事件设为 `i`，仅在 `foul`/`tackle` 时调用 `s.endRun(false)`，在 `pass`/`chip`/`cross`/`dribble`/`shot` 时调用 `s.endRun(s.dribbler == i)`。当球员盘带后球被对手 `intercept`/`block`/`save`，或出界（`throw`/`goal_kick`/`corner`）、越位、红牌、伤退、甚至**中场休息 `half`** 后，25 分钟后该球员再次传球，`s.endRun(s.dribbler == i)` 依然判定为 `true` 并错误累加 `DribblesSucc++`！
- **对玩家造成的具体影响**：盘带成功率数据失真（被拦截丢球仍算盘带成功），进而污染球员评分与过人榜。
- **复现步骤**：运行 `go test -v ./internal/scorecard -run TestGeminiScorecardBug_DribbleStateLeakAcrossPossessionLoss`。
- **根本原因**：第 212-216 行的死球/丢球状态重置 switch 只重置了 `provider/receiver/free/penalty`，遗漏了 `s.endRun(false)`（重置 `s.dribbler = -1`）。
- **建议修复方案**：在 `result.go:213` 的所有死球/球权中断事件（`start, end, half, shootout, penalty, throw, goal_kick, corner, offside, foul, post, red, injury, intercept, tackle, save, block`）以及对手 `receive`/`header` 时统一调用 `s.endRun(false)`。
- **可能产生的副作用**：无负面副作用，会令过人成功数略降为真实值。
- **修复后验收标准**：`TestGeminiScorecardBug_DribbleStateLeakAcrossPossessionLoss` 通过；连续盘带后传球/射门仍正确计成功。

---

### [MS-02] 补时阶段替补登场球员 `Played = 0`、`Minutes = 0`（赛钟截断忽略 `Added`）
- **严重程度**：`P1`
- **证据等级**：`A`（`TestGeminiScorecardBug_AddedTimeSubZeroMinutes` 稳定复现）
- **涉及位置**：
  - `match-engine/internal/pitch/types.go:243-263` (`stamp`)
  - `match-engine/internal/scorecard/result.go:183-186, 371-372, 382-390` (`apply`, `appearance`)
- **现有实际行为**：`pitch.stamp()` 在补时阶段把 `e.Time` 钳位在 `Half`（30000）或 `2*Half`（60000），把补时放在 `e.Added`。而 `scorecard` 仅用 `e.Time` 记录 `r.start` 和 `r.end`，完全忽略 `e.Added`！导致下半场补时第 5 秒登场并踢了 85 秒的替补，记录为 `Played = 0 ticks, Minutes = 0`。此外第 390 行 `end/(60*Hz) - start/(60*Hz)` 为边界差，49:59 登场踢 1 秒得 1 分钟，48:01 登场踢 58 秒反得 0 分钟。
- **对玩家造成的具体影响**：补时替补出场时间、体能消耗、实战成长和金靴分钟数平局规则（SEA-14）不准确。
- **复现步骤**：运行 `go test -v ./internal/scorecard -run TestGeminiScorecardBug_AddedTimeSubZeroMinutes`。
- **根本原因**：把显示时钟 `e.Time` 当作单调累计比赛时长，丢失了补时增量 `e.Added`；且用整分钟截断相减代替时长换算。
- **建议修复方案**：在 `play` 中追踪累计比赛时间（`e.Time + 各节累计 Added`，不含中场 5 分钟休息），`Played = r.end - r.start`，`Minutes` 对实际出场 `Played > 0` 采用 `max(1, int(math.Round(float64(Played)/(60*pitch.Hz))))`（或先由用户确认是否向下取整/至少 1 分钟）。
- **可能产生的副作用**：常规踢满全场含补时 1 分钟的球员可能记录 51 分钟而非固定 50 分钟，需确认赛后统计口径是“含补时实际分钟”还是“常规上限 50/70”。
- **修复后验收标准**：补时替补登场踢 85 秒后 `Played == 1700`、`Minutes >= 1`。

---

### [MS-03] `scorecard.Build` 赛后评分误将旧引擎“增量修正值”当作总分，帽子戏法 + 2 助攻仅得 6.8 分
- **严重程度**：`P0`（严重破坏单场 MVP、赛季平均分榜和玩家核心成就感）
- **证据等级**：`A`（`TestGeminiScorecardBug_RatingFormulaCapsHatTrickBelow8` 稳定复现）
- **涉及位置**：
  - `match-engine/internal/scorecard/result.go:399` (`appearance`)
  - `match-engine/internal/engine/rating_calculator.go:12-190` (`CalculatePostMatchRating`)
- **现有实际行为**：`engine.CalculatePostMatchRating` 在旧引擎中只是在“赛中事件实时评分（进球 +1.0、助攻 +0.6 等）”之上叠加的微调项（范围仅约 `-1.0 ~ +1.3`）。`scorecard/result.go:399` 直接写 `6 + engine.CalculatePostMatchRating(&ps, p.Position)`，导致前锋上演**帽子戏法（3 球）+ 2 助攻**最终评分只有 **6.8 分**，门将单场 10 次扑救零封最高只有 **6.3 分**，全场几乎不可能有人超过 7.3 分！
- **对玩家造成的具体影响**：球星上演帽子戏法只拿 6.8 分，直接摧毁玩家赛后复盘成就感，同时压缩了 MVP 评选与赛季最佳评分榜的区分度。
- **复现步骤**：运行 `go test -v ./internal/scorecard -run TestGeminiScorecardBug_RatingFormulaCapsHatTrickBelow8`。
- **根本原因**：复用旧引擎辅助函数时未注意其前提是“已包含赛中基础加减分”。
- **建议修复方案**：在 `scorecard` 中为连续空间引擎建立独立的完整评分函数（或补上进球、助攻、乌龙、失球/零封、关键传球、扑救、红黄牌、实际出场时间权重等核心得分项，再叠加 `CalculatePostMatchRating` 细微修正），确保平庸表现 ~6.0、梅开二度 ~8.0–8.5、帽子戏法 ~9.0–9.8、红牌/乌龙 ~4.0–5.0。
- **可能产生的副作用**：影响单场 MVP 归属与球员状态系统（`recent_ratings`），需重新校准 MVP 分布。
- **修复后验收标准**：3 球 2 助前锋评分 ≥ 8.5；0 贡献平庸首发 ~6.0；红牌离场 ≤ 5.2。

---

### [MS-04] `scorecard.Build` 拒绝 `abandoned` 裁决、直接任意球射门漏计 `FreeKicks/FreeKickGoals`、缺失离场事件与点球大战事件未交叉校验
- **严重程度**：`P0`（`abandoned` 与完整性校验缺口） / `P2`（直接任意球射门）
- **证据等级**：`A`（已由 4 组独立 Go 测试稳定复现）
- **涉及位置**：
  - `match-engine/internal/scorecard/result.go:102-104`（拒绝 `"abandoned"`）
  - `match-engine/internal/scorecard/result.go:282-293`（`shot` 分支清空 `s.free`，不处理 `e.Restart == "free"`）
  - `match-engine/internal/scorecard/result.go:382-387`（未校验 `p.OutAt >= 0` 时是否收到对应 `sub`/`red`/`injury` 离场事件，也未校验 `p.OnAt > 0` 是否收到 `sub` 登场事件）
  - `match-engine/internal/scorecard/result.go:110-117, 218`（未校验 `penalty_result` 事件累计点球比分是否与 `m.Penalties` 一致）
- **最小反例**：
  - `TestGeminiScorecardBug_AbandonedMatchRejected`：合法弃赛被拒。
  - `TestGeminiScorecardBug_DirectFreeKickShot`：直接任意球射门破门，`FreeKicks=0, FreeKickGoals=0`。
  - `TestGeminiScorecardBug_MissingLeaveEventNotDetected`：球员 `OutAt=10000` 但事件丢失，`Build` 静默通过并给出全场 `50` 分钟。
  - `TestGeminiScorecardBug_ShootoutEventsNotValidatedAgainstPenaltyScore`：`Penalties=[4,3]` 但 0 条 `penalty_result` 事件，`Build` 静默通过。
- **建议修复方案**：
  1. 在 `appearance()` 中强校验：若 `p.OnAt > 0` 必须出现过 `sub`（`r.start > 0` 或明确标记 `entered == true`）；若 `p.OutAt >= 0` 必须出现过 `sub`/`red`/`injury`（`r.end >= 0`）且时刻匹配。
  2. 在 `apply()` 中解析 `penalty_result` 事件，在 `Build()` 末尾校验点球事件与 `m.Penalties` 一致。
  3. 在 `case "shot":` 中补充 `if e.Restart == "free" { ps.FreeKicks++; s.free = i }`。
  4. 统一 `abandoned` 裁决协议。

---

### [MS-05] `scorecard.Build` 伤病诊断硬编码 `"dangerous_foul"` 且沿用旧 12 天重伤表（违反 MED-07）
- **严重程度**：`P1`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `match-engine/internal/scorecard/result.go:413-420` (`appearance`)
  - `match-engine/internal/engine/withdrawal.go:12-39` (`DiagnoseWithdrawal`)
  - `match-engine/internal/engine/injury.go:16-82` (`RecoveryRanges`)
- **现有实际行为**：`scorecard.Build` 对所有 `p.Status == "injured"` 的球员统一传 `"dangerous_foul"` 给 `engine.DiagnoseWithdrawal`，而 `engine/injury.go:16-82` 的恢复天数表仍为中伤 `4–9` 天、重伤 `7–12` 天，与已确认的 `MED-07`（轻伤 1–2 / 中伤 3–5 / 重伤 6–9 天）冲突。且 `pitch` 赛中只产生 `Status == "injured"` 的强制伤退，不支持 `MED-08` 要求的“轻伤可带伤继续比赛”。
- **建议修复方案**：伤病原因与初步伤情应在 `pitch` 发生伤病事件时记录；恢复天数表统一按 `MED-07` 调整为轻 1–2 / 中 3–5 / 重 6–9 天。

---

### [MS-06] Python 后端结算与 Go `scorecard.Result` 存在严重字段忽略与键名不兼容
- **严重程度**：`P0`（正式接入 `pitch/2` 结算前的硬阻断）
- **证据等级**：`A` + `B`（代码对照 + `TestGeminiScorecardJSONSchemaForPythonConsumer`）
- **涉及位置**：
  - `backend/app/services/match_simulator.py:568, 592-621` (`_update_player_stats_from_engine`)
  - `backend/app/services/season_service.py:826-834` (`_process_match_day`)
  - `backend/app/routers/matches.py:131-147` (`get_match_lineups`)
- **具体不兼容清单**：
  1. **忽略真实出场时间**：`match_simulator.py:568, 597` 硬编码 `minutes = 70 if resolution in {"extra_time", "penalties"} else 50`，完全忽略 `ps["minutes_played"]`！替补登场 1 分钟或第 5 分钟红牌罚下的人，在 `PlayerSeasonStats.minutes_played` 中都被记满 50 分钟！（讽刺的是同文件第 724 行疲劳计算却读取了 `player_stats.get("minutes_played")`）。
  2. **忽略 `conceded_on_pitch`**：`match_simulator.py:592-595` 按全队总失球判门将零封，忽略 `ps["conceded_on_pitch"]`；若首发门将上半场零封离场、替补门将下半场失球，首发门将零封丢失；反之若门将下半场零封替补登场，也不按在场失球计算。
  3. **忽略精确成功次数，改用四舍五入百分比反推**：`match_simulator.py:604, 607, 612, 616, 621` 忽略 `scorecard` 已输出的 `passes_succ`、`tackles_succ`、`crosses_succ`、`headers_succ`、`dribbles_succ`，反而用 `round(attempts * accuracy / 100)` 反推，存在舍入误差。
  4. **赛后邮件字段名错误（现网已存在的缺陷）**：`season_service.py:826-834` 读取 `ps.get("is_mvp")` 和 `ps.get("player_name", "未知")`，而 Go `domain.PlayerResultStat` 和 `scorecard.Appearance` 输出的字段均为 `"name"` 且无 `"is_mvp"`。导致**所有比赛结果邮件的 MVP 为空，所有伤病球员姓名永远显示为“未知”**！
  5. **缺少 `match_setup` 和顶层 `narratives`**：`scorecard.Result` 不含 `match_setup`（`GET /matches/{id}/lineups` 依赖它还原首发/替补/阵型）和顶层 `narratives`（仅 `events[i].narrative`）。正式接入时需由后端结算包装器补齐 `match_setup`（源自 19:45 锁阵快照）。
- **建议修复方案**：
  - `_update_player_stats_from_engine` 优先读取 `ps.get("minutes_played")`、`ps.get("conceded_on_pitch")` 及五项 `*_succ` 整数，仅在旧引擎历史数据缺失该字段时才回退旧算法。
  - 修正 `season_service.py:827, 831` 使用 `ps.get("name") or ps.get("player_name") or "未知"`，并从 `AwardService.award_match_mvp` 返回值取 MVP 姓名。

---

### [MS-07] 比赛结算缺少幂等守卫、双锁不互斥、单场接口漏算财务且存在随机引擎静默回退开关
- **严重程度**：`P0`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/match_simulator.py:129-172` (`apply_result`)
  - `backend/app/routers/matches.py:172-199` (`simulate_match`)
  - `backend/app/services/season_service.py:737-793, 928-945` (`_handle_match_day`, `_process_match_day`, `_simulate_fixtures_with_engine`)
- **现有实际行为**：
  1. `MatchSimulator.apply_result()` 不检查 `fixture.status == FixtureStatus.FINISHED`（或已有 `MatchResult`），重入即双重累加积分榜、杯赛小组榜、球员统计、红黄牌停赛、体能磨损和经验成长。
  2. `POST /matches/{id}/simulate` 仅拿 Redis 锁 `lock:fixture:{id}` 且无 DB `FOR UPDATE`；`MATCH_DAY` 仅拿 `lock:matchday:{s}:{d}` + DB `FOR UPDATE`；二者并发时无共同锁，可双写。且 `POST /matches/{id}/simulate` **漏调 `finance_service.settle_match_finance`** 与结果通知。
  3. `season_service.py:763-767` 在调用 Go HTTP 引擎前就已执行 `SELECT ... FOR UPDATE` 并 `flush()` 改写了 `Fixture.status`，违背了第 783 行注释声称的“避免长事务持有行锁跨过耗时引擎调用”。
  4. `season_service.py:929, 943` 保留 `MATCH_ENGINE_FALLBACK_RANDOM`（退化为 11 人随机比分且不写 `MatchResult`）。
- **建议修复方案**：
  1. 在 `apply_result()` 入口执行 `SELECT Fixture ... FOR UPDATE`，若 `status == FINISHED` 直接拒绝/幂等返回；为 `MatchResult.fixture_id` 确保唯一索引。
  2. 统一单场结算与比赛日结算为同一个服务方法（必须包含 `settle_match_finance` 与通知入队），彻底移除 `MATCH_ENGINE_FALLBACK_RANDOM` 对正式比赛的回退路径。
  3. 将 `MATCH_DAY` 拆为“只读构造请求 -> 无事务调引擎 -> 开短事务行锁校验状态并原子落库”。
