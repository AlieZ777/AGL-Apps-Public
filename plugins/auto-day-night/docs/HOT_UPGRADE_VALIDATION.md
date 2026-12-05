# 0.2.2 热升级修复与验证

2026-12-01 完成本地构建与验证。GitHub 发布包由自动构建生成，其摘要以正式发布记录为准；下文记录本地验收产物。

## 修复内容

Agent 与全部 helper 按完整构建摘要隔离包名，GeometryRules 的原厂目标前缀单独保留。
不同构建在同一原厂视图 ClassLoader 中共存，不再因旧类驻留拒绝加载。

固定的 `lab.daynight.bridge.v1.RuntimeRegistry` 协调唯一活动会话，记录构建、helper JAR
摘要、随机 session ID、generation 和生命周期。跨构建清理必须携带当前 owner；旧会话
不能移除新会话。清理句柄由注册表转发给实际所属的 Agent，并且不在注册表锁内等待 UI
或 ASL。清理失败保留 `RECOVERY_REQUIRED`，完成 UI 恢复、地图清理与在途模式写入等待
后才能回到 `ORIGINAL`。

旧版适配器识别发布过的 0.2.0／0.2.1 Agent，检查固定名称 helper 的真实 owner 及其
定时器、监听器、数据投影、主题服务、渲染对象和地图恢复状态。活动、未知或无法确认
清理的旧实现不接管。原始版本没有在途写入计数；如果检测到旧版曾提交模式纠正写入，
会明确返回 `LEGACY_RUNTIME_UNVERIFIED`，要求重启 HMI 后迁移，不能仅靠等待时间猜测。

新版点击回调、菜单扫描和渐变计时器使用安装 epoch 拒绝过期回调；模式纠正写入保留
完成责任。管理器 schema 2 记录 boot ID、JVM 启动毫秒、PID／tick、会话及代次，写入
文件和目录同步到磁盘。每 5 秒检查 JVM 内健康状态，具体异常放在日志首行，保留 cause
与清理失败信息。

`cleanup_complete` 在本实现中表示当前结果已回到确认清理的原厂状态；活动会话返回
false。旧 helper 类仍可驻留，不代表仍有活动资源。

## 安装包

最终本地包：`build/daynight-hot-upgrade-release/auto-day-night-0.2.2.tar.gz`。

```text
c2331eb65762433a4d48908792a79e672a82af7ec9d6fd6f254c8d9e8f8f74ea
```

ARM64 管理器及 2995／3001 独立补丁均已构建。包中 11 个文件与 build.json 的摘要一致，
不分发原厂 JAR。原始固件输入只保留在开发机，已通过 ignore 规则防止误提交。

## 自动验证

- Attach Python／Java 测试 38 项全部通过，无跳过。覆盖两个固件的构建、原厂接口、
  地图订阅、冷却与渐变、旧回调、在途写入、类共存、并发 owner、旧清理、失败恢复和
  legacy 拒绝条件。
- 管理器与 Attach launcher：`go test -race ./...`、`go vet ./...` 全部通过。
- 新增管理器回归验证安装前持久化 session、使用准确代次清理、错误消息完整性、未知
  schema 保留恢复记录及跨 boot 的 PID／tick 碰撞保护。
- `git diff --check`、运行包原始输入隔离、manifest／README 一致性与产物摘要检查通过。

## 原厂 2995 GPU QEMU

最终包与最后一版 Java payload 相同；最终包随后只加强了 Go 管理器的 boot ID／JVM
启动时间和磁盘同步。下表区分直接验证最终包与该相同 payload 的结果。

