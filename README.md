# AI Agent Lab（Python × Go）

一个从零手搓到可上线的 AI Agent 学习实验场。主线只有一句话：

> **Python 管大脑，Go 管外壳。**

| Python 负责 | Go 负责 |
|---|---|
| LLM 调用、流式解析、prompt | HTTP / SSE 网关、鉴权、限流 |
| 工具 schema、控制循环 | 超时、取消传播、并发控制 |
| RAG、记忆、评测 | 可靠任务队列、幂等、真实系统工具后端、部署 |

前 3 轮纯 Python，把 Agent 心智建起来；第 4 轮起 Go 接管服务外壳，正好把已有的 Go 经验平移进来。

## 快速开始

环境：Go 1.27+、Python 3.12（uv 会自动装）、uv、Docker。

### 有 API key（DeepSeek / OpenAI 兼容）

```bash
make sync
cp python/.env.example python/.env   # 填入 DEEPSEEK_API_KEY
make i1 Q="用一句话介绍你自己"
```

### 没有 key，先用 mock 跑通链路

```bash
make sync
cp python/.env.example python/.env
# 编辑 python/.env：注释掉真实配置，启用 AGENTLAB_API_KEY=mock 等三行

make mock            # 终端 A，监听 127.0.0.1:8787
make i1 Q="你好"      # 终端 B
```

预期输出：`[mock] 收到 1 条消息，最后一条是：你好`

### I4 本地服务（mock 模式）

```bash
make mock       # 终端 A：OpenAI 兼容 mock（127.0.0.1:8787）
make serve-py   # 终端 B：Python FastAPI 服务（127.0.0.1:8000）
make serve-go   # 终端 C：Go SSE 网关（127.0.0.1:8080，对外唯一入口）
make i4 Q="计算 2+3*4"
```

或直接 `curl -N -H 'X-Request-Id: demo-1' -d '{"question":"计算 2+3*4"}' http://127.0.0.1:8080/v1/chat`。
契约见 `docs/contracts.md`；Go 超时用 `GATEWAY_TIMEOUT=2s make serve-go` 调整。

### 测试

```bash
make test       # Python pytest + Go 测试
make lint       # ruff + go vet
```

## 目录

```
docs/curriculum.md    # 7 个迭代的详细课表
docs/contracts.md     # 第 4 轮起：Python↔Go 契约
docs/learning-log.md  # 每轮固定记录：新 Python 点 / 踩坑 / Go 对照
python/src/agentlab/  # config + llm（I1）、tools/agent（I3）、server（I4）
python/scripts/       # 每轮一个可运行入口
python/tests/         # pytest，验收脚本化
mock/server.py        # OpenAI 兼容 mock
go/gateway/           # I4：SSE 网关（go.mod 在仓库根）
go/toolsvc/           # 第 5 轮：工具服务
```

## 迭代地图

每个迭代都小，但都以"能跑起来的完整东西"收尾。

| 迭代 | 交付物 | 语言分工 | 状态 |
|---|---|---|---|
| I1 | 单轮对话 CLI | 纯 Python | ✅ |
| I2 | 多轮 + 流式 REPL | 纯 Python | ✅ |
| I3 | 手写工具循环（3 个工具） | 纯 Python | ✅ |
| I4 | Agent 服务 + Go SSE 网关 | Python + Go | ✅ |
| I5 | 工具并发 + Go 工具服务 | Python + Go | ⬜ |
| I6 | 记忆 + 最小 RAG（带引用） | Python + Go | ⬜ |
| I7 | 长任务 + trace + compose 上线 | Python + Go | ⬜ |

## 每轮固定仪式

1. 5 分钟回顾上一轮验收
2. 用一句话写下本轮目标
3. 编码
4. 跑验收命令
5. 在 `docs/learning-log.md` 记 3 行：新 Python 点 / 踩坑 / Go 对照
6. 一次 commit + tag（`i1-hello`、`i2-chat` …）
