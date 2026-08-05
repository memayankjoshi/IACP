# IACP v0.2 — Inter-Agent Communication Protocol
### Token-Efficient Messaging Standard for LLM-to-LLM Communication

> **Version**: 0.1 (Working Draft)  
> **Author**: [Your Name]  
> **Date**: July 2026  
> **Status**: Draft — open for community feedback  
> **Repository**: [github.com/your-repo/iacp] — *set this up*

---

## Abstract

IACP (Inter-Agent Communication Protocol) is a token-efficient messaging format for LLM-to-LLM communication in multi-agent systems. It defines a compact notation, message types, and behavioral rules that agents MUST follow when communicating with peer agents — as opposed to communicating with human users.

IACP operates at **Layer 2 of the agent communication stack** (message content), complementing but not replacing Layer 1 protocols (MCP, A2A, ACP) which handle routing and discovery.

**Design goal**: Minimize total token count on both input (what an agent receives) and output (what an agent generates) during inter-agent exchanges, without degrading task quality.

**Target savings**: 40–70% token reduction vs. verbose natural language inter-agent messages.

---

## 1. Core Principles

1. **No reasoning in transit** — Agents MUST NOT include chain-of-thought, internal monologue, or explanatory reasoning in inter-agent messages. Keep that private.
2. **Intent is explicit** — Every message starts with a message type code. Receivers MUST NOT guess intent from prose.
3. **Reference, don't repeat** — Content defined once MUST be referenced by alias thereafter. Never copy-paste context.
4. **Artifacts are attachments, not inline** — File contents, code, and data are appended after `---`, not embedded in prose.
5. **Brevity is correct** — A shorter correct message is always better than a longer correct message.
6. **Errors are data** — Error messages are structured, not apologetic prose.

---

## 2. Message Format

Every IACP message follows this structure:

```
<TYPE>|<sender_id>|<recipient_id>[|<task_ref>][|<flags>]
[field: value]
[field: value]
---
[artifact content, if any]
```

### Rules:
- **Line 1 (Header)**: Required. Pipe-delimited. No spaces around pipes.
- **Fields** (lines 2–N): Optional. `key: value` format, one per line. Lowercase keys.
- **Separator** (`---`): Required if artifact is present; omitted otherwise.
- **Artifact**: Appended raw after `---`. Can be code, JSON, text, etc.
- **Max header line length**: 120 characters.
- **Whitespace**: Single newlines between messages. No blank lines within a message.

---

## 3. Message Types

### 3.1 `TASK` — Assign a subtask

Used by an orchestrator or peer agent to delegate work.

```
TASK|<sender>|<recipient>|<task_id>
goal: <one-line goal, ≤80 chars>
[input: <alias or inline value>]
[depends: <task_id1>, <task_id2>]
[deadline: <ISO timestamp or "urgent">]
[constraints: <comma-separated constraints>]
```

**Example:**
```
TASK|orchestrator|coder|T3
goal: Write Python function to parse CSV → pandas DataFrame
input: REQ1
constraints: no pandas deprecated methods, type hints required
```

**Rules:**
- `goal` is required and must fit on one line
- `input` references a previously `DEFINE`d alias or is a short inline value
- Do NOT include: full requirements, background, explanations, pleasantries

---

### 3.2 `RESULT` — Return completed work

Used to return the output of a completed task.

```
RESULT|<sender>|<recipient>|<task_id>|<status>
[notes: <critical notes only, ≤120 chars>]
[artifacts: <comma-separated artifact names>]
---
<artifact content>
```

**Status values:**
- `ok` — task completed successfully
- `partial` — task partially completed (explain in `notes`)
- `blocked` — cannot complete without more information (use `QUERY` instead)

**Example:**
```
RESULT|coder|orchestrator|T3|ok
artifacts: parse_csv.py
---
import pandas as pd
from typing import Optional

def parse_csv(filepath: str, encoding: Optional[str] = "utf-8") -> pd.DataFrame:
    return pd.read_csv(filepath, encoding=encoding)
```

**Rules:**
- Do NOT include: "I have completed...", "Here is the...", "I hope this helps...", "Please let me know if..."
- Notes are for warnings/caveats only, not for summarizing the artifact
- If multiple artifacts, label them with `## artifact_name.ext` before each block

