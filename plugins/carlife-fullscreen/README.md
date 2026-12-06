# CarLife 全屏

CarLife 投屏时把画面铺满 1560×700 并隐藏左侧栏，退出时按保存的原几何完整恢复。运行时通过 JDK Attach 注入 HMI 的 Java 进程，**不修改任何原厂文件、不替换 `viewhandler.jar`**。

## 已验证范围

- 大众 ID.3，ICAS3 S2995，HMI HCN1.1.134，中控 1560×700
- 系统版本 `3001` 未验证

## 行为

- 监视线程每 1.5 秒检查 `CARLIFE_MAIN` 视图；出现后约 0.5 秒应用全屏，消失后立即恢复
- HMI 重启后由 `run.sh` 的守护循环重新注入
- 不依赖原厂日夜、导航或其它插件

## 已知问题

- **不是 1:1 分辨率**：原厂 `viewhandler.jar` 下视频层按 1365×700 渲染后拉到 1560×700，横向约 1.14 倍，画面略糊、触摸有轻微偏移。要 1:1 需要改原厂视图常量（`rbC/rbD` 666/1354 → 700/1366），本插件不包含
- 极快速反复进出 CarLife 时，HMI 布局引擎有竞态，偶发错位，重进一次可恢复
- **还有其它未发现的 bug**：这是个人实验项目，只在作者自己的车上长期验证过。欢迎大家一起研究、提 Issue 或 PR

## 安装与回退

- BetterMEB 安装后默认关闭自启；验收后再按需开启
- 退出插件会调用 `cleanup.sh` 尽力恢复原布局；HMI 重启会彻底清除注入
- 使用 JDK 21 和仓库 `source/2995/` 中由 Git LFS 管理的原厂 JAR；构建前按 `source/2995/inputs.json` 校验 SHA-256，仅编译期使用，不随包分发。生成的 Agent 与 Attach loader 均为 Java 8 字节码：

```sh
git lfs pull
python3 plugins/carlife-fullscreen/build.py --inputs source --jdk "$JAVA_HOME" --output build/carlife-fullscreen
python3 plugins/carlife-fullscreen/verify_package.py build/carlife-fullscreen/carlife-fullscreen-*.tar.gz
```

也可通过 `--inputs /path/to/hmi-jars` 或 `HMI_JAR_DIR` 指定 SW2995 输入目录，兼容旧文件名 `MIBHMI.jar`，摘要必须与仓库锁定输入一致。

PR 和 main 的 CI 自动编译并上传 `carlife-fullscreen-sw2995` 制品，包含安装用 `.tar.gz`、SHA-256 和构建记录。商店描述引用首个真实运行包；后续只需提高 `manifest.json` 的版本，main 构建通过后便会自动发布版本 Release 并更新商店目录。

## 作者

元宝
