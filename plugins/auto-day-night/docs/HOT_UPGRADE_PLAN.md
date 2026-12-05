# 日夜自动模式热升级兼容修复方案

日期：2026-12-01。状态：方案，尚未实现。建议修复版本：0.2.2，实际版本号在发布时确定。

> 实现进展：0.2.2 本地修复已完成，实测范围与仍未实现的宿主配套项目见 [验证记录](HOT_UPGRADE_VALIDATION.md)。下文保留原方案作为设计依据。

目标是在原厂 HMI JVM 持续运行的情况下，由 BetterMEB 完成「停止旧版 → 升级安装包 → 启动新版」。支持从已发布的 0.2.0、0.2.1 迁移，并为后续版本建立可重复的升级协议。原厂 JAR、固件校验、菜单行为、渐变和冷却设置沿用现有约束。

## 1. 已确认的问题

2995 GPU QEMU 已复现以下过程：

| 步骤 | 实际结果 |
| --- | --- |
| 在干净 JVM 中运行原版 0.2.0 | `RUNNING`，Agent 为 `INSTALLED` |
| 点击 Web 商店更新到原版 0.2.1 | 旧版 remove 成功，安装包替换成功 |
| 在原 JVM 中启动 0.2.1 | `FAILED`，`A different day/night helper is already loaded` |
| 保留 0.2.1，在新 HMI JVM 中清除故障并启动 | 成功运行 |

失败过程中 JVM 的 PID 和启动 tick 均未改变，说明此次故障发生在插件加载阶段。原始安装包摘要：

```text
0.2.0  4cc5e6f3928eacfad40ff221efa3f3d110c688de3cd6e395bd9ca118e21058f4
0.2.1  376ed170966f5cdf9b6aad7056849fbe4cf0b6f41ff71319c248d039e4fa5fab
```

实现基线为 AGL-Apps `943352c`，重点位置为：

- `upstream/attach/build.py::build_jars()`：Agent 按构建摘要生成包名，helper 仍使用固定的原厂视图包名。
- `upstream/attach/java/DayNightAgent.java::loadHelpers()`：新版发现固定名称的旧 `DayNightSelection`，而本版 `runtimeViews` 尚为空，于是拒绝安装。
- `RuntimeViews.restore()`、`ThemeController.stop()`：恢复运行资源，但 Java 类定义继续驻留在原厂 ClassLoader 中。
- BetterMEB `internal/httpapi/packages.go::applyStagedCore()`：`started=true` 目前只表示已提交启动，安装操作不等待插件 ready。

仅移除拒绝判断会使新版误用旧 helper；仅更改 Agent 包名无法隔离 helper。修复必须同时处理类身份和运行资源所有权。

## 2. 架构决定

### 2.1 所有版本化代码使用独立命名空间

Agent 和全部 helper 按构建身份生成独立包名，例如：

```text
lab.daynight.attach.r<namespace-id>.DayNightAgent
lab.daynight.runtime.r<namespace-id>.RuntimeViews
lab.daynight.runtime.r<namespace-id>.DayNightSelection
lab.daynight.runtime.r<namespace-id>.ThemeController
lab.daynight.runtime.r<namespace-id>.ThemeTransition
lab.daynight.runtime.r<namespace-id>.MapTheme
lab.daynight.runtime.r<namespace-id>.ViewNodes
lab.daynight.runtime.r<namespace-id>.GeometryRules
```

继续将 helper 定义到经过校验的原厂 `viewLoader` 中，以复用原厂接口的类身份。新增代码不再占用固定的原厂视图包名。内部类、匿名类、lambda 的宿主类一起迁移。

`namespace-id` 在编译前计算，覆盖全部源码、生成的 GeometryRules、固件输入摘要、目标类摘要、桥接协议版本、构建规则及固定工具链标识。采用完整 SHA-256 生成合法包名，避免摘要截短带来的身份歧义。实际编译产物另存 `bundle_sha256`；同一命名空间如出现不同产物摘要，必须拒绝复用。

必须拆分以下两个概念：

| 名称 | 含义 |
| --- | --- |
| `target_class_prefix` | 原厂菜单类所在包名，用于目标发现和原厂摘要校验 |
| `runtime_helper_prefix` | 本构建 helper 的包名，用于加载和反射调用 |

