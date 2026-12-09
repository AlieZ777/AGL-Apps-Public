# N-SPORT 电子声浪

公开版安装前，请先按[仓库说明](../../README.md#在-bettermeb-中设置地址)在 BetterMEB 配置应用来源，然后刷新目录安装。

作者：**兔**。插件 ID：`nsport-studio`。源码版本：`1.0.6`，基于作者 1.0.4 源码适配。

1.0.6 为 **2961/H48.6223.14、2995/HCN1.1.134、3001/HCN1.1.153** 分别编译原生组件。运行时核对唯一 HMI JVM 的启动类路径及对应 HMI/OSGi 摘要，不匹配或多个主 JAR 时拒绝附加。每个配置有独立 Java 类名空间、不可变 helper 缓存和原会话清理入口。

2995 已在原厂 HMI QEMU 台架验证菜单、中文/数字、页面及设置触控保存。3001 使用原厂 HMI/视图 JAR 的混合台架，属于实验适配。2961 原生运行和各版本实车音频仍待验证。后台、音效及默认配置沿用作者实现。[验证范围](docs/MULTIFIRMWARE-1.0.6.md)

作者源码位于 [source/](source/)。`UPSTREAM.json` 记录原始压缩包摘要及改编文件，未将历史测试日志算作本轮验证。旧预编译目录已移除，Go、Java、图标和校验文件均在构建时生成。

## 安装与旧版迁移

[1.0.4 历史安装包](https://github.com/vw-id-headunit-lab/AGL-Apps/releases/tag/nsport-studio-v1.0.4) 的 H48 清单曾误标 2995；1.0.5 已修正为仅 2961。1.0.6 实际重编并新增 2995/3001 原生组件，推送 `main` 后由 CI 发布新包并更新目录、固件声明和下载摘要，旧 Release 保留。

此前“模拟音浪／拖拉机模拟声浪”的 ID 为 `tractor-sound`，与新包不同，上传新包会作为新插件安装。旧插件已从仓库和商店目录移除；车机上已安装的旧版需先停止、关闭自启并手动卸载，再安装 N-SPORT 电子声浪。历史 Release 仍保留，新的音色和设置需要重新选择。原 `voice`、`gain-percent` 与新 `preset`、`gain` 不是相同的配置结构，本次不做自动映射。

升级现有 `nsport-studio` 前，驻车、停止声浪并关闭原生界面，停止旧插件并确认图标撤回，再上传指定升级包。原生界面需要在设置中“关→开”重新注册，重启后也需手动重新开启。原包默认关闭自启、原生界面、停车试听和实时测试。

## 功能与设置

作者的运行清单声明 8 项设置，并支持实时应用：

| 设置 | 默认值 |
|---|---|
| 原生界面 | 关闭，关→开触发 |
| 发动机音色 | N-IGNITION 四缸八挡；另有 V6 RACE PRO、DEEP、BALANCED、CRISP |
| 驾驶风格 | 运动；可选舒适、赛道 |
| 声浪音量 | 5%；界面范围 1–70，原程序另受 gainlimit 约束，默认上限 35 |
| 声音增益修正 | 0；范围 -50–50 |
| 播放时长 | 3 分钟；可选 90 秒、5 分钟、10 分钟、手动关闭 |
| 车内实时测试 | 关闭，关→开触发 |
| 停车试听 | 关闭，关→开触发 |

Web 控制台源码位于 `source/release-1.0.4/ui/index.html`，使用宿主当前会话中的 `/api/v1/plugins/nsport-studio` 配置和设置接口。已发布原生界面包含 46 个 Java 8 class，带各自固件的 HMI/OSGi 摘要与所属会话清理脚本。上述不代表已在实车执行通过。

## 从源码构建

`manifest.json` 是发布版本与支持固件声明的入口；`profiles.json` 固定三套输入。需要 Go 1.23.2 或以上、JDK 21 及原厂 JAR，后者作为 Git LFS 构建输入管理。

| 固件 | HMI 输入 | HMI SHA-256 |
|---|---|---|
| 2961 | `source/2961/MIBHMI-STD-H48.6223.14-bin.jar` | `02b0bfbc10755cd7e83b8367dccb6f62f35b49c2e5fc9f82d26fa15fc4f8b073` |
| 2995 | `source/2995/MIBHMI-STD-HCN1.1.134-bin.jar` | `c27e37f93b9877c023487af8566e5cb33b9475835fcee6fe1b68f6c8affc7e17` |
| 3001 | `source/3001/MIBHMI-STD-HCN1.1.153-bin.jar` | `9af3c4a335693cc7baf081dda5b938e6e5fb1dc463bb3dd1799cf2e62740819d` |

各目录的配套 `osgi.jar` 摘要均为 `69a64d1a1c4dd99b292f9d52af0bb25ad9d6d6b1260f6ce03f7fc7608b43844b`；虽然字节相同，仍按对应固件路径独立读取、核验。两份 2961 依赖的原始归属保持不变。

```sh
git lfs pull --include='source/2961/*.jar,source/2995/*.jar,source/3001/*.jar'
python3 -B plugins/nsport-studio/build.py --inputs source --jdk /path/to/jdk21 --output build/nsport-source
python3 -B plugins/nsport-studio/verify_package.py build/nsport-source/nsport-studio-1.0.6-bettermeb.tar.gz
```

输出目录必须不存在。完整包包含共同的三个 Linux ARM64 静态 Go 程序、三套 Java 8 Agent/图标、原生选路脚本、配置、Web 页和完整分层摘要；原厂 JAR 不混入安装包。仅验证 Go 组件可使用 `--go-only`，该模式不输出可安装包。

## 测试与 CI

Linux 上执行作者的 Go race/vet、管理器生命周期及 Java 通信/驻车保护测试：

```sh
python3 -B plugins/nsport-studio/check.py --jdk /path/to/jdk21
python3 -B -m unittest discover -s plugins/nsport-studio/tests -v
```

`--panel` 额外运行作者的 Playwright 模拟宿主测试，需安装 Playwright/Chromium；可用 `--browser /path/to/chromium` 选择已有浏览器。macOS 可用 `--java-only` 运行 Java 测试，再交叉编译 Go 组件到 Linux 验证；作者 Go 代码依赖 Linux 系统调用和 `/proc`，不能直接在 macOS 运行全部测试。

源码包缺少历史 V8 的 `audio/sounds/v8_*.wav`。测试入口明确列出并排除对应六项历史测试，保留其余测试；不将历史日志当成本次结果。`source/test-results*` 为作者提供的历史记录。

[Build and publish plugins](../../.github/workflows/plugin-release.yml) 的 N-SPORT job 在 GitHub 托管 runner 执行 Go race/vet、管理器生命周期、Java 和 Web 模拟测试，并生成完整安装包供 Actions Artifacts 下载。全部插件的测试与构建成功后，发布 job 从源码准备版本包、发布 Release、推送固定包提交并更新商店目录，随后发布 V2 目录；后续提升根 `manifest.json` 的版本即可自动发布。

工作流使用本仓库 `source/{2961,2995,3001}/` 的 Git LFS 固件输入，检出时自动下载；无需自托管 runner 或额外的固件路径变量。发布包和 Actions 构建附件均只包含运行包、校验文件及构建摘要记录，不包含依赖 JAR。任一固件缺失或摘要不匹配时均拒绝完整打包，不回退复用其他固件依赖。

本次验证结果及实车验收边界见 [VERIFICATION.md](VERIFICATION.md)。

商店目录使用紧凑显示名“N-SPORT电子声浪”以满足车机目录文本宽度限制；包内完整名称仍为“N-SPORT 电子声浪”。

停止时由原作者的清理入口撤回其拥有的原生界面会话。出现未完成的会话清理时保留现场，在旧会话清理完成后再继续升级或回退；不强制 Attach、不终止原厂 HMI。详细边界见作者的运行说明。
