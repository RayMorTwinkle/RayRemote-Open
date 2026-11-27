<div align="center">

# 🪟 RayRemote-Open

**把一扇窗，带进浏览器。**<br>
你选窗口，你来批准；另一端打开浏览器，就能一起看、一起协作。

[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white)](go.mod)
[![WebRTC](https://img.shields.io/badge/WebRTC-%E6%B5%8F%E8%A7%88%E5%99%A8%E8%BF%9E%E6%8E%A5-7B61FF?style=for-the-badge&logo=webrtc&logoColor=white)](docs/protocol.md)
[![MIT License](https://img.shields.io/badge/License-MIT-32C48D?style=for-the-badge)](LICENSE)
[![GitHub Pages](https://img.shields.io/badge/GitHub%20Pages-%E5%9C%A8%E7%BA%BF%E4%BD%93%E9%AA%8C-218BFF?style=for-the-badge&logo=github&logoColor=white)](https://raymortwinkle.github.io/RayRemote-Open/)
[![中文宣传片](https://img.shields.io/badge/%E4%B8%AD%E6%96%87-%E5%AE%A3%E4%BC%A0%E7%89%87-FF6B8A?style=for-the-badge&logo=youtube&logoColor=white)](https://raymortwinkle.github.io/RayRemote-Open/media/promo.mp4)
[![Star](https://img.shields.io/badge/GitHub-%E7%82%B9%E4%B8%AA%20Star-FFB84D?style=for-the-badge&logo=github&logoColor=white)](https://github.com/RayMorTwinkle/RayRemote-Open)

[✨ 在线交互体验站](https://raymortwinkle.github.io/RayRemote-Open/) · [🎬 观看中文宣传片](https://raymortwinkle.github.io/RayRemote-Open/media/promo.mp4) · [🚀 3 分钟上手](#-3-分钟本地跑起来) · [📊 实测对比](#-实测改善before-vs-after) · [🏗️ 核心架构](#️-工作原理)

</div>

<div align="center">

<a href="https://raymortwinkle.github.io/RayRemote-Open/media/promo.mp4"><img src="docs/media/showcase-1.png" alt="RayRemote-Open 中文宣传片封面：把一扇窗带进浏览器" width="100%"></a>

**▶ 点击封面，观看中文宣传片**　·　[✨ 打开在线交互体验站](https://raymortwinkle.github.io/RayRemote-Open/)

<video src="https://raymortwinkle.github.io/RayRemote-Open/media/promo.mp4" controls width="100%" poster="docs/media/showcase-1.png"></video>

<sub>如果当前页面不支持内嵌视频，请使用上方封面或 <a href="https://raymortwinkle.github.io/RayRemote-Open/media/promo.mp4">视频直链</a>播放；也可以查看<a href="docs/media/promo.mp4">仓库中的视频文件</a>。</sub>

</div>

<table>
<tr>
<td width="50%" align="center"><img src="docs/media/showcase-2.png" alt="原生版窗口预览索引评测的宣传片画面"><br><strong>📊 窗口预览，少走弯路</strong><br><sub>原生版评测动画中的计数过程；最终结果见下方表格。</sub></td>
<td width="50%" align="center"><img src="docs/media/showcase-3.png" alt="RayRemote-Open 开源项目宣传画面"><br><strong>🪟 下一扇窗口，由你来选</strong><br><sub>开源、可探索，也欢迎你参与。</sub></td>
</tr>
</table>

## 💡 为什么做它？

想给朋友看一个窗口，或者一起在画面上指指点点，却不想把整个桌面都交出去？🪟 RayRemote-Open 让主机选择分享范围，并在每次会话前亲自批准访客。浏览器里的共享白板、窗口画面和按需授权的工具，让协作从一扇窗开始。🤝

## ✨ 核心亮点

- 🖼️ **只分享选中的窗口**：通过浏览器的分享选择器选择应用窗口；选择标签页或整个屏幕会被拒绝。
- 📌 **在白板上一起说清楚**：访客点击画面放置标记、发送文字便签，主机白板同步更新。
- 🔑 **每次会话由主机点头**：主机与访客使用不同的邀请链接，访客申请后须由主机批准；结束后再次进入需要重新批准。
- 🧩 **按需操作原生控件**：主机预先绑定指定窗口，访客可检查冻结画面并操作受支持的控件；画面变化时旧操作会被拒绝。
- ⌨️ **终端需要单独授权**：启动时启用终端，并在当次会话中明确授予权限后，访客才能使用主机的真实 shell。
- 🌱 **轻量启动**：Go 服务负责本地认证与信令；本地体验无需账号、安装程序、公共信令服务或前端构建。

## 🏗️ 工作原理

```mermaid
flowchart LR
    H[主机浏览器] <-->|认证与会话批准| S[本地 Go 服务]
    V[访客浏览器] <-->|邀请与信令| S
    H -->|WebRTC 视频| V
    V <-->|WebRTC 白板交互与终端数据| H
    S <-->|可选：PTY / ConPTY| T[主机 shell]
    S <-->|可选：绑定窗口| W[原生窗口助手]
    W -->|窗口画面| H
```

主机和访客分别认证；一个房间容纳一位主机和一位访客。视频由浏览器编码并通过 WebRTC 传输，终端与原生窗口能力都需要主机显式开启和授权。更详细的消息与边界见[协议文档](docs/protocol.md)。

<details>
<summary><strong>🔍 原生控制、跨设备与验证边界</strong></summary>

- **原生控件**：macOS 助手需要 macOS 14 或更新版本、Apple 命令行开发工具以及屏幕录制和辅助功能权限；支持对绑定窗口中可明确识别的按钮、复选框和单选按钮执行 AXPress。[Windows 助手](native/windows/README.md)需要交互式桌面及对应 .NET 环境，支持的控件取决于 UI Automation 和应用本身；部分 GPU 窗口可能无法正常捕获。
- **终端**：访客操作的 shell 具有启动服务的用户权限，请只授予可信的访客。
- **跨设备**：使用 `-listen` 绑定可访问的具体 IP 或主机名，并通过 `-cert`、`-key` 提供匹配且受信任的 TLS 证书和密钥；双方还需要可直连的 ICE 路径。
- **当前验收范围**：公开版已验证双浏览器白板及本地 PTY 等功能；macOS 原生操作受测试环境权限限制，Windows 原生桌面运行及跨设备局域网连接仍需实机验证。游戏、任意原生键盘输入、全局指针控制和自动启动代理不在当前范围内。详见[验证记录](docs/verification.md)。

macOS 上可在仓库根目录构建助手，并从列表中选择窗口 ID：

```sh
mkdir -p bin
swiftc -O native/macos/main.swift -o bin/ray-window
./bin/ray-window list
# 将 WINDOW_ID 替换为列表中的窗口 ID
go run . -window-helper ./bin/ray-window -window-id WINDOW_ID
```

</details>

## 📊 实测改善（Before vs After）

下面是 **RayRemote 原生版**的重构对比，帮助你看见一次具体优化的效果。独立开源版采用不同的信令服务，**这些数字不是对开源版整体性能的测量**。

| 原生版测试项目 | Before | After | 测量内容 |
|:---|---:|---:|:---|
| 512 个合成窗口预览 | 131,328 | **512** | 一批列表与更新中的元数据 ID 读取次数 |
| 128 帧检查 | 866,911 | **33,441** | 每次操作分配字节数，B/op |
| 截断输入被错误接受 | 5 / 5 | **0 / 5** | 五种固定截断样本 |
| CLI 退出码符合预期 | 5 / 10 | **10 / 10** | 两个有效及八个异常输入 |

<details>
<summary><strong>📐 查看测试口径与反例</strong></summary>

窗口预览使用合成数据，512 个更新在两次运行中均已应用；帧检查的字节数是五次 Go 基准样本的中位数。这些测试使用共享机器、合成数据及顺序运行，不能推断广域网延迟、真实桌面交互时间、编码帧率或生产环境尾延迟。并非所有计时都变快：128 窗口批次的中位数从 0.4258 ms 增至 1.3384 ms。完整工作负载、版本、样本与其他反例见[评测报告](docs/evals/results.md)；复现原生服务的指定版本需要访问相应源码。公开版的功能验证另见[验证记录](docs/verification.md)。

</details>

## 🚀 3 分钟本地跑起来

准备好 **Go 1.23 或更新版本**，以及支持 WebRTC 和 canvas 捕获的两个最新版桌面浏览器或标签页。首次构建会下载固定版本的 Go 依赖。

```sh
git clone https://github.com/RayMorTwinkle/RayRemote-Open.git
cd RayRemote-Open
go run .
```

1. 在分享窗口的电脑上打开终端打印的 **Host** 链接；在另一个标签页打开 **Viewer** 链接。
2. 访客点击 **Request a session**；主机保留 **Interactive whiteboard**，点击 **Approve viewer**。
3. 在访客端点击画面、发送便签，看看主机白板的变化。点击 **End session** 结束会话。

邀请链接只显示在启动终端中，主机和访客使用不同的随机密钥：**Host 链接留在主机，只把 Viewer 链接分享给访客**。刷新页面后重新打开打印的邀请链接；重启服务会更换两把密钥。

想尝试窗口分享？在主机批准时选择 **Choose an app window**，再通过浏览器选择应用窗口。想尝试终端？使用 `go run . -terminal` 启动，并在会话批准表单中单独授予 shell 权限。

## 📚 延伸阅读 & 许可

- ✨ [在线交互体验站](https://raymortwinkle.github.io/RayRemote-Open/) · 🎬 [中文宣传片](https://raymortwinkle.github.io/RayRemote-Open/media/promo.mp4)
- 📊 [原生版评测报告与原始数据](docs/evals/results.md) · 🧪 [开源版验证记录](docs/verification.md) · 🏗️ [通信协议](docs/protocol.md)
- 🪟 [Windows 原生窗口助手指南](native/windows/README.md) · 👋 [Ray 的个人主页](https://raymor.top)
- 📜 本项目采用 [MIT License](LICENSE)；内置浏览器终端来自 `@xterm/xterm@5.5.0`，其[上游许可](web/vendor/LICENSE-xterm.txt)随仓库提供。

<div align="center">

如果这个项目让你想到了下一次协作，欢迎点一颗 ⭐ **Star**，也欢迎一起探索。

</div>