尤其 `GeometryRules.CLASS_PREFIX` 仍应指向原厂目标类，不能随 helper 的 package 改成新包名。在源码生成阶段修改 package 声明和显式 helper 引用，保留原厂类型名、目标列表和资源路径；不对整个 JAR 做无差别字符串替换。

旧类可以继续驻留，但停止后不能继续持有活动资源。此方案不依赖即时类卸载，不使用 redefine/retransform，也不自动重启 HMI。每个不同构建会留下类元数据，需在反复升级验收中测量 Metaspace 和活动引用增长。

### 2.2 同一 JVM 使用一个固定协议的运行注册表

新增 `lab.daynight.bridge.v1.RuntimeRegistry`，定义到同一原厂 `viewLoader`。它只负责会话协调，不承载菜单、主题或地图实现。各构建共用同一份经过校验的桥接定义，接口只使用 JDK 类型及明确版本化的桥接类型。

注册表记录：协议版本、当前构建身份、bundle 摘要、会话 ID、操作 ID、generation、生命周期状态和活动 Runtime 句柄。它必须在后续构建中保持同一协议及定义；不兼容的桥接版本返回明确错误，不能另建 v2 注册表绕开仍活动的 v1 会话。

注册表是 JVM 内资源所有权的事实来源；磁盘记录用于证明管理器的清理责任。仅靠管理器的 `session.lock` 或当前按构建分目录的临时锁，无法协调不同构建和手工 Attach。

操作流程采用「短锁预留操作 → 解锁 → 在 UI／ASL 执行 → 短锁提交」。等待 UI、ASL、渲染或异步请求时不能持有注册表锁，也不能在 UI 线程等待 ASL 清理。超时不释放仍在执行的操作所有权。

### 2.3 一次只能有一个资源所有者

每次安装生成新的 `session_id` 和 generation。即便重启的是同一构建，也不能复用上次安装的回调凭证。

定时器、点击监听器、主题接收器、地图订阅、异步读取、显式模式写入和渐变完成回调，都在其线程中验证本会话及 generation。进入清理阶段后禁止发起新的业务写入；清理操作使用单独的清理凭证继续恢复资源。

不能仅凭超时认定旧会话死亡，也不能让旧版管理器的延迟 remove 卸载新会话。`configure` 和 `remove` 必须匹配请求中的 `session_id + generation`。

## 3. 停止与安装的事务边界

```mermaid
stateDiagram-v2
    [*] --> ORIGINAL
    ORIGINAL --> INSTALLING: 预留会话并校验
    INSTALLING --> INSTALLED: 安装及健康检查通过
    INSTALLING --> RESTORING: 安装失败
    INSTALLED --> RESTORING: 停止或升级
    RESTORING --> ORIGINAL: 全部清理及异步屏障通过
    RESTORING --> RECOVERY_REQUIRED: 清理失败或结果不确定
    RECOVERY_REQUIRED --> RESTORING: 重试原会话清理
```

这里的状态覆盖 UI、ASL 和渲染资源，不沿用当前「UI restore 返回后即可为 ORIGINAL」的较窄语义。特别是 0.2.1 的 `awaitMapCleanup()` 可能在 UI restore 之后失败，新协议必须将这段等待也纳入事务。

停止顺序：

1. 标记会话停止，撤销业务回调资格，在 UI 线程停止菜单、主题、渐变和点击读回计时器。
2. 移除属于本会话的监听器，恢复数据集投影、菜单几何与 AUTO 可见状态；恢复主题服务、接收器及 Screen UI，释放本会话离屏资源。
3. 在 ASL 线程撤销地图回调包装，恢复原订阅和原厂配色，记录异步完成结果。
4. 从 Attach 工作线程等待清理完成，并在 UI／ASL 各进行一次所有权和活动资源复查。只有清理确认成功，注册表才发布 `ORIGINAL`，管理器才写 `CLEAN` 并删除清理责任记录。

恢复对象时必须比较对象身份，只恢复仍由自己持有的槽位。若其它插件已改动同一槽位，不覆盖对方，也不能直接把冲突记成清理成功。记录残留资源和错误，保留重试所需句柄。

UI 或 ASL 队列屏障只证明已入队工作执行到指定位置，不能证明外部异步请求都已完成。新 Runtime 需跟踪影响状态的在途请求；已提交且无法取消的写入须得到完成确认，否则返回 `RECOVERY_REQUIRED`。恢复失败时不安装新 Runtime。

