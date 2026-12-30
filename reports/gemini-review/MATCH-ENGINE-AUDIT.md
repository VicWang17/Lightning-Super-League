# 三维比赛引擎架构与运行审计（MATCH-ENGINE-AUDIT）

> 审计日期：2026-12-24 · 审计范围：`match-engine/internal/pitch/`、`match-engine/internal/broadcast/`、`match-engine/cmd/pitch/`、`backend/app/routers/pitch.py`、`backend/scripts/pitch_trial.py`、`frontend/src/pages/Match/LiveMatch.tsx` & `live/`
> 关联 TODO：`ENG-10`、`MAT-03`、`MAT-06`、`MAT-07`、`MAT-09`、`MAT-10`、`MAT-11`

---

## 一、总体架构独立判断

新三维空间引擎（`pitch/2` + `broadcast` + UDS 代理 `routers/pitch.py` + 前端 `LiveMatch/Stadium`）是一套**工程隔离做得比较克制、确定性基础良好**的技术原型，但目前距离“商业化正式服主引擎”仍有若干架构断点与边界缺陷。

### 值得肯定的设计
1. **核心仿真与时钟/IO 解耦**：`internal/pitch` 不读取 `time.Now()`、不依赖网络/数据库，随机数 `Match.Random`（xorshift64）写入快照，保证同输入、同指令序列在原速与倍速及重启后状态完全一致。
2. **原子落盘 + CRC32 校验 + 输入摘要绑定**：`broadcast/store.go` 使用 `CreateTemp -> Write -> Sync -> Close -> Rename -> DirSync` 和 CRC32 信封，`pitch.Spec.Digest()` 将开球阵容、属性、战术、随机种子与终场记录绑定。
3. **事件游标防丢失**：`broadcast/http.go` SSE 流允许丢帧不丢事件，客户端基于 `Last-Event-ID`/`after` 严格校验 `note.seq === cursor + 1` 并自动重连补发。
4. **隐私边界**：`pitch.Frame` / `pitch.Info` 不序列化体能、战术滑杆、随机数、待执行指令或指纹；`ControlBox` 的经理状态走单独的鉴权端点 `GET/POST /matches/{id}/trial/{trial}/control`。

### 架构现状定位（区分“缺陷”与“未完成迁移”）
- **尚未接入（非故障）**：`pitch/2` 当前仅运行在本地 UDS 试赛模式（`ENV == "dev"`），`backend/app/routers/pitch.py:48-50` 明确只允许开发态只读试赛；`scorecard.Build()` 尚未接入正式联赛结算路径；正式服 `MATCH_DAY` 仍调用旧版整场同步 Go 引擎（`internal/engine`）。
- **已存在的真实缺陷与风险**：见下方逐条审计发现。

---

## 二、核心审计发现

### [ME-01] `broadcast.Open()` 对单文件或系统时钟微回拨缺乏容错，单场异常导致全服 128 场直播进程无法重启
- **严重程度**：`P0`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `match-engine/internal/broadcast/host.go:59-88` (`openAt`)
  - `match-engine/internal/broadcast/store.go:73-113` (`readRecord`, `Final`)
- **现有实际行为**：
  1. `openAt()` 遍历试赛目录中全部 `.json` 存档；**只要其中任意 1 份文件校验失败、版本不匹配或时钟检查失败，`openAt()` 立即返回错误，`cmd/pitch/main.go:83` `log.Fatal` 退出整个进程**，导致其余 127 场正常比赛全部中断。
  2. `readRecord()` 第 96 行检查 `if elapsed(now, r.Started, r.Speed) < m.Tick` 并报错 `"主机时间早于已保存进度，检查系统时钟"`。然而 `r.Started` 来自墙上时钟 `time.Now().UnixNano()`（受 NTP 校时微调影响）。若主机 NTP 回调 200ms 且刚完成一次 checkpoint，重启或 `Final()` 结算即失败。
