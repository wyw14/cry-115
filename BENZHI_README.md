基于 Go 实现的 RunwayGuard 项目，一款机场跑道安全联控服务，协调灯光、关闭、巡检、侵入和放行状态。

RunwayGuard 以本地文件事件日志和快照保存运行事实，通过 HTTP 提供跑道状态、灯光场景、道面巡检、侵入事件和放行操作。

构建：

```sh
go build -mod=vendor ./...
```

运行：

```sh
go run -mod=vendor ./cmd/runwayguard -addr 127.0.0.1:21215 -data data -web web
```

打开 `http://127.0.0.1:21215/web/closures.html` 使用运营页面。
