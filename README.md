# IACP Gateway

Drop-in proxy that cuts multi-agent LLM API token costs by ~50% without changing your code.

I burnt $300 testing multi-agent chains last month because AutoGen re-sent thousands of `<think>` tokens and verbose JSON on every turn. Built a lightweight Go proxy to strip the bloat on the fly.

## How it works

```
Your Agent Framework          IACP Gateway           LLM Provider
(AutoGen/CrewAI/etc)   -->    (Go proxy)      -->    (Groq/OpenAI)
                            Strips <think> tags
                            Compresses JSON to IACP
                            Strips pleasantries
```

The gateway sits between your agent framework and the LLM API. It intercepts every chat completion request, strips reasoning blocks from historical messages, transpiles verbose JSON agent outputs into compact IACP format, and forwards the lean payload upstream. Your code doesn't change — just point your `base_url` at the gateway.

## 1-minute quickstart

```bash
# Run with Go
export IACP_UPSTREAM_KEY="gsk_..."
go run main.go --port 8080

# Or with Docker
docker build -t iacp-gateway .
docker run -p 8080:8080 -e IACP_UPSTREAM_KEY=$GROQ_API_KEY iacp-gateway
```

Then change your client's base URL:

```python
# Before
client = OpenAI(base_url="https://api.groq.com/openai/v1", api_key="...")

# After
client = OpenAI(base_url="http://localhost:8080/v1", api_key="...")
```

## Benchmark results

Validated with `llama-3.3-70b-versatile` via Groq API against JSON Structured Outputs + Chain-of-Thought baseline:

| Task Type | Baseline Tokens | IACP Tokens | Token Savings | Quality Score |
|---|---|---|---|---|
| Simple (CSV Parser, 3 agents) | 1,515 | 743 | **51.0%** | 9.0 / 10 |
| Complex (FastAPI Microservice, 5 agents) | 7,715 | 3,694 | **52.1%** | 9.0 / 10 |
| Error-Heavy (SQL Builder, 4 agents) | 4,955 | 3,016 | **39.1%** | 9.0 / 10 |

Quality scores from a blind LLM judge evaluating only final artifacts against requirements — no knowledge of which format was used.

Reproduce: `python benchmarks/benchmark.py` (needs `GROQ_API_KEY` in env).

## Configuration

| Env Variable | Default | What it does |
|---|---|---|
| `IACP_PORT` | `8080` | Gateway listen port |
| `IACP_UPSTREAM_URL` | `https://api.groq.com/openai/v1` | Upstream provider base URL |
| `IACP_UPSTREAM_KEY` | (required) | API key for the upstream provider |
| `IACP_UPSTREAM_MODEL` | `llama-3.1-8b-instant` | Default model |
| `IACP_ENABLE_TRANSPILE` | `false` | Enable JSON-to-IACP compression |
| `IACP_STRICT_SCHEMA` | `false` | Disable all compression (raw pass-through) |
| `IACP_ENABLE_FINOPS` | `true` | Token usage tracking at `/v1/stats` |
| `IACP_SCHEMA_LOCK_DEPTH` | `4` | Max JSON nesting before backing off transpilation |

## API endpoints

| Endpoint | Method | Purpose |
|---|---|---|
| `/health` | GET | Health check |
| `/v1/chat/completions` | POST | OpenAI-compatible proxy |
| `/v1/stats` | GET | Token savings analytics |

### Optional headers

| Header | Purpose |
|---|---|
| `X-IACP-Session-ID` | Session tracking for FinOps |
| `X-IACP-Mode` | Force `strict-json` to disable transpilation per-request |

## What's IACP?

IACP (Inter-Agent Communication Protocol) is a token-efficient messaging format for LLM-to-LLM communication. The full spec is in [`spec/iacp_v0.2_spec.md`](spec/iacp_v0.2_spec.md).

Core idea: when AI agents talk to each other, they don't need pleasantries, repeated context, or reasoning. The protocol defines 6 compact message types (TASK, RESULT, QUERY, ERR, ACK, DEFINE) and a mandatory `<think>` tag separation rule so reasoning never hits the wire.

## Project structure

```
├── main.go                   # Entry point
├── pkg/
│   ├── proxy/               # HTTP reverse proxy + retry logic
│   └── transpiler/          # IACP compressor, think stripper, fallback engine
├── spec/
│   └── iacp_v0.2_spec.md    # Protocol specification
├── benchmarks/
│   └── benchmark.py         # Reproducible benchmark suite
├── examples/
│   └── gtm_sales_swarm.py   # Multi-agent GTM sales workflow demo using IACP
├── Makefile
└── Dockerfile
```

## Running the GTM Swarm Demo

You can run the GTM Sales Swarm demo to see how IACP optimizes token usage across multi-agent pipelines:

```bash
# Optional: start the IACP gateway first in one terminal
go run main.go --port 8080

# Run the demo in another terminal
python examples/gtm_sales_swarm.py
```

## Building

```bash
make build   # go build -o bin/iacp-gateway .
make test    # go test ./...
make run     # go run main.go --port 8080
```
