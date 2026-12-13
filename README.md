# IACP

A small Go proxy that makes multi-agent LLM pipelines cheaper to run.

Agent frameworks resend the whole conversation on every turn, including old `<think>` reasoning blocks and verbose JSON that later agents never need. IACP sits between your framework and any OpenAI-compatible API and trims that history before forwarding the request. Your code only changes its base URL.

```
agent framework  ->  IACP (localhost:8080)  ->  LLM provider
                     strips old <think> blocks
                     compacts agent JSON (optional)
                     drops filler from past assistant turns
```

## Run it

```bash
export IACP_UPSTREAM_KEY=...        # your provider key
go run . --port 8080
```

```python
client = OpenAI(base_url="http://localhost:8080/v1", api_key="...")
```

Docker: `docker build -t iacp . && docker run -p 8080:8080 -e IACP_UPSTREAM_KEY=... iacp`

Only the message history is rewritten. Every other request field (`tools`, `temperature`, `stream`, ...) and any non-string message content passes through untouched. Streaming responses are flushed as they arrive.

## Configuration

| Variable | Default | |
|---|---|---|
| `IACP_HOST` / `--host` | `127.0.0.1` | Interface to bind |
| `IACP_PORT` / `--port` | `8080` | Port |
| `IACP_UPSTREAM_URL` | `https://api.groq.com/openai/v1` | Provider base URL |
| `IACP_UPSTREAM_KEY` | | Provider API key |
| `IACP_UPSTREAM_MODEL` | `llama-3.1-8b-instant` | Default model |
| `IACP_AUTH_TOKEN` | | If set, clients must send `Authorization: Bearer <token>` |
| `IACP_ENABLE_TRANSPILE` | `false` | Compact agent JSON into IACP messages |
| `IACP_STRICT_SCHEMA` | `false` | Turn all rewriting off |
| `IACP_SCHEMA_LOCK_DEPTH` | `4` | Skip compaction for deeper JSON |
| `IACP_ENABLE_FINOPS` | `true` | Token tracking at `/v1/stats` |

Endpoints: `GET /health`, `GET /v1/stats`, `POST /v1/chat/completions`. Other paths are proxied as-is. Send `X-IACP-Session-ID` to group stats by session.

If you expose the gateway beyond localhost, set `IACP_AUTH_TOKEN`: otherwise anyone who can reach it can use your provider key.

## The protocol

IACP is also a compact message format for agent-to-agent traffic: six message types (TASK, RESULT, QUERY, ERR, ACK, DEFINE) and a rule that reasoning stays inside `<think>` tags so it never has to be forwarded. Spec: [`spec/iacp_v0.2_spec.md`](spec/iacp_v0.2_spec.md).

`benchmarks/benchmark.py` compares agents talking in IACP against a JSON + chain-of-thought baseline on Groq (`llama-3.3-70b-versatile`), with a blind LLM judge scoring the final output:

| Task | Baseline tokens | IACP tokens | Saved | Judge score |
|---|---|---|---|---|
| CSV parser, 3 agents | 1,515 | 743 | 51% | 9/10 |
| FastAPI service, 5 agents | 7,715 | 3,694 | 52% | 9/10 |
| SQL builder with errors, 4 agents | 4,955 | 3,016 | 39% | 9/10 |

This measures the message format, not the proxy on its own; how much the proxy saves depends on how much reasoning and JSON your pipeline carries. Reproduce with `GROQ_API_KEY` set.

`examples/gtm_sales_swarm.py` is a small multi-agent demo you can point at the gateway.

## Development

```bash
make build
make test
```