- **对玩家造成的具体影响**：比赛日 20:00 全服 128 场同时进行时，任意单场存档损坏或宿主机 NTP 校时回拨数十毫秒，将直接导致全服 128 场直播瘫痪无法拉起，或合法完赛的比赛被 `Final()` 拒绝结算。
- **复现步骤**：
  1. 启动 `broadcast.Open(dir)` 并创建 2 场试赛。
  2. 将其中 1 场的 `.json` 截断 1 字节，或将 `r.Started` 向前拨 1 秒（模拟 NTP 回调）。
  3. 重新调用 `broadcast.Open(dir)`。
- **最小反例**：在 `dir` 中存在正常文件 `match-001.json` 和损坏文件 `match-002.json` 时，`broadcast.Open(dir)` 返回错误而非隔离 `match-002.json` 并恢复 `match-001.json`。
- **根本原因**：启动恢复未做单场故障隔离（quarantine）；`readRecord` 使用非单调墙上时钟 `time.Now()` 做硬性下界拒绝。
- **建议修复方案**：
  - `openAt()` 改为记录损坏/异常场次到独立错误映射（供运维告警与人工干预），继续加载并追赶其余健康场次。
  - `readRecord()` 允许可配置的微小回拨容忍窗口（如 `<= 2s` 时将目标 tick 钳位至 `m.Tick`），并在 `Final()` 结算已完成存档时跳过墙上时钟与 `m.Tick` 的比对（已终场记录不再推进）。
- **可能产生的副作用**：若不设回拨上限（例如容忍小时级回拨），会掩盖真实系统时钟错误；因此容忍阈值应严格限定在秒级（如 2 秒）并记录告警日志。
- **修复后验收标准**：128 场中注入 1 份损坏存档时，其余 127 场正常恢复追帧；系统时钟回调 500ms 后，`Open()` 与 `Final()` 均正常工作且无回退 tick。

---

### [ME-02] `pitch/2` 门将红牌/伤退后无法在中场或换人时更换客串门将，且无替补门将时强制锁死门将位
- **严重程度**：`P1`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `match-engine/internal/pitch/instructions.go:169-171, 197-199` (`checked`)
  - `match-engine/internal/pitch/instructions.go:353-363` (`replace`)
  - `match-engine/internal/pitch/instructions.go:381-395` (`injury`)
  - `frontend/src/pages/Match/live/ControlBox.tsx:90, 99, 164`
- **现有实际行为**：
  1. 当首发门将被红牌罚下（`dismiss` -> `replace(s, i, -1, "red")`），引擎硬编码把 `Slots[7]`（倒序第一个在场球员，通常是前锋！）拉进 `Slots[0]` 客串门将。
  2. 随后在中场休息时，经理若想把前锋换回前场、改让守门属性更高的后卫或中场客串门将，`checked()` 第 197 行检查 `m.Players[slots[0]].Position != "GK" && slots[0] != t.Slots[0]` 会直接拒绝！
  3. 同样，经理若想用替补席上的高扑救非门将球员换下已受伤/疲惫的客串门将，第 169 行 `if slot == 0 && m.Players[b].Position != "GK"` 也会拒绝（即使球队替补席没有门将——按总纲第 04 章，一线队允许只有 1 名门将）。
  4. 前端 `ControlBox.tsx:99,164` 直接 `disabled` 了 `slot 0`，界面完全不提供更换客串门将的交互。
- **对玩家造成的具体影响**：球队只带 1 名门将且门将红牌后，系统强制让中锋守门，经理在中场休息时也无法把中锋换回锋线，违背足球常识与 `GAME-SCOPE.md` 第 04 章（“比赛中无可用门将时，由其他位置球员客串”）。
- **复现步骤**：门将（slot 0）红牌离场 -> 进入 `Interval` 中场 -> 提交 `Order` 交换 `slots[0]`（原前锋）与 `slots[1]`（后卫）。
- **根本原因**：校验逻辑把“正常情况必须有专业门将”硬编码为“任何情况下不允许非 GK 进入 slot 0”，未区分“场上/替补是否还有可用 GK”。
- **建议修复方案**：
  - 当场上和替补均无可用 `GK` 时，允许中场 `Order` 将任意在场球员移至 `slots[0]`，并允许用非 `GK` 替补换下客串门将。
  - 红牌自动指定临时门将时，优先选在场 `Keeping + Reaction` 最高的球员，而非简单取 `j = 7`（前锋）。
