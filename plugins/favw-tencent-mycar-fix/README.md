# 腾讯我的车定位弹窗修复（favw-tencent-mycar-fix）

BetterMEB 进程插件。修复一汽大众 ID 系列软件版本 3001.01 上「微信发送地点后车机不弹窗」。

插件在车机上把原厂 `MXNavi` 解包、改写微信收点的厂商判断，再让导航从修正版程序启动；原厂分区里的文件不改动，停止插件即切回原厂。默认关闭自启。

## 现象与原因

微信发送地点后，车机在线服务已经接收到坐标和地点（接口返回 `HTTP 201`），但导航界面不弹窗；同一台车用官方 App 发送地点时正常。

原因是导航界面 `CCellLib_Popup::DealPOISendToCar` 的微信分支会读取厂商编号，只放行 `4`（上汽大众）。一汽大众车机报告的是 `5`，地点在构造弹窗之前就被丢弃。官方 App 走的是不含厂商判断的通用分支，所以不受影响。

插件把该判断改为同时接受 `4` 和 `5`，其余逻辑、跳转目标和日志调用保持原样。

## 工作原理

1. 核对固件标记 `EVENT_3001.01_251202/build_icas3cn/`，以及 `MXNavi`、`libMXProtocol.so`、`libSDKBusinessIF.so` 的 SHA-256 和只读挂载；任一不符即停止。
2. 用包内的 UPX 5.3.1（Linux ARM64）把原厂 `MXNavi` 解包到新文件，改写 `0x789FAC` 处 20 字节的厂商判断，校验修正版摘要后确认可以加载。
3. 在 `/data/lge/navi/favw-3001-tencentmycar-fix/` 生成运行目录：修正版程序放在 `payload/`，`MXNavi/` 里是指向原厂配置与动态库的链接，同时保存原厂链接备份 `navicore.target` 及其 SHA-256。
4. 把 `/data/lge/navi/navicore` 原子切换到该目录并重启 `naviengine.service`；95 秒内修正版没有起来，由 systemd 定时器自动切回原厂。
5. 确认运行中的进程确实指向 `payload/MXNavi` 后才写 `ready`。运行期间每 10 秒巡检一次，状态丢失时最多重装 3 次。

## 适用范围

| 项目 | 值 |
| --- | --- |
| 系统版本 | 3001，仅 3001.01（HMI `EVENT_3001.01_251202/build_icas3cn/`） |
| 车型 | 一汽大众 ID 系列；实车验证 ID.4 CROZZ（C15） |
| 架构 | ARM64 |
| 前置条件 | 车机已 root，`naviengine.service` 与 `vw-hmi.service` 正常运行 |
| 默认自启 | 关闭 |

## 安装与使用

1. 在 BetterMEB 的插件商店里找到「腾讯我的车定位弹窗修复」（ID `favw-tencent-mycar-fix`，版本 0.1.0）并安装。
2. 安装后默认不会自启，在插件管理里手动启动，等待就绪。首次启动约 30–60 秒，期间导航服务会重启一次。
3. 用微信发送一个地点，车机应弹出收到目的地的确认框；官方 App 的收点路径不受影响。
4. 想让修复在下次开机后继续生效，在插件管理里开启自启；否则重启后回到原厂状态。

## 停止与回退

停止插件时，插件会把 `navicore` 切回 `/lge/app_ro/navi/naviengine/package/vw/cn`，确认导航以原厂程序运行后删除修复目录。

`cleanup.sh` 可以独立执行同样的恢复流程，重复执行没有副作用，结束时把 `CLEAN` 或 `FAILED: ...` 写入 `cleanup.status`。卸载前请先停止插件；若 `cleanup.status` 是 `FAILED`，说明原厂程序未被确认恢复，修复目录会保留供排查，此时不要手动删除该目录，先确认 `navicore` 指向和 `naviengine` 实际运行的程序。

## 构建与校验

```sh
python3 -B plugins/favw-tencent-mycar-fix/build.py --output build/
python3 -B plugins/favw-tencent-mycar-fix/verify_package.py build/*.tar.gz
python3 -B -m unittest discover -s plugins/favw-tencent-mycar-fix/tests -v
```

构建机只需要 Python 3，不依赖固件、JDK 或 Go；运行包为 Linux ARM64。`verify_package.py` 校验 12 个条目的名称、权限、逐文件内容和摘要。

## 已知问题

- 启动和停止都会重启 `naviengine.service`，导航会短暂不可用。
- 修正版程序由原厂二进制派生，仍属原权利人，插件包不包含它，也不包含任何原厂文件。
- 只对微信来源的收点生效；官方 App 和其它来源的收点本来就走通用分支。
- 本插件不能和作者的其它版本修复同时存在：如果车上装过非商店版本的修复，请先按其说明恢复原厂，再安装本插件。

## 验证范围

实车验证（一汽大众 ID.4 CROZZ，3001.01）：微信与官方 App 分别弹窗，整机重启后复测通过；恢复后 `navicore` 与运行进程均指回原厂。

未验证：其它固件与 HMI 变体、休眠、长期运行。

## 许可

插件脚本与构建代码采用 [MIT 许可证](LICENSE)。

`bin/upx` 为未修改的 [UPX 5.3.1](https://github.com/upx/upx/releases/tag/v5.3.1) Linux ARM64 构建，SHA-256 `d07ae3136e54eb25c5681e78a3bc206d7858570338dec8e741149f983663b7de`，按 GPL-2.0-or-later 分发，许可证文本见 `bin/UPX-LICENSE` 与 `bin/UPX-COPYING`。

作者 AlieZ777，原始项目 [favw-3001-tencentmycar-fix](https://github.com/AlieZ777/favw-3001-tencentmycar-fix)。
