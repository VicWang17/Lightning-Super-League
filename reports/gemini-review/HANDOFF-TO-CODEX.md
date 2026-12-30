# 审计交接清单（HANDOFF-TO-CODEX）

> 交接日期：2026-12-24 · 审计方：Gemini（独立技术审计与自动化测试专项） · 接收方：Codex / 项目所有者
> 工作区路径：`/Users/wangyihui3/Code/Lightning-Super-League`（全部改动保持未提交状态，零修改原有文件）

---

## 1. 本次究竟做了什么

严格围绕商业化品质目标，按优先级完成了四大块**独立代码审查 + 可重复自动化测试 + 统计压力实验**：
1. **第一优先级（三维比赛引擎与权威结算）**：
   - 通读 `match-engine/internal/pitch/`、`internal/broadcast/`、`internal/scorecard/result.go`、`cmd/pitch/`、`internal/engine/withdrawal.go & rating_calculator.go & injury.go & skill.go`、`backend/app/services/match_engine_client.py`、`match_simulator.py`、`season_service.py`、`routers/matches.py`、`routers/pitch.py`、`routers/internal.py`、`scripts/pitch_trial.py`、`verify_pitch.py` 及 `frontend/src/pages/Match/LiveMatch.tsx` & `live/*`。
   - 独立开发并运行了 `scorecard` 自动化测试套件（13 组 20 项，覆盖全部 24 类统计与篡改场景），暴露并保留了 7 组真实缺陷用例。
   - 独立开发并运行了 `pitch/2` 物理、运动学与固定种子主客互换配对实验（7 组实验，累计 1,245+ 场完整比赛模拟），量化揭露了“无脑神阵跨 +20 OVR 80% 胜率”、微观事件弹珠机化及 7/23 属性与 21/35 技能未接入等问题。
2. **第二优先级（经济系统独立压力审查）**：
   - 深度审查 `design/ECONOMY.md`、`reports/2026-12-23/FIN-11.md`、`research/economy/*.py` 及真实后端 `economy_config.py` / `finance_service.py`。
   - 独立编写并运行了 `research/gemini_review/economy_stress_audit.py`（6 进程并行、3 种子、2,160 个模拟服季），重点覆盖原研究未测的 **100 季超长周期、9 窗口高频交易、极端人类策略（囤钱/倒卖/全力青训/败家）、降级 5 季追踪、S20/S50 迟到新经理追赶与高龄估值解析**。
3. **第三优先级（游戏世界长期稳定性审计）**：
   - 静态深审 `events.py`、`game_clock_state.py`、`season_service.py`、`scheduler.py`、`simulation_runner.py`、`contract_service.py`、`transfer_service.py`、`roster_lifecycle_service.py`、`suspension_service.py`、`finance_service.py`、`youth_academy_service.py`、`ai_team_management_service.py` 及路由层 `players.py`、`transfers.py`、`free_market.py`。
   - 重点排查了已修主入口之外的**旁路绕过**，发现多条无鉴权写路由、零签字费薅自由球员绕过、破产关季死锁、僵尸报价跨季偷人、账本缺行锁与伤停叠加跨季漏清等高危问题。
4. **交付全部 10 份独立中文审计报告**，供 Codex 逐项复核、决定是否采用及分批修复。

---

## 2. 新增的所有文件

严格限定在授权的 4 个目录范围内，共计新增 **15 个文件**：

### 2.1 审计报告（`reports/gemini-review/`，10 个文件）
- `reports/gemini-review/README.md`
- `reports/gemini-review/EXECUTIVE-SUMMARY.md`
- `reports/gemini-review/MATCH-ENGINE-AUDIT.md`
- `reports/gemini-review/MATCH-SETTLEMENT-AUDIT.md`
- `reports/gemini-review/FOOTBALL-SIMULATION-REVIEW.md`
- `reports/gemini-review/ECONOMY-STRESS-REVIEW.md`
- `reports/gemini-review/WORLD-STABILITY-AUDIT.md`
- `reports/gemini-review/TEST-RESULTS.md`
- `reports/gemini-review/PROPOSED-TODO.md`
- `reports/gemini-review/HANDOFF-TO-CODEX.md`

