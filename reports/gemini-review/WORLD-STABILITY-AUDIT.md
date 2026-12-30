# 游戏世界长期稳定性审计（WORLD-STABILITY-AUDIT）

> 审计日期：2026-12-24 · 审计方式：纯静态代码深审 + 历史证据复核（严格只读，未启动或修改任何数据库）
> 关联 TODO：`RUN-01`、`RUN-02`、`RUN-03`、`RUN-04`、`RUN-05`、`RUN-07`、`RUN-08`、`PLR-02`、`PLR-04`、`PLR-09`、`PLR-11`、`MKT-05`、`MKT-16`、`FIN-05`、`MED-03`、`ACC-03`

---

## 一、总体稳定性独立判断

虽然近期通过 `safe23` 完成了第 1 个比赛日（128 场）的零违规快照验证，但从**“永久运行、不清档、多真人并发、跨数十个赛季”**的商业化标准审计当前后端代码，仍存在 **10 项高危（P0/P1）跨系统稳定性与权限绕过缺陷**。其中多项属于“已修复主入口、但存在旁路入口直接绕过限制”的典型线上事故隐患。

---

## 二、核心审计发现

### [WS-01] 多处旁路 API 路由完全缺失鉴权与归属校验，直接绕过续约限制、自由市场签字费与青训归属
- **严重程度**：`P0`（多人试玩前硬阻断，可任意篡改他人球队与免费薅自由球员）
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/routers/players.py:889-982` (`POST /{player_id}/contract/sign`, `/contract/renew`, `/contract/release`)
  - `backend/app/routers/transfers.py:470-569` (`reject_transfer_offer`, `counter_transfer_offer`, `create_final_transfer_offer`, `release_player`)
  - `backend/app/services/youth_academy_service.py:456-489` (`sign_player`)
- **现有实际行为**：
  1. **`/players/{id}/contract/sign` 超级绕过**：
     - 路由完全没有 `Depends(get_current_user)`，信任请求体中的任意 `req.team_id`。
     - 调用该接口签自由球员，直接走 `ContractService.sign_contract` 而非 `sign_free_agent`：**免扣自由市场签字费**、**不关闭 `FreeAgentListing`（残留幽灵挂牌）**、**不写 `TransferRecord`**！
     - 调用该接口给本队非最后一年合同的球员重签，直接绕过 `renew_contract` 第 344 行的 `contract_end_season != current_season` 检查，可把 4 年高薪合同立刻缩成 1 年低薪合同！
  2. **`/players/{id}/contract/renew`、`/contract/release` 与 `transfers.py` 多条写路由** 同样缺少 `get_current_user` 和球队归属校验，任何用户可传入竞争对手的 `team_id` 强行解约对手核心或接受/拒绝报价。
  3. **`YouthAcademyService.sign_player`**：第 465–489 行仅校验 `academy_player.status == IN_ACADEMY`，**未校验 `academy_player.team_id == team_id`**，可直接把别人家青训营的天才签进自己一线队。
- **对玩家造成的具体影响**：开放多人试玩后，极易发生恶意越权操作、零成本白嫖自由市场、非法缩短老将合同，直接破坏世界存档与公平性。
- **建议修复方案**：
  1. 彻底废除或仅供内部服务使用的通用 `/players/{id}/contract/sign`，所有签约按业务场景分流到唯一受控入口（续约 / 自由市场 / 青训提拔）。
  2. 在 `ContractService.sign_contract()` 服务层增加防御性断言：有队球员禁止走非续约路径、自由球员必须经由 `sign_free_agent`（校验并关闭 `FreeAgentListing`）。
  3. 全部写路由统一强制接入 `Depends(get_current_user)` 并校验 `Team.user_id == current_user.id`；`YouthAcademyService.sign_player` 强制校验 `academy_player.team_id == team_id`。
- **修复后验收标准**：双账号集成测试覆盖上述所有路由，跨队请求全部返回 `403` 且数据库零变更；尝试用 `/contract/sign` 签自由球员或提前缩短合同全部失败。

---

### [WS-02] `SEASON_END` 毫无幂等保护，且当任意球队余额 `< 10,000` 或满 18 人缺门将时直接崩溃阻塞全服跨季
- **严重程度**：`P0`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/season_service.py:989-1069` (`_handle_season_end`)
  - `backend/app/services/roster_lifecycle_service.py:399-456` (`_process_auto_fill`, `_auto_fill_team`)
