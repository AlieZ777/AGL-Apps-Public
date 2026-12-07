# CarLife 全屏

进入 CarLife 后隐藏侧栏，将 CarLife 视图和 Canvas 调整为当前原厂屏幕的实际尺寸；退出、停止或注入失败时恢复本次保存的几何和侧栏可见性。不修改原厂文件，不替换 `viewhandler.jar`。

## 固件范围

仅支持 `firmware.json` 中有真实原厂 JAR 和 SHA-256 的版本，禁止用 `*` 声明界面插件兼容。

| 软件版本 | HMI | 验证范围 |
| --- | --- | --- |
| 2961 | H48.6223.14 | 原厂 API 编译、JAR 身份核验、离线回归；实车待验证 |
| 2978 | H48.6728.13 | 原厂 API 编译、JAR 身份核验、离线回归；实车待验证 |
| 2995 | HCN1.1.134 | 作者已验证旧版 ID.3；本版完成 API 与离线回归，实车仍需复验 |
| 3001 | HCN1.1.153 | 原厂 API 编译、JAR 身份核验、离线回归；实车待验证 |

运行时核对 HMI JAR 的真实 SHA-256，同一软件号的其他 HMI 变体、缺少配套 JAR 的固件均不启用。需要带 JDK Attach 支持的原厂 Java 8 环境；从目标进程定位 JVM 和 `tools.jar`，不依赖固定安装路径。

## 行为与限制

- 通过原厂 UI Invoker 操作控件，约 0.5 秒稳定等待后应用全屏；按实际屏幕尺寸适配 1920×860 等分辨率，保留原车 240 像素侧栏的完整恢复信息。
- 保存并恢复确切对象的几何及侧栏原始可见性。重复启动不会叠加监视线程，停止先使旧回调失效，再恢复布局。
- HMI 重启后重新核对 PID 和启动 tick、输入摘要及接口；只清理本插件的资源，不按进程名称批量杀进程。
- 不修改原厂视频层分辨率常量。全屏几何适配不保证视频 1:1 清晰度与触摸映射，仍需各固件实车验收。快速切换时的原厂布局竞态仍需观察。
- BetterMEB 3.2.6+，安装后默认关闭自启。更新需重启 HMI，清除旧版本已加载的 Agent；版本之间使用独立类命名空间。

## 构建与 CI

从仓库根目录执行，使用 JDK 21，生成 Java 8（class major 52）组件：

```sh
git lfs pull
python3 -B -m unittest discover -s plugins/carlife-fullscreen/tests -v
python3 plugins/carlife-fullscreen/build.py --inputs source --jdk "$JAVA_HOME" --output build/carlife-fullscreen
python3 plugins/carlife-fullscreen/verify_package.py build/carlife-fullscreen/carlife-fullscreen-*.tar.gz
```

构建逐一校验四个固件的输入摘要，并用各自 HMI/OSGi JAR 编译 `FirmwareApiProbe.java`。Agent 通过反射调用这些已验证接口，包内只带自编代码与允许的输入摘要，不分发原厂 JAR。回归覆盖多种屏幕尺寸、侧栏原始隐藏状态、部分失败回滚、重复启停及未知 JAR 拒绝。

PR 和 main 的 CI 自动上传 `carlife-fullscreen-multifirmware`，包含安装 `.tar.gz`、SHA-256 和构建记录。main 构建通过后自动发布预发布 Release 并更新商店目录；后续提高 `manifest.json` 版本即可触发新包发布。增加固件前须补充对应的 LFS JAR、来源摘要和 `firmware.json`，并通过相同检查。

## 回退

先停止插件并确认清理成功，再重启 HMI 清除已加载的 Agent，随后安装上一版本原包及其匹配目录描述。0.1.0 仅支持 SW2995。保留 `data/`，不要手改已发布包的清单或摘要。

## 作者

元宝

0.1.2 修复原厂启动类路径（`-Xbootclasspath/a`）加载 HMI 时 `CodeSource` 为空导致的启动失败；仍对实际类资源所在 JAR 完整校验 SHA-256。Agent 明确报错时立即记录日志并终止启动，不再静默等待 60 秒超时。
