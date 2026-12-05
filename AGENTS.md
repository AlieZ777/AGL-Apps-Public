# 插件提交规则

- 新增 `plugins/<id>/` 插件时，必须在同一次提交中更新根目录 `catalog.tsv`，并提供对应的 `plugins/<id>/plugin.json`；不能只提交源码或 CI 构建附件。
- 目录为七列 TSV，ID、已发布版本及支持固件须与下载描述和运行包一致。进程插件须引用真实可下载的固定提交及 SHA-256，并核对 Release 附件；禁止占位 URL、摘要或附件 ID。
- 新增进程插件须接入 CI 自动打包和发布流程，后续提升运行清单版本即可构建、发布并更新商店描述。
- 提交前运行 `python3 tools/plugin-release.py check-catalog`、`python3 -B tools/test-plugin-release.py` 和适用的插件测试；提交后确认远端目录及下载有效。
- 设备凭据、已绑定设备身份和台架私有配置不提交。
- 界面以1920×860全屏、240像素原车侧栏和1680×860内容区为设计坐标