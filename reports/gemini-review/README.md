# Lightning Super League — Gemini 独立技术审计与自动化测试总索引（README）

> 审计日期：2026-12-24 · 仓库路径：`/Users/wangyihui3/Code/Lightning-Super-League`
> 工作区保护：本目录及授权新增的 Go/Python 测试脚本均保持本地未提交状态，**零修改**任何既有源码、设计文档、TODO、数据库或存档。

---

## 一、报告导航

| 文件 | 核心内容 | 重点读者 |
|---|---|---|
| [EXECUTIVE-SUMMARY.md](EXECUTIVE-SUMMARY.md) | 审计总览、五大红线级发现、值得保留的资产与四阶段整改路线 | 项目所有者 / 技术总监 |
| [HANDOFF-TO-CODEX.md](HANDOFF-TO-CODEX.md) | **最重要交接文档**：12 项完整交接清单、前十优先问题、命令与复现、哪些可直接采用/需复核/需用户决定、前后 Git 状态核对 | Codex 工程师 / 项目所有者 |
| [MATCH-ENGINE-AUDIT.md](MATCH-ENGINE-AUDIT.md) | `pitch/2` + `broadcast` + `routers/pitch.py` + `LiveMatch` 架构、容错、门将红牌/换人边界、写放大与 UI 草稿丢失审计（`ME-01`~`ME-06`） | 比赛引擎与前端工程师 |
| [MATCH-SETTLEMENT-AUDIT.md](MATCH-SETTLEMENT-AUDIT.md) | 现有/理想数据流图、单场权威结果风险矩阵、`scorecard/result.go` 7 项实测缺陷、Go-Python 契约断裂与结算幂等审计（`MS-01`~`MS-07`） | 引擎与后端结算工程师 |
| [FOOTBALL-SIMULATION-REVIEW.md](FOOTBALL-SIMULATION-REVIEW.md) | 连续空间足球真实性与可玩性审计：1,245+ 场配对实验数据、无脑神阵实证、微观事件弹珠机化、7 项未接属性与 21 项未接技能（`FS-01`~`FS-04`） | 数值策划 / 比赛引擎工程师 |
| [ECONOMY-STRESS-REVIEW.md](ECONOMY-STRESS-REVIEW.md) | FIN-11 独立批判性复核与 100 赛季 6 大场景压力实验（2,160 服季）：高频交易通缩、全 AI 通胀、极端策略对抗、降级追踪、迟到新经理追赶、高龄估值失真与后端代差（`EC-01`~`EC-04`） | 经济系统策划 / 后端工程师 |
| [WORLD-STABILITY-AUDIT.md](WORLD-STABILITY-AUDIT.md) | 游戏世界长期稳定性与跨系统旁路审计：无鉴权接口与签约绕过、破产关季崩溃、僵尸报价跨季偷人、账本并发漂移、实时时钟回跳、伤停叠加与多服隔离（`WS-01`~`WS-10`） | 后端架构 / QA 工程师 |
| [TEST-RESULTS.md](TEST-RESULTS.md) | 全部 Go / Python 独立自动化测试与统计实验的明细、命令、通过/失败清单 | QA / Codex 工程师 |
| [PROPOSED-TODO.md](PROPOSED-TODO.md) | 建议新增与更新至根目录 `TODO.md` 的标准化条目（不直接改写原 `TODO.md`） | 项目所有者 / Codex |

---

## 二、授权新增的独立测试与研究产出

1. **`match-engine/internal/scorecard/gemini_scorecard_test.go`**
   - 13 组（20 项）独立 Go 自动化测试，覆盖正常/平局/加时/点球/乌龙/助攻/补射/换人/二次离场/红牌/伤病/零封/篡改输入及 Python JSON 契约校验；保留 7 个证实缺陷的失败用例。
2. **`match-engine/internal/pitch/gemini_simulation_audit_test.go`**
   - 7 组独立 Go 物理、运动学与固定种子配对实验（累计 1,245+ 场模拟），量化验证对称性、实力差曲线、战术克制、无脑神阵、未接属性/技能及运动学边界。
3. **`research/gemini_review/economy_stress_audit.py`**
   - 独立可复现的 Python 100 赛季多进程压力测试脚本（支持 `1/3/5/10/20/30/50/100` 季检查点、基尼系数、高频 9 窗、极端策略、降级追踪、迟到新经理追赶、高龄估值解析）。
   - 产出数据：`research/gemini_review/out/long_horizon_100s.csv`、`research/gemini_review/out/economy_stress_summary.json`。