- **可能产生的副作用**：需确保存在可用替补门将时仍保留“优先换上门将”或明确提示，避免玩家误操作把正常门将换成前锋。
- **修复后验收标准**：无替补门将且首发门将红牌后，系统自动选守门属性最高者暂代；中场允许经理将任意在场非门将移入 `slots[0]` 并正常运行下半场。

---

### [ME-03] 弃赛裁决（`Result = "abandoned"`）在 `pitch` 与 `scorecard` 间协议断裂
- **严重程度**：`P0`
- **证据等级**：`A`（已由 `TestGeminiScorecardBug_AbandonedMatchRejected` 稳定复现）
- **涉及位置**：
  - `match-engine/internal/pitch/play.go:257` (`restartPlay`)
  - `match-engine/internal/pitch/shootout.go:22` (`setupPenalty`)
  - `match-engine/internal/scorecard/result.go:102-104` (`Build`)
- **现有实际行为**：`pitch` 在极端少人（无人可发死球或点球无主罚者/无门将）时调用 `m.finish("abandoned", winner)`，将 `m.Result` 设为 `"abandoned"`。但 `scorecard.Build` 只允许 `"regular" | "extra_time" | "penalties"`，遇到 `"abandoned"` 直接报错 `"未定义的比赛裁决"`。
- **对玩家造成的具体影响**：一旦正式比赛发生极端多张红牌/伤退触发弃赛，该场比赛将永久卡死无法结算入库，阻塞整个比赛日和杯赛晋级。
- **复现步骤**：运行 `go test -v ./internal/scorecard -run TestGeminiScorecardBug_AbandonedMatchRejected`。
- **根本原因**：`pitch` 与 `scorecard` 缺少共享的裁决结果枚举和弃赛裁定规则（例如弃赛判 0:3 还是保留比分）。
- **建议修复方案**：先由项目所有者确认弃赛判定规则（保留当前比分判负或判 0:3，且确定少于几人判弃赛——8 人制通常少于 5 人），随后在 `pitch`、`scorecard` 和 Python `MatchSimulator` 统一支持该裁决类型。
- **可能产生的副作用**：改变弃赛人数阈值会影响红牌/伤退极端测试。
- **修复后验收标准**：`pitch` 产生的任何 `m.Result` 枚举都能被 `scorecard.Build` 与后端结算完整接受并正确更新积分/晋级。

---

### [ME-04] `broadcast` 进程重启与高并发下的写放大、全量 JSON 序列化阻塞问题
- **严重程度**：`P1`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `match-engine/internal/broadcast/host.go:174-184` (`run`)
  - `match-engine/internal/broadcast/host.go:249-285` (`submit`)
- **现有实际行为**：
  1. 每场比赛每 60 秒（`60*pitch.Hz`）在持有 `g.mu.Lock()` 的情况下执行全量 `m.Save()`（包含不断增长的 `m.Events`，单场终场可达 1,800–2,000 条事件，约 300–500KB JSON）+ 同步磁盘写入 `tmp.Sync()` + `directory.Sync()`。
  2. 每次经理提交指令 `submit()`，都会在持有 `g.mu.Lock()` 下执行：**全量 `m.Save()` -> 全量 `pitch.Recover()` 深拷贝 -> `clone.Submit()` -> 再全量 `clone.Save()` + `fsync` + `dir fsync`**！
  3. 128 场同时开球时，所有 128 个 goroutine 的 60 秒 checkpoint 在同一秒齐发（因为 `started` 相同），在同一目录上并发执行 128 次 `tmp.Sync()` + `directory.Sync()`，且每场每次指令还要做两次全量 JSON 编解码。