### 2.2 独立 Go 自动化测试（2 个文件）
- `match-engine/internal/scorecard/gemini_scorecard_test.go`
- `match-engine/internal/pitch/gemini_simulation_audit_test.go`

### 2.3 独立 Python 经济压测脚本与实验数据（3 个文件）
- `research/gemini_review/economy_stress_audit.py`
- `research/gemini_review/out/long_horizon_100s.csv`
- `research/gemini_review/out/economy_stress_summary.json`

---

## 3. 实际执行的命令

1. 基线状态与环境检查：
   - `git status --short --branch` 与 `git status --porcelain=v1`（前后各执行一次并 `diff -u` 核对）
   - `find reports/2026-12-23 match-engine research ...`
2. 原有 Go 基线测试：
   - `cd match-engine && ../.cache/go/bin/go test -v ./internal/pitch ./internal/broadcast ./internal/scorecard`
3. 新增 Go `scorecard` 自动化测试：
   - `cd match-engine && ../.cache/go/bin/go test -v -count=1 ./internal/scorecard`
4. 新增 Go `pitch` 仿真与平衡配对实验：
   - `cd match-engine && ../.cache/go/bin/go test -v -count=1 -run '^TestGemini' ./internal/pitch -timeout 120s`
   - `cd match-engine && ../.cache/go/bin/go test -v -count=1 -run '^TestGeminiMetaExploitVsStrongerTeam$' ./internal/pitch -timeout 60s`
5. 新增 Python 100 季经济压力实验：
   - `backend/.venv/bin/python research/gemini_review/economy_stress_audit.py`
6. 后端静态代码交叉检索：
   - `grep -rn "clear_suspension_for_new_season\|apply_result(\|sign_contract(\|release_player\|ROSTER_MIN\|ROSTER_MAX" backend/app/ | sort`

---

## 4. 测试通过、失败和未运行的数量

- **基线 Go `pitch` 原有测试**：11 项通过，0 项失败。
- **基线 Go `broadcast` 原有测试**：2 项通过，1 项因当前无网络沙箱禁 loopback TCP (`TestPublicClockAndResume`: `connect: operation not permitted`) 失败（非业务代码错误）。
- **新增 Go `scorecard` 测试（`gemini_scorecard_test.go`）**：13 组顶层测试（20 个子项）中，**6 组（13 项）通过，7 组失败**。这 7 组失败均为真实复现的 `scorecard/result.go` 缺陷，按要求保留原失败用例不降低断言。
- **新增 Go `pitch` 审计实验（`gemini_simulation_audit_test.go`）**：**7 组（1,245+ 场模拟）全部运行完成（PASS）**，日志完整量化了无脑神阵、微观失真与未接属性/技能。
- **新增 Python 100 季经济压测（`economy_stress_audit.py`）**：**5 大实验（2,160 个服季）全部运行通过**。
- **未运行项**：未运行任何会启动/读写 MySQL/Redis 的后端集成测试（`backend/tests/`）、前端 Playwright 浏览器测试、或真实 256 队世界推进脚本（遵守工作区保护要求）。

---

## 5. 最值得优先修复的十个问题（按风险与阻断程度排序）