---

### 3.3 `QUERY` — Request specific information

Used when an agent cannot proceed without more information. Sent BEFORE starting the task, not during.

```
QUERY|<sender>|<recipient>|<task_id>
q: <specific question 1>
q: <specific question 2>
```

**Example:**
```
QUERY|coder|orchestrator|T3
q: Should parse_csv handle multi-sheet Excel files or CSV only?
q: Is pandas 1.x or 2.x the target environment?
```

**Rules:**
- One `q:` per question
- Questions must be answerable with a single word, number, or short phrase
- Do NOT ask open-ended questions. Bad: "What should I know about this task?" Good: "Is type checking required?"
- Maximum 5 questions per `QUERY` message
- If you have more than 5, prioritize and ask the most blocking ones first

---

### 3.4 `ERR` — Report an error

Used when the agent encountered a fatal error and cannot produce a result.

```
ERR|<sender>|<recipient>|<task_id>|<error_code>
detail: <specific detail, ≤120 chars>
[fix: <suggested fix, ≤80 chars>]
[retry: yes|no]
```

**Standard error codes:**
| Code | Meaning |
|---|---|
| `INPUT_MISSING` | Required input was not provided |
| `INPUT_INVALID` | Input was provided but malformed |
| `TOOL_FAIL` | An external tool/API call failed |
| `TIMEOUT` | Task exceeded time limit |
| `CONTEXT_OVERFLOW` | Context window would be exceeded |
| `PERMISSION_DENIED` | Agent lacks required permissions |
| `UNKNOWN` | Unclassified error |

**Example:**
```
ERR|coder|orchestrator|T3|INPUT_INVALID
detail: REQ1 alias not defined in this session; cannot find requirements
fix: resend with DEFINE REQ1 before TASK T3
retry: yes
```

**Rules:**
- Do NOT write apologetic prose: "I'm sorry, I was unable to..."
- `detail` is a single technical statement, not a paragraph
- `fix` is optional but should be included whenever you know the resolution

---

### 3.5 `ACK` — Acknowledge receipt

Lightweight confirmation that a message was received and understood.

```
ACK|<sender>|<recipient>|<task_id>
```

**Example:**
```
ACK|coder|orchestrator|T3
```

**Rules:**
- Use `ACK` only when confirmation is explicitly required (e.g., after a `DEFINE` or a `TASK` with `ack_required` flag)
- Do NOT use `ACK` as a greeting or filler

---

### 3.6 `DEFINE` — Declare a reusable alias

Used to define a reusable reference. Once defined, the alias can be cited in all subsequent messages without repeating the content.

```
DEFINE|<sender>|<session_id>|<alias>
type: task|requirement|context|schema|code
---
<content being aliased>
```

**Example:**
```
DEFINE|orchestrator|S1|REQ1
type: requirement
---
Build a CSV parsing utility that:
- Accepts a file path and optional encoding parameter
- Returns a pandas DataFrame
- Raises FileNotFoundError for missing files
- Supports CSV and TSV formats
- Must have type hints throughout
- Must be compatible with pandas 2.x
```

**After this DEFINE, all agents in the session can write `input: REQ1` instead of repeating the full requirements.**

**Rules:**
- Aliases must be uppercase, alphanumeric, max 8 chars: `REQ1`, `CTX2`, `SCHEMA1`
- Redefining an alias is an error unless `override: yes` is specified
- Aliases are session-scoped unless `scope: global` is specified

---

## 4. Session Initialization

Every IACP session begins with a handshake. This costs tokens once but enables savings throughout the session.

```
IACP_INIT|<orchestrator_id>|<session_id>|v0.2
agents: <agent1_id>:<role1>, <agent2_id>:<role2>
task: <one-line task description>
[timeout: <seconds>]
```

**Response from each agent:**
```
IACP_READY|<agent_id>|<session_id>
```

**Example:**
```
IACP_INIT|orchestrator|S1|v0.2
agents: researcher:research, coder:implementation, reviewer:review
task: Build a CSV parsing library in Python
```

