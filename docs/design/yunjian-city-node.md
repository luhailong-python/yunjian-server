# 《云间城记》独立多人城建节点设计（`go/city_node`）

## 1. 背景与隔离边界
本仓 Fork 自 `luyuan-cpp/xuanming-server-mmo`。为确保后续能够持续通过 `git fetch upstream && git merge upstream/main` 无冲突吸收上游底座严重 Bug 修复，同时**完全不依赖也不启动原仓的回合制战斗服（`cpp/nodes/battle` / `go/battle`）**，《云间城记》的所有新增服务端代码严格隔离在以下三个独立目录中：

- `proto/yunjian/city.proto`：独立协议契约源（零修改上游 `.proto`）。
- `go/city_node/`：独立 Go 模块（纯标准库，零外部依赖冲突，兼容 Go 1.24+）。
- `deploy/yunjian/`：独立部署编排（仅拉起云间城记所需节点，不包含原回合制战斗服）。

## 2. 全平台协议设计（PC + Android + iOS + 微信小游戏 / WebGL）
- 放弃仅原生可用的裸 TCP 入口，统一暴露 **HTTP/HTTPS REST API（含 CORS 预检）+ RFC 6455 WebSocket（`/ws/city`）**。
- PC/Android/iOS 客户端使用 .NET `ClientWebSocket`，WebGL/微信小游戏使用 `.jslib` 桥接 `WebSocket` / `wx.connectSocket`，一套服务端同时服务全端。

## 3. Actor 并发模型与一致性保证
- 每座城池运行在独立的 `CityActor` 单协程中，独占城池地形、多格建筑占用矩阵、在线会话与经济模拟 Tick，通过有界通道串行消费不可变命令消息，彻底消除共享锁竞争与重叠建造竞态。
- 持久化通过 `store.CityStore` 接口抽象，默认采用临时文件 + `os.Rename` 原子落盘；后续接入完整集群时可直接挂接上游 MySQL/TiDB 落库管道。

## 4. 后续新增独立玩法节点（如自研战斗/城防服）的扩展方式
按同样模式在 `go/<new_node>/` 或 `cpp/nodes/<new_node>/` 新建独立节点模块，并在 `proto/yunjian/` 新增独立协议文件，继续保持零侵入上游核心源码。