安装在原厂状态下执行：完成输入校验、类加载和接口预检后，预留会话，在 UI 线程安装，在 ASL 线程确认地图订阅状态，再检查目标菜单、主题服务和监控器。失败时只撤销本候选会话。清理成功返回原厂状态；清理失败保留恢复责任。

设置沿用 `config.json` 的 500 ms／3 分钟等用户值。冷却时间不作为本次跨构建状态迁移内容：升级暂停期恢复原厂主题，新版启动时按原厂信号与保存模式重新初始化。允许短暂回到原厂显示，不能承诺升级时渐变无缝续播。

## 4. 0.2.0／0.2.1 的一次性迁移

新包名解决后续类冲突，但既有版本没有注册表和会话协议。首个修复版必须包含 `LegacyRuntimeAdapter`；支持范围按实际发布产物列出，不能仅按语义版本号放行。

### 4.1 先识别，再检查已停止状态

- 构建时生成 2995／3001、0.2.0／0.2.1 的兼容表：安装包与 payload 摘要、准确 Agent 类名、定义 ClassLoader、必需成员签名、helper 布局和清理方式。以实际归档产物作为测试夹具。
- 在 JVM 中通过 `Instrumentation.getAllLoadedClasses()` 查找已加载实例，避免仅为探测而加载旧类。候选名称、loader 和结构须与兼容表一致；有多个活动候选、未知定义或不完整注入时停止迁移。名称和成员结构属于兼容识别，不能冒充已加载字节的密码学验证。
- BetterMEB 正常升级先由旧管理器完成停止和清理。适配器只接受清理完成的已知旧会话，不自动接管或卸载手工加载的活动补丁。
- 不能只检查旧 Agent 的 `PatchSession=ORIGINAL`。失败的 0.2.1 Agent 也可能为 ORIGINAL，但固定名称的 helper 实际属于此前成功运行的 0.2.0；必须找到这些 helper 的真实归属并检查它们。

### 4.2 旧版清理确认项

检查在原厂 UI／ASL 各自线程内进行，以对应版本的字段和对象关系为准：

| 资源 | 接受条件 |
| --- | --- |
| `RuntimeViews` | monitor 已停，几何、可见状态及 dataSets 恢复记录为空，无旧投影仍占用目标节点 |
| `DayNightSelection` | timer／pending 已清除，listeners 和 views 已清空，旧 epoch 已失效 |
| `ThemeController` | 已停止；observer、接收器包装、projection、renderer、monitor 均不再活动 |
| `ThemeTransition` | 动画已停，旧 Screen UI 已撤销，离屏资源已释放 |
| 0.2.1 `MapTheme` | 旧包装已恢复，cleanup Future 成功，`awaitMapCleanup()` 完成 |
| 原厂共享槽位 | 无上述旧构建仍拥有的活动对象，不能只看静态字段已置空 |

若旧版清理已发起但仍有地图完成等待，只允许对已确认归属的清理句柄继续等待或重试清理；不运行第二次业务安装。

旧版本无法补装 generation 检查或完整在途计数。迁移必须单独审计旧回调路径：其 epoch 检查能否阻止迟到写入、是否仍有已经提交的模式写入未完成。不能用固定 sleep 或一次队列屏障宣称问题已解决。对升级恰逢手动点击、模式写入或动画收尾而无法证明清理完成的情形，保留恢复状态并明确要求重启 HMI 后再试。

检查通过后，记录一次 legacy 清理确认，将其视为已退休运行时；新版本加载独立包名的 helper。旧类不删除，也不复用。后续启动仍检查是否有旧版重新取得活动资源。

首轮迁移的并发边界是 BetterMEB 管理的升级流程。原始 0.2.0／0.2.1 CLI 不认识新注册表，无法追溯性地强制它遵守新锁；不能承诺与并发手工旧版 install 兼容。观察到冲突时拒绝候选安装并报告所有权冲突。

### 4.3 必须覆盖的迁移结果

| 当前情况 | 修复版行为 |
| --- | --- |
| 原版 0.2.0 已运行，正常停止后升级 | 清理确认通过后热启动修复版 |
| 原版 0.2.1 已运行，正常停止后升级 | 等待地图清理，再热启动修复版 |
| 0.2.0 → 0.2.1 已失败，JVM 留有 0.2.0 helper | 识别实际旧归属，清理确认后启动修复版，不要求重新运行失败的 0.2.1 |
| 旧包已安装但从未运行 | 无 legacy Runtime 时直接启动 |
| 清理失败、未确认的在途写入、未知 helper | 不接管，输出可执行的恢复说明 |
| 修复版 → 后续兼容版 | 使用共享注册表完成交接 |