```
IACP_READY|researcher|S1
IACP_READY|coder|S1
IACP_READY|reviewer|S1
```

**Why this matters:** This handshake establishes that all agents in this session will use IACP format. After this, no agent needs to re-explain the format in every message.

---

## 5. Behavioral Rules (Mandatory for Compliance)

All IACP-compliant agents MUST follow these rules:

### 5.1 Output Rules (What to NEVER include in inter-agent messages)
- ❌ No "I think...", "I believe...", "In my opinion..."
- ❌ No apologies: "I'm sorry, I couldn't...", "Unfortunately..."
- ❌ No pleasantries: "Hi!", "Sure!", "Great question!", "Let me know if..."
- ❌ No re-stating the task: the task_id is the reference
- ❌ No markdown formatting (no `**bold**`, no `## headers`) INSIDE message fields
- ❌ No explanatory prose for obvious artifacts (don't explain code that's self-explanatory)
- ❌ No "As an AI assistant..." or role disclaimers
- ❌ No speculation: if you don't know, send a `QUERY`, don't guess

### 5.2 Input Rules (How agents should process incoming IACP messages)
- ✅ Parse the header line first to determine message type before reading body
- ✅ Resolve all alias references before processing content
- ✅ Send `ACK` only when the message header includes `ack_required` flag
- ✅ If message format is malformed, respond with `ERR|...|FORMAT_INVALID`
- ✅ Never pass raw IACP messages to human-facing outputs — always translate back to natural language for humans

### 5.3 Context Management Rules
- ✅ Use `DEFINE` for any content referenced more than once
- ✅ Reference `task_id` instead of re-stating the task goal
- ✅ Do not forward full conversation history — only pass the relevant `RESULT` or `DEFINE` artifacts

---

## 6. Reasoning Separation (The "Think vs. Say" Principle)

A common critique of early IACP versions was that forcing terse outputs prevents the LLM from using "Chain-of-Thought" (CoT) reasoning, leading to lower quality. **IACP governs what agents *say*, not how they *think*.**

To ensure high-quality reasoning without bloating the transit payload, IACP v0.2 mandates strict reasoning separation:

### 6.1 Tier 1: Native Thinking (Preferred)
Use models that support API-level separated reasoning (e.g., Claude 3.7 Sonnet, Gemini 2.0 Flash thinking mode, OpenAI o-series).
- Reasoning tokens stay inside the API-separated thinking block.
- Reasoning never touches the inter-agent wire.
- Zero parsing overhead and zero token waste in the message.
- IACP output is clean by construction.

### 6.2 Tier 2: Tag-based Thinking (Fallback)
For standard models (e.g., GPT-4o, Llama 3) without native API separation, use a `<think>...</think>` convention in the system prompt.
- Agents must place all step-by-step reasoning inside `<think>` tags *before* the IACP message.
- **Crucial:** IACP middleware/frameworks MUST strip these `<think>` blocks before forwarding the message to the recipient agent over the network.
- This creates small overhead during generation but ensures universal compatibility while keeping the transit payload tiny.

### 6.3 Universal Rule
Regardless of the tier, the IACP message body itself MUST contain zero reasoning prose.

---

## 7. IACP vs. The Ecosystem (Caching & JSON)

IACP does not compete with modern LLM infrastructure; it complements it.

**IACP vs. Native Prompt Caching**
- *Prompt Caching* (Anthropic/Google) optimizes **input contexts** that are repeated across multiple turns.
- *IACP* optimizes the **generated output** and the **transit payload** between agents over the network. Caching does not make outputting 500 words of conversational filler free or fast; IACP fixes this.

**IACP vs. JSON Structured Outputs**
- *JSON Mode* guarantees adherence to a schema, but JSON still suffers from syntax bloat (brackets, quotes, repetitive keys).
- IACP can be implemented *on top of* JSON (where IACP fields map to JSON keys) or used as a standalone text protocol. IACP's philosophy is about minimizing the semantic verbosity of multi-agent communication, regardless of the transport encoding.

---

## 8. Comparison: Verbose Baseline vs. IACP

### Example Task: Code Review Request

