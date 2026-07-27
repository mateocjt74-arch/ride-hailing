# Go-Kratos 开发强制规则

本项目基于 Go-Kratos 框架开发，仓库地址：

https://github.com/go-kratos/kratos

## 一、执行前必须先列出的 Kratos 命令

在新增服务、proto 或生成代码前，必须先在回复中列出计划执行的官方命令。常用命令如下：

```powershell
kratos new <service-name>
kratos proto add api/<module>/v1/<resource>.proto
kratos proto client api/<module>/v1/<resource>.proto
kratos proto server api/<module>/v1/<resource>.proto -t internal/service
go generate ./...
go build ./...
```

如需使用 Makefile 中的项目命令，必须优先确认 Makefile 已定义对应目标：

```powershell
make api
make all
make build
```

## 二、框架资源创建规则

1. 所有服务、proto 资源优先使用 Kratos 官方 CLI 命令创建。
2. 禁止手动新建 Kratos 框架标准文件。
3. 禁止随意新增或调整项目顶层目录结构。
4. 无官方脚手架命令覆盖的业务代码才允许手动创建。
5. 手动创建的业务代码目录布局必须对齐 `kratos new` 初始化模板。
6. 禁止自定义一套与 Kratos 原生结构冲突的分层架构。

## 三、Proto 规则

1. proto 文件统一放在：

```text
api/{module}/v1/
```

2. 新增 proto 必须使用：

```powershell
kratos proto add api/<module>/v1/<resource>.proto
```

3. `pb.go`、`*_http.pb.go`、`*_grpc.pb.go`、OpenAPI 等自动生成文件只允许通过命令重新生成。
4. 禁止手动修改任何自动生成文件。
5. 修改接口时应先改 proto，再重新生成代码。

## 四、分层架构规则

项目代码必须严格遵守 Kratos 原生 DDD 分层：

```text
internal/handler -> internal/service -> internal/data
```

各层职责如下：

| 层级 | 职责 | 禁止事项 |
| --- | --- | --- |
| `internal/handler` | 请求接收、参数绑定、请求转发 | 禁止写业务逻辑，禁止直接访问 data |
| `internal/service` | 业务编排、业务校验、状态流转 | 禁止直接操作底层数据库连接 |
| `internal/data` | 数据仓储、数据库访问、缓存访问、外部存储访问 | 禁止反向调用 service 或 handler |

调用方向必须单向：

```text
handler -> service -> data
```

禁止跨层乱调用，禁止 data 调 service，禁止 service 调 handler。

## 五、多服务并行开发规则

本项目采用多服务并行开发模式，各业务模块必须按工程化思维拆分职责，避免不同服务、不同层级之间职责混乱。

### 5.1 控制层规则

`internal/handler` 只负责请求入口相关工作：

1. 接收 HTTP/gRPC 请求。
2. 绑定和校验基础请求参数。
3. 调用对应 service。
4. 转换统一响应结构。

控制层禁止：

1. 编写核心业务逻辑。
2. 直接访问数据库、缓存、消息队列等基础设施。
3. 直接调用 data 层。
4. 编写鉴权、限流、黑名单阻断等横切逻辑。
5. 拼装复杂业务返回数据。

### 5.2 中间件规则

鉴权、阻断和通用横切能力必须优先放在 middleware 中处理：

1. 登录态校验。
2. 权限鉴定。
3. token 解析。
4. 请求限流。
5. 黑名单、账号禁用、风控阻断。
6. Trace、日志、Recover、CORS 等通用能力。

禁止把通用鉴权或阻断逻辑散落在各个 handler 或 service 方法中。业务专属校验可以留在 service，但通用入口拦截必须通过 middleware 统一处理。

### 5.3 服务层规则

`internal/service` 是业务逻辑层，需要明确区分以下职责：

1. 业务规则校验：如实名状态、订单状态、支付超时、配置开关是否允许操作。
2. 业务流程编排：如创建订单、支付、接单、完成行程、评价等状态流转。
3. 数据处理：如金额计算、字段聚合、DTO 转换、返回结构组装。
4. 调用 data 层完成数据查询和持久化。

服务层禁止：

1. 直接写 SQL 或直接操作底层数据库连接。
2. 把参数解析、鉴权中间件逻辑、数据持久化细节和返回结构全部混写在一个大方法里。
3. 一个方法承载过多互不相关的业务流程。
4. 跨服务直接访问其他服务数据库。

复杂业务必须拆成清晰的小函数，例如：

```text
validateCreateOrderRequest
checkPassengerRealName
calculateOrderPrice
buildOrderSnapshot
persistOrder
buildCreateOrderReply
```

### 5.4 数据层规则

`internal/data` 只负责数据仓储和外部资源访问：

1. 数据库 CRUD。
2. Redis 缓存读写。
3. MQ 消息发送或消费的基础封装。
4. 外部存储访问。
5. 第三方客户端的基础适配。

数据层禁止：

1. 编写订单状态流转、计费规则、实名准入等业务判断。
2. 返回直接暴露数据库实现细节的对象给 handler。
3. 反向调用 service 或 handler。

### 5.5 多服务边界规则

1. 每个服务只维护自己业务边界内的数据模型和仓储。
2. 服务间协作优先通过明确的 API/gRPC 契约完成。
3. 禁止一个服务直接操作另一个服务的业务表。
4. 公共能力应抽象为配置、SDK、middleware 或独立基础服务，不应复制粘贴到每个业务服务。
5. 跨服务接口变更必须先更新 proto，再生成代码，再调整调用方。

## 六、依赖注入规则

1. 新增组件必须纳入 Wire 依赖注入。
2. 新增 provider 后必须执行：

```powershell
go generate ./...
```

3. 禁止手动篡改 `wire_gen.go`。
4. `wire_gen.go` 只能由 Wire 重新生成。
5. 如果生成失败，优先修复 provider、构造函数、接口绑定或依赖循环问题。

## 七、代码输出规范

1. 输出实现方案前，先列出需要执行的 Kratos 官方 CLI 命令。
2. 每段代码必须标注完整文件路径。
3. 涉及自动生成文件时，只说明生成命令，不直接贴手改内容。
4. 涉及业务代码时，必须说明该文件属于 handler、service 还是 data 层。
5. 新增接口时必须明确：

```text
proto 路径
handler 路径
service 路径
data 路径
生成命令
验证命令
```

## 八、人工创建代码的边界

只有以下情况允许手动创建代码文件：

1. Kratos 官方 CLI 没有对应脚手架命令。
2. 文件属于业务实现、仓储实现、领域对象、配置补充、测试用例或文档。
3. 文件位置符合 Kratos 初始化模板和项目既有目录习惯。

即使允许手动创建，也必须遵守：

1. 不新增无关顶层目录。
2. 不引入自定义 MVC、Clean Architecture 等与当前 Kratos 分层冲突的目录。
3. 不绕过 proto 直接新增 HTTP 路由。
4. 不绕过 Wire 手动拼装生产环境依赖。

## 九、开发验证规则

完成代码修改后，至少执行以下验证：

```powershell
go generate ./...
go test ./...
go build ./...
```

如果项目 Makefile 已维护统一命令，可以使用：

```powershell
make all
```

验证失败时必须说明失败命令、失败原因和已处理/未处理状态。
