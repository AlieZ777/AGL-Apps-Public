# 实现结构

项目只有一条 Attach 构建链和一个车机入口。车机执行 `daynight-patch`，开发机执行
`python3 attach/build.py --version 2995 --jdk ... --output ...`。

## 单一版本配置

`source/<版本>/inputs.json` 同时提供：

- 三个构建输入 JAR 的文件名和 SHA-256。
- 目标视图类的名称、摘要、角色和布局分组。
- AUTO 可见性的字节位置及预期指令。
- 三个下拉控件的固定索引、名称、原尺寸、目标尺寸和字节码位置。
- 日夜属性编号、属性读取次数和行对应的模式值。

构建时验证该清单，生成 Agent 的校验资源和 `GeometryRules`。已创建控件的运行时修改读取
同一份配置。增加版本需要对应清单和适配验证。

## 构建流程

1. 校验所选版本的三个 JAR 和目标 class 摘要。
2. 从原 JAR 读取目标 class，记录校验摘要。
3. 编译菜单适配器、主题控制与渐变 helper，生成几何规则并一起编译为 Java 8。
4. 为已校验的系统目标生成有效值过滤调用，编译 Agent，打包原 class 摘要、增强定义、固件摘要和 helper 摘要。
5. 用 Go 交叉编译 Linux ARM64 客户端，将两个临时 JAR 嵌入单文件补丁。
6. 输出 `daynight-patch` 与 `build.json`，删除构建临时目录。

Python 负责构建编排，JDK 编译辅助类，Go 提供车机可执行入口。

## 运行时加载和回退

客户端定位唯一的 HMI JVM，在目标 `/tmp` 释放内嵌文件，通过 HotSpot Attach 加载
`agentmain`。Agent 根据内嵌的版本配置校验原 JAR、原 class 与 class loader，加载辅助类，
对原厂 `AslTargetSystemGeneral` 请求类重转换，再在原 UI dispatcher 中更新控件与数据接口。
系统目标的 `Oq(int)` 在保存请求模式之后、分发有效值之前调用源过滤器。`Or(int)` 在保存地图
偏好后过滤地图有效值。两者保留原厂持久化、原始传感器输入与后续通知代码。

`PatchSession` 区分 ORIGINAL、INSTALLING、INSTALLED、RESTORING、RECOVERY_REQUIRED。
回退失败时保留恢复责任供 remove 重试。未开始的 UI 请求可取消；
已开始的修改等待结果后再返回。

卸载在 ASL 线程撤销源过滤器，并依次执行 `Oq(jIB)` 与 `Or(jID)` 分发最新原厂状态，然后恢复
原始内存定义、控件几何、数据接口和根界面绘制对象。helper 类与原生 Attach 库可能保留
到 JVM 退出。默认报告和临时 JAR 在读取结果后清理，锁文件留在 `/tmp` 供串行操作复用。

## 菜单状态

唯一菜单实现为 `attach/java/DayNightSelection.java`。保存模式通过原 ASL API 异步读取，
结果回到 UI 线程；绘制函数不等待同步持久化。明确点击后有限次读回，必要时最多补发一次
原厂设置请求，修复 AUTO 与实际主题相同时切不回手动的问题。

epoch、请求序号和点击标识用于拒绝过期结果；卸载或新请求后，旧回调不再设置模式。
AUTO 的实际主题使用原厂日夜输入。

## 主题控制与实时配置

`SystemTheme` 在原厂 ASL 线程处理源端有效值。系统 AUTO 冷却发生在
`updateDayNightValue`、`updateDayNightMode` 和 HAS 的分发之前。地图 AUTO 与系统 AUTO
共用已批准主题，手动地图偏好透传。系统请求模式、地图偏好和原始传感器值均由原厂维护。

`ThemeController` 订阅已经提交的原厂皮肤通知并驱动渐变。原皮肤服务及其订阅者保留原厂连接。
动画完成时通过带代次的回调通知源端开始冷却，过期动画回调无法修改新切换。
冷却到期或配置缩短时，ASL 线程重跑原厂系统和地图分发，所有订阅者收到统一有效值。

`ThemeTransition` 包装根 Screen 的 UI，在原厂同一 UI 线程实时绘制日间与夜间状态，使用离屏纹理
与缓入缓出曲线混合。绘制期间保留纹理引用，完成后释放资源并恢复图形状态。视图、控件显隐或
原生显示图层变化时提前结束渐变。渲染能力不足时即时提交主题，冷却仍按切换完成时间计算。

BetterMEB 使用 `transition-ms` 和 `cooldown-minutes` 保存设置。管理器每秒检查配置，变更后通过
`configure` Attach 请求将已校验的数值传入 UI 线程。渐变时长用于下一次切换，冷却时间立即重算。
停止会撤销计时器与主题包装，epoch 和请求序号使旧 ASL、动画与计时回调失效。