已有 `FAILED` 锁存还需由 BetterMEB 升级后的状态更新或显式「清除故障」解除；适配器不直接修改宿主状态文件。

## 5. 管理器与报告协议

升级 `PLUGIN_DATA_DIR/session.json` 的 schema，保留旧记录读取能力。新记录在现有 PID、启动 tick、固件之外保存：`boot_id`、JVM 启动毫秒、`namespace_id`、`bundle_sha256`、`session_id`、generation 和操作 ID。

在第一次资源变更前写入操作责任；安装成功后补齐已确认会话身份。管理器中断、Attach 超时或报告丢失时，通过相同操作 ID 查询注册表并继续恢复，不能删除记录后盲目重新 install。旧 schema 只走已知 legacy 适配路径，不能当作任意新会话的卸载授权。

新 JSON 保留现有字段，并增加以下信息：

```json
{
  "protocol_version": 1,
  "namespace_id": "<full-build-sha256>",
  "bundle_sha256": "<artifact-sha256>",
  "session_id": "<random-install-id>",
  "generation": 2,
  "operation_id": "<request-id>",
  "cleanup_complete": true,
  "error_code": null,
  "error": null
}
```

`cleanup_complete` 表示上个会话或本次回退的清理已确认，不要求类定义消失。`status` 报告注册表中的实际活动构建，不能仅返回本 Agent 的静态状态。普通 status 为只读，恢复由带会话身份的显式操作执行。

建议错误码：`LEGACY_RUNTIME_ACTIVE`、`LEGACY_RUNTIME_UNVERIFIED`、`RUNTIME_BUSY`、`OWNER_MISMATCH`、`PROTOCOL_MISMATCH`、`BUNDLE_ID_MISMATCH`、`CLEANUP_INCOMPLETE`、`OPERATION_UNCERTAIN`、`HMI_IDENTITY_CHANGED`。同时保留异常 cause 与 suppressed 清理错误。

Go launcher 即使子进程非零退出，也应解析已产生的 JSON，把具体错误及恢复建议放在日志首行，完整报告单独输出。管理器必须验证构建、会话、generation、目标 JVM 和预期设置后才发布 ready。停止时仅在明确清理成功后报告 CLEAN。

## 6. BetterMEB 升级反馈

当前 UI 的「应用已安装，已提交启动」不等于已运行。宿主配套改造应把包提交结果和运行结果分开：

1. 当 `start_after=true` 时，提交安装包并请求启动，然后按 manifest 的就绪超时等待监督器确认本次启动代次 ready。
2. 结果区分 `package_committed`、`start_requested`、`runtime_ready`；`started=true` 只有在确认 ready 后使用。不能把同 ID 的旧进程或旧 ready 文件当作本次启动成功。
3. 包替换已完成但新 Runtime 失败时，返回「已升级到 X，启动失败」，附错误码、清理结果及恢复建议。Web 与原生商店共同覆盖这一路径。
4. `start_after=false` 时仍只安装并保持停止。插件单独修复应能在现有宿主运行；宿主反馈改造作为配套提交，不能成为解决类冲突的前提。

本轮不增加自动回退安装包。当前宿主在新 Runtime ready 前已经提交文件替换，失败不能伪装成未升级；自动回退还需另外设计包备份保留和再次启动协议。

## 7. 实施顺序与修改范围

| 顺序 | 文件／模块 | 交付内容 |
| --- | --- | --- |
| 1 | `upstream/attach/build.py`、`patch_config.py` | 构建身份、全量 helper 命名空间、原厂目标前缀拆分及产物清单 |
| 2 | 新 `RuntimeRegistry.java`、`RuntimeHandle.java` | 固定桥接协议、会话所有权、操作保留及 generation 校验 |
| 3 | `DayNightAgent.java`、`PatchSession.java`、`RuntimeViews.java` | 安装／恢复事务扩展至全部线程；注册表状态与健康报告 |
| 4 | `DayNightSelection.java`、`ThemeController.java`、`ThemeTransition.java`、`MapTheme.java` | 迟到回调隔离、在途写入跟踪、可重试清理及资源身份检查 |
| 5 | 新 `LegacyRuntimeAdapter.java`、发布产物兼容表 | 0.2.0／0.2.1 已停止运行时迁移，含升级失败后补救 |
| 6 | `AgentRequest.java`、launcher `command.go`／`payload.go`、`manager/` | 操作与会话参数、磁盘 schema、错误输出、超时恢复及跨构建锁 |
| 7 | Attach／manager 测试、`README.md` | 真实旧包回归、恢复说明和适用边界 |
| 8 | BetterMEB `packages.go`、监督器等待接口、Web／原生客户端 | 安装后等待真实 ready，正确呈现部分成功 |

