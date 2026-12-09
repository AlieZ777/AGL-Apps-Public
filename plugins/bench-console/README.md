# 控制台（bench-console）

在原厂应用网格中加入「控制台」入口，用 USB 键盘执行 shell 命令并查看回显。运行时通过 Java Attach 和 CIO 注入，停止插件后移除图标与页面，不修改原厂文件。

作者 Kingman，上游为 [icas3-console](https://github.com/xiabinbin1225-king/icas3-console)，自编代码采用 [MIT 许可证](LICENSE)。导入的固定提交和源码摘要记录在 [UPSTREAM.json](UPSTREAM.json)，仅支持 SW3001 / HMI HCN1.1.153。作者已验证菜单、页面、键盘输入和命令执行；本仓库 CI 检查编译、打包及受管入口，更新后的安装包仍需实车确认。

安装后手动启动插件，进入应用网格 →「控制台」。默认关闭自启；确认运行正常后可在 BetterMEB 中开启。页面为行式终端，不支持 `vim`、`top` 等交互程序。

## 从源码构建

需要 JDK 21，以及仓库中固定摘要的 SW3001 HMI、ViewHandler、OSGi 输入：

```sh
git lfs pull --include='source/3001/*.jar'
python3 -B plugins/bench-console/build.py --inputs source --jdk "$JAVA_HOME" --output build/bench-console
python3 -B plugins/bench-console/verify_package.py build/bench-console/bench-console-*.tar.gz
AGL_FIRMWARE_ROOT="$PWD/source" python3 -B -m unittest discover -s plugins/bench-console/tests -v
```

构建器先核对固件摘要，再以 Java 8 目标编译自编 Agent 和 Launcher；安装包不包含厂商 JAR、源码或商店下载描述。构建记录包含固件、源码和 JAR 摘要，压缩包同时提供 SHA-256 校验文件。

[插件 CI](../../.github/workflows/plugin-release.yml)运行测试、编译和安装包核验，并保存 Actions 制品。全部插件检查通过后，`main` 发布任务自动发布 Release、固定包提交并更新商店目录；后续只需提升 `manifest.json` 版本。

## 停止与回退

在 BetterMEB 停止插件，确认 `$PLUGIN_TMP_DIR/cleanup.status` 为 `CLEAN` 后再卸载或更换版本。清理失败时会记录 `FAILED`，可检查 `/tmp/bench-console-attach.log` 后重试；重启 HMI 会清除运行时注入。

1.0.2 保留为上游已发布的基线包。1.0.3 接入源码 CI，修正 Launcher 类名，默认关闭自启，并加入完整的构建与包校验记录。
