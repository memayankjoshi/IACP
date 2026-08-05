"""
IACP v0.2 Comprehensive Benchmark Suite (Powered by Groq API)
============================================================
Compares:
  - BASELINE: JSON Structured Outputs + Chain-of-Thought (CoT) (Industry Standard: AutoGen/CrewAI style)
  - IACP v0.2: Token-Efficient Inter-Agent Protocol (with Tier 2 <think> tag transit stripping)

Model: llama-3.3-70b-versatile via Groq API (High Speed, Ultra-low Latency)

Tasks Evaluated:
  - Task A (Simple): 3 agents, short pipeline (CSV parser)
  - Task B (Complex): 5 agents, multi-step pipeline (FastAPI User Management Microservice)
  - Task C (Error-Heavy): 4 agents, deliberate failure injection and stack trace communication

Evaluation:
  - Blended Input/Output token counts and total savings %
  - Blind Evaluation Judge: Assesses ONLY final artifacts against initial prompt (0-10 score), completely blind to orchestration format.
"""

import os
import json
import re
import time
from dataclasses import dataclass, field
from typing import Optional, List, Dict, Any
import tiktoken
from groq import Groq
from rich.console import Console
from rich.table import Table
from rich.panel import Panel

console = Console()

MODEL_NAME = "llama-3.3-70b-versatile"
GROQ_API_KEY = os.environ.get("GROQ_API_KEY", "")

client = Groq(api_key=GROQ_API_KEY)

# Token counting helper
enc = tiktoken.get_encoding("cl100k_base")
def count_tokens(text: str) -> int:
    try:
        return len(enc.encode(text))
    except Exception:
        return len(text.split()) * 4 // 3

# ============================================================
# PARSER & STRIPPER HELPERS
# ============================================================
def strip_think_tags(text: str) -> str:
    """Strip <think>...</think> blocks for IACP Tier 2 transit."""
    return re.sub(r'<think>.*?</think>', '', text, flags=re.DOTALL).strip()

def extract_json(text: str) -> Dict[str, Any]:
    """Helper to extract JSON payload from markdown or response text."""
    try:
        match = re.search(r'```json\s*(.*?)\s*```', text, re.DOTALL)
        if match:
            return json.loads(match.group(1))
        match_raw = re.search(r'\{.*\}', text, re.DOTALL)
        if match_raw:
            return json.loads(match_raw.group(0))
        return json.loads(text)
    except Exception:
        return {"raw_text": text}

# ============================================================
# LLM CALL WRAPPER WITH GROQ API & RETRIES
# ============================================================
@dataclass
class AgentTurn:
    agent: str
    message_sent: str
    response_received: str
    input_tokens: int
    output_tokens: int

@dataclass
class RunResult:
    approach: str
    task_name: str
    turns: List[AgentTurn] = field(default_factory=list)
    final_artifact: str = ""
    blind_quality_score: float = 0.0
    blind_judge_reason: str = ""

    @property
    def total_input_tokens(self) -> int:
        return sum(t.input_tokens for t in self.turns)

    @property
    def total_output_tokens(self) -> int:
        return sum(t.output_tokens for t in self.turns)

    @property
    def total_tokens(self) -> int:
        return self.total_input_tokens + self.total_output_tokens

def call_llm(system_prompt: str, user_message: str) -> tuple[str, int, int]:
    for attempt in range(5):
        try:
            chat_completion = client.chat.completions.create(
                messages=[
                    {"role": "system", "content": system_prompt},
                    {"role": "user", "content": user_message}
                ],
                model=MODEL_NAME,
                temperature=0.2,
            )
            response_text = chat_completion.choices[0].message.content or ""
            
            # Use Usage if provided by API, otherwise tiktoken count
            if chat_completion.usage:
                inp_t = chat_completion.usage.prompt_tokens
                out_t = chat_completion.usage.completion_tokens
            else:
                inp_t = count_tokens(system_prompt + "\n" + user_message)
                out_t = count_tokens(response_text)
                
            return response_text, inp_t, out_t
        except Exception as e:
            if "429" in str(e) or "rate_limit" in str(e).lower() or "too_many_requests" in str(e).lower():
                import re
                wait = (attempt + 1) * 10
                m = re.search(r"Please try again in (\d+\.?\d*)s", str(e))
                if m:
                    wait = float(m.group(1)) + 1
                console.print(f"[yellow]Groq Rate Limit ({e}): waiting {wait}s...[/yellow]")
                time.sleep(wait)
            else:
                raise e
    return response_text, inp_t, out_t

