# 腾讯我的车定位弹窗修复（favw-tencent-mycar-fix）

修复一汽大众 ID 系列软件版本 3001.01 上「微信发送地点后车机不弹窗」的问题：车机收到微信来源的坐标和地点（接口返回 `HTTP 201`），但导航界面在 `CCellLib_Popup::DealPOISendToCar` 里只允许厂商编号 `4`（上汽大众）构造弹窗，一汽大众车机报告的是 `5`，地点在弹窗提交前就被丢弃。

插件在车机上把原厂 `MXNavi` 解包、把厂商判断改成同时接受 `4` 和 `5`，再把 `/data/lge/navi/navicore` 指向带修正版程序的目录。原厂分区只读文件不改动，停止插件或卸载时链接切回原厂并清理修复目录。

插件 ID 使用 `favw-` 前缀（FAW），只面向一汽大众 ID 系列。

## 适用范围

| 项目 | 值 |
| --- | --- |
| 系统版本 | `3001`，**仅 3001.01**（HMI `EVENT_3001.01_251202/build_icas3cn/`） |
| 车型 | **一汽大众 ID 系列**；实车验证为 ID.4 CROZZ |
| 架构 | ARM64 |
| 前置条件 | 车机已 root；`naviengine.service` 与 `vw-hmi.service` 正常运行 |
| 作者 | AlieZ777，原始项目 [favw-3001-tencentmycar-fix](https://github.com/AlieZ777/favw-3001-tencentmycar-fix) |
| 默认自启 | 关闭。**停止插件即恢复原厂**，需要修复持续生效时请在插件管理里开启自启 |

安装前会核对固件标记、三项原厂组件摘要和只读挂载，任一不符即停止；上汽大众车型、3001 的其他 HMI 变体及其它系统版本均未验证。

## 安装后会发生什么

1. 校验固件标记、`MXNavi`、`libMXProtocol.so`、`libSDKBusinessIF.so` 的 SHA-256 和只读挂载。
2. 用插件自带的 UPX 5.3.1（Linux ARM64）把原厂 `MXNavi` 解包到新文件，改写 `0x789FAC` 处 20 字节的厂商判断，使微信分支同时放行 `4` 和 `5`。
3. 在 `/data/lge/navi/favw-3001-tencentmycar-fix/` 生成运行目录：`payload/MXNavi` 为修正版，`MXNavi/` 内是启动脚本和指向原厂配置、动态库的链接，另存原厂链接备份 `navicore.target` 及其 SHA-256。
4. 把 `/data/lge/navi/navicore` 原子切换到该目录并重启 `naviengine.service`；95 秒内修正版未起来则由 systemd 定时器自动回退原厂。
5. 确认运行中的进程确实指向 `payload/MXNavi` 后才写 `ready`。

停止插件或卸载时反向执行：链接切回 `/lge/app_ro/navi/naviengine/package/vw/cn`，确认导航以原厂程序运行后删除修复目录。

## 使用

1. 在 BetterMEB 中安装本插件，默认不会自启。
2. 在插件管理里手动启动，等待就绪（首次启动约 30–60 秒，期间导航服务会重启）。
3. 用微信发送一个地点，车机应弹出「收到来自微信的目的地」确认框；官方 App 的收点路径不受影响。
4. 需要回退时停止插件；停止后 `/data/lge/navi/navicore` 指回原厂，微信弹窗重新受原厂厂商判断控制。

插件运行期间会每 10 秒核对一次运行状态，发现修正版不在运行时最多重装 3 次，仍失败则退出并由宿主记录失败。

## 风险与限制

- 需要 root 且会重启导航服务：启动、停止插件时导航会短暂不可用。
- 修正版由原厂二进制派生，`payload/MXNavi` 仍属原权利人；插件包内不包含任何原厂文件。
- 卸载插件不会自动回退到原厂以外的状态：若 `cleanup.sh` 报 `FAILED`，说明原厂程序未确认恢复，修复目录会保留供排查，需人工介入。
- 已验证范围：**一汽大众 ID.4 CROZZ 实车（软件版本 3001.01）**，微信与官方 App 分别弹窗，整机重启后复测通过；恢复后导航链接与运行进程均指回原厂。其它固件、长时间运行和休眠未验证。

## 目录

```text
plugins/favw-tencent-mycar-fix/
  manifest.json        受管运行清单（daemon，3001，默认关闭自启）
  run.sh               exec manager/manager.sh serve
  cleanup.sh           exec manager/manager.sh cleanup
  manager/common.sh    路径、摘要常量与共用的校验函数
  manager/install.sh   解包、打补丁、切换链接、等待修正版起来（含自动回退）
  manager/restore.sh   切回原厂、确认运行、清理修复目录（幂等）
  manager/manager.sh   受管生命周期：serve / cleanup
  bin/upx              UPX 5.3.1 Linux ARM64 解包器
  bin/UPX-LICENSE      UPX 许可证（GPL-2.0-or-later）
  build.py             生成确定性 tar.gz 运行包
  verify_package.py    运行包条目、权限、摘要校验
  tests/               结构与补丁契约回归
```

## 构建与校验

```sh
python3 -B plugins/favw-tencent-mycar-fix/build.py --output /tmp/mycar-build
python3 -B plugins/favw-tencent-mycar-fix/verify_package.py /tmp/mycar-build/*.tar.gz
python3 -B -m unittest discover -s plugins/favw-tencent-mycar-fix/tests -v
```

## 许可

插件脚本与构建代码采用 [MIT 许可证](LICENSE)。`bin/upx` 为未经修改的 [UPX 5.3.1](https://github.com/upx/upx/releases/tag/v5.3.1) Linux ARM64 构建，SHA-256 `d07ae3136e54eb25c5681e78a3bc206d7858570338dec8e741149f983663b7de`，按 GPL-2.0-or-later 分发，许可证文本见 `bin/UPX-LICENSE` 与 `bin/UPX-COPYING`，源码见上游发布页。原厂导航组件及其派生补丁不随本插件分发。