- **现有实际行为**：
  1. **`SEASON_END` 无幂等检查**：`_handle_season_end` 未检查 `season.status == SeasonStatus.FINISHED` 或下一季是否已存在。若事件被重放、恢复存档后重消费或部分重试，会重复触发 AI 决策、重复退役、重复颁冠军（SEA-10）、并创建**重复的新赛季与重复赛程/事件队列**。
  2. **自动补员撞死余额检查**：`_auto_fill_team` 先把系统生成补员写入 DB，再调 `contract_service.sign_contract()`，后者调用 `finance_service.can_sign_player()` 校验 `balance >= 10,000`。若某支球队季末亏损余额不足 1 万且恰好因退役/到期低于 12 人或少门将，**直接抛 `RuntimeError`，导致整个 `SEASON_END` 事务回滚，256 支球队全部卡死无法进入下赛季！**
  3. **18 人无门将死锁**：若某队在到期/退役后仍满 18 人但缺少门将（例如 AI 刚补满 18 名外场球员），第 407 行 `len(members) + needed > 18` 直接抛 `ValueError` 炸毁关季。
- **建议修复方案**：
  1. `_handle_season_end` 入口对 `Season` 加 `FOR UPDATE` 锁，若 `season.status == SeasonStatus.FINISHED` 直接幂等返回；对 `(zone_id, season_number)` 加数据库唯一约束。
  2. `_auto_fill_team` 的紧急补员遵循 `GAME-SCOPE.md` 第 10 章（允许在余额不足/超帽时执行最低阵容例外，绕过 `MIN_SIGNING_BALANCE` 拦截）。
  3. AI 补员与引援逻辑在名单达到 17 人且仍无门将时，保留最后 1 个名额给门将。
- **修复后验收标准**：构造“余额为 -50,000 且仅剩 10 人无门将”的球队执行 `SEASON_END`，关季成功并补至 12 人含 1 门将；重复投递同一 `SEASON_END` 事件不产生第二个新赛季或双倍冠军。

---

### [WS-03] 合同到期、球员退役、主动解约均未清理未决转会挂牌与报价，可产生跨季僵尸报价甚至“重签后被上季报价偷人”
- **严重程度**：`P0`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/roster_lifecycle_service.py:172-208, 229-291` (`_retire_player`, `_process_contract_expirations`)
  - `backend/app/services/transfer_service.py:1075-1154` (`_apply_release`)
  - `backend/app/services/transfer_service.py:1160-1263` (`process_expired_offers`, `process_listing_deadlines`)
- **现有实际行为**：
  1. 当球员合同到期变自由身、退役、或被主动解约时，以上 3 个函数均**未取消**该球员已存在的 `TransferListing`（仍为 `ACTIVE`）、`TransferNegotiation`（仍为 `OPEN`）和 `TransferOffer`（仍为 `PENDING_RESPONSE`）。
  2. 极端跨季漏洞：球员在第 S 季末被挂牌并收到报价 -> `SEASON_END` 合同到期变自由身 -> 第 S+1 季初原队从自由市场签回该球员 -> 第 S 季的 `TRANSFER_LISTING_DEADLINE` 或 `TRANSFER_OFFER_EXPIRES` 触发 -> 检查 `player.team_id == seller_team_id` **竟然通过**，上季过时报价强行把刚签回的球员买走！
  3. 此外，`_apply_release` 未清空 `player.squad_number = None`，未检查是否已有活跃 `FreeAgentListing`（可重复挂自由市场），且自由市场签字费仍为 `market_value * 0.55`（FIN-10）。
- **建议修复方案**：抽离统一辅助方法 `TransferService.cancel_all_open_transfers_for_player(player_id, reason)`，在退役、合同到期、主动解约以及任意转会成交的同一事务内强制关闭该球员全部活跃 `TransferListing`、`TransferNegotiation`、`TransferOffer`。
- **修复后验收标准**：球员在有活跃挂牌和待响应报价时发生合同到期/退役/解约，相关挂牌与报价全部变为关闭态；原队重签后旧报价不可被接受或自动成交。

---

### [WS-04] `FinanceService.apply_transaction` 缺少账户行锁与数据库唯一幂等约束，并发写入会导致账本与余额永久漂移
- **严重程度**：`P0`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/finance_service.py:73-126` (`apply_transaction`)
  - `backend/app/services/finance_service.py:516-520` (`close_season_finance`)
  - `backend/app/services/transfer_service.py:896-913`（转会流水未传 `idempotency_key`）