# ============================================================
# TASK DEFINITIONS
# ============================================================
TASK_A_PROMPT = """
Build a Python function parse_csv(filepath: str, encoding: str = 'utf-8') -> pd.DataFrame that:
1. Reads CSV or TSV files
2. Handles FileNotFoundError gracefully
3. Includes type hints and returns pandas DataFrame
"""

TASK_B_PROMPT = """
Build a complete Python FastAPI User Management Microservice module with:
1. Pydantic v2 Models for UserCreate, UserUpdate, UserResponse
2. In-memory repository with async methods (create, get, list, update, delete)
3. Router endpoints with proper HTTP status codes (201, 200, 404, 400)
4. Comprehensive docstrings and type annotations
5. Unit test suite using pytest and httpx AsyncClient
"""

TASK_C_PROMPT = """
Build a robust Python SQL Query Builder class:
1. Must handle select, insert, update, delete
2. Intentionally handle a complex stack trace and error recovery scenario (e.g. invalid SQL injection detection, syntax error recovery, and missing WHERE clause safety check)
"""

# ============================================================
# SYSTEM PROMPTS
# ============================================================

# BASELINE: JSON Structured Outputs + Chain-of-Thought (CoT)
BASELINE_SYSTEM = """
You are an AI agent operating in a JSON-Structured Multi-Agent Framework.
You MUST think step-by-step before answering.

You MUST respond ONLY with a valid JSON object matching this schema:
{
  "thought_process": "Detailed step-by-step reasoning...",
  "status": "ok" | "partial" | "error",
  "notes": "Detailed explanation of work or feedback...",
  "artifact": "Code, file content, or document output...",
  "errors": ["List of errors or issues if any"]
}
"""

# IACP v0.2: Token-Efficient Inter-Agent Protocol
IACP_SYSTEM = """
You are operating in an IACP v0.2 multi-agent session.

RULES:
1. Put any step-by-step reasoning inside <think>...</think> tags FIRST.
2. After </think>, output ONLY the IACP formatted payload:
   <TYPE>|<sender>|<recipient>|<task_id>
   field: value
   ---
   [artifact content]

Message types: TASK, RESULT, QUERY, ERR, ACK, DEFINE.
Field guidelines: Use `notes:` for caveats, `detail:` for errors. No conversational filler or greetings.
"""

# ============================================================
# PIPELINE EXECUTORS
# ============================================================

# --- TASK A PIPELINE ---
def run_task_a_baseline() -> RunResult:
    res = RunResult(approach="BASELINE (JSON + CoT)", task_name="Task A (Simple)")
    
    # Turn 1: Orch -> Coder
    prompt1 = f"Task Assignment: {TASK_A_PROMPT}"
    out1, inp_t, out_t = call_llm(BASELINE_SYSTEM, prompt1)
    res.turns.append(AgentTurn("orchestrator->coder", prompt1, out1, inp_t, out_t))
    json1 = extract_json(out1)
    coder_artifact = json1.get("artifact", out1)
    
    # Turn 2: Coder -> Reviewer
    prompt2 = f"Review this code artifact according to requirements:\n{coder_artifact}\n\nRequirements:\n{TASK_A_PROMPT}"
    out2, inp_t, out_t = call_llm(BASELINE_SYSTEM, prompt2)
    res.turns.append(AgentTurn("coder->reviewer", prompt2, out2, inp_t, out_t))
    
    res.final_artifact = coder_artifact
    return res

