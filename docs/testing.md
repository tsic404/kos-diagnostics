# kos-diagnostics 构建与测试

本页承载从根 README 移出的构建、测试命令与用例范围。

## 构建与测试

```sh
make lint        # gofmt 检查 + go vet
make test        # 单元与验收用例
make acceptance  # 只跑 tests/acceptance/，-v
make pack        # 写出扩展包与摘要
```

验收用例按行为命名：`tests/acceptance/page_and_export/`、`adapter_unavailable/`、`bundle_contents/`、`unreadable_evidence/`（对应 DIAG-TC-1/13/89/90，均 P1），以及 `tests/acceptance/package_contract/`（对应 KOSD-TC-155，P0：包结构、清单字段集合、条目与声明一一对应、摘要覆盖）。
证据链的分段顺序、来源、事实/推断区分与定位断言由单测 `page_evidence_test.go` 覆盖（DIAG-TC-12）。
用例读的是内存 API server：证据链与诊断包由 kosd 的真实实现组装，世界夹具见 `tests/acceptance/fixture/`。