1. **`FS-01` [P0 · 证据 A/C] `pitch/2` 存在跨 20 OVR 碾压的“无脑神阵”**：`F05(1-2-4)+满逼抢/快节奏/高射门` 同实力胜均衡 97.5%，低 20 OVR 仍以 80.0% 胜率碾压高 20 OVR 强队（`pitch/movement.go`, `ball.go`, `play.go`）。
2. **`WS-01` [P0 · 证据 B] 多条写路由无鉴权与超级旁路**：`routers/players.py:889-982` 与 `routers/transfers.py:470-569` 无 `get_current_user`/归属校验；`/players/{id}/contract/sign` 可 0 签字费薅自由球员并绕过末季续约限制；`youth_academy_service.py:456` 未校验 `academy_player.team_id == team_id`。
3. **`MS-07` [P0 · 证据 B] 比赛权威结算缺幂等守卫、双锁不互斥且单场接口漏算财务**：`match_simulator.py:129` `apply_result` 无 `FINISHED` 检查；`matches.py:172` 单场模拟漏调 `settle_match_finance`；`season_service.py:763` 持行锁跨 HTTP 调引擎且保留 `MATCH_ENGINE_FALLBACK_RANDOM`。
4. **`MS-06` [P0 · 证据 A/B] Go `scorecard` 与 Python 结算契约严重错位**：`match_simulator.py:568,592-621` 忽略 `minutes_played`、`conceded_on_pitch` 和 5 项 `*_succ`；`season_service.py:827,831` 错读 `player_name`/`is_mvp` 导致现网赛后邮件伤员全名“未知”。
5. **`MS-03` & `MS-01/02/04` [P0 · 证据 A] `scorecard/result.go` 7 项测试证实缺陷**：帽子戏法 + 2 助仅 6.8 分、`abandoned` 拒结、盘带跨半场泄漏、补时替补 0 分钟、直接任意球射门漏计、缺离场事件与点球事件未交叉校验。
6. **`WS-02` [P0 · 证据 B] `SEASON_END` 无幂等保护且破产球队缺人直接炸毁全服跨季**：`season_service.py:989` 重放会双开新季/双颁冠军；`roster_lifecycle_service.py:407,444` 在余额 `<10,000` 或 18 人缺门将时抛异常回滚全服关季。
7. **`WS-03` & `WS-08` [P0 · 证据 B] 合同到期/退役/解约不清理活跃挂牌与报价 + 截止失败不顺延**：存在跨季僵尸报价及原队重签后被上季旧报价偷人漏洞（`roster_lifecycle_service.py:172,229`、`transfer_service.py:1075,1187,1243`）。
8. **`WS-04` [P0 · 证据 B] `FinanceService.apply_transaction` 无账户行锁与数据库唯一幂等约束**：并发写入可致 `TeamFinance.balance` 与流水永久漂移，且 `close_season_finance:518` 不校验差额、`finance_service.py:1124` 的 `FinancialHealth.D` 为死代码。
9. **`ME-01` [P0 · 证据 B] `broadcast.Open()` 无单场故障隔离且对系统时钟微回拨零容忍**：128 场并行时任意 1 个 `.json` 损坏或 NTP 微调将导致整个直播进程无法重启（`broadcast/host.go:59-88`, `store.go:96-113`）。
10. **`WS-05` & `WS-06` [P0 · 证据 B] 实时时钟忽略暂停时长且硬编码 UTC + 伤停叠加跨季漏清停赛**：`game_clock_state.py:109` 停服维护恢复后瞬间跳时补跑；`scheduler.py:617` 仅清 `status == SUSPENDED` 漏掉同场伤+红牌球员。

*(附：P1 级高影响项还包括 `FS-02` 44 射门/33 扑救弹珠机化、`FS-03` 7 项属性与 21 项技能零影响、`EC-01/02/03` 高频 7% 交易税通缩 / 全 AI 100 季 10 倍通胀 / 全力青训 2.6 倍夺冠与 39 岁老将 25 倍高估。)*

---

## 6. 哪些结论可以直接采用（证据充分、无需争议）

- **`scorecard/result.go` 的 7 项缺陷修复**（`MS-01`~`04`）及对应 `gemini_scorecard_test.go` 回归用例（除 `abandoned` 裁决口径与补时分钟取整规则外，其余均为纯确定性程序错误）。
- **Python 结算字段修复**（`MS-06`：`minutes_played`、`conceded_on_pitch`、`*_succ` 整数直读、`season_service.py` 的 `name` 字段修正）。
- **权限与旁路封堵**（`WS-01`：给 `players.py`、`transfers.py` 补鉴权与归属校验、封堵 `/contract/sign` 绕过、`youth_academy_service.py` 校验 `academy_player.team_id == team_id`）。
- **核心幂等与事务安全修复**（`MS-07` `apply_result` 幂等与单场财务补齐、`WS-02` `SEASON_END` 幂等与紧急补员财务例外、`WS-03` 离队/到期/退役清理转会挂牌报价、`WS-04` `apply_transaction` 行锁+唯一索引、`WS-06` 伤停与停赛正交清理、`WS-07` 退役纳入伤停与自由球员、`ME-01` `broadcast.Open` 单场故障隔离、`finance_service.py:1124` 死代码修复）。

