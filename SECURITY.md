# 安全策略

## 支持范围

只为最新版本提供安全修复。npm 安装的用户先运行 `npm update -g @hongmengchen/harness-terminal`，独立二进制用户可运行 `hmck upgrade hmck`。

## 报告问题

请通过 GitHub 的私密渠道报告，不要开公开 issue：

https://github.com/hongmengchen/harness-terminal/security/advisories/new

报告里请写清版本（`hmck version`）、系统/终端、复现步骤和影响。**不要粘贴真实 token、配置文件、公司内部仓库地址或用户名**；用 `owner/repo`、`git.example.com`、`alice` 这类假值代替。

这是个人项目，会在力所能及的范围内尽快回复，通常不超过 7 天。

## 程序的安全边界

- 自有工具从官方 npm 包获取，校验 SHA-512；其他工具使用其配置的发布渠道，不执行发布包里的安装脚本
- 下载先落到缓存目录，校验通过后再原子替换；失败不会动原文件
- 内置工具的下载地址固定为公开仓库；`hmck add` 加的自定义工具会按你填的 `owner/repo` 下载，添加前请自行确认来源
- 没有遥测；自动下载/安装开关只在你手动打开后生效