def run_task_a_iacp() -> RunResult:
    res = RunResult(approach="IACP v0.2", task_name="Task A (Simple)")
    
    # Turn 1: Orch -> Coder
    prompt1 = f"IACP_INIT|orch|S1|v0.2\nTASK|orch|coder|T1\ngoal: {TASK_A_PROMPT}"
    out1_raw, inp_t, out_t = call_llm(IACP_SYSTEM, prompt1)
    out1_stripped = strip_think_tags(out1_raw)
    res.turns.append(AgentTurn("orchestrator->coder", prompt1, out1_stripped, inp_t, out_t))
    
    parts = out1_stripped.split("---")
    artifact1 = parts[1].strip() if len(parts) > 1 else out1_stripped
    
    # Turn 2: Coder -> Reviewer
    prompt2 = f"RESULT|coder|reviewer|T1|ok\nartifacts: parse_csv.py\n---\n{artifact1}\n\nTASK|orch|reviewer|T2\ngoal: Review parse_csv.py"
    out2_raw, inp_t, out_t = call_llm(IACP_SYSTEM, prompt2)
    out2_stripped = strip_think_tags(out2_raw)
    res.turns.append(AgentTurn("coder->reviewer", prompt2, out2_stripped, inp_t, out_t))
    
    res.final_artifact = artifact1
    return res

# --- TASK B PIPELINE (Complex 5-agent multi-step) ---
def run_task_b_baseline() -> RunResult:
    res = RunResult(approach="BASELINE (JSON + CoT)", task_name="Task B (Complex 5-Agent)")
    
    p1 = f"Design Pydantic v2 models for: {TASK_B_PROMPT}"
    out1, i1, o1 = call_llm(BASELINE_SYSTEM, p1)
    res.turns.append(AgentTurn("orch->architect", p1, out1, i1, o1))
    art1 = extract_json(out1).get("artifact", out1)

    p2 = f"Implement Async Repo & FastAPI Router based on models:\n{art1}"
    out2, i2, o2 = call_llm(BASELINE_SYSTEM, p2)
    res.turns.append(AgentTurn("architect->backend", p2, out2, i2, o2))
    art2 = extract_json(out2).get("artifact", out2)

    p3 = f"Write pytest AsyncClient unit tests for FastAPI router and repo:\n{art2}"
    out3, i3, o3 = call_llm(BASELINE_SYSTEM, p3)
    res.turns.append(AgentTurn("backend->qa", p3, out3, i3, o3))
    art3 = extract_json(out3).get("artifact", out3)

    p4 = f"Review FastAPI application, repo, and tests for security vulnerabilities:\nApp:\n{art2}\nTests:\n{art3}"
    out4, i4, o4 = call_llm(BASELINE_SYSTEM, p4)
    res.turns.append(AgentTurn("qa->security", p4, out4, i4, o4))
    
    res.final_artifact = f"# Models & App\n{art2}\n\n# Tests\n{art3}"
    return res

def run_task_b_iacp() -> RunResult:
    res = RunResult(approach="IACP v0.2", task_name="Task B (Complex 5-Agent)")
    
    p1 = f"IACP_INIT|orch|S2|v0.2\nDEFINE|orch|S2|REQ1\ntype: requirement\n---\n{TASK_B_PROMPT}\n\nTASK|orch|arch|T1\ngoal: Design Pydantic models per REQ1"
    out1_raw, i1, o1 = call_llm(IACP_SYSTEM, p1)
    out1 = strip_think_tags(out1_raw)
    res.turns.append(AgentTurn("orch->architect", p1, out1, i1, o1))
    art1 = out1.split("---")[1].strip() if "---" in out1 else out1

    p2 = f"RESULT|arch|backend|T1|ok\nartifacts: models.py\n---\n{art1}\n\nTASK|orch|backend|T2\ngoal: Build FastAPI repo & router using models.py"
    out2_raw, i2, o2 = call_llm(IACP_SYSTEM, p2)
    out2 = strip_think_tags(out2_raw)
    res.turns.append(AgentTurn("architect->backend", p2, out2, i2, o2))
    art2 = out2.split("---")[1].strip() if "---" in out2 else out2

    p3 = f"RESULT|backend|qa|T2|ok\nartifacts: app.py\n---\n{art2}\n\nTASK|orch|qa|T3\ngoal: Write pytest test suite for app.py"
    out3_raw, i3, o3 = call_llm(IACP_SYSTEM, p3)
    out3 = strip_think_tags(out3_raw)
    res.turns.append(AgentTurn("backend->qa", p3, out3, i3, o3))
    art3 = out3.split("---")[1].strip() if "---" in out3 else out3

    p4 = f"RESULT|qa|sec|T3|ok\nartifacts: test_app.py\n---\n{art3}\n\nTASK|orch|sec|T4\ngoal: Security review app.py and test_app.py"
    out4_raw, i4, o4 = call_llm(IACP_SYSTEM, p4)
    out4 = strip_think_tags(out4_raw)
    res.turns.append(AgentTurn("qa->security", p4, out4, i4, o4))

    res.final_artifact = f"# App\n{art2}\n\n# Tests\n{art3}"
    return res

