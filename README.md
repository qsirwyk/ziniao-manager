# 紫鸟店铺管理器

Windows x64 桌面程序，使用 WebView2、Go、Wails、Vue 3 和 SQLite，采用 [MIT 许可证](LICENSE)。

[下载 Windows x64 最新版](https://github.com/qsirwyk/ziniao-manager/releases/latest/download/ZiniaoManager.exe) · [历史版本和 SHA-256 校验文件](https://github.com/qsirwyk/ziniao-manager/releases)

每次推送到 `master` 后，GitHub Actions 会自动测试、编译并发布。下载后将 `ZiniaoManager.exe` 放到可写目录运行。管理器会监听所有网卡的 16852 端口，仅在可信网络中使用。

1. 运行 `ZiniaoManager.exe`，在设置中填写企业名称、用户名、密码和紫鸟客户端路径。
2. 保存普通模式下的工作，完全退出普通紫鸟。点击“启动紫鸟”，管理器以 WebDriver 模式启动 E:\SuperBrowser\starter.exe。可以通过环境变量 ZINIAO_CLIENT 指定其他安装路径。已启动 WebDriver 时直接刷新。
3. 双击店铺打开可见窗口。管理器在第一个页面执行 IP 检测，成功后导航到主页。仅复用由本管理器记录并验证过的会话。普通模式的窗口不会自动导入。
4. 点关闭窗口按钮隐藏到托盘。右键托盘退出管理器，保留紫鸟窗口。不要同时运行会终止紫鸟进程的旧脚本。

管理器在 EXE 旁的 `data` 目录保存 sessions.db、webview 和 temp。账号和 API 令牌使用 Windows DPAPI 加密保存在数据库中。升级只覆盖 EXE，保留 data。

换电脑时只需把 EXE 放进可写目录，确保目标机安装紫鸟和 WebView2。首次启动会生成 data，重新填写账号、检查紫鸟路径，并更新调用方的 API 令牌。不要分发个人数据库和缓存。同一台电脑同一用户移动目录时先退出管理器，再移动整个文件夹。

## Python

安装 requests 和 playwright。点击复制令牌，将值放入调用进程的 ZINIAO_TOKEN 环境变量。把 sdk 目录加入 Python 搜索路径。

```python
from ziniao_manager import ZiniaoManager

manager = ZiniaoManager()
print(manager.shops())
with manager.connect("替换为列表中的 ID", open_if_needed=False) as context:
    print([page.title() for page in context.pages])
```

默认 open_if_needed=True 会按需打开窗口。退出上下文时断开 Playwright。调用方自行协调同店铺的业务操作，管理器只串行化打开、切换和关闭请求。

## 本地接口

管理器监听 0.0.0.0:16852，不限制来源 IP。HTTP 和 WebSocket 均要求 `Authorization: Bearer <令牌>`，不接受浏览器 Origin 请求。先在界面同步列表。

局域网 Agent 设置环境变量 `ZINIAO_URL=http://管理器内网IP:16852` 和 `ZINIAO_TOKEN`，Python SDK 会通过 `ws://管理器内网IP:16852/shops/{id}/cdp/ws` 连接已就绪的店铺。调试端口与紫鸟客户端的 16851 仍仅供本机使用。HTTP 和 WS 传输未加密，只在可信内网使用。令牌可控制店铺浏览器，复制完整请求会把密码写入剪贴板。

- GET /health 检查 16851 TCP 连通性
- GET /shops 与 GET /shops/running 读取列表和就绪店铺
- GET /shops/{id}/cdp 获取已验证的 debuggingPort
- POST /shops/{id}/open 打开或复用
- POST /shops/{id}/close 关闭窗口

## 开发

Windows 下使用 Go 1.26、Node 22 和 npm，在 PowerShell 运行 .\build.ps1。脚本先构建前端资源，再执行模拟服务测试和编译。可选的 .tools\go 目录仅用于本地构建，不随程序分发。