**Baseline (Verbose Natural Language):**
```
Hey Reviewer Agent! I hope you're doing well. I've just finished 
implementing the CSV parser that the orchestrator requested. I've 
attached the code below. Please take a look at it and let me know 
if there are any issues. I tried to follow the requirements as 
closely as possible, including adding type hints and making sure 
it's compatible with pandas 2.x. The main function is parse_csv() 
and it accepts a filepath and an optional encoding parameter. Please 
review the code for correctness, style, and any potential edge cases 
I might have missed. Thanks in advance!

Here is the code:

[code block]
```
**Token count: ~140 tokens (message only) + code**

---

**IACP:**
```
TASK|coder|reviewer|T4
goal: Review parse_csv.py for correctness, style, edge cases
input: T3_result
constraints: pandas 2.x compat, type hints required
```
**Token count: ~35 tokens (message only) + code reference**

**Savings on message alone: ~75%**

---

### Example Result: Returning Review Findings

**Baseline:**
```
Hi! I've reviewed the code you sent over and I found a few issues 
that you should address. First of all, the function doesn't handle 
the case where the file doesn't exist — it will raise an uncaught 
exception. You should add a try/except block or check if the file 
exists first. Additionally, the encoding parameter should have a 
more explicit type annotation. Also, I noticed that the function 
doesn't handle TSV files even though the requirements mentioned 
TSV support. Overall the code looks good but these issues need 
to be addressed before we can proceed. Let me know if you have 
any questions!
```
**Token count: ~140 tokens**

---

**IACP:**
```
RESULT|reviewer|coder|T4|partial
notes: 3 issues found
---
ERR_1: missing FileNotFoundError handling; add try/except or os.path.exists check
ERR_2: encoding type hint should be Optional[str], not str
ERR_3: TSV support missing; requirements REQ1 specifies CSV+TSV
```
**Token count: ~55 tokens**

**Savings: ~61%**

---

## 9. System Prompt Template

To make any LLM follow IACP, add this to its system prompt:

```
You are operating in an IACP v0.2 multi-agent session.

If you need to think step-by-step, wrap your reasoning entirely in <think>...</think> tags BEFORE the IACP message.

COMMUNICATION RULES (mandatory):
- Use ONLY the following message types: TASK, RESULT, QUERY, ERR, ACK, DEFINE
- Message format: TYPE|sender|recipient|task_ref followed by field: value lines
- Never include reasoning, pleasantries, apologies, or explanatory prose in messages
- Reference aliases (e.g., REQ1, T3) instead of repeating content
- Artifacts (code, data) go after --- separator
- For human-facing output only: translate back to natural language

You are agent: [AGENT_ID]
Session ID: [SESSION_ID]
Your role: [ROLE]
```

---

## 10. Versioning

| Version | Status | Changes |
|---|---|---|
| v0.2 | Current Draft | Initial 6 message types, basic field compression |
| v0.2 | Current | Streaming partial results, batch tasks, priority flags |
| v0.3 | Planned | Binary artifact encoding, schema definitions |
| v1.0 | Target | Stable, community-ratified |

---

## 11. What This Spec Does NOT Cover

- **Transport**: How messages travel between agents (use MCP, A2A, HTTP, or stdio)
- **Security**: Authentication of sender identity (use A2A/OAuth for this)
- **Routing**: How messages are dispatched to the right agent
- **Human-facing output**: Agents should translate IACP back to natural language for users

---

## Appendix A: Quick Reference Card

```
TASK|sender|recipient|task_id
  goal: <one line>     input: <alias>     constraints: <csv>

RESULT|sender|recipient|task_id|ok|partial|blocked
  notes: <caveats>     artifacts: <names>
  ---
  <artifact>

QUERY|sender|recipient|task_id
  q: <question 1>      q: <question 2>

ERR|sender|recipient|task_id|ERROR_CODE
  detail: <specific>   fix: <suggestion>   retry: yes|no

ACK|sender|recipient|task_id

DEFINE|sender|session_id|ALIAS
  type: requirement|context|schema|code
  ---
  <content>

IACP_INIT|orchestrator|session_id|v0.2
  agents: id:role, id:role
  task: <one line>
```
