# N-SPORT 电子声浪 1.0.4 本地验证

日期：2026-12-03。作者：兔。插件 ID：`nsport-studio`。

本文保留首次导入与源码替换的历史记录。1.0.5 更正了 2961 依赖归属；1.0.6 实际新增独立的 2995/3001 原生编译配置，最新范围见 [多固件适配验证](docs/MULTIFIRMWARE-1.0.6.md)。此前 2995 台架结果不代表 2961 运行验证。

- PASS：原作者压缩包路径、文件类型、数量和展开大小检查；原包顶层 SHA256SUMS、native/SHA256SUMS 和 native/build.json 全部文件摘要核对。
- PASS：导入前后对比，除在 manifest.json 补作者“兔”及更新顶层 SHA256SUMS 外，二进制、脚本、网页、图标、默认配置和许可证逐字节保留。
- PASS：三份可执行文件为 Linux AArch64 静态 ELF；管理器与声浪引擎带 Go 1.23.2 / CGO_DISABLED 构建元数据；原生 JAR 的 46 个 class 均为 Java 8（major 52）。
- PASS：运行、清理、原生控制和原生预览脚本的 sh -n 语法检查。
- PASS：作者原包和适配包均通过本机 BetterMEB 实际 StageFromReader 安装器校验；8 项设置及 config.json 默认值通过宿主设置校验。默认关闭自启、原生界面、试听和实时测试。
- PASS：在临时宿主目录中先安装旧 tractor-sound，再安装新包，确认新 ID 作为独立插件安装，旧目录、配置和 data 不变。网页控制台和原生 Agent 文件均安装到新目录。
- PASS：最终压缩包两层内部摘要、可执行权限及外部 SHA-256 校验文件核对。

本地安装包：`/Users/weijiangchen/src/AGL-Apps/packages/nsport-studio-1.0.4-bettermeb.tar.gz`
SHA-256：`9d9223e3bbe5b0529a2ea63c8842f18943164689bd35ce1d3123b31ba141d30b`
作者原始压缩包 SHA-256：`be25994aa2bf596635745596773cf2562e086cbadbdea19ffbbd0e266289aedb`

1.0.4 初次发布时，N-SPORT 电子声浪接入统一 CI、GitHub Release 和 package-assets 固定包提交，商店目录新增 nsport-studio。当时仍保留旧 tractor-sound 代码与目录，后续移除情况见下文；本地 0.3.0 实验改动未包含在发布提交中。

限制：首次导入阶段仅包内静态及宿主安装器验证，没有执行 ARM64 管理器、声浪引擎或 HMI Attach，也未验证网页运行时、原生界面像素／触控和实体车机音频。包内作者声明的历史测试保留为来源记录，不等于本次重新执行。作者当时将 H48.6223.14 误标为 SW2995，现已按用户提供的信息更正为 SW2961；作者标注宿主 BetterMEB 3.1.23。

迁移：停止旧模拟音浪并关闭自启，再安装新插件并重新设置；两个 ID 不会自动继承配置。回退时先停止、清理新插件的原生界面，再启用旧包。已有 nsport-studio ID 的安装按作者说明指定升级并保留配置。

## GitHub 发布检查（2026-12-03）

- PASS：13 项统一发布器测试；新增覆盖 runtime/manifest.json 读取、作者 -bettermeb 文件名与 CI 标准文件名转换，以及新版准备流程。
- PASS：再次核验和打包后，压缩包字节与之前本地验证版本一致。CI 保持原包及作者八项设置、实时应用和 Web 面板声明。
- 目录显示名使用紧凑写法“N-SPORT电子声浪”，完整运行名称保持“N-SPORT 电子声浪”；当前车机目录标题宽度不接受多出的空格。
- 新目录和插件描述在同一次提交加入，下载固定到真实的 package-assets 提交，并使用实际 Release 附件 ID 和 SHA-256。
- 远端工作流结果见 Actions 的“Check plugin catalog”和“Publish plugin releases”。

## 旧插件移除（2026-12-03）

按用户要求，从当前仓库和商店目录移除 `tractor-sound`，删除其专属构建入口，通用发布器测试改用 `nsport-studio`。保留新 N-SPORT 电子声浪及全部已发布 Release。上述旧版安装与迁移验证为移除之前的历史记录；车机旧安装仍需用户手动停止、卸载。此次没有修改 N-SPORT 1.0.4 的运行文件和安装包。

- PASS：移除后目录检查为 8 条、12 项发布器测试通过；N-SPORT 1.0.4 重新打包的 SHA-256 仍为 `9d9223e3bbe5b0529a2ea63c8842f18943164689bd35ce1d3123b31ba141d30b`。需要回退仓库移除操作时，可回退此次移除提交。

