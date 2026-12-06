# 版本化固件构建输入 / Versioned firmware build inputs

三个 AGL-Apps 仓库共享同一份 `source/`：原厂 JAR 通过 Git LFS 管理，输入摘要和适配记录随源码版本化。

| 软件版本 | HMI 版本 | 目录 |
| --- | --- | --- |
| 2961 | H48.6223.14 | `2961/` |
| 2978 | H48.6728.13 | `2978/` |
| 2995 | HCN1.1.134 | `2995/` |
| 2995 | HCN1.1.157 | `2995/hcn157/` |
| 3001 | HCN1.1.153 | `3001/` |

每套输入包括 `inputs.json`、主 HMI JAR、`viewhandler.jar` 和 `osgi.jar`，共 15 个 JAR。
HCN1.1.157 是 SW2995 的 HMI 变体，不是新的软件版本；其 OSGi 仅复用基础 SW2995 的编译接口，来源在清单中单独注明。

`inputs.json` 的 `files` 记录实际路径和 SHA-256；`patch`、`runtime_source_sha256`、`runtime_symbols` 等字段保留已经核验的菜单类、字节码和原厂符号映射，供需要它们的构建器使用。2961 与 2978 使用各自的 H48 映射，不能直接套用 HCN 字段名或字节偏移。

这里归档的是构建与适配输入。三个仓库各自的插件支持范围，以对应插件的运行清单、固件配置、源码测试和发布包为准；同步 JAR 与配置不自动扩展任何插件的兼容声明，也不代表完成实车验证。界面插件只有对应真实固件输入和适配检查通过后才可声明具体版本，不使用 `*` 代替未知固件适配。

2961 的主 HMI 与 OSGi 最初由用户提供，视图 JAR 于 2026-12-05 补充，内嵌版本同为 H48.6223.14。
2978 于 2026-12-06 从用户授权车机只读提取，主 HMI 和视图 JAR 的内嵌版本为 H48.6728.13；SW2978 由用户提供，`/etc/version` 仅是系统构建时间。原始路径、大小、采集校验见 `2978/inputs.json` 和 `2978/README.md`。
3001 三个 JAR 由用户提供。所有配置中的文件摘要、菜单 class 摘要均须对照实际 JAR 核验，OSGi 相同摘要不等于主 HMI 或视图相同。

```sh
git lfs pull --include='source/**/*.jar'
```

原厂 JAR 只用于编译、摘要识别和静态检查，不随插件运行包分发。原厂二进制权利归原权利人，仓库许可证仅覆盖自编源码。此目录不记录设备凭据、连接地址或已绑定设备身份。

The three AGL-Apps repositories share these exact firmware inputs. Each profile pins its own HMI, view and OSGi SHA-256; SW2995/HCN1.1.157 remains a distinct HMI variant. File/class digests and symbol mappings are build evidence, not a blanket plugin compatibility or vehicle-validation claim. OEM binaries are build-only Git LFS inputs and must not be included in runtime packages.
