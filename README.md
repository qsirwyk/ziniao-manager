# 紫鸟店铺管理器

Windows x64 桌面程序，使用 WebView2、Go、Wails、Vue 3 和 SQLite。

1. 双击 ZiniaoManager.exe。在设置中填写紫鸟企业名称、用户名和密码。凭据写入当前 Windows 用户的凭据管理器。
2. 保存普通模式下的工作，完全退出普通紫鸟。点击“启动紫鸟”，管理器以 WebDriver 模式启动 E:\SuperBrowser\starter.exe。可以通过环境变量 ZINIAO_CLIENT 指定其他安装路径。已启动 WebDriver 时直接刷新。
3. 双击店铺打开可见窗口。管理器在第一个页面执行 IP 检测，成功后导航到主页。仅复用由本管理器记录并验证过的会话。普通模式的窗口不会自动导入。
4. 点关闭窗口按钮隐藏到托盘。右键托盘退出管理器，保留紫鸟窗口。不要同时运行会终止紫鸟进程的旧脚本。

会话数据库位于 %LOCALAPPDATA%\ZiniaoManager\sessions.db。账号与 API 令牌分别存放在 Windows 凭据管理器的 ZiniaoManager/Account 与 ZiniaoManager/API。只在可信本机环境使用，避免向他人泄露令牌及 CDP 端口。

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

http://127.0.0.1:16852 使用 Authorization: Bearer <令牌>，不接受浏览器 Origin 请求。先在界面同步列表。

- GET /health 检查 16851 TCP 连通性
- GET /shops 与 GET /shops/running 读取列表和就绪店铺
- GET /shops/{id}/cdp 获取已验证的 debuggingPort
- POST /shops/{id}/open 打开或复用
- POST /shops/{id}/close 关闭窗口

## 开发

Windows 下使用 Go 1.26、Node 22 和 npm，在 PowerShell 运行 .\build.ps1。脚本先构建前端资源，再执行模拟服务测试和编译。可选的 .tools\go 目录仅用于本地构建，不随程序分发。
