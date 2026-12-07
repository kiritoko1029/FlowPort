# FlowPort

<img src="assets/flowport.png" width="88" height="88" alt="FlowPort">

用 Viva 编写的桌面应用，通过本机 HTTP CONNECT 或 SOCKS5 代理转发指定应用的新连接。默认规则匹配 LM Studio，默认上游是 Clash 的 `127.0.0.1:7890`。支持 Windows x64 和 Apple Silicon。

## 使用

在 [GitHub Releases](https://github.com/kiritoko1029/FlowPort/releases/latest) 下载 Windows x64 的 Setup.exe 或 Apple Silicon 的 .pkg。macOS 需要 14.0 或更高版本。

1. 保持 Clash 运行，在 FlowPort 填写 Clash 的本地代理地址。HTTP 代理填写完整地址，例如 `http://127.0.0.1:7890`。SOCKS5 可填写 `socks5://127.0.0.1:7891` 或仅填写 IP 和端口。
2. 点 **选择运行中的进程**，直接点选列表中的应用，也可输入名称筛选。默认的 **按名称** 会合并同名实例，并将选中的名称用于名称片段匹配。切换到 **按 PID** 可以只选一个实例。应用刚启动时可点 **刷新**。
3. 点击 **测试上游** 检查访问 Hugging Face 的 HTTPS 连接。再点 **启动代理**。Windows 会请求管理员许可加载 WinDivert 驱动。Mac 会安装上游的 Mitmproxy Redirector 并请求允许网络扩展。
4. 在 LM Studio 暂停并继续原下载。FlowPort 的 **累计** 和 **接收** 数值会随新连接更新。停止规则前可先暂停下载，避免中断活跃传输。

停止或关闭窗口会结束该次转发。Windows 设置保存在用户配置目录的 FlowPort 子目录，macOS 保存在 ~/Library/Application Support/FlowPort。

## 范围

每次启用一条规则。HTTP CONNECT 支持 TCP，包括 LM Studio 的 HTTPS 下载。该模式会关闭目标进程的外部 UDP 连接。SOCKS5 模式支持 TCP 和 UDP，UDP 需要上游支持 UDP ASSOCIATE。回环流量保留本地访问。TLS 握手和证书验证由原应用完成。Windows 通常提供已解析的目标 IP，所以本机 DNS 结果会影响连接。系统级 DNS 服务发出的请求属于该服务的进程。

## 从源码构建

使用 Go 1.26 或更高版本、Python 3.12 到 3.14。Apple Silicon 上使用原生 arm64 工具链和 Xcode Command Line Tools。在源码目录执行对应的命令。

Windows PowerShell

```powershell
python -m venv .build-env
.\.build-env\Scripts\python -m pip install mitmproxy_rs==0.12.16 pyinstaller==6.22.3
.\.build-env\Scripts\python build.py
```

macOS Terminal

```sh
python3 -m venv .build-env
.build-env/bin/python -m pip install mitmproxy_rs==0.12.16 pyinstaller==6.22.3
.build-env/bin/python build.py
```

构建产物在 build 目录。首次启用规则时由系统处理网络权限。主程序使用 Viva v0.6.12，转发层使用 mitmproxy_rs v0.12.16 的本地重定向 API。许可证在 licenses 目录。

## 发布安装包

GitHub Actions 的 **Build installers** 可手动构建两个平台。推送与 Info.plist 版本一致的标签（例如 `v0.3.0`）后，工作流会测试、构建、安装验证，并将两个安装包和 SHA256SUMS.txt 上传到对应 Release。
