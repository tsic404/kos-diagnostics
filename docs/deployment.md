# kos-diagnostics 部署前置与观察

本页只写本应用的部署前置、宿主读取器与观察。E5 共通的包投递、组件创建、激活确认与清理只由 kosd 维护，唯一公开操作入口是 [kosd「扩展装载」](https://github.com/tsic404/kosd/blob/main/README.md#扩展装载)；本页不复述这些步骤。

## 应用前置

- 制品：`make pack` 输出 `dist/kos-diagnostics.tar` 与 `.digest`，摘要 `sha256:11a037534c032f514ca907f494a9f6eaddcb943c7239f58c0e94dc36f909cb50`（2026-12-11 本机打包器输出，供核对制品）。
- 依赖与适用版本：kosd 控制面诊断链与诊断包服务；控制面已内置本产品读取器；目标框架范围 `>=1.1 <2.0`。
- 数据：仅当前会话可见的合成应用与合成敏感值；无可见异常时页面给出空态。
- 授权与环境：按 kosd 指南核对隔离测试集群、控制面、包目录、组件与包权限、测试账号；本页不另写共通操作指南。

## 宿主读取器

当前 kosd 构建已内置本产品读取器：`pkg/panel` 按产品标识 `kos-diagnostics` 注册 `pages.Readings` 到 `pages.Router`，无需人工接线。宿主注入时使用 `Product{Dynamic, Environment, Now}`（或 `NewReader`）：`Dynamic` 是控制面集群客户端，`Environment` 是诊断链报告的扩展状态，`Now` 是读取时钟。读取器只解析服务端条目，条目引用的产品没有接入时按 `CapabilityMissing` 拒绝，不给编造值。页面是否存在只由激活声明经 `PageFor` 决定；产品不自带后端、不持有凭据，读取按调用者会话裁剪可见对象（`KOSD-C-59`）。

## 观察与导出（未验证）

- 同会话读取路径：在已登录桌面的同源会话中请求 `GET /api/v1/diagnostics/{namespace}/{name}/bundle`，只对当前会话可见的合成应用执行；控制面以 `Content-Disposition: attachment; filename="diagnostic-bundle-{name}.json"` 返回命名附件。
- `POST /api/v1/diagnostics/bundles` 需要 JSON `{"namespace":"...","name":"..."}` 与同一会话授权；当前桌面动作不带请求体，因此桌面按钮不能完成导出。
- 脱敏判据：附件内能认出对应应用与 `evidence` 段；不含日志内容、凭据或敏感参数。用合成分辨值（例如一个合成口令字符串）验证它不出现在结果中；证据不附真实凭据或生产数据。
- 一段证据读取失败时，其他证据与返回入口仍可用；无权身份不获取不应见的内容。
- 贡献退场（停用或卸载后页面与导出动作撤下）由 kosd 指南的恢复与清理负责；本页只陈述预期可观察结果。

**未验证**：以上装载、页面观察与导出未在本环境执行。缺前置：已授权的隔离测试集群（kosd 控制面与桌面）、控制面读取包目录与创建 `SystemComponent` 的权限、可登录账号、控制面诊断服务、仅当前会话可见的合成应用与合成敏感值。本环境只有 `kubectl` 而无集群上下文；不以测试用内存 API server、夹具或单测代替该终点。
