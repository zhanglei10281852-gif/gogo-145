# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

一条提示同时动两支吊杆时，下一条提示被算成太早喊了。内置例子 transform 的第 13 到 15 行是 CUE 100 加两次移动：MOVE LX1 TO 3.0 IN 12.0 和 MOVE CL1 TO 2.0 IN 24.0。batten cues -show transform 打出 100 这一行是 0.00 到 12.00、run 12.00，可这条提示里 CL1 要走 24 秒；同一行的 moves 列明明写着 LX1 12.00->3.00, CL1 12.00->2.00 两次移动。紧接着 110 这一条是 standby，打出的开始时间是 12.00 —— 也就是操作员被告知在 CL1 还在半空中走着的时候就喊下一条。往后整台戏跟着提前：120 是 onend 110+2.0 打出 30.00、130 打出 42.00、140 打出 66.00，全长 82.00 s。batten timeline -show transform -width 40 画得很清楚：100 那一行 CL1 的横条从 0.00 拉到 24.00，而 110 那一行 TR2 的横条从 12.00 就开始了，两条横条重叠了 12 秒。后果不是只差几秒：batten check -show transform 报出 1 faults，fault interlock CL1 and TR2 are interlocked in zone upstage but both move between 12.00 s and 24.00 s (cue 110, line 16) —— CL1 和 TR2 在脚本里被写进了同一个互锁分区 upstage，本来靠 110 等 100 走完来错开，现在被判成同时动。只有一次移动的提示看不出问题：flyout、creep、heavy、deadhang、sprint 这几份每条提示都只动一支吊杆，打出的 run 与该次移动的时长一一对应，check 也都正常。130 那一条同样动两支（CL1 走 24 秒、TR1 走 16 秒），打出的 run 是 24.00，看起来又是对的。一条提示里的每一次移动都是在提示被喊的那一刻同时起步的，操作员不可能在还有东西在半空中走的时候喊下一条。先不要修改代码。请调查为什么同时动两支吊杆的提示时长会算错，给出可核验证据、完整因果链，并定位具体 Go 文件和符号。

## 含 Bug 版本

- 仓库：zhanglei10281852-gif/gogo-145
- 仓库地址：https://github.com/zhanglei10281852-gif/gogo-145.git
- parent SHA：b39df099433a1343e9195cd633e5be49af7fa850

## 复现步骤

```bash
git clone -- https://github.com/zhanglei10281852-gif/gogo-145.git bug-repro
cd bug-repro
git checkout --detach b39df099433a1343e9195cd633e5be49af7fa850
go test -timeout=120s -count=1 -v ./internal/plan -run "^TestACueIsAsLongAsItsSlowestMove$"
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test -timeout=120s -count=1 -v ./internal/plan -run "^TestACueIsAsLongAsItsSlowestMove$"
=== RUN   TestACueIsAsLongAsItsSlowestMove
    cue_length_test.go:34: cue 10 ends at 12.000 s, its slowest move takes 24 s
--- FAIL: TestACueIsAsLongAsItsSlowestMove (0.00s)
FAIL
FAIL	batten/internal/plan	0.003s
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
$ go test -timeout=120s -count=1 -v ./internal/plan -run "^TestACueIsAsLongAsItsSlowestMove$"
=== RUN   TestACueIsAsLongAsItsSlowestMove
    cue_length_test.go:34: cue 10 ends at 12.000 s, its slowest move takes 24 s
--- FAIL: TestACueIsAsLongAsItsSlowestMove (0.02s)
FAIL
FAIL	batten/internal/plan	0.190s
FAIL

```

stderr：

```text
(empty)
```

## 通过条件

定位 internal/plan/plan.go 的 Compile 里算一条提示跑多久的那几行，说明它取的是这条提示第一次移动的时长而不是所有移动里最长的那个时长，注释写的正是 the cue is over when its slowest move has stopped；说明为什么只有多次移动的提示会错、只有一次移动时两种写法完全一致（这解释了 flyout、creep、heavy、deadhang、sprint 全部正常），也说明为什么 transform 的 130 看起来是对的（那一条把 24 秒的 CL1 写在了 16 秒的 TR1 前面，第一次移动恰好就是最慢的一次），而 100 把 12 秒的 LX1 写在了 24 秒的 CL1 前面就露了出来，也就是说结果取决于脚本里两行 MOVE 的书写顺序；说明这个时长向外扩散的三条路径：standby 提示的开始时间取前一条提示的结束时间、ONEND 挂上去的提示取被挂那条的结束时间加延时、整台戏的全长取所有提示结束时间的最大值，因此 transform 的 110 从 24.00 提前到 12.00、120 从 42.00 提前到 30.00、130 从 54.00 提前到 42.00、140 从 78.00 提前到 66.00，全长从 94.00 s 变成 82.00 s；说明可核验的安全后果：CL1 与 TR2 在脚本里同属 upstage 分区，本来靠 110 等 100 走完来错开，时长算短之后两段移动在 12.00 s 到 24.00 s 重叠，batten check -show transform 因此报出一条 interlock fault，而正确的时长下这份剧目是 verdict clear；说明 batten timeline 里 100 那一行 CL1 的横条拉到 24.00 而 110 那一行 TR2 的横条从 12.00 起步，两条横条重叠 12 秒，是最直接的对照；说明正确行为是让一条提示跑到它最慢的那次移动停下为止：提示里的每一次移动都在提示被喊的那一刻同时起步，没有任何一次移动的结束时间晚于这条提示的结束时间，且其中恰有一次与提示同时结束，两行 MOVE 无论怎么排先后结果都一样；有可核验证据且目标仓库零改动；本题的校准与远端复跑均在 golang:1.22 linux/amd64 单架构完成，结论可用同一环境复核。