- **现有实际行为**：
  1. `apply_transaction()` 内部读取 `TeamFinance` 时**不加 `with_for_update()`**。虽然 `TransferService._lock_finances` 在外层加了锁，但发薪、比赛财务、医疗扣款、开季入账、青训扣费等入口并未全部锁定 `TeamFinance`。当两个请求并发修改同一球队余额时，后提交者覆盖前者 `team_finance.balance`，导致 `TeamFinance.balance != sum(FinanceTransaction)`（永久丢账或凭空多钱）。
  2. 幂等校验仅靠应用层 `SELECT` 查询 JSON 字段 `extra_data["idempotency_key"]`，无数据库唯一键，并发重试可双写。
  3. `close_season_finance` 第 518 行直接用 `opening_balance + net_income` 覆写 `season_finance.current_balance`，既不校验也不报警其与 `team_finance.balance` 的差额。
- **建议修复方案**：
  1. 在 `apply_transaction()` 内部对 `TeamFinance` 执行 `SELECT ... FOR UPDATE`（或要求统一按 `team_id` 升序加锁）。
  2. 为 `finance_transactions` 增加可空的独立 `idempotency_key` 列并建立 `(team_id, season_id, source_type, idempotency_key)` 唯一索引，且为转会/解约/签字费补齐业务幂等键（如 `transfer_buy_{negotiation_id}`）。
  3. `close_season_finance` 强制断言 `season_finance.current_balance == team_finance.balance`，不符时抛出异常阻止静默错账。

---

### [WS-05] `GameClockStateService` 实时模式忽略暂停/重启时长并硬编码 UTC，且事件重试在真实停服后易永久死锁
- **严重程度**：`P0`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/game_clock_state.py:108-115, 129-143` (`compute_now`, `set_mode`)
  - `backend/app/core/events.py:318-331` (`EventQueue.fail`)
- **现有实际行为**：
  1. `compute_now()` 在 `mode == "realtime"` 时直接返回 `datetime.utcnow()`（UTC，而非总纲 RUN-08 确认的北京时间 UTC+8），且**完全忽略 `virtual_anchor` 与 `real_anchor`**！这意味着 `set_mode("paused")` 停服维护 3 小时后再 `set_mode("realtime")`，时钟瞬间跳过 3 小时，期间堆积的比赛、训练、AI 转会扫描全部在同一秒瞬间爆发。
  2. `EventQueue.fail()` 的 `max_retries = 3`，退避为 `5s, 10s`。若 Go 比赛引擎在 20:00 重启耗时 20 秒，`MATCH_DAY` 在 15 秒内耗尽 3 次重试直接变为永久 `FAILED`，后续赛季不再推进。
- **建议修复方案**：
  - 统一世界时钟基准为北京时间（或显式 UTC+8 转换），`realtime` 模式也应使用 `virtual_anchor + (now - real_anchor)`（除非运维显式“同步至当前现实时间”）。
  - 区分关键世界调度事件（`MATCH_DAY`、`TRAINING_DAY`、`SEASON_END` 等）与普通事件的重试策略：关键事件采用指数退避（如 10s / 30s / 2m / 5m / 15m）并触发运维告警，避免 15 秒瞬断即永久死锁。

---

### [WS-06] 伤病与停赛重叠时，跨季停赛清理漏掉“受伤中兼停赛”球员，且停赛系统仍为旧规则
- **严重程度**：`P0`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/match_simulator.py:664, 752`
  - `backend/app/services/scheduler.py:616-620` (`create_new_season`)
  - `backend/app/services/suspension_service.py:20-23, 68-82, 124-134`
- **现有实际行为**：
  1. 若某球员在同一场比赛既吃红牌又受伤，第 664 行先设 `status = SUSPENDED` 和 `current_suspension = {...}`，第 752 行再覆盖 `status = INJURED`。
  2. 跨季时 `scheduler.py:617` 仅查询 `WHERE Player.status == PlayerStatus.SUSPENDED`，**漏掉了 `status == INJURED` 但 `current_suspension IS NOT NULL` 的球员**！
  3. 停赛倒计时 `match_simulator.py:840` 也仅检查 `player.status == PlayerStatus.SUSPENDED`，导致该球员伤愈复出后永久携带残留的 `current_suspension` JSON 且永不倒计时！
  4. 此外 `suspension_service.py` 仍是旧规则（5 黄停 1 场、红牌停 2 场、跨赛事累加、第 6/7 黄重复停赛），与已确认的 `MED-03`（分赛事 3 黄停 1 场、红牌停 1 场）不符。
- **建议修复方案**：
  - `scheduler.py:617` 改为 `WHERE Player.current_suspension.isnot(None)`（并限定当前 `zone_id`）。
  - 伤停状态与停赛状态应正交维护（`status` 派生自 `current_injury` 与 `current_suspension`，伤愈时若仍有未服满停赛则转为 `SUSPENDED` 而非直接 `ACTIVE`）。
  - 按 `MED-03` 重构分赛事黄牌累计与已消耗阈值记录。