---

## 7. 哪些结论需要 Codex 独立复核

1. **`FS-01` / `FS-02` 的具体物理与战术调参幅度**：我们的配对实验证明了“无脑神阵”和“44 射门/33 扑救”的根因，但调参会联动改变场均进球、体力曲线、实力差胜率曲线和 3D 动作节奏，需 Codex 在修改后重跑全套配对矩阵与 `TestGeminiStrengthGapCurve` 联合复核。
2. **`ME-04` 128 场并发中场集中提交指令的磁盘 fsync 实测**：我们在代码层面识别了 `submit()` 全量深拷贝与 60 秒齐发 fsync 风暴，建议 Codex 在真实 SSD/容器环境跑一次 128 场并发指令压测以量化实际 P99 延迟，决定是否立刻改为 WAL 架构。
3. **`WS-01` 全部路由的权限盘点**：我们重点检查了 `players.py`、`transfers.py`、`free_market.py`、`matches.py`、`pitch.py`，建议 Codex 对 `training.py`、`finance.py`、`injuries.py`、`teams.py` 做一次全量依赖注入扫描，避免遗漏其他无鉴权写接口。
4. **经济高频交易压力的真实人机行为验证**：`A3a/A3b` 揭示了 9 窗口下 7% 交易税的通缩坍塌，但代理模型仍是随机抽样竞价；Codex 需在后端落地 FIN-11 参数后用真实 256 队调度 + 真实 AI 交易器重跑 W05。

---

## 8. 哪些方案需要项目所有者（用户）最终决定（证据等级 E）

1. **弃赛规则（`ME-03` / `MS-04`）**：8 人制比赛中少于几人判弃赛？弃赛按当前比分判负还是固定判 0:3？个人统计与进球/停赛是否保留？
2. **门将红牌/无替补门将时的客串规则（`ME-02` / `ENG-06`）**：首发门将红牌且无替补门将时，是否允许经理在中场或死球时自由指定任意场上球员客串门将（当前被 `checked()` 锁死）？
3. **出场分钟数统计口径（`MS-02`）**：补时替补登场是否至少计 1 分钟？踢满含补时 2 分钟的常规赛是记 50 分钟上限还是 52 分钟？
4. **队间交易摩擦税率（`EC-01`）**：在 28 天全季交易高频场景下，7%（5% 卖方税 + 2% 买方签字费）造成严重通缩；是否同意将总摩擦税下调至 3%–4%（或取消买方 2% 签字费）？
5. **低活跃服/囤钱流的盈余调节机制（`EC-02`）**：原 `adaptive` 方案因 55% 盈利上限无法阻止 100 季 10 倍通胀与个人囤积 2,772 万现金；是否允许对超过 `3B–4B` 的超高额闲置现金取消盈利上限或征收温和资产管理费？
6. **高龄球员（34–39 岁）参考价下限与期望工资折价（`EC-03`）**：是否将 `age_factor` 下限从 0.38 下调至 ~0.10，并允许 34+ 岁期望工资随年龄温和递减？
7. **全力青训（25%B 档位）边际收益调整（`EC-03`）**：是否适度收敛全力青训的线性叠加收益，防止长期退化为唯一最优策略（当前夺冠率 2.6 倍于普通策略）？
8. **新 3D 引擎补齐 23 项属性与 35 项技能的节奏（`FS-03`）**：是在首版接入正式联赛前一次性补齐全部 23 属性和正面技能，还是先补齐 23 属性、技能分批校准？

---

## 9. 如何重复运行全部新增测试

所有命令在仓库根目录 `/Users/wangyihui3/Code/Lightning-Super-League` 下执行：

```sh
# 1. 运行 scorecard 独立自动化测试（含 7 组暴露缺陷的失败用例）
(cd match-engine && ../.cache/go/bin/go test -v -count=1 ./internal/scorecard)

# 2. 运行 pitch/2 物理、运动学、对称性、实力差、战术矩阵与无脑神阵实验（约 18 秒）
(cd match-engine && ../.cache/go/bin/go test -v -count=1 -run '^TestGemini' ./internal/pitch -timeout 120s)

# 3. 运行 100 赛季经济压力与极端策略实验（6 进程并行，约 2.5 分钟）
backend/.venv/bin/python research/gemini_review/economy_stress_audit.py
```

