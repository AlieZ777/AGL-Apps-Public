# N-SPORT 1.0.6 多固件适配与验证

日期：2026-12-03。作者：兔。此版本保留作者 Go 音频引擎与默认配置，增加 2995 和 3001 原生组件，2961 组件继续独立编译。

## 构建与运行架构

安装包包含 `native/2961`、`native/2995`、`native/3001` 三套 Java 8 Agent、生成图标和受管预览入口，公共管理器和音频程序各一份。三个 Agent 分别针对 H48.6223.14、HCN1.1.134 和 HCN1.1.153 原厂 API 编译；`profiles.json` 固定对应文件名及 HMI/OSGi 摘要。

`native-control.sh` 查找唯一 `de.vw.mib.MIBMain` JVM，只接受其 `-Xbootclasspath/a:` 中的主 HMI JAR，再核对该进程挂载根目录下的 HMI/OSGi 摘要。存在其他版本文件不会触发回退，多个匹配或错误摘要直接拒绝附加。独立 Launcher 在 Attach 前再次验证唯一主 JAR 路径、摘要、PID/starttime/namespace，以及新鲜零车速和停止状态。

每个构建的 Java 类名空间包含源码和固件配置摘要，避免同 JVM 多次升级使用旧类。活跃 helper 复制到不可变缓存，停止和升级通过旧会话原构建撤回，只有确认清理成功才删除归属记录。没有重写原厂类、替换 HMI 文件、关闭摘要保护或终止原厂 JVM。

`verify_package.py` 校验全部固件声明、独立类名空间、Java 8 字节码、Launcher 依赖常量及每层完整校验和；确认包中没有原厂 HMI/OSGi JAR。统一发布和独立构建 CI 都调用它，输入使用私有 Git LFS 的三套 JAR。

## 本地检查

- PASS：三套原厂 API 均独立编译，Agent 各有 46 个 Java 8 class，类名空间互异。
- PASS：12 项统一发布器测试、10 项源码打包/运行配置选择测试、Java 通信和驻车保护测试、Launcher 启动类路径测试。运行选择测试覆盖三个已安装 JAR 并存、错误摘要、不在 boot classpath、歧义主 JAR等情况。
- PASS：完整包校验为 36 个运行文件，分层校验和及执行位正确，不含原厂依赖。
- Go 音频和管理器源码未改变，沿用上一版本已通过的 64 项音频、3 项管理器及远端 race/vet 结果；新版 CI 仍重跑这些检查。六项缺少原始 V8 WAV 的历史测试仍明确排除，不算作通过。

本地最终构建包：`build/nsport-multifirmware-1.0.6-final/nsport-studio-1.0.6-bettermeb.tar.gz`。

```text
sha256: 3876311633f52ad79aa88f391f814008af6360dfef7acb90762c541dce57d7f9
```

CI 的工具链补丁版本可能导致不同压缩包摘要，正式下载以 CI 更新的 `plugin.json` 为准。

## 2995 QEMU 原厂 HMI

台架使用 SW2995 AGL、HCN1.1.134、原厂 PID1/JVM、4 GB RAM、1560×700、独立可写磁盘副本。车速/TripComputer 使用明确的测试 HTTP 夹具，不连接车辆。

- PASS：经 BetterMEB 正式上传升级，保存已有配置，自动启动后台。
- PASS：选择 `2995` profile，原生 Attach 和菜单注册成功，菜单第二页出现 N-SPORT 图标，点击打开原生页面。
- PASS：中文、音色、5% 音量及数字显示；真实指针输入切换 RACE、选择 V6 DEEP、进入更多设置并将增益修正改为 5，宿主配置接口回读一致。
- PASS：未发生原厂 HMI 重启的同 JVM 更新/注册，旧会话清理后使用新 namespace。
- 停止、再次启动和重复清理结果保存于台架证据目录，实际最终结果以 `final-summary.json` 为准。

证据：台架 `local/nsport-2995-adapt-v9kcvmw2/`，含 `native-page-retry.png`、`diag-race-touch.png`、`native-engine-settings.json`、`native-boost-settings.json`、`native-more-saved.png` 和各次升级/清理回读。

## 3001 实验台架

台架以 SW2995 AGL/底层资源为基础，仅在 RAM 中加入用户提供的原厂 3001 HCN1.1.153 主 JAR、对应视图 JAR和此前验证过的 3001 台架适配器。3001 主 JAR 是启动类路径中唯一主 HMI；没有把 HCN1.1.153 伪装成 HCN1.1.134。**该环境不是完整 SW3001 系统。**

- PASS：使用独立 `3001` profile，校验原厂 JAR 后 Attach，菜单注册成功。
- PASS：N-SPORT 图标和原生页面实际显示，中文、布局和基本数字可见。
- 新版最终组件通过 Attach/状态检查；在混合底层环境中仍存在原厂上下文和台架触控/画面不稳定，本轮未将全部原生设置触控保存记为通过。
- 因而 3001 仅声明实验适配，不能等同于完整系统和实体车验收。

证据：台架 `local/nsport-3001-adapt-5qpuedq4/`，含 `menu-page2.png`、`native-page.png`、原生注册/状态/升级日志，以及独立 JVM 身份与原厂 3001 主 JAR 摘要。

## 限制、遗留与回退

2961 保留原独立编译配置，未在本轮运行其原厂 HMI。台架没有实际 ALSA PCM，未验证功放、提示音/导航/CarPlay 共存或实车车速接口；音频仍受原程序 PCM 占用和车速保护。原 CLI `demo-wav -seconds 5` 输出 30 秒的既有问题未在本适配中修改。

首次安装因独立测试磁盘仅 512 MB、剩余不足而失败；只把测试副本扩容到 2 GB 后重新安装成功。没有修改原台架磁盘或固件。中途截图通道超出原有效时长后刷新不可靠，随后重新冷启动 3001 实验环境，未把旧截图作为最新构建验证。

回退：关闭原生界面并停止插件，确认原会话已撤回后通过 BetterMEB 上传前版；1.0.5 仅声明 2961，不能作为 2995/3001 原生适配回退包。安装器保留配置与历史 Release，未删除用户数据。