## 作者源码替换（2026-12-03）

已从作者 `nsport-studio-1.0.4-source.zip` 导入完整源码，共 94 个普通文件，全部与原始压缩包逐文件摘要一致。源压缩包 SHA-256：

```text
6aede11a4c369d0da13c2e8d771ed2027d344bab632d3d2941f43a8799ad72cd
```

原 `runtime/` 预编译目录已移除，运行清单移至插件根 `manifest.json`。新 `build.py` 从 Go 源码生成引擎、管理器、超时工具，从 Java 源码生成 Agent JAR 和图标，再组合作者的发布脚本、默认配置和 Web UI。两层校验文件和本地构建记录重新生成，不回退复用旧二进制。原作者的源码、历史测试日志和交接说明均保留在 `source/`，仓库的路径适配在外层构建/测试入口完成。

本次使用用户补充的 H48 构建依赖，HMI 摘要为 `02b0bfbc10755cd7e83b8367dccb6f62f35b49c2e5fc9f82d26fa15fc4f8b073`、OSGi 摘要为 `69a64d1a1c4dd99b292f9d52af0bb25ad9d6d6b1260f6ce03f7fc7608b43844b`，均匹配作者的编译/运行期要求。原厂输入作为外部依赖，未复制到源码目录、安装包或公共 CI 附件。

### 验证结果

- PASS：九个 Java 源文件的摘要与作者 1.0.4 原生构建记录一致；发布脚本、默认配置、Web UI 与作者运行包一致。
- PASS：使用 Go 1.27.1 和 JDK 21 完成全部源码构建，生成三个静态 Linux AArch64 ELF 和 46 个 Java 8 class。生成的 Agent JAR SHA-256 仍为 `cbaea8efdfa92f9254f0d9480e9e465b9542b9e63337f95da3e96214d215aee9`，图标也与作者发布物逐字节一致。
- PASS：两次独立完整构建的安装包逐字节一致。完整包包含 18 个运行文件，不含原厂 HMI/OSGi JAR 或源文件，两层内部摘要、执行权限和外部摘要均正确。
- PASS：QEMU Linux ARM64 中执行 64 项音频顶层测试和 3 项管理器测试。原源码的另外六项历史 V8 测试依赖未提供的 `audio/sounds/v8_*.wav`，已明确排除，未记为通过；作者历史日志也未算作本次结果。
- PASS：Linux ARM64 目标的 `go vet ./...`；实际超时工具的非法参数、超时退出 124 和子进程退出码透传检查。
- PASS：49 项 Java 通信、事务和驻车保护断言；7 项作者 Playwright 模拟宿主页面检查，包括打开不播放、保存/回读、保留无关字段、互斥播放请求和停止。
- PASS：4 项源码打包边界检查，包括错误 HMI/缺失依赖拒绝、组件构建不产生不完整安装包，以及压缩包复现/校验。
- PASS：统一发布器 12 项测试、8 条商店目录检查及 `git diff --check`。新版本构建已改为精确 H48 输入的固件 runner；托管 CI 新增源码检查及 Go 组件构建。尚未提交或推送，因此没有将远端 CI 标为通过。
- PASS：在独立的 QEMU 台架磁盘副本中，通过 BetterMEB 实际上传升级接口安装完整源码包，保留配置；启动、重启、停止均成功，最终停止且自启关闭。
- PASS：源码编译引擎以固定 seed=12345、gain=5% 生成五种音色，全部与上一轮作者发布二进制生成的 WAV 逐字节相同。

本地完整源码构建包：

```text
build/nsport-source-full-20261203/nsport-studio-1.0.4-bettermeb.tar.gz
sha256: ab169cf173110f5e1d4fab5239073daf0a7beafc5a3e059edca0dd2a18b5ce06
```

本地 Go/Java/Web、打包日志和记录位于仓库被忽略的 `build/nsport-source-*`。QEMU 原始测试、安装/启停结果位于台架的 `local/nsport-source-20261203-9ny_7fjy/`。

### 仍保留的边界

没有修改作者的运行逻辑。离线 CLI 的 `demo-wav -seconds 5` 仍生成 30 秒 WAV。当前 QEMU 继续使用 HCN1.1.134 固件，H48 Agent 的精确依赖保护仍会拒绝在该 JVM 加载；本次证明 H48 Agent 可以完整重编，未将其记为 H48 画面/触控验收。缺少实际 ALSA PCM，未验证物理音频或实车共存。

本轮 Linux 测试使用交叉编译的无 race 测试程序；race 测试已接入新 Linux 源码 CI，尚未在本轮本机执行。安装包与原发布包摘要不同，主要可执行文件使用本轮工具链重新生成；当前目录和 Release 仍保留已发布的 1.0.4 原包，不能用新字节覆盖既有 Release。需要发布源码重编包时，先递增根 `manifest.json` 版本。

