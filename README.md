# RelayClock

RelayClock 是游泳接力试采的 HTTP 复盘服务。导入参考计时钟的发令读数、触板计数和摄像机帧号，校对每条设备时基，再检查各泳道棒次的触壁用时与触壁至下一棒离台的间隔。样本完全合成，服务不接实物设备。

## 从空目录开始

需要 Go 1.23 或后续兼容版本，无第三方依赖。请由一个服务实例独占一个数据目录。

```bash
go run ./cmd/relayclock -listen 127.0.0.1:8080 -data ./trials
```

在另一终端执行下面的操作。首次用新的数据目录导入，重复提交同一试采 ID 会返回 409。

```bash
base=http://127.0.0.1:8080
curl -fsS -H 'Content-Type: application/json' --data-binary @examples/dock.json "$base/trials"
curl -fsS "$base/trials/dock-practice/replay"
curl -fsS -X PUT -H 'Content-Type: application/json' --data-binary @examples/camera-shift.json "$base/trials/dock-practice/marks"
curl -fsS -H 'Content-Type: application/json' --data-binary @examples/late-frame.json "$base/trials/dock-practice/signals"
curl -fsS "$base/trials/dock-practice/splits.csv"
```

首次回放里 L4 的第 1 次交接为 38 至 122 ms。L5 第 1 次触壁有两条候选，离台暂缺，备用摄像机的原始帧仍可查看。改标后 L4 交接为 78 至 162 ms。补帧后 L5 的第 1 次触壁仍有歧义，第 2 棒游程已可计为 30598 至 30682 ms。最终 CSV 可与 `examples/dock-r3.csv` 对照。

## 操作和时间合同

| 方法与地址 | 功能 |
| --- | --- |
| POST /trials | 写入完整试采，服务分配版本 1 |
| GET /trials/{id} | 查看当前试采的来源、原始信号、窗口和标记 |
| PUT /trials/{id}/marks | 以 `revision` 和完整 `marks` 数组替换标记。空数组清空标记 |
| POST /trials/{id}/signals | 以 `revision` 和非空 `signals` 数组追加未见过的信号 ID |
| GET /trials/{id}/replay | 查看投影、标记身份、触壁与离台候选及棒次测量 |
| GET /trials/{id}/splits.csv | 下载当前快照的分段时间、端点状态与信号身份 |

一次修改使用当前版本，成功后递增。错误字段、无效引用、重复信号或无效标记返回 400，整次修改无效。找不到试采返回 404，试采 ID 已存在或版本已过期返回 409。JSON 回放和 CSV 各自使用单次读取的快照，可用返回的版本核对是否对应。重启后读取当前快照。

参考钟以毫秒表示，触板读数是设备计数，录像读数是帧号。设备的 `raw_radius` 以对应原生坐标计。触板与录像各用两个标记作有界线性校准。标记中的参考区间包含两端，先按原生区间传播误差，然后向外取整到毫秒。标记不足或原生误差区间越出标记，保留原始观测及原因。在零点附近，参考钟发令的不确定区间可伸到零点以前。

每条泳道用预登记的互不重叠窗口指定预期到壁时段，含起点、排除终点。投影区间碰到窗口即可成为候选，只有唯一且完全落入窗口时才选定。第一棒游程从发令开始，后续棒从本泳道上一次离台开始，游程终点为该棒触壁。末棒没有后续离台要求。交接间隔为离台减触壁，允许负值。缺失或歧义时不给出点估计。端点可观测但顺序不确定时，游程只给出与非负时长相容的范围及状态。原始数据与不确定性均独立于比赛成绩判定。

同一窗口出现多条触壁候选时，可以人工选定一条给分段使用。选择随泳道棒次保存在独立的版本化文档中，不改动原始试采；回放里选定状态为 `selected`，原有候选仍全部列出。只有投影完全落入当前窗口的触壁才能选定。重新对时若把已选信号移出窗口（或使其失去校准），回放挂起该选择、给出原因并继续自动配对；撤回选择同样恢复自动配对。

## 场边浏览器工作台

启动服务后访问 http://127.0.0.1:8080/workshop/。可以导入 `examples/dock.json`，也可以用试采 ID 打开已有试采。总览使用原生回放结果标记计划窗口、时刻范围和分段，并保留对原信号的直接入口。校准页显示设备原坐标、标记参考范围和覆盖统计。观测页可按泳道、设备、映射状态和信号 ID 筛选，表只导出匹配的记录。

校准、泳道和读数 CSV 都附有试采修订号，从工作台下载时如果试采刚被更新，服务会要求先刷新。原来的分段 CSV 入口照常使用。每条现场检查记录连同当时的试采修订保存，处理后可另记结论，且不会修改原始观测或自动配对。试采或检查记录被别人修改后，过期的检查表单不能覆盖现有记录。

总览页的触壁选择区按泳道棒次列出各窗口候选，可展开查看原始读数，合格候选可直接选定或撤回。选择请求同时校验试采修订号与选择文档版本；两名计时员同时提交时，过期的请求会被拒绝（409），不能覆盖他人刚保存的选择。

`go test ./...` 包括工作台读写、版本判定和导出检查。浏览器走查使用系统上的 Chromium 或 Edge。设置环境变量 `CHROMIUM_BIN` 为浏览器可执行文件后，在仓库根目录运行 `node checks/browser.mjs`。


## 公开检查

```bash
go test ./...
go build ./cmd/relayclock
bash scripts/verify.sh
```

最后一条使用临时数据目录和本地回环 HTTP，检查校准修改、过期修改被拒、补帧、CSV 与重开。需 Bash、curl 和 diff。可用 `RELAYCLOCK_VERIFY_PORT` 设置空闲端口。
