# SW2978 原厂适配输入

2026-12-06（Asia/Shanghai）从用户授权的车机只读提取，沿用仓库 `source/<固件版本>/`
的构建输入结构。软件版本 **2978** 由用户提供；主 HMI 文件名和配套视图 JAR 的内嵌
Maven 版本均为 **H48.6728.13**。车机 `/etc/version` 的值是系统构建时间，不能作为 SW 版本证据。

| 本地文件 | 车机原始路径 | 字节数 |
| --- | --- | ---: |
| `MIBHMI-STD-H48.6728.13-bin.jar` | `/vw/hmi/jar/MIBHMI-STD-H48.6728.13-bin.jar` | 54,293,414 |
| `viewhandler.jar` | `/vw/hmi/Resources/skin1/viewhandler.jar` | 10,079,116 |
| `osgi.jar` | `/vw/hmi/lib/osgi.jar` | 12,062 |

完整 SHA-256、来源路径和校验记录见 [inputs.json](inputs.json)。所有 JAR 均通过：

- 提取前、提取后的车机端 SHA-256 一致，并与本地文件逐一匹配。
- ZIP/JAR 全部条目解压及 CRC 校验，无重复条目。
- `viewhandler.jar` 的 `META-INF/maven/de.vw.mib/VW_CNS3_OI10_Skin/pom.properties`
  中 `version=H48.6728.13`。

`osgi.jar` 与三个仓库 2961、2995、3001 的对应文件逐字节相同，可用于编译接口。
主 HMI 和视图 JAR 与已有版本不同，适配时应使用本目录的配套输入并按摘要识别。

三个 AGL-Apps 仓库共享本目录的原厂 JAR、摘要和适配记录，清单另保留已核验的日夜菜单
class 摘要与原厂状态字段/方法映射。具体插件是否启用 SW2978，以各仓库相应插件的固件
配置、运行清单和测试记录为准；输入同步不自动添加任何插件兼容声明，实车验证仍需单独完成。
原厂二进制并非可编辑源码，权利归原权利人，项目许可证仅覆盖自编源码。
JAR 沿用根目录 `.gitattributes` 的 Git LFS 规则。

提取过程未修改车机 HMI、安装插件或重启进程。本目录不包含设备身份、凭据或私有配置。