# --- TASK C PIPELINE (Error-Heavy & Recovery) ---
def run_task_c_baseline() -> RunResult:
    res = RunResult(approach="BASELINE (JSON + CoT)", task_name="Task C (Error-Heavy)")
    
    p1 = f"Task: {TASK_C_PROMPT}"
    out1, i1, o1 = call_llm(BASELINE_SYSTEM, p1)
    res.turns.append(AgentTurn("orch->coder", p1, out1, i1, o1))
    art1 = extract_json(out1).get("artifact", out1)

    error_trace = "Traceback (most recent call last):\n  File 'query.py', line 42, in execute\n    raise UnsafeQueryError('WHERE clause missing in UPDATE query!')\nUnsafeQueryError: WHERE clause missing in UPDATE query!"
    p2 = f"Code submitted:\n{art1}\n\nExecution resulted in error:\n{error_trace}\n\nPlease analyze error and request fix."
    out2, i2, o2 = call_llm(BASELINE_SYSTEM, p2)
    res.turns.append(AgentTurn("tester->coder_error", p2, out2, i2, o2))
    notes2 = extract_json(out2).get("notes", out2)

    p3 = f"Fix the reported error:\n{notes2}\n\nOriginal Code:\n{art1}"
    out3, i3, o3 = call_llm(BASELINE_SYSTEM, p3)
    res.turns.append(AgentTurn("coder->fix", p3, out3, i3, o3))
    art3 = extract_json(out3).get("artifact", out3)

    res.final_artifact = art3
    return res

def run_task_c_iacp() -> RunResult:
    res = RunResult(approach="IACP v0.2", task_name="Task C (Error-Heavy)")
    
    p1 = f"IACP_INIT|orch|S3|v0.2\nTASK|orch|coder|T1\ngoal: {TASK_C_PROMPT}"
    out1_raw, i1, o1 = call_llm(IACP_SYSTEM, p1)
    out1 = strip_think_tags(out1_raw)
    res.turns.append(AgentTurn("orch->coder", p1, out1, i1, o1))
    art1 = out1.split("---")[1].strip() if "---" in out1 else out1

    error_trace = "Traceback (most recent call last):\n  File 'query.py', line 42, in execute\n    raise UnsafeQueryError('WHERE clause missing in UPDATE query!')\nUnsafeQueryError: WHERE clause missing in UPDATE query!"
    p2 = f"ERR|tester|coder|T1|UNSAFE_QUERY\ndetail: {error_trace}\nfix: Add mandatory WHERE check in update()\nretry: yes"
    out2_raw, i2, o2 = call_llm(IACP_SYSTEM, p2)
    out2 = strip_think_tags(out2_raw)
    res.turns.append(AgentTurn("tester->coder_error", p2, out2, i2, o2))

    p3 = f"TASK|orch|coder|T2\ngoal: Fix UNSAFE_QUERY error per ERR feedback\ninput: T1_code\n---\n{art1}"
    out3_raw, i3, o3 = call_llm(IACP_SYSTEM, p3)
    out3 = strip_think_tags(out3_raw)
    res.turns.append(AgentTurn("coder->fix", p3, out3, i3, o3))
    art3 = out3.split("---")[1].strip() if "---" in out3 else out3

    res.final_artifact = art3
    return res

# ============================================================
# BLIND QUALITY JUDGE
# ============================================================
BLIND_JUDGE_SYSTEM = """
You are an expert impartial software quality evaluator.
Evaluate the provided final software artifact against the original user requirement prompt.

Rules:
1. Focus ONLY on code completeness, correctness, type safety, error handling, and specification fulfillment.
2. You have NO knowledge of what framework or communication protocol was used to generate this.
3. Score strictly between 0.0 and 10.0.

Respond strictly in JSON format:
{
  "score": 8.5,
  "reason": "Clear explanation of code quality and fulfillment..."
}
"""

