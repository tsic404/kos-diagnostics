# kos-diagnostics 参考

本页承载从根 README 移出的模块、页面与扩展包细节。读者入口与最短示例留在 [根 README](../README.md)；装载步骤见 [deployment.md](deployment.md)。

## 模块

| 模块 | 职责 | 契约 |
|---|---|---|
| `declaration.go` | 页面、展示项与导出动作的声明；贡献随组件就绪激活、停用撤销 | `DIAG-C-1`、`KOSD-C-18`、`KOSD-C-28` |
| `readings.go` | 条目读取的分派与可见性 | `KOSD-C-53`、`KOSD-C-59` |
| `health.go` | 降级原因与建议动作（计算源：健康与条件的聚合，应用另取证据链结论） | `DIAG-C-1`、`KOSD-C-53` |
| `blocked.go` | 卸载卡住与阻塞对象（对象源：应用阶段、阻塞清单与卷的阻塞条件） | `DIAG-C-1`、`KOSD-C-33`、`KOSD-C-38` |
| `evidence.go` | 各段证据与事实/推断区分 | `DIAG-C-1`、`KOSD-C-26` |
| `export.go` | 诊断包导出入口与导出目标 | `DIAG-C-1`、`KOSD-C-12`、`KOSD-C-26` |
| `manifest.go` | 同一份声明生成的 kos-sdk 清单：`KOSD-C-18` 的封闭字段集合 | `SDK-C-3` |
| `package.go` | 经 kos-sdk 打包：清单、UI 资产与包摘要 | `SDK-C-4`、`KOSD-C-17` |
| `cmd/kos-diagnostics-pack/` | 打包入口：写出扩展包与摘要 | `KOSD-C-17`、`SDK-C-4` |

模块不持有状态：证据与诊断包读时生成，不落库。

## 页面

| 展示项 | 来源类型 | 内容 |
|---|---|---|
| 降级原因与建议动作 | 计算源 | 聚合规则与判定过的对象 |
| 卸载卡住与阻塞对象 | 对象源 | 卡住的应用与阻塞清单中的对象 |
| 各段证据 | 对象源 | 引用链逐段证据，扩展段按声明段位插入 |
| 诊断包导出 | 计算源 | 可导出的应用；动作 `POST /api/v1/diagnostics/bundles` |

页面只读：非导出项各自声明只读原因，页面唯一动作是导出；导出读时生成，不写对象。导出入口随组件启停出现与消失。

## 扩展包

扩展包是系统组件的安装输入：`SystemComponent.spec.package` 引用工件并按摘要校验，安装路径不认产品名（`KOSD-C-17`）。第一方与第三方共用 kos-sdk 的打包路径，同一输入产出同一结构（`SDK-C-4`）。

| 条目 | 内容 |
|---|---|
| `manifest.json` | `Declaration()` 渲染的清单，字段集合等于 `KOSD-C-18` 的封闭集合；不新增字段，缺项不补默认值 |
| `assets/<path>` | 清单声明的 UI 资产；本产品不声明 UI 资产，因此裸包没有这一项 |
| `digest` | 覆盖清单与全部 UI 资产的 `sha256:<hex>` 摘要 |

声明不带 UI 资产，所以不提供资产时包只有 `manifest.json` 与 `digest` 两个条目；打包器不凭空造资产，也不为凑结构补写未声明的贡献。

清单要点：

- 标识 `kos-diagnostics`、版本 `1.0.0`、目标框架范围 `>=1.1 <2.0`。
- 贡献只有诊断页（含导出动作）；没有对象类、控制器、能力、设置项。
- `apiGroup` 缺省：本产品不贡献对象类，不虚构 API 组（`KOSD-C-19`）。
- 依赖只到框架范围，不依赖其他扩展；权限只声明页面读取范围与所需控制面角色，页面只读，无写入范围与对象写权限。
- 组件配置结构与状态接口为空，卸载保留语义为空：页面没有自有状态，卸载不留下资源（`KOSD-C-18`、`KOSD-C-29`）。

```sh
make pack   # 写出 dist/kos-diagnostics.tar 与 dist/kos-diagnostics.tar.digest
```

`make pack` 读 `assets/`（缺失即无 UI 资产），校验清单并产出带 `sha256:<hex>` 摘要的包；同一清单与资产总是产出同一结构与同一摘要。