回退源码替换可从替换前提交 `0f8c79c` 恢复本次涉及的插件目录、发布器和文档，并移除新增的专属工作流；无需操作商店或历史 Release。原始二进制来源及摘要仍保存在 `UPSTREAM.json` 的 `runtime_release` 中。

## 固件身份更正（2026-12-03）

用户明确指出，补充依赖中的 `MIBHMI-STD-H48.6223.14-bin.jar` **和 `osgi.jar` 都来自 2961**。此前把这套原生组件归为 2995 不正确。

- 根运行清单改为源码版 **1.0.5 / supported_system_versions=["2961"]**。因固件声明变化递增版本，未覆盖 1.0.4 历史字节。
- 发布器和对应测试成套使用 `$AGL_FIRMWARE_ROOT/2961/MIBHMI-STD-H48.6223.14-bin.jar` 与 `2961/osgi.jar`；其他插件使用的 2995/3001 输入保持其原有归类。
- 构建入口增加声明校验：使用当前 H48 构建配置时，若根清单声明 2995，编译前即拒绝。生成的 `native/build.json` 和本地构建记录标明 2961；包内 README 开头注明原作者 SW2995 交接文字为历史误标。
- `UPSTREAM.json` 增加两份依赖的 2961 归属记录。94 个作者原始文件仍逐字节保留，原清单错误作为历史输入留存；实际打包使用修正后的根清单。
- 本地目录与说明已标记“1.0.4 误标 2995，暂勿安装”。旧下载描述仍忠实对应 1.0.4 原包，待正式发布时才由统一流程更新为 1.0.5/2961。尚未推送，线上文件没有改变。

PASS：使用已核验的 2961 HMI/OSGi 重新完成全量源码构建。新包版本与固件声明、原生目标记录、README 更正、两层校验和均正确；Agent JAR 与此前作者构建保持字节一致。统一发布器 12 项、源码打包 5 项测试及目录校验通过。实际 BetterMEB `StageFromReader` 安装器已校验新包并读出 1.0.5 / 2961 声明。

```text
build/nsport-source-2961-20261203/nsport-studio-1.0.5-bettermeb.tar.gz
sha256: ad31d7890edec8b492a52c6efb57cc1fc358f62770cf4465c0306c2583ea87d4
```

**本次没有 2961 实机或完整 2961 虚拟机运行结果。** 先前 2995/HCN1.1.134 的 Go 测试、Web、合成与后台启停记录仍成立，但不证明 2961 的车辆接口、原生菜单、画面、触控或物理音频可用。2995 原生界面需要使用 2995 HMI/OSGi 另行适配并验证；没有仅替换文件名或摘要来宣称适配完成。

## 自动打包发布接入（2026-12-03）

按用户要求提交源码并接入自动发布。检查远端发现没有配置自托管 runner，因此将 N-SPORT 迁入托管固件构建集合；两份用户提供的 2961 依赖按仓库既有规则放入私有仓库 `source/2961/`，由 Git LFS 管理。原厂依赖不会进入 Release 或 Actions 安装包附件。

- 独立 `Build N-SPORT from source` 工作流：LFS 检出、Go race/vet、管理器生命周期、Java/Web 模拟测试、完整源码构建和安装包附件。
- 统一 `Publish plugin releases` 工作流：新版本自动配置 JDK 21、读取固定摘要的 2961 输入、运行 Go/Java 检查、生成完整 ARM64 包、发布预发布 Release、推送 `package-assets` 固定包提交，并自动更新 `catalog.tsv` 与 `plugin.json` 的版本、固件声明、Release 附件 ID 和摘要。
- 本地已通过 12 项发布器测试、5 项打包边界测试、目录检查及双 JAR 摘要检查。远端实际结果在推送后核对，不将本地配置检查当作 Actions 执行成功。

## 1.0.6 多固件原生组件

新增 `profiles.json`、基于运行 JVM 启动类路径与摘要的 native 选路、三套独立 Java 编译/类名空间，以及完整包 `verify_package.py`。根清单支持 2961、2995、3001，版本提升为 1.0.6，3001 为实验适配。CI 从对应固件目录分别读取 HMI/OSGi，完整打包校验后再发布。

三套 Agent 均完成本地独立源码构建；2995 已验证原车菜单、页面和设置触控保存；3001 在混合台架加载及显示，不能代替完整 3001 实车。源码变动限于原生构建、Launcher 运行身份保护与 Agent 页面关闭诊断，Go 音频核心没有修改。详细证据、未验证范围和回退见 [MULTIFIRMWARE-1.0.6.md](docs/MULTIFIRMWARE-1.0.6.md)。