def evaluate_blind_quality(prompt: str, final_artifact: str) -> tuple[float, str]:
    user_msg = f"ORIGINAL USER REQUIREMENT:\n{prompt}\n\nFINAL GENERATED ARTIFACT:\n{final_artifact}"
    text, _, _ = call_llm(BLIND_JUDGE_SYSTEM, user_msg)
    
    try:
        data = extract_json(text)
        score = float(data.get("score", 7.0))
        reason = data.get("reason", "Evaluation complete.")
        return score, reason
    except Exception:
        return 7.0, f"Raw judge response: {text[:100]}"

# ============================================================
# MAIN BENCHMARK RUNNER
# ============================================================
def main():
    console.print(Panel.fit(f"[bold blue]IACP v0.2 Open Benchmark Suite (Groq API)[/bold blue]\nModel: {MODEL_NAME}\nBaseline: JSON Structured Outputs + Chain-of-Thought"))
    
    tasks = [
        ("Task A (Simple)", TASK_A_PROMPT, run_task_a_baseline, run_task_a_iacp),
        ("Task B (Complex 5-Agent)", TASK_B_PROMPT, run_task_b_baseline, run_task_b_iacp),
        ("Task C (Error-Heavy)", TASK_C_PROMPT, run_task_c_baseline, run_task_c_iacp)
    ]
    
    summary_data = []

    for name, original_prompt, fn_base, fn_iacp in tasks:
        console.print(f"\n[bold yellow]>>> Running {name}...[/bold yellow]")
        
        base_res = fn_base()
        iacp_res = fn_iacp()

        # Blind Judge Evaluation
        b_score, b_reason = evaluate_blind_quality(original_prompt, base_res.final_artifact)
        i_score, i_reason = evaluate_blind_quality(original_prompt, iacp_res.final_artifact)

        base_res.blind_quality_score = b_score
        base_res.blind_judge_reason = b_reason
        iacp_res.blind_quality_score = i_score
        iacp_res.blind_judge_reason = i_reason

        savings = ((base_res.total_tokens - iacp_res.total_tokens) / base_res.total_tokens) * 100

        summary_data.append({
            "task": name,
            "baseline_tokens": base_res.total_tokens,
            "iacp_tokens": iacp_res.total_tokens,
            "savings_pct": savings,
            "baseline_score": b_score,
            "iacp_score": i_score,
            "quality_delta": i_score - b_score
        })

        console.print(f"  [bold]Baseline Total Tokens:[/bold] {base_res.total_tokens} (Score: {b_score}/10)")
        console.print(f"  [bold]IACP v0.2 Total Tokens:[/bold] {iacp_res.total_tokens} (Score: {i_score}/10)")
        console.print(f"  [bold green]Token Savings: {savings:.1f}%[/bold green] (Quality Delta: {i_score - b_score:+.1f})")

    # Output Summary Table
    table = Table(title="IACP v0.2 Benchmark Results Summary (Groq Llama 3.3 70B)", header_style="bold cyan")
    table.add_column("Task Benchmark", style="bold")
    table.add_column("Baseline Tokens", justify="right")
    table.add_column("IACP v0.2 Tokens", justify="right")
    table.add_column("Token Savings (%)", justify="right", style="green")
    table.add_column("Baseline Score", justify="right")
    table.add_column("IACP Score", justify="right")
    table.add_column("Quality Delta", justify="right")

    for row in summary_data:
        table.add_row(
            row["task"],
            f"{row['baseline_tokens']:,}",
            f"{row['iacp_tokens']:,}",
            f"{row['savings_pct']:.1f}%",
            f"{row['baseline_score']:.1f}",
            f"{row['iacp_score']:.1f}",
            f"{row['quality_delta']:+.1f}"
        )

    console.print("\n")
    console.print(table)

    out_file = os.path.join(os.path.dirname(__file__), "benchmark_results.json")
    with open(out_file, "w") as f:
        json.dump(summary_data, f, indent=2)

    console.print(f"\n[bold green]Benchmark done. Results: {out_file}[/bold green]")

if __name__ == "__main__":
    main()
