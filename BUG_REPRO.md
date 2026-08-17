# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

无信号缓存的轨迹会丢，先不要修改代码，帮我查清楚原因。

现象：终端在无信号区把一批轨迹点缓存了下来（上传接口返回“已缓存待补传”，待补传批次数 1）。恢复信号后系统做了一次补传，但这次补传因为任务当时还不能接收轨迹点而失败；失败之后待补传批次数变成 0，这批点再也没有进入任务，后面无论怎么补传、任务恢复到可接收状态，那段轨迹都彻底不见了。任务里的轨迹点数和覆盖率都少了这一批。

按业务要求，补传失败应该持续重试直到成功，不允许丢数据。请说明是哪个 Go 文件、哪个符号的什么行为导致这批缓存被丢弃，以及它如何造成上面的数据永久丢失。请给出实际证据。这一轮只要诊断结论，请先不要修改仓库里的代码。

## 含 Bug 版本

- 仓库：11DingKing/go-ecfc00-t011-05
- 仓库地址：https://github.com/11DingKing/go-ecfc00-t011-05.git
- parent SHA：5ad50ac08972a0c0930efdb9685ea7785424db42

## 复现步骤

```bash
git clone -- https://github.com/11DingKing/go-ecfc00-t011-05.git bug-repro
cd bug-repro
git checkout --detach 5ad50ac08972a0c0930efdb9685ea7785424db42
go test ./internal/service -run "^TestQueuedTrajectorySurvivesFailedRetry$" -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/service -run "^TestQueuedTrajectorySurvivesFailedRetry$" -count=1 -v
=== RUN   TestQueuedTrajectorySurvivesFailedRetry
    trajectory_retry_persist_test.go:43: pending batches after a failed retry = 0, want 1 (batch kept for retry)
--- FAIL: TestQueuedTrajectorySurvivesFailedRetry (0.00s)
FAIL
FAIL	reserve-patrol/internal/service	0.040s
FAIL

```

stderr：

```text
(empty)
```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/service -run "^TestQueuedTrajectorySurvivesFailedRetry$" -count=1 -v
=== RUN   TestQueuedTrajectorySurvivesFailedRetry
    trajectory_retry_persist_test.go:43: pending batches after a failed retry = 0, want 1 (batch kept for retry)
--- FAIL: TestQueuedTrajectorySurvivesFailedRetry (0.00s)
FAIL
FAIL	reserve-patrol/internal/service	0.005s
FAIL

```

stderr：

```text
(empty)
```

## 通过条件

准确定位 internal/service/service.go 的 (*Service).ProcessTrajectoryQueue：出队后遇到失败直接退出循环，没有把批次放回队列（也未累计重试次数）
解释 Dequeue 已经把批次从队列切片里移除 → storeTrajectory 失败后既不 Requeue 也不做其他持久化 → 批次只存在于局部变量并随 break 丢弃 → 待补传计数归零、后续任何补传都无法恢复这批点、任务轨迹数与覆盖率永久偏低的完整因果链
结论有代码阅读或定向复现证据（如 go test ./internal/service -run '^TestQueuedTrajectorySurvivesFailedRetry$' -count=1 -v）；目标仓库保持零改动
