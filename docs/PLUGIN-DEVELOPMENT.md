# BetterMEB 插件开发规则

本文适用于 AGL Apps 公开版仓库。安装入口与应用来源地址见[仓库说明](../README.md#在-bettermeb-中设置地址)。开发和提交时遵守根目录 [AGENTS.md](../AGENTS.md)，具体实现以插件源码、运行清单和配套 BetterMEB 为准。

## 1. 先确定插件需要哪些能力

当前在线目录发布 BetterMEB 进程插件。是否需要原生页面，决定其是否还要提供 JVM Attach 组件。

| 需求 | 实现方式 | 本仓库示例 |
|---|---|---|
| 轮询车辆接口并执行独立业务 | BetterMEB 监督的前台进程，提供启动和清理入口 | [SmartLight](../plugins/smartlight-agl/docs/bettermeb.md) |
| 修改原厂界面的特定行为 | manager 校验固件和 JVM，加载自编 Java Agent，并在停止时恢复 | [日夜自动模式](../plugins/auto-day-night/README.md) |
| 独立菜单、原生页面、业务后台和 Web 控制台 | 受管 manager、业务进程、Java Agent 与配置接口协作 | [N-SPORT](../plugins/nsport-studio/README.md) |

无需原生页面的功能可以直接使用普通进程。原生界面目前依赖固件专用的 OSGi、CIO、Widgets 和服务适配，不存在一个只实现接口就能跨固件运行的通用页面 SDK。

HMI 插件中心的声明式卡片是另一种宿主组件机制。本仓库进程包的 `plugin.json` 不能放入卡片 `entry`，也不能把 Java 类名、JAR、脚本或网页地址当作卡片入口。

## 2. 目录结构和代码职责

每个插件使用稳定、唯一的 `plugins/<id>/` 目录。ID 只使用小写字母、数字和连字符，以字母或数字开头，最长 32 个字符；发布后更换 ID 会被宿主视为另一个插件。

```text
catalog.tsv                       已发布插件目录
plugins/<id>/
  plugin.json                     商店下载描述
  manifest.json                   包内运行清单，源码位置可按构建器组织
  README.md                       安装、使用、验证范围和回退说明
  run.sh / cleanup.sh             受管启动和独立清理入口
  build.py 或其他构建入口         从源码生成运行包
  manager/ 或 source/manager/     进程身份、会话、就绪和资源回收
  source/native/                  可选的 Java Agent 和原生控件
  tests/                          业务与生命周期回归
source/<固件版本>/                固定摘要的外部编译输入
tools/                            共享发布及校验工具
```

这是职责示意，不要求各插件目录完全相同。SmartLight 的运行清单位于 [`deploy/plugins/smartlight-agl/manifest.json`](../plugins/smartlight-agl/deploy/plugins/smartlight-agl/manifest.json)；N-SPORT 的原生源码位于 [`source/native/`](../plugins/nsport-studio/source/native/)。构建器必须明确处理这些实际路径。

网络、磁盘、业务计算和绘制应按职责拆分。Go 后台负责业务和持久化，manager 负责受管生命周期，Java Agent 负责 HMI 内的菜单、页面及适配操作。不要在 UI 绘制或点击回调中执行同步网络请求。

## 3. 三处发布信息必须对应

| 文件 | 作用 | 版本与固件字段 |
|---|---|---|
| 根目录 `catalog.tsv` | 插件发现、显示名称、分类和说明 | 第四列为已发布插件版本 |
| `plugins/<id>/plugin.json` | 商店描述、安装包地址和摘要 | `version`、`supportedSystemVersions` |
| 包内 `manifest.json` | 运行入口、生命周期、配置与宿主能力 | `version`、`supported_system_versions` |

ID、已发布版本和支持固件必须与实际运行包一致。不能只增加源码或 Actions 附件：新增插件须在同一次提交中提供目录行及对应的 `plugin.json`。

### 七列目录

首行固定为 `hmi-plugin-catalog-v1`。后续每行依次是 ID、名称、分类、已发布版本、图标、摘要、详情，使用真实制表符分隔，不能用空格替代。

例如，本仓库的 N-SPORT 条目可拆为：

| 列 | 内容示例 |
|---|---|
| ID | `nsport-studio` |
| 名称 | `N-SPORT电子声浪` |
| 分类 | `声音效果` |
| 已发布版本 | `1.0.6` |
| 图标 | `trip` |
| 摘要 | 五种发动机音色与原生界面。 |
| 详情 | 作者、支持固件、最低宿主和验证范围。 |

`box`、`stage`、`trip`、`theme` 是目录内置图标名称，原生菜单的自编图片由 Agent 独立加载。商店名称和说明应使用面向用户的文字，说明功能、必要条件与实验适配范围。

### 包内运行清单

以下为日夜插件的清单结构节选；完整字段见其 [`manifest.json`](../plugins/auto-day-night/manifest.json)。

```json
{
  "schema_version": 1,
  "id": "auto-day-night",
  "name": "日夜自动模式",
  "version": "0.2.6",
  "supported_system_versions": ["2995", "3001"],
  "type": "daemon",
  "enabled": true,
  "autostart": false,
  "entrypoint": "run.sh",
  "cleanup_entrypoint": "cleanup.sh",
  "ready": {"type": "file", "stable_sec": 1},
  "restart": {"policy": "never", "max_retries": 0, "backoff_sec": []},
  "start_timeout_sec": 90,
  "stop_timeout_sec": 160
}
```

新插件默认关闭自启，由用户在验收后选择开启。入口脚本必须可执行，保持前台进程，使用 `exec` 交给 manager 或业务程序，避免后台化导致宿主失去监督对象。

超时要覆盖各阶段的总预算，包括后台就绪、Attach、回复等待和失败恢复；不要直接复制其他插件的秒数。需要等待业务初始化的插件使用 file ready，写入 `$PLUGIN_TMP_DIR/ready` 的非空回执后，宿主还会等待 `stable_sec`。

### 商店下载描述

进程插件使用 `manifestVersion: 2`、`apiVersion: 2` 和 `type: "bettermeb"`，同时声明 ID、版本、支持固件、作者、固定提交下载地址、SHA-256 和真实 `releaseAssetId`。完整实例见 [`nsport-studio/plugin.json`](../plugins/nsport-studio/plugin.json)。

不要提交占位 URL、摘要或附件 ID，也不要把浮动分支地址当作已发布包地址。SHA-256 计算对象是最终压缩包的原始字节。固定下载提交保存于 `package-assets` 分支，Release 附件须与该提交中的包逐字节一致。

发布新版本期间，源码运行清单可以先升版，商店描述和目录仍指向已发布的旧包；CI 成功发布后自动更新两者。不要提前把目录改成尚无安装包的版本。

## 4. 配置、数据与受管生命周期

从 BetterMEB 提供的环境读取实际路径，避免写死安装目录或设备地址。当前插件使用的主要变量如下：

| 环境变量 | 用途 |
|---|---|
| `PLUGIN_ID` | 核对当前插件身份 |
| `PLUGIN_DIR` | 已安装运行包目录 |
| `PLUGIN_CONFIG` | 当前配置文件路径 |
| `PLUGIN_DATA_DIR` | 持久业务数据、会话和恢复材料 |
| `PLUGIN_TMP_DIR` | `ready`、`cleanup.status` 等运行回执 |

例如，日夜插件的 [`run.sh`](../plugins/auto-day-night/run.sh) 直接 `exec "$PLUGIN_DIR/bin/daynight-manager" serve`，其 [`cleanup.sh`](../plugins/auto-day-night/cleanup.sh) 独立执行同一 manager 的 `cleanup`。监督器提供的其他身份和代次字段，应按所用 BetterMEB 版本的实际契约核对。

### 启动

1. 在产生副作用前安装退出信号处理，核对受管上下文并取得单实例锁。
2. 对账上次会话；旧清理未完成时保留上下文，不能假装已经恢复。
3. 校验运行包、固件和 helper 摘要；将 helper 放入内容寻址的不可变路径。
4. 如需后台，保存并核对其 PID 与 `/proc/<pid>/stat` 启动 tick，等待业务接口真正可用。
5. 如需 Attach，找到唯一的 `de.vw.mib.MIBMain` JVM，记录 PID、启动 tick 和启动身份；在安装前落盘会话、token 和恢复上下文。
6. 安装自有资源，核对回复及实际状态。具备菜单时确认注册结果；页面由用户点击打开。
7. 最后报告就绪。启动进程、发出安装请求或 `loadAgent` 返回，都不足以证明业务已就绪。

N-SPORT 的后台就绪和原生界面启用是分开的：运行中的 manager 观察 `nativeui` 配置，满足条件后才注册原生界面。不能据此要求所有插件在启动时都创建菜单。

### 停止、异常退出和升级

停止时先拒绝新工作、取消轮询和调度，然后关闭自有页面、注销自有菜单、恢复本次会话改变的状态并停止精确的子进程。各阶段分别处理错误，某一步失败不能跳过后续回收。

全部确认完成后才写 `CLEAN` 并移除恢复记录；失败写 `FAILED: ...`，保留重试所需上下文。日夜插件的 [`manager/main.go`](../plugins/auto-day-night/manager/main.go) 提供 ready、会话核对和清理回执的实际例子；N-SPORT 的 [`cleanup.sh`](../plugins/nsport-studio/source/release-1.0.4/cleanup.sh) 提供独立兜底入口。

清理须支持重复执行、安装中断及 manager 被强制终止的情况。PID 已复用、boot 身份变化或 HMI 已退出时，不把旧会话指令发给新进程。读取状态失败不能直接当作进程不存在，也不能按公共菜单名移除未知插件的资源。

升级保留用户配置和 `data/`。旧 JVM 仍可能加载旧 helper，不能覆盖它使用的 JAR 路径，也不能提前删除恢复旧会话所需的制品。旧清理未完成时拒绝继续加载新会话。详细实现可参照日夜插件的[升级与恢复说明](../plugins/auto-day-night/README.md)。

## 5. JVM Attach、线程和类隔离

Agent 使用 Java 8 字节码，class major 为 **52**。开发机使用 JDK 21 等构建工具，运行时通过车机原有 Java 8 与其 Attach 能力执行；不把开发机 JVM 或原厂 `tools.jar` 放进插件包。

Agent JAR Manifest 需声明 `Agent-Class`。如需类重转换，还要声明相应能力并在目标 JVM 验证支持。Agent 的入口形如：

```java
public static void agentmain(String requestPath, Instrumentation instrumentation)
        throws Exception {
    // 读取并验证本地请求，交由受控生命周期线程执行，再写回复。
}
```

请求使用插件私有的本地文件，限制大小，校验路径和会话身份。launcher 等待原子回复，并核对 action、token、目标 PID、启动 tick 和结果。安装超时可能已产生副作用，须执行同身份清理，不能立即再次 Attach。

N-SPORT 的 [`Launcher.java`](../plugins/nsport-studio/source/native/src/Launcher.java) 核对 JVM 主类、启动类路径、HMI/OSGi 摘要及回复身份；[`DemoAgent.java`](../plugins/nsport-studio/source/native/src/DemoAgent.java) 实现安装、状态、移除和会话所有权。文件名保留既有名称，内容是插件实际原生组件，复制时须重做自己的身份、协议与条件。

| 工作 | 执行位置 |
|---|---|
| Attach 请求解析、会话和生命周期串行化 | Agent 控制线程 |
| CIO 菜单注册、注销和字典验证 | 原厂 `FrameworkEventDispatcher` |
| View/Widget 创建、更新、挂载、移除和导航 | 原厂 UI `Invoker` |
| 使用原厂 ASL 服务时的回调和状态变更 | 对应固件的 ASL 调度队列 |
| HTTP、磁盘、业务轮询和耗时计算 | Go 后台或有界工作线程 |

不要在 UI/ASL 队列上阻塞等待同一队列的任务。周期工作用 pending 标记合并未完成任务，结果携带 session/generation/epoch，丢弃页面关闭或会话切换前的迟到响应。超时的注册若可能正在执行，仍需在相同队列安排清理。

N-SPORT 的[原生构建器](../plugins/nsport-studio/source/native/build.py)根据固件和源码摘要生成 `bench.hmidemo.r<摘要>` 命名空间。新构建应同时采用新类命名空间与不可变路径；只更换 JAR 文件名不能替换 JVM 已加载的同名类。固定桥接 ABI 若被跨构建共享，应明确保留其兼容契约，并做升级回归。

## 6. 原生菜单、页面和设计坐标

### 菜单

参照 N-SPORT 的 [`MenuModule.java`](../plugins/nsport-studio/source/native/src/MenuModule.java)，通过原厂 `AppFrameworkCioFactory` 注册自有 intent，检查 `MenuAction / GridMenuAction` 和当前菜单过滤器允许追加模式。注册后核对 available、visible、文本、图标资源和字典中的结果。

持有自己创建的菜单对象，停止时注销同一对象。不要替换 BetterMEB 或原车菜单入口。没有匹配的菜单过滤器或服务时报告不支持。

### 页面和触摸

本仓库新增界面统一使用以下设计坐标：

| 区域 | 设计尺寸 |
|---|---|
| 全屏 | 1920 × 860 |
| 原车左侧栏 | 240 × 860 |
| 插件内容区 | 1680 × 860 |

设计稿中的插件坐标以内容区左上角为原点；显示在全屏时，左侧保留原车侧栏。实际运行须读取原厂 `ScreenAreaStage` 的位置和尺寸，对内容、字体和触摸坐标进行一致映射，不能只缩放绘制。

N-SPORT 的 [`StageViewport.java`](../plugins/nsport-studio/source/native/src/StageViewport.java)演示原厂 stage 定位、几何核对和触摸所有权；[`StudioHostPage.java`](../plugins/nsport-studio/source/native/src/StudioHostPage.java)展示页面控件与布局。该既有页面内部仍使用 1365×700 坐标做映射，是阅读旧实现时的细节；新增页面按上表设计，不将某个台架尺寸当作所有车机的固定尺寸。

页面挂载只修改自己的 View，保留原节点的相对顺序。侧栏和顶部下拉手势应继续工作，插件内部空白区域要消费自己的触摸。手势拖出页面时取消原按钮，不把拖动当成侧栏点击。底层页面或几何变化后撤下自有 View；关闭时从当前子节点列表移除自己，不能恢复过时的全局 child 数组。找不到原 stage 时应失败，不能退化为全屏覆盖。

### 字体和状态

参照 [`LabelFont.java`](../plugins/nsport-studio/source/native/src/LabelFont.java)核对中文、数字、单位和纯数字区域的实际显示。该实现引用原厂 `ZYHei_GB18030_c.ttf`，字体名仍需随目标固件确认，不打包原厂字体。

页面至少表达加载中、有效数据、过期、断线和错误。真实零值与未知值分开处理；业务接口成功不代表屏幕已经正确绘制。先跑通“菜单 → 静态中文与数字 → 按钮 → 返回与停止”，再增加轮询、设置和弹窗。

## 7. 配置、Web 和业务状态

配置默认值须让新安装可以明确启停；演示设备身份、地址和凭据不能作为生产默认值。修改配置时校验类型、范围和语义，升级保留原有数据，对迁移失败保留可恢复状态。

需要 BetterMEB 设置项时，在运行清单声明宿主支持的类型、路径、默认值和选项，并由程序读取配置后实际应用。N-SPORT 的 [`manifest.json`](../plugins/nsport-studio/manifest.json)使用 `settings_apply: "live"`，其配置包括布尔、整数和选择项；不能仅声明实时应用而不实现加载、校验及状态反馈。

Web 面板使用宿主会话及插件配置接口，不内置固定认证值。N-SPORT 的 [`ui/index.html`](../plugins/nsport-studio/source/release-1.0.4/ui/index.html)、[`StudioClient.java`](../plugins/nsport-studio/source/native/src/StudioClient.java)和 [`PanelState.java`](../plugins/nsport-studio/source/native/src/PanelState.java)可用于阅读保存、版本冲突、状态读取和失败反馈。

对定时读取的数据使用真实采样年龄与本地单调时钟；一次成功心跳不能让旧值重新变新。过期、断线或后台退出后显示不可用，并停止依赖新鲜数据的操作。涉及播放或原生界面条件时，应复核当前状态；N-SPORT 的驻车、停止播放和数据新鲜度检查是具体业务约束，新增插件须定义自己的条件。

## 8. 固件适配、构建和制品边界

支持系统版本是清单声明，实际适配还须核对具体 HMI、OSGi、视图 JAR、类定义和服务。只修改版本数组、改文件名或让 Java 编译成功，不算完成适配。

N-SPORT 的 [`profiles.json`](../plugins/nsport-studio/profiles.json)分别绑定 2961/H48.6223.14、2995/HCN1.1.134、3001/HCN1.1.153 的真实输入摘要，构建时独立生成组件，运行时按实际 JVM 启动路径和摘要选用。日夜插件还依赖各固件的[输入清单](../plugins/auto-day-night/upstream/source/2995/inputs.json)和补丁验证。已有适配范围不自动扩展到相同系统号的其他 HMI 变体。

新插件先列出已经验证的具体固件；不要在未验证宿主和工具链支持时扩写支持范围。实验适配在商店说明和 README 中标明，虚拟机验证、混合固件台架和实车验证分别记录。

构建从源码生成 Linux ARM64 运行程序及需要的 Java 8 组件。Go 使用 `CGO_ENABLED=0`、`-trimpath -buildvcs=false -ldflags="-s -w"`，校验静态 ELF64 AArch64。原厂 HMI、OSGi、JVM、字体和完整固件不混入运行包，输入摘要和权利说明保留。

日夜插件使用[锁定的 ProGuard 依赖](../tools/protection-tools.json)，实际保护后的 Java 制品须通过生命周期及业务回归再打包。混淆不能破坏 Agent 入口、反射入口或固定桥接 ABI；映射与私有恢复材料不上传。N-SPORT 使用其现有[包校验器](../plugins/nsport-studio/verify_package.py)核对独立固件组件和运行文件，不能把不同插件的校验规则互相替代。

运行包须提供可执行入口、正确 manifest 和使用说明。共享发布工具限制压缩包不超过 32 MiB、展开内容不超过 64 MiB、归档条目不超过 512，拒绝绝对路径、`..`、重复路径和非普通文件/目录条目。完整逻辑见 [`Package.validate_archive`](../tools/plugin-release.py)。

## 9. 测试和验收

提交前至少执行目录及共享发布工具检查：

```sh
python3 tools/plugin-release.py check-catalog
python3 -B tools/test-plugin-release.py
python3 -B tools/test-catalog-release.py
python3 -B tools/test-release-protection.py
```

再执行与改动相关的插件检查。以下命令从仓库根目录运行：

```sh
# SmartLight
(cd plugins/smartlight-agl && go test -race ./... && go vet ./...)
python3 -B plugins/smartlight-agl/python-trigger/tests/test_trigger.py

# 日夜：校验输入，并运行 Go race/vet、脚本和 Java/Python 回归
python3 -B tools/check-daynight.py --inputs source --jdk /path/to/jdk21

# N-SPORT：完整 Go 测试依赖 Linux；--panel 还需要 Playwright/Chromium
python3 -B plugins/nsport-studio/check.py --jdk /path/to/jdk21 --panel
python3 -B -m unittest discover -s plugins/nsport-studio/tests -v
```

本地完整打包示例（输出使用尚不存在的新路径）：

```sh
git lfs pull
python3 -B plugins/nsport-studio/build.py \
  --inputs source --jdk /path/to/jdk21 --output build/nsport-dev
python3 -B plugins/nsport-studio/verify_package.py \
  build/nsport-dev/nsport-studio-1.0.6-bettermeb.tar.gz
```

版本化文件名随运行清单更新。macOS 可使用 N-SPORT 的 `--java-only` 检查 Java 逻辑，完整 Linux 测试由 CI 执行；没有在本机运行的测试必须如实说明。

| 阶段 | 必须核对的结果 |
|---|---|
| 主机构建 | 固件摘要、Java 8、静态 ARM64、包摘要、执行位和自编制品边界 |
| 最小 Attach | 错误进程身份拒绝，安装/状态/移除回复对应同一会话 |
| 菜单与页面 | 图标和文字可见，点击产生实际效果，侧栏、顶部手势和导航保留 |
| 配置和业务 | 保存后回读一致，冲突不覆盖，零值有效，过期/断线及时退出有效状态 |
| 生命周期 | 正常停止、半途失败、超时、强停兜底、重复清理、HMI 重启和同 JVM 升级 |
| 实车 | 明确车型与固件，单独验证音频/车辆接口共存、休眠、冷启动和长期稳定性 |

测试记录写明源码版本、输入摘要、执行环境、通过/失败、排除项和待验收范围。历史日志不能替代本轮测试；编译成功、进程 RUNNING、接口返回成功都不能代替界面和生命周期验收。

## 10. 接入自动发布

首次新增插件时，先从待提交源码构建并验证实际运行包，准备真实固定包提交及 Release 附件，再将源码、目录行、下载描述和 CI 集成一起提交。没有真实包之前，不提交伪造下载描述充当发布占位。

新增插件至少接入：

1. [`tools/plugin-release.py`](../tools/plugin-release.py) 中的运行清单读取位置、构建命令和适用 runner；共享工具不会自动识别任意新构建器。
2. [工作流](../.github/workflows/auto-day-night.yml)中的插件测试、依赖准备、完整打包与制品核验；新增固件依赖也要接入输入校验。
3. 共享发布逻辑和相应回归，保证后续提升运行清单版本即可发布。
4. README 的安装、配置、固件范围、验证记录和回退说明，以及作者与许可证。

目前工作流包含日夜、SmartLight、N-SPORT、CarLife 全屏和方向盘按键增强五个构建 job，全部成功后才进入发布 job。方向盘按键增强使用纯 shell 包，无需固件 JAR、Go 或 Java；独立 job 运行插件测试、全部脚本语法检查及安装包内容/权限/摘要核验，共享发布器对后续新版本执行同样的检查。PR 只测试和打包；符合条件的 `main` 推送及手动运行会发布。只修改根目录说明或 `docs/` 不在当前发布工作流的路径触发范围内。

插件发布创建 `<id>-v<版本>` Release，校验附件摘要，保存固定包提交，再更新目录与下载描述。已发布包字节不能用相同版本替换；修复源码、包内说明或运行文件导致包字节变化时，发布新的插件版本。

随后 [`tools/catalog-release.py`](../tools/catalog-release.py)生成独立 `catalog-vN`，包含五个附件：`catalog.tsv`、`index.json`、`catalog-release.json`、`catalog-snapshot.tar.gz`、`SHA256SUMS`。相同内容重复发布会验证并复用，内容变化则递增目录号。`catalog-assets` 只保存目录快照，`package-assets` 保存运行包，不能把开发源码或私有配置混入目录附件。

发布后回读远端目录，实际下载附件并核对 SHA-256、包内身份、支持固件和 `releaseAssetId`。BetterMEB 3.2.0 起使用 V2 目录；应用来源填写：

```text
https://api.github.com/repos/vw-id-headunit-lab/AGL-Apps-Public/releases/latest
```

回退时保留历史运行包，发布新的目录快照。目录回退不自动降级车机上的插件，设备端按插件说明完成停止、清理和版本切换。设备凭据、绑定身份、台架地址、私钥和会话 token 只保存在相应私有环境中，不进入源码、示例、截图或发布附件。

## 11. 常见问题

| 现象 | 优先检查 |
|---|---|
| 进程启动但业务不可用 | ready 是否过早，后台接口及初始化是否完成 |
| 菜单没有入口 | CIO 过滤器、注册回复、available/visible 和图标资源 |
| 图标可见但页面打不开 | UI 队列、原 stage 几何、页面条件和 Agent 错误 |
| 中文正常但数字被裁切 | 字体、字号、文字框高度和实际像素 |
| 点击穿透或侧栏不可用 | 内容区范围、背景触摸消费和拖出后的 CANCEL |
| 更新后仍运行旧逻辑 | 类命名空间、不可变制品路径和旧会话清理 |
| 停止后仍有菜单或效果 | 独立清理入口、会话所有权和是否过早写入 CLEAN |
| 断线后仍显示旧状态 | 源采样年龄、单调时钟、队列延迟及过期处理 |
| 插件不出现在商店 | 七列目录、描述文件、已发布包、V2 Release 与应用来源地址 |
