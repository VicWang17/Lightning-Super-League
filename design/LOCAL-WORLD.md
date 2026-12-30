# 本机游戏世界

使用本地回环地址。每个世界独占一个 Docker Compose 项目，包括 MySQL 8.0、Redis 7 的数据卷及随机端口。服务代码来自当前工作区。默认生产 Compose 的部署方式没有改变。

## 第一次使用

需要 Docker Compose v2、Python 3.12、Go 1.22 以上和 Node 22。下列命令都从仓库根目录执行。在已有工作区先查看依赖，首装步骤适合空目录。可把 Go 安装在 PATH 或项目的 `.cache/go`。浏览器回归用 Playwright。

```sh
uv venv --python 3.12 backend/.venv
uv pip install --python backend/.venv/bin/python -r backend/requirements.txt
(cd frontend && npm ci && npx playwright install chromium)
export LSL_WORLD=myclub23
scripts/sandbox up
scripts/sandbox seed --seed 1222
scripts/sandbox play
```

使用 [本地网页](http://127.0.0.1:28715) 进入已分配的球队。隔离档的真人经理是 `human@lightning.dev`，本机口令 `human_password`。这套登录信息只用于本地开发。公开注册尚未接入邮箱验证。要换端口，在启动前导出 `LSL_GO_PORT`、`LSL_API_PORT` 和 `LSL_UI_PORT`。一个世界只运行一个消费者。

- 每个新终端先设相同的 `LSL_WORLD`。现有世界执行 `up` 和 `play` 即可。不要再执行 seed。不要在有存档的环境执行 `make init-system`、`make dev-bootstrap` 或删除卷。
- `play` 管理 Go、API、前端及消费者。新档默认单步模式，初始为 2026-12-28 00:00。消费者在暂停和单步状态下不自动处理事件。游戏时钟停在开球之前时，网页不会倒计时到现实当天。
- 在另一终端执行 `scripts/sandbox doctor` 检测网页、API、MySQL、Redis、引擎及消费者。执行 `scripts/sandbox status` 查看时间、下一事件、赛季与队列。
- `scripts/sandbox resume --speed 1` 恢复等速，`--speed 60` 表示现实 1 秒走游戏 1 分钟。`scripts/sandbox pause` 停表，已经开始的事件仍需完成。先暂停再用 Ctrl-C 停止服务，避免重新启动时补跑停机时间。正常退出会等待正在进行的事件，随后 `scripts/sandbox stop` 只停止数据服务，保留数据卷。
- 如需逐步推进，单独在不同终端运行 `scripts/sandbox engine`、`scripts/sandbox api`、`scripts/sandbox web`。此时 doctor 应显示消费者已停止。再用 `scripts/sandbox advance --events 1` 或 `scripts/sandbox advance --until 2026-12-28T19:00`。19:00 可查看赛前准备，20:00 触发比赛，22:00 结算训练，23:00 AI 扫描转会。日期均按游戏日历输入。步进器不会回拨时间。当前正式赛结算仍走现有 Go 整场模拟路径。
- `scripts/sandbox test -q` 和 `scripts/sandbox browser` 自动创建独立测试项目，结束仅清理该测试项目。直接在 backend 里运行 `.venv/bin/python -m pytest -q` 会用 SQLite 和临时 Redis，MySQL 行锁与枚举测试需用前一个命令。

## 存档与恢复演练

世界置于 step 或 paused，停止 play、worker 与其他写入，等待 advance 完成。快照是本地开发数据库的单事务压缩备份，含账号资料，仅保存在忽略目录 `.cache/saves/`。Redis 用作缓存和锁，恢复时在新实例中重建。只应恢复自己生成且信任的 SQL。校验和只能检测文件损坏。恢复前脚本拒绝非空数据库、非空 Redis、同名写入以及与消费者并发拷贝。若恢复中断，保留现场，另取名字重试。

```sh
export LSL_WORLD=myclub23
scripts/sandbox save before_round
export LSL_WORLD=copy23
scripts/sandbox up
scripts/sandbox restore before_round
scripts/sandbox status
scripts/sandbox play
```

跨版本只在副本上升级。先把原版本停在已知安全点，再从新世界运行 `scripts/sandbox run bash -c 'cd backend && python -m alembic upgrade head'`。该命令仅修表结构，无法据此推断旧球员的真实出生赛季或补齐缺失合同。发现 failed、processing 时推进器停止，先查看 `scripts/sandbox sql -e "SELECT id,event_type,status,retry_count,error_msg FROM event_queues WHERE status IN ('failed','processing') OR retry_count>0"`。普通异常会回滚事件内所有写入，前两次失败按游戏时钟延迟 5、10 秒。排除根因后重新运行 advance。永久失败与旧版本处理中断的残留应在副本核对，不能直接把状态改成成功。

## 重跑验收

先在一个终端为以下新世界启动 `scripts/sandbox engine`。也可复用同一工作区已启动的本机无状态 Go 服务。单步操作无需网页进程。

```sh
export LSL_WORLD=seasoncheck23
out="$PWD/.cache/$LSL_WORLD"
scripts/sandbox up
scripts/sandbox seed --seed 1222 --calendar draft28 --all-ai
scripts/sandbox save seasoncheck23_open
scripts/sandbox advance --seasons 3 --out "$out"
scripts/sandbox advance --until 2027-03-22T21:00 --out "$out"
scripts/sandbox verify --seasons 3 --out "$out/verification.json"
```

- 28 天使用[赛历 A 讨论稿](GAME-SCOPE.md)，附加赛为第 23、25 天，第 27、28 天休赛。仅作用于隔离试验。旧版 25 天和原先六次发薪的实际机制仍可单独验证。经济研究中的 28 次发薪另行建模。
- `events.jsonl` 逐条记录事件、时刻与耗时，`checks.jsonl` 记录现金、人员、归属、赛果、合同和余额差额。按事件导出 CSV。比较相同事件点的业务字段，忽略机器耗时、口令哈希和现实创建时间。重放真人档需在相同游戏时刻重复相同操作。
- 验收器独立复算积分、主客配对、单日参赛次数、杯赛冠军、跨区与升降名单、下一季首日、合同、重复扣款和账本。排程通过与名单合规分别报告，任一异常返回非零。首日也可在尚无已结束赛季时用 `verify --seasons 0` 检查，不能替代三季验收。

## 在开发期间复跑同一版本

工作区会继续修改时，用 `scripts/freeze-world baseline23` 保存与模拟有关的 Python、Go、排期脚本、迁移与沙箱配置。该名字必须此前不存在。`source.sha256` 为文件逐项清单，未提交的源码也包含在内。它复用当前的 Python 环境、Go 工具链、头像和本机备份目录。另记解释器、Go 和数据库镜像版本。前端、依赖二进制及数据库内容均须另外保存。隔离长跑时禁止在中途替换已启动的引擎。

```sh
scripts/freeze-world baseline23
cd .cache/frozen/baseline23
shasum -a 256 -c source.sha256
export LSL_WORLD=baseline23
export LSL_GO_PORT=28733
scripts/sandbox up
scripts/sandbox seed --seed 1222 --calendar draft28 --all-ai
scripts/sandbox save baseline23_start
scripts/sandbox engine
```

从另一个终端进入相同目录，设置相同的世界名与引擎端口。使用上面的 advance 和 verify 命令。可把 `--seasons 3` 拆成三次 `--seasons 1`，每次在正常退出后执行一次不同名字的 save。首日、关季前和新季开赛后各留一个快照，便于定位首次分歧。新副本用新的世界名。复制数据库后再次推进前应确认 Go 服务运行相同的引擎版本。

## 在新副本验证空间比赛日

仅适用已锁阵的开幕日存档和对应的整轮 `pitch/2` 终场文件。需要能读取本地 Docker、Go、后端虚拟环境。下面使用已保存的 `dev23_locked` 和 `.cache/pitch/bridge23`。每次将 `check_…` 换成未用过的名字。中断演练的名字须以 `check_fault` 开头并再加后缀。

```sh
scripts/check-pitch-world check_normal01 dev23_locked bridge23 one
scripts/check-pitch-world check_fast01 dev23_locked bridge23 fast
scripts/check-pitch-world check_fault01 dev23_locked bridge23 one --interrupt
cmp .cache/check_normal01/verification.json .cache/check_fast01/verification.json
cmp .cache/check_normal01/verification.json .cache/check_fault01/verification.json
```

脚本在独立的 MySQL 与 Redis 卷中恢复锁阵存档，关闭旧比赛服务连接。读取方先验证整套输入，再一次提交比赛日。中断演练会在事务已写入 64 场时强制退出子进程，使用另一连接核对结果、积分、奖项、通知和队列状态，等待原锁自然过期才重试。保存 `rollback.tsv` 与 `verification.json`。不把这些终场文件导入源存档。若失败，保留现场，按[独立复核](../reports/2026-12-28/REVIEW.md)定位差异。结束后可用 `LSL_WORLD=check_normal01 scripts/sandbox stop` 分别停掉自己的副本。

## 容量与故障

数据库卷在 Docker 虚拟机内，宿主机磁盘空闲不能表示数据库有空间。`doctor` 返回 docker_free_mib。新建隔离库关闭 MySQL 复制日志，建档使用 InnoDB 压缩页保存比赛和训练结果。日常检查到低于 640 MiB 时暂停推进并返回错误。此值仅为临界保护线，一轮比赛仍可能耗尽磁盘。预留完整世界、副本及 DDL 临时空间，大批量测试前先查 `docker system df -v`，另为宿主机上的压缩备份留空间。

旧的本地沙箱需要节省空间时，先暂停、停掉所有写入、保存并核对备份。只对自己的副本运行 `scripts/sandbox compact`，它持有消费者锁，将 match_results 和 training_results 两张表转为 InnoDB 8 KiB 压缩页，逐表核对 `CHECKSUM TABLE … EXTENDED`。已压缩的表跳过。DDL 有隐式提交，出错时保留证据，在空的新世界恢复。不要清空任何共享卷、截断事件、抹去比赛明细或重建世界。MySQL 1114 时先解决容量，再确认失败事务已回滚，通过 advance 从原事件继续。
