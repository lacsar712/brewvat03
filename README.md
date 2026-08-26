基于 Go 实现的啤酒发酵罐调度 Web 项目，一款后端服务，处理罐温 CIP 校验、出站指令与发酵批次落库。

# BrewVat Tank

啤酒发酵罐 / 温控 CIP 批次调度投递

Read `PROJECT.md` for the product scope, who uses it, and what the records mean. This is not a generic CMS.

## Run

```bash
set GOTOOLCHAIN=local
set CGO_ENABLED=0
go test ./... -count=1
go run ./cmd/server -addr 127.0.0.1:8080 -db ./data.sqlite
go run ./cmd/seed -db ./data.sqlite
```

Open http://127.0.0.1:8080/ for the console.
