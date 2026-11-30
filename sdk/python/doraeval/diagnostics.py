from __future__ import annotations

import re
import traceback
from typing import Any

_sensitive = {"authorization", "proxyauthorization", "cookie", "setcookie", "password", "passwd", "apikey", "xapikey", "token", "accesstoken", "refreshtoken", "clientsecret", "secret", "signingkey"}

def redact_text(value: str) -> str:
    value = re.sub(r"(?i)\bBearer\s+[^\s\"'<>]+", "Bearer [REDACTED]", value)
    value = re.sub(r"(?i)((?:api[_-]?key|access[_-]?token|refresh[_-]?token|password|client[_-]?secret|authorization|cookie)[\"']?\s*[=:]\s*[\"']?)[^\s,\"';&<>]+", r"\1[REDACTED]", value)
    value = re.sub(r"\bsk-[A-Za-z0-9_-]{12,}\b", "[REDACTED]", value)
    return re.sub(r"(?i)([?&](?:token|api_key|key|password|secret|access_token)=)[^&#\s\"']+", r"\1[REDACTED]", value)

def redact(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: "[REDACTED]" if re.sub(r"[-_.]", "", str(key).lower()) in _sensitive else redact(child) for key, child in value.items()}
    if isinstance(value, (list, tuple)):
        return [redact(child) for child in value]
    if isinstance(value, str):
        return redact_text(value)
    return value

def error_info(error: BaseException) -> dict[str, Any]:
    return redact({"type": type(error).__name__, "message": str(error),
        "stacktrace": "".join(traceback.format_exception(type(error), error, error.__traceback__)),
        "httpStatus": getattr(error, "status_code", getattr(error, "status", None)),
        "requestId": getattr(error, "request_id", None), "details": getattr(error, "body", None),
        "cause": str(error.__cause__) if error.__cause__ else None})