| 场景 | 结果及进程身份 |
| --- | --- |
| 原版 0.2.0 运行 → 最终 0.2.2 包 | 通过，PID 32500、tick 818975 保持不变，最终 RUNNING |
| 原版 0.2.0 → 原版 0.2.1 失败 → 最终 0.2.2 包 | 先复现原错误，再恢复 RUNNING，全程相同 PID 32500／tick 818975 |
| 原版 0.2.1 运行 → 修复 payload | 通过，PID 25825、tick 753849 保持不变 |
| 修复 payload → 最终包（管理器更新） | 通过，相同 PID 25825／tick 753849，schema 2 与 boot ID 落盘，最终 ready |
| 10 个不同构建进行 50 次 install／remove | 全部通过，同一 JVM 25825；每轮均验证旧 owner remove 被拒绝，并由另一构建按正确 owner 完成清理 |
| 设置 0 ms／0 冷却、800 ms／30 秒冷却，再恢复 500 ms／3 分钟 | 热更新与读回通过，用户设置恢复 |
| 地图主题、停止恢复原订阅、再次启动 | 通过：活动时 bound=true，停止后 bound=false，再次启动 bound=true |

测试前为获得干净的旧版基线重启过 HMI；上述每条升级链内部均核对相同 JVM。
最终包测试走真实 BetterMEB 本地上传安装接口和监督器，未替换包内程序、未修改旧包
版本号。此次修复验收没有重新测试 Web／原生商店的仓库更新按钮；此前原错误通过 Web
更新按钮复现。宿主的「包已提交／已提交启动」语义未在本次修改，真实运行结果均另行
等待并确认 ready／RUNNING。

原版安装包摘要：

```text
0.2.0  4cc5e6f3928eacfad40ff221efa3f3d110c688de3cd6e395bd9ca118e21058f4
0.2.1  376ed170966f5cdf9b6aad7056849fbe4cf0b6f41ff71319c248d039e4fa5fab
```

### 连续交接资源测量

每次停止后反射检查全部已加载修复构建的 menu monitor、几何／数据投影记录、点击
listener／view、主题包装、地图 owner／清理、Screen UI 和渐变计时器。每次均为零活动
运行时。10 个不同构建的类定义和 JVM 持有的 JAR 文件允许继续驻留。

| 交接次数 | 已加载 Runtime 数 | 活动 Runtime 数 | Metaspace 字节 | 线程数 | FD |
| --- | --- | --- | --- | --- | --- |
| 0 | 1 | 0 | 107839448 | 42 | 121 |
| 10 | 11 | 0 | 110634264 | 42 | 131 |
| 20 | 11 | 0 | 110886264 | 42 | 131 |
| 30 | 11 | 0 | 110811520 | 42 | 131 |
| 40 | 11 | 0 | 110811584 | 42 | 131 |
| 50 | 11 | 0 | 110874976 | 42 | 126 |

首次加载 10 个构建增加约 2.9 MiB Metaspace；复用这些构建时未出现随交接次数持续
累积的活动引用、线程或 FD。heap 为未强制 GC 的瞬时值，在约 40–167 MB 之间波动，
本次不据此宣称长期无内存泄漏。实车长期升级次数和不同构建数量仍需独立观察。

## 证据、恢复与边界

虚拟机项目的 `local/daynight-hot-upgrade-fix-20261201/` 保存：

- `final-regressions.json`、`final-upgrade-full.log`：最终包的 0.2.0 迁移及失败升级恢复。
- `021-running-baseline.json`、`021-to-final.json`：原版 0.2.1 运行与迁移。
- `stress.py`、`stress-results.json`、`resources-*.txt`：50 次交接及资源测量。
- `functional-results.json`：设置和地图恢复验证。
- `final-managed-session.json`、`release-state.json`：最终管理器包的会话与状态。

客户机备份：`/lge/app_rw/daynight-hot-upgrade-backup-20261201/plugin.tar.gz`。
测试后保留修复版正常运行；清理临时传包服务、防火墙规则和探测文件，保留正式数据与
证据。需要回退旧版时先停止修复版并确认清理成功，再恢复备份包；固定名称旧 helper
与旧 Agent 的组合不一定支持任意热回退，必要时重新启动 HMI 后再启动旧版。

3001 本次通过构建及真实固件接口的自动测试，未运行完整 3001 系统；未在实车验证。
原生／Web 更新按钮的就绪反馈、全流程自动回退、未知 legacy 构建迁移属于后续独立
改进。本文验收范围是插件的类隔离、受管升级迁移、会话所有权及清理恢复。
