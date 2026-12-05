# 代码来源

本示例于 2026-12-02 从本机 `AGL-Apps/plugins/ble-tpms/hmi/src/` 选择性整理。
AGL-Apps 当时 HEAD 为 `51651ae1e64d6938a51bbf4f5ac1ff4ab863a25b`，
**胎压实现位于未提交工作树，HEAD 不是这份源码的版本标识**。
四个原始输入的逐文件 SHA-256 见 [upstream-inputs.json](upstream-inputs.json)。

| 文件 | 来源与本次改动 |
|---|---|
| `MenuModule.java` | 胎压菜单模块；改为独立 demo identity/icon，允许调用方在注册前持有模块，安装失败后仍可清理 |
| `StageViewport.java` | 胎压 viewport；保留原 stage/侧栏/顶部/导航检查与触摸 CANCEL，移除未使用的滚动接口 |
| `LabelFont.java` | 胎压字体辅助类；更改包名，保留 SW2995 字体选择 |
| `Launcher.java` | 胎压 launcher；添加显式 manual 参数和运行期原厂 JAR 摘要检查 |
| `DemoAgent.java`、`DemoPage.java` | 本次自编示例；基于上述生命周期/原生控件接入方式，实现菜单和页面内计数 |
| `build.py`、`guest-demo.sh` | 本次自编构建与手动驱动，不是胎压生产 manager |

契约核对来源为本机 `bettermeb`，HEAD 为
`6a1fae2c0cfd5b07bbfdbbea9ae2363f457d0fad`，重点查阅
`BetterMEB_V3_Implementation.md` 第 7 节与 `internal/supervisor/`。
引用的是当前工作树行为，后续应随宿主升级重新核对。

复制和新编代码采用 GPL-3.0-only，完整文本随示例提供。构建使用的 HMI/OSGi JAR
是开发者自备的外部输入，未复制其类定义、字体、图片或二进制到示例。
编译输出的构建记录另列本示例源文件与运行文件摘要，避免混淆原始输入和改编产物。

## 0.9.4 集成
StudioHostPage、PanelState、StudioClient、LabelFont 来自 N-SPORT 0.8.3 H48 host-page 开发包；统一包名并由构建器生成源码摘要命名空间。DemoPage 改为该组件的 QEMU 专用 StageViewport 适配器，调用 shown/close，保留原厂侧栏和导航离开检测。MenuModule、Launcher、StageViewport 和 0.9.3 受管生命周期逻辑原样保留。