---

## 10. 哪些已有设计或实现可能存在根本性问题

1. **战术引擎“单边增益”设计思路（`pitch/2`）**：当前滑杆把逼抢、节奏、射门心态做成几乎无负外部性的加速/增频器，而持球推进速度被压到 `~37%` 全速导致防反打不穿高位与 1 后卫阵型。若只靠微调几个常数而不引入“持球反击速度 + 进攻越位线反插 + 快节奏精度代价 + 高逼抢体能与失位代价”，无脑神阵会反复换皮重生。
2. **经济平衡高度依赖不可控的“交易活跃度”**：用固定 7% 交易税充当核心回收阀，会导致“活跃服通缩枯竭、冷清服通胀 10 倍”的剪刀差。长期健康经济应尽量让**交易税轻量化（防刷为主）**，让**刚性经营成本（工资 + 维护 + 青训）与分级收入自身接近动态平衡**。
3. **旧引擎 / 试赛引擎 / 经济研究模型三轨并行导致的验收幻觉**：现网跑旧引擎+旧 10 倍经济参数，`pitch/2` 跑本地 UDS 试赛，`FIN-11` 跑独立 Python 代理模型。务必警惕把某一轨道的局部通过误当成整体闭环。

---

## 11. 可以安全删除或独立采用的文件清单

- **强烈建议永久保留并纳入 CI 的文件**：
  - `match-engine/internal/scorecard/gemini_scorecard_test.go`（修复 `MS-01`~`04` 后作为 `scorecard` 核心回归套件）
  - `match-engine/internal/pitch/gemini_simulation_audit_test.go`（作为 `pitch/2` 平衡回归门禁，特别建议把 `TestGeminiMetaExploitVsStrongerTeam` 加入发版前平衡断言）
- **可保留作研究基线，也可归档后安全删除的文件**：
  - `research/gemini_review/economy_stress_audit.py` 及 `research/gemini_review/out/*`
  - `reports/gemini-review/*.md`（待问题录入 `TODO.md` 并完成整改复测后可归档）

---

## 12. 本次工作尚未覆盖的风险

1. **未做真实数据库与并发负载压测**：未运行 MySQL 8 InnoDB 并发事务死锁测试、未压测 128 场真机 SSE 长连接与前端 WebGL 渲染帧率（受只读保护要求限制）。
2. **未做前端跨浏览器/移动端实机交互走查**：未启动前端服务或 Playwright 检查 `ControlBox`、手机端文字直播及旧业务页（`BudgetPlanning`、`Tactics`、`Transfer`）。
3. **未审计全部辅助服务细节**：如 `player_state_service.py`、`training_growth_service.py` 细节曲线、`award_service.py`、`record_service.py`、`leaderboard_service.py`、`notification_service.py`、`auth.py` 会话安全等未展开逐行审计。
4. **未覆盖真人社交/作弊博弈样本**：包括小号多开、解约金定向挖角、锁阵前 1 秒卡点转会与跨端断网重连等真实多人对抗场景。

---

## 附：执行前后 Git 工作区状态核对证明

- **执行前快照**：`git status --porcelain=v1` 共 199 条既有未提交/未跟踪记录（保存于本次会话记录 `git_status_before.txt`）。
- **执行后差异（`diff -u git_status_before.txt git_status_after.txt`）**：
  ```diff
   ?? match-engine/internal/scorecard/
   ?? reports/2026-12-22/
   ?? reports/2026-12-23/
  +?? reports/gemini-review/
   ?? research/
   ?? scripts/
  ```
- **结论**：原有 199 条工作区状态**零修改、零删除、零覆盖、零提交**；全部新增文件严格位于 `reports/gemini-review/`、`match-engine/internal/scorecard/gemini_*_test.go`、`match-engine/internal/pitch/gemini_*_test.go` 与 `research/gemini_review/` 四个授权范围内。
