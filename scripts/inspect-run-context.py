"""Read one stopped harness snapshot. Print sizes and identifiers, never prompts or tool bodies."""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import re
import sqlite3
from contextlib import closing


def artifact(state, ref):
    if not re.fullmatch("sha256:[0-9a-f]{64}", ref):
        raise ValueError("invalid reference")
    path = state / "artifacts" / "objects" / ref[7:]
    if path.is_symlink():
        raise ValueError("unsafe path")
    data = path.read_bytes()
    if hashlib.sha256(data).hexdigest() != ref[7:]:
        raise ValueError("wrong digest")
    return data


def measure_tool(item, prompt):
    result = item.get("result") or {}
    texts = [c["text"] for c in result.get("content", []) if c.get("type") == "text"]
    structured = result.get("structured_content")
    metric = {"tool": item["tool"], "status": item.get("status"),
              "text_bytes": sum(len(s.encode()) for s in texts)}
    if structured is not None and len(texts) == 1:
        try:
            metric["same_structured_content"] = json.loads(texts[0]) == structured
        except ValueError:
            metric["same_structured_content"] = False
    if item["tool"] == "rd_guide" and structured:
        bundle = structured["result"]["bundle"]
        block = bundle["must"].encode()
        metric.update(skills=[(s["name"], s["version"]) for s in bundle["skills"]],
                      bundle_bytes=len(block), references=len(bundle.get("references") or []),
                      same_block_in_stdin=bool(block) and block in prompt)
    return metric


def measure(stdout, prompt):
    commands, tools, totals = [], [], []
    payload, repeated, invalid = None, None, 0
    for line in stdout.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            invalid += 1
            continue
        if event["type"] == "turn.completed":
            totals.append(event.get("usage"))
        if event["type"] != "item.completed":
            continue
        item = event["item"]
        if item["type"] == "command_execution":
            commands.append(len(item["aggregated_output"].encode()))
        elif item["type"] == "mcp_tool_call":
            tools.append(measure_tool(item, prompt))
            if item["tool"] == "rd_submit":
                payload = item["arguments"].get("payload")
                repeated = None
        elif item["type"] == "agent_message" and payload is not None:
            try:
                repeated = json.loads(item["text"]) == payload
            except ValueError:
                repeated = False
    return {"commands_bytes": commands, "command_total_bytes": sum(commands),
            "mcp": tools, "last_message_matches_submit": repeated,
            "invalid_lines": invalid, "turn_completed_count": len(totals)}, totals


def inspect_attempt(state, row):
    tr = json.loads(artifact(state, row["transcript_ref"]))
    if (tr["operation_key"] != "attempt:" + row["id"] or
            tr["input"]["id"] != row["input_ref"]):
        raise ValueError("wrong attempt")
    manifest = json.loads(artifact(state, row["input_ref"]))
    if (manifest["prompt"] != tr["stdin"] or
            manifest["binding"]["run_id"] != row["run_id"] or
            manifest["binding"]["role"] != row["role"] or
            tr["stdin"]["id"] != "sha256:" + tr["stdin"]["hash"]):
        raise ValueError("wrong prompt")
    prompt = artifact(state, tr["stdin"]["id"])
    result, totals = measure(base64.b64decode(tr["stdout"], validate=True), prompt)
    usage = json.loads(row["usage_json"])
    result.update(requested_model=manifest["requested"]["model"],
                  requested_effort=manifest["requested"]["effort"],
                  stdin_bytes=len(prompt), exit_code=tr.get("exit_code"),
                  truncated=tr.get("truncated"), timed_out=tr.get("timed_out"),
                  transcript_matches_attempt=tr["usage"] == usage)
    fields = ("input_tokens", "cached_input_tokens", "output_tokens", "reasoning_output_tokens",
              "cache_write_input_tokens")
    counts = {k: usage[k]["value"] if usage.get(k, {}).get("known") else None for k in fields}
    result["attempt_tokens"] = counts
    result["frame_matches_attempt"] = None
    if len(totals) == 1 and isinstance(totals[0], dict):
        result["frame_matches_attempt"] = all(totals[0].get(k) == counts[k] for k in fields)
    return result


def inspect(state, run):
    db = state / "state.sqlite"
    wal = state / "state.sqlite-wal"
    if wal.exists() and wal.stat().st_size:
        raise ValueError("use a stopped, checkpointed copy")
    with closing(sqlite3.connect(db.as_uri() + "?mode=ro&immutable=1", uri=True)) as conn:
        conn.row_factory = sqlite3.Row
        if not conn.execute("SELECT 1 FROM runs WHERE id=?", (run,)).fetchone():
            raise ValueError("run not found")
        report = {"run_id": run, "scope": "attempts_only", "attempts": []}
        for row in conn.execute("SELECT id,run_id,role,transcript_ref,input_ref,usage_json "
                                "FROM attempts WHERE run_id=? ORDER BY id", (run,)):
            entry = {"attempt_id": row["id"], "role": row["role"]}
            try:
                entry.update(inspect_attempt(state, row))
            except (KeyError, ValueError, TypeError, AttributeError, OSError):
                entry["error"] = "missing_invalid_or_unbound_evidence"
            report["attempts"].append(entry)
        return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("state", type=Path, help="stopped state directory with empty WAL")
    parser.add_argument("run_id")
    args = parser.parse_args()
    try:
        report = inspect(args.state.resolve(), args.run_id)
    except (ValueError, OSError, sqlite3.Error):
        parser.error("check the stopped snapshot, empty WAL, schema and run ID")
    print(json.dumps(report, ensure_ascii=False, indent=2))
    if any("error" in a or a.get("invalid_lines") or a.get("truncated") or
           a.get("turn_completed_count", 0) > 1 or
           a.get("frame_matches_attempt") is False or not a.get("transcript_matches_attempt")
           for a in report["attempts"]):
        raise SystemExit(1)
