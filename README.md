<h1 align="center">
  <img src="resources/icon.png" width="56" height="56" alt="" align="center">&nbsp;Finallyshell (Command &amp; Output Color Edition)
</h1>

<p align="center">
  基于 <a href="https://github.com/TooonyChen/finallyshell">TooonyChen/finallyshell</a> 的定制版本，专注于在 SSH 终端中通过独立配色清晰区分<strong>输入的命令</strong>与<strong>命令响应输出</strong>，方便快速定位与复制输出内容。
</p>

<p align="center">
  <b>简体中文</b> · <a href="README.zh-CN.md">中文说明</a> · 基于 Go + MyGo + libghostty-vt
</p>

<p align="center">
  <img src="docs/screenshots/command-output-colors.jpg" alt="命令与输出独立配色效果预览">
</p>

## 本版本特色

- **命令与输出独立自定义配色**
  - 在 **选项 › 终端 › 配色** 中开启 **区分命令与输出颜色**，可分别为「输入的命令」和「普通响应内容」选择快捷色块或自定义 `#rrggbb` 十六进制色值。
  - 修改即时生效到所有已打开的 SSH 终端会话，设置页下方提供实时对比预览，支持随配置云同步。
- **开箱即用，无需改动服务器**
  - 优先识别 **OSC 133** 语义提示符，普通 Linux/macOS/Windows 服务器自动启用轻量启发式提示符识别，连接即生效。
- **不破坏原有色彩与全屏应用**
  - 程序自身的 ANSI 彩色输出（如 `ls --color`、`WARN`/`ERROR`）保持原样，仅对默认前景色做命令/输出区分。
  - 进入 `vim`、`htop`、`less` 等全屏应用（Alternate Screen）时自动暂停染色。

## 快速使用

1. 启动应用，打开 **选项 › 终端 › 配色**。
2. 勾选 **区分命令与输出颜色**。
3. 分别选择或输入 **命令颜色**（默认 `#ffd166`）和 **输出颜色**（默认 `#a9b1d6`）。

## 从源码构建

需要 Go 1.27+：

```bash
# 直接运行
go run .

# 打包 Windows 便携版（产物在 dist/windows-amd64/）
go tool mygo build -platform windows/amd64 -skip-installer -o dist
```

## 致谢与许可

- 原项目：[TooonyChen/finallyshell](https://github.com/TooonyChen/finallyshell)（继承其 SSH 连接管理、SFTP 文件面板、服务器监控、分屏与快捷命令等全部原生功能）
- 许可证：沿用原仓库 [LICENSE](LICENSE)（PolyForm Noncommercial）