- **对玩家造成的具体影响**：在磁盘 I/O 稍慢的云服务器或 128 场并发高峰（特别是中场休息所有人集中调战术时），`g.mu.Lock()` 阻塞会导致 SSE 推送卡顿、`submit` 响应超时，甚至拖慢 20Hz 模拟追帧。
- **复现步骤**：128 场同时推进到第 45 分钟，并发向 64 支球队提交临场指令，测量 `submit` P99 延迟与 SSE 帧间隔。
- **根本原因**：用“整场快照覆盖写”代替“开球快照 + 追加指令日志（WAL）”。
- **建议修复方案**：
  - 由于 `pitch` 是严格确定性的，持久化只需要保存 **1 份不可变开球 Spec + 追加式指令日志（accepted command log）**，定期快照可交由异步后台以交错偏移（jitter，如 `60s + hash(id)%30s`）落盘，避免 128 场同时 fsync 风暴。
  - `submit()` 校验前可在无锁或轻量拷贝 `Team` 状态下预校验，或直接校验后原子提交命令日志，不再每次指令都反序列化全部 2,000 条历史事件。
- **可能产生的副作用**：引入命令日志回放后需保证恢复测试（`TestDurableReplayWithUnobservedTime`）覆盖“快照 + 尾部 WAL 回放”。
- **修复后验收标准**：128 场并发中场集中提交 200 条指令时，指令响应 P99 < 100ms，SSE 帧延迟无显著尖峰。

---

### [ME-05] `ControlBox` 在 `Revision` 变化时整组件重挂载，会静默清空经理未提交的草稿
- **严重程度**：`P2`
- **证据等级**：`B`（代码路径明确证明）
- **涉及位置**：
  - `frontend/src/pages/Match/live/ControlBox.tsx:55, 61`
  - `match-engine/internal/pitch/instructions.go:397, 408` (`injury`, `dismiss` 递增 `t.Revision++`)
- **现有实际行为**：`ControlBox` 将 `<Board key={[current.revision, current.stage, current.slots.join(',')].join('/')} />` 作为 React key。每 1.6 秒轮询 `/control`。若经理正在调整 3 个滑杆和 2 个换人尚未点“确认下达”，此时场上发生本队伤退/红牌/条件计划触发导致 `current.revision` 递增，`Board` 会立刻卸载重挂载，经理未提交的所有草稿瞬间丢失且无任何提示。
- **对玩家造成的具体影响**：比赛关键时刻（例如本队刚吃红牌或有人伤退），经理正在排的战术调整突然被清空，体验挫败。
- **建议修复方案**：仅在 `current.stage` 变更或用户主动点击“刷新/确认”时重置草稿；当 `current.revision` 后台更新而用户存在未提交脏草稿（`changed === true`）时，保留草稿并显示醒目提示条“场上阵容/状态已更新，请核对后重新提交”。
- **修复后验收标准**：经理编辑战术未提交期间触发一次伤退，草稿仍保留并提示冲突，不会无声丢失。

---

### [ME-06] 手机/桌面 3D 加载策略与试赛网关的工程边界评估
- **严重程度**：`P2`（迁移前必须收口的设计与安全项）
- **证据等级**：`B`
- **涉及位置**：
  - `backend/app/routers/pitch.py:48-50` (`socket_path`)
  - `frontend/src/pages/Match/live/useBroadcast.ts:80-90` (`useWidePitch`)
  - `frontend/src/pages/Match/LiveMatch.tsx:100-103` (`Official`)
- **现有实际行为**：
  1. `routers/pitch.py:50` 硬编码 `os.getenv("ENV") == "dev"`，正式环境不可用（目前是刻意隔离，正式接入时需改为显式配置开关 + 正式鉴权）。
  2. `Official` 模式（正式比赛）在 `LiveMatch.tsx:100-103` 中直接把 `engine_result.events` 按 `mmss(Math.round((e.minute||0)*60), 1)` 渲染，但未处理加时、补时（`added_ticks`）与点球大战事件，且在比赛未结束时仅每 15 秒轮询 `/matches/{id}`。
  3. `useWidePitch` 使用 `(min-width: 700px) and (pointer:fine), (min-width: 1100px)` 控制 3D 懒加载，iPad/大屏平板横向宽度 ≥1100px 时会加载 3D，小屏手机不会下载 3D chunk，符合 `MAT-11` 方向，但需在正式服上线前补充实机弱网测试。
