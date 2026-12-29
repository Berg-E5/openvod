# OpenVOD 插件开发手册（Goja JS 沙箱规范）

OpenVOD 采用内置 **Goja JavaScript 沙箱** 运行社区插件，跨平台免编译、支持后台 `.zip` 热上传与热启停，并通过声明式权限清单与超时熔断机制杜绝盗版插件后门。

## 1. 标准目录与 `plugin.json`

```text
my-plugin/
├── plugin.json
└── main.js
```

```json
{
  "id": "my-plugin",
  "name": "我的示例插件",
  "version": "1.0.0",
  "runtime": "goja_js",
  "entry": "main.js",
  "hooks": ["play.before_resolve", "video.after_publish", "transcode.completed"],
  "permissions": {
    "http_allowlist": ["api.example.com"],
    "kv_storage": true,
    "max_exec_ms": 1500
  }
}
```

## 2. 沙箱内置 API (`openvod`)

| API | 说明 |
| :--- | :--- |
| `openvod.on(hookName, fn)` | 注册生命周期 Hook 回调，返回值对象可覆盖上游上下文 |
| `openvod.config()` | 读取站长在后台保存的插件 JSON 配置 |
| `openvod.kv.get(k)` / `set(k, v)` / `del(k)` | 读写当前插件专属隔离的 `plugin_kv` 持久化存储 |
| `openvod.http.get(url, opts)` / `post(url, opts)` | 发起受 `http_allowlist` 白名单与 SSRF 防护校验的 HTTP 请求 |
| `openvod.log.info(msg)` / `warn(msg)` | 写入带 `plugin_id` 标识的结构化服务日志 |

## 3. 安全限制

- 无操作系统文件、环境变量或子进程访问能力。
- 每次 Hook 执行超过 `max_exec_ms` 将被 Goja VM 强制中断，不会阻塞或拖垮主站点。
- 未列入 `http_allowlist` 或解析到内网 IP 的外发请求会被自动拒绝。
