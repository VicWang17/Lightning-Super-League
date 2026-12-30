# 建议补充或更新到根目录 TODO.md 的条目（PROPOSED-TODO）

> 说明：严格遵守只读保护规则，本文件仅提出待补充/待更新建议，**未修改**根目录 `TODO.md`。请项目所有者与 Codex 审核后按需合并。

---

## 一、建议新增条目

### 比赛引擎与结算组（ENG / MAT）
- `[ ] ENG-19 P0｜复现（Gemini 审计）｜pitch/2 存在无脑统治战术（F05+满逼抢/快节奏/高射门），同实力对均衡胜率 97.5%，跨 +20 OVR 仍以 80.0% 胜率碾压（FS-01） → 为快节奏、高逼抢、高位防线、高射门心态引入真实足球代价（误差、体能陡增、身后反越位反击空当），提高带球反击推进速度，验证同实力下无单一战术对均衡胜率超 52% 且 DeepCounter 可有效克制 HighPress。`
- `[ ] ENG-20 P1｜复现（Gemini 审计）｜pitch/2 微观事件分布失真：场均 43.9 射门、33.5 次门将扑救（90% 扑救率）、190.6 抢断、186.1 拦截、0.37 盘带、0.11 角球、0.00 越位、0.70 点球（FS-02） → 校准射门选择与扑救率（65–75%）、增加门将/后卫出底线折射角球、打破进攻跑位 `limit-0.7` 硬钳位恢复越位、重做 1v1 盘带过人逻辑。`
- `[ ] ENG-21 P1｜复现（Gemini 审计）｜pitch/2 中 7/23 项属性（BAL、COM、POS、RUS、DEC、FK、PK）与 21/35 项技能完全零影响，`playmaker_focus` 硬编码槽位 4，体能未按物理/技术/意识分层衰减（FS-03） → 逐项接入 23 属性与全部正面技能并补单属性/单技能对照回归。`
- `[ ] MAT-13 P0｜复现（Gemini 审计）｜scorecard.Build 存在 7 项统计与校验缺陷：盘带跨半场/拦截泄漏、补时替补出场 0 分钟、弃赛 `abandoned` 拒结、帽子戏法仅 6.8 分、直接任意球射门漏计、缺失离场事件与点球事件未校验（MS-01~04） → 修复并令 `match-engine/internal/scorecard/gemini_scorecard_test.go` 全部 13 组用例变绿。`
- `[ ] MAT-14 P0｜代码（Gemini 审计）｜Python `MatchSimulator._update_player_stats_from_engine` 忽略 Go 输出的 `minutes_played`、`conceded_on_pitch` 及 5 项 `*_succ` 整数；`season_service.py` 错读 `player_name`/`is_mvp` 导致赛后邮件伤员全显示“未知”（MS-06） → 统一 Go-Python 赛果契约，真实出场时间与精确统计贯通入库与邮件。`
- `[ ] MAT-15 P0｜代码（Gemini 审计）｜`MatchSimulator.apply_result` 无 `FINISHED` 幂等守卫，`POST /matches/{id}/simulate` 与 `MATCH_DAY` 锁不互斥且漏调 `settle_match_finance`；`broadcast.Open()` 单场损坏或 NTP 微回拨拖垮全服 128 场直播（MS-07, ME-01） → 统一单一权威结算入口与行锁幂等，增加 `broadcast` 单场故障隔离。`

### 世界稳定性与权限组（RUN / MKT / PLR / ACC）
- `[ ] ACC-13 多人 P0｜代码（Gemini 审计）｜`routers/players.py`（`/contract/sign`, `/renew`, `/release`）与 `routers/transfers.py` 多条写路由完全缺少用户登录鉴权与球队归属校验；`YouthAcademyService.sign_player` 未校验 `academy_player.team_id == team_id`；`/contract/sign` 可直接免签字费签自由球员并绕过续约末季限制（WS-01） → 废除通用无保护签约入口，全部写接口强校验登录与俱乐部归属，补双账号越权回归。`
- `[ ] RUN-10 P0｜代码（Gemini 审计）｜`SEASON_END` 无幂等保护；破产球队（余额 `<10,000`）或 18 人缺门将时 `_auto_fill_team` 直接抛错卡死全服跨季；`FinanceService.apply_transaction` 缺 `TeamFinance` 行锁与唯一索引；实时模式 `GameClockStateService` 忽略暂停时长且用 UTC（WS-02, WS-04, WS-05） → 补 `SEASON_END` 幂等与紧急补员财务例外、账本行锁+唯一键、北京时间单调锚点与关键事件指数退避。`
- `[ ] MKT-20 P0｜代码（Gemini 审计）｜合同到期、退役、解约均未关闭活跃 `TransferListing`/`TransferNegotiation`/`TransferOffer`，存在跨季僵尸报价甚至重签后被旧报价成交的漏洞；挂牌截止失败未顺延次高报价（WS-03, WS-08） → 球员离队/到期/退役事务内统一撤销全部在途转会，截止自动成交按出价顺序顺延。`
- `[ ] MED-10 P0｜代码（Gemini 审计）｜同场受伤+红牌球员 `status` 被覆写为 `INJURED`，导致跨季 `scheduler.py:617` 漏清 `current_suspension` 且永不倒计时；退役筛选漏掉伤停球员与全部自由球员（WS-06, WS-07） → 正交维护伤病与停赛状态、跨季按 `current_suspension IS NOT NULL` 清理、退役纳入伤停与自由球员。`

---

## 二、建议更新已有条目的备注

- **`FIN-11`（经济平衡专项）**：补充独立 100 季压测风险——(1) 9 窗口高频交易下 7% 双边交易税导致主力购买力跌至 14%–29%、受助率升至 1.2%–4.0%；(2) 全 AI 100 季 `adaptive` 调节因 55% 盈利上限无法封顶，总现金涨至 30.6 万万；(3) `youth_max` 50 季夺冠率超普通策略 2.6 倍；(4) 37–39 岁 `age_factor` 0.38 下限过高；(5) `finance_service.py:1124` 的 `FinancialHealth.D` 为死代码；(6) `rosters.py:133` 连续降级免税重置 bug。以上需在正式落参前由项目所有者确认调整口径。
- **`ENG-06`（无可用门将客串）**：补充 `pitch/2` 审计结果——门将红牌后强制将 `slot 7`（前锋）移入球门，且中场休息和换人校验阻断经理更换客串门将（ME-02）。
- **`QA-02`（Go 测试）**：当前 `match-engine/internal/scorecard` 此前无任何测试文件，已新增 `gemini_scorecard_test.go`（13 组用例，6 通过 7 失败暴露真实缺陷）和 `gemini_simulation_audit_test.go`（7 组物理与统计实验）。