---

### [WS-07] 退役逻辑漏掉伤停球员与全部自由球员，导致伤停老将“永生”且自由球员表无限膨胀
- **严重程度**：`P1`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：`backend/app/services/roster_lifecycle_service.py:145-153` (`_process_retirements`)
- **现有实际行为**：查询条件为 `Player.status == PlayerStatus.ACTIVE` 且 `Player.team_id.isnot(None)`。
  1. 39 岁老将若季末恰好处于 `INJURED` 或 `SUSPENDED`，100% 跳过退役判定。
  2. 所有自由球员（`team_id IS NULL`）永远不参与退役，随着永久服运行数十个赛季，自由市场与 `players` 表将积累上万名 50–100 岁的“活化石自由球员”，拖慢全部查询。
- **建议修复方案**：退役筛选改为 `Player.status.in_([ACTIVE, INJURED, SUSPENDED])`，并对 34+ 岁自由球员同样执行退役并关闭其 `FreeAgentListing`（同时按 `PLR-11` 改为季初宣布、季末正式退役）。

---

### [WS-08] 挂牌截止自动成交失败后不顺延次高报价，且成交后不自动清理买方已无力支付的其余在途报价
- **严重程度**：`P0`（直接违背 MKT-05 与 MKT-16）
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/transfer_service.py:1187-1204` (`process_expired_offers`)
  - `backend/app/services/transfer_service.py:1243-1257` (`process_listing_deadlines`)
  - `backend/app/services/transfer_service.py:953-976` (`_apply_transfer`)
- **现有实际行为**：
  1. `process_listing_deadlines` 仅用 `limit(1)` 取最高报价 `best`。若 `best` 因余额不足或满 18 人结算失败，标记 `SETTLEMENT_FAILED` 后直接结束，**不会顺延尝试第二高有效报价**。
  2. 当买方成交一笔转会后，`_apply_transfer` 仅关闭了“该球员”的其他报价，**没有扫描并失效“该买方”因余额不足或满 18 人而不再合法的其他在途报价**，导致多名卖家白等至截止才失败。
- **建议修复方案**：`process_listing_deadlines` 按 `(amount DESC, created_at ASC)` 遍历全部候选报价直到某笔成功或全部失效；`_apply_transfer` 成交后异步/同事务扫描买方剩余 `PENDING_RESPONSE` 报价，若余额不足或满员则自动标为失效并通知卖方。

---

### [WS-09] 多处核心定时任务与查询缺失 `zone_id` 隔离（跨服污染隐患）
- **严重程度**：`P1`（单服首版暂不触发，开第二服前为 `P0` 阻断，对应 `RUN-07`）
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `backend/app/services/roster_lifecycle_service.py:145, 238, 401`（退役、到期、补员均扫全库）
  - `backend/app/services/season_service.py:436, 611`（`TRAINING_DAY`、`SEASON_START` 刷新描述均扫全库）
  - `backend/app/services/scheduler.py:617`（停赛清零扫全库）
  - `backend/app/services/transfer_service.py:855`（`_get_current_season` 未按球队 `zone_id` 过滤）
- **建议修复方案**：为 `Team` / `Player` / `Season` 关联查询显式传入 `season.zone_id` 过滤条件。

---

### [WS-10] 现有测试尚未覆盖的关键稳定性边界清单（建议纳入回归套件）
当前 239 项后端测试已覆盖单日开赛、部分合同/训练/账本回归，但仍缺失以下关键边界用例：
1. **并发双成交撞线**：两家买方同时接受同一卖方两笔报价导致卖方跌破 12 人或失去唯一门将；或同一买方并发接受两笔报价突破 18 人/余额超支。
2. **破产球队关季**：余额为负且人数 `< 12`、缺门将的球队经历 `SEASON_END` 与次季 `SEASON_START`。
3. **跨季挂牌与到期竞态**：第 28 天 23:00 挂牌收报价 -> 23:59 合同到期 -> 次季重新签回 -> 触发旧报价。
4. **伤病+红牌同场叠加跨季**：验证停赛清理与伤病恢复互不覆盖状态。
5. **事件中断与双投递演练（W04）**：分别在 `MATCH_DAY`、`WAGES_PAID`、`SEASON_FINANCE_CLOSED`、`SEASON_END` 提交前后模拟崩溃与重投，逐表比对余额、合同、积分、赛季数。
6. **跨账号越权矩阵**：双真人账号对全部 `players.py`、`transfers.py`、`free_market.py`、`youth` 写接口执行交叉攻击测试。