先完成类身份和干净 legacy 迁移的原型验证，再补齐事务与异常路径；全部验收门槛通过后才能发布。不能将只通过「新 JVM 首次安装」的构建作为热升级修复发布。

## 8. 验收标准

### 自动测试

- 两个不同构建的全部 helper 可在同一 ClassLoader 共存；停止后旧构建没有活动资源。相同构建重复启动不重复定义类；同一命名空间配不同 bundle 必须拒绝。
- GeometryRules 在迁移包名后仍能发现两套固件的原厂菜单，原厂目标摘要继续严格校验。
- 两个安装请求竞争时只有一个取得所有权；旧 session 的 configure／remove 不能修改新 session。
- 在 UI 排队、菜单恢复、主题接收器恢复、渲染释放、地图 ASL 恢复和在途写入等待处注入失败，必须正确保留责任并支持重试。
- 迟到计时器、点击读回、模式写入回调和渐变完成回调跨升级到达时，不能覆盖新 Runtime 的状态。
- 覆盖报告丢失、管理器中断、清理超时、磁盘旧记录、PID 复用、JVM 换代，以及包已提交但启动失败。
- 使用原始发布包作为夹具完成所有 legacy 路径，覆盖 0.2.0 与失败的 0.2.1 Agent 同时驻留。未知产物、活动手工补丁和部分注入一律不得误接管。

### 2995 GPU 虚拟机

必须分别从 Web 和原生商店实际点击更新，保留安装包摘要、请求、状态及完整日志：

| 场景 | 通过条件 |
| --- | --- |
| 原版 0.2.0 运行 → 修复版 | 同一 PID／tick，最终 ready，无旧资源残留 |
| 原版 0.2.1 运行 → 修复版 | 同上，并确认旧地图包装恢复 |
| 原版 0.2.0 → 原版 0.2.1 失败 → 修复版 | 无 HMI 重启即可恢复运行 |
| 修复版 A → B → A | 兼容协议内连续成功，旧回调不影响新会话 |
| 展开菜单、手动切换、冷却、渐变中更新 | 成功交接或明确保留可恢复状态，无双重所有者 |
| 清理失败后重试 | 新 Runtime 不提前开始，原责任记录保留 |
| 连续 50 次交接，含至少 10 个不同构建 | 活动计时器／监听器／地图绑定不累积；记录 Metaspace、heap、FD 和离屏资源趋势 |

每次成功还需验证手动日／夜、AUTO、地图配色、渐变和冷却设置，以及停止后恢复原厂。菜单关闭与重建、主页地图和告警／倒车界面不能被升级残留覆盖。长期资源增长需给出测量结论，不能以类数量不为零判断清理失败，也不能将增长忽略。

3001 至少完成相同固件接口和 legacy 夹具测试，并在对应原厂 JVM 环境验证；当前混合环境证据不等同于完整 3001 实车验收。实车回归仍需独立记录。

## 9. 发布与回退

发布新的不可变版本包，保留 0.2.0／0.2.1 原始资产作为复现依据；运行包、构建清单、商店版本及 SHA-256 一起更新。升级说明写明旧版迁移范围、清理失败时的恢复步骤和短暂恢复原厂显示的行为。

失败恢复优先移除已确认归属的候选会话并恢复原厂；存在未完成恢复时保留记录和旧句柄。只有清理成功后才允许换回已知包。0.2.0／0.2.1 没有新桥接协议，不能承诺任意 JVM 历史下都能热回退到它们；旧版回退必要时重启 HMI，再清除宿主故障并启动。

完成定义：原版 0.2.0／0.2.1 的热迁移、后续兼容版交接、失败恢复、Web／原生按钮和资源回归均有证据；修复版在实车上线前还需完成对应实车验收。本文只提供设计，未修改实现或发布产物。
