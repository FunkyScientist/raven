"""Tiny client for the Raven alert API.

- Standard library only (Python 3.9+).
- Never raises by default: failures return ``Result(ok=False, error=...)`` and are logged.
- 3 s timeout, one retry on network errors with the same Idempotency-Key.

    from raven_alerts import Raven

    raven = Raven(os.environ["RAVEN_URL"], os.environ["RAVEN_KEY"])
    raven.critical("Payment sync failed", "Stripe webhook 500 x3",
                   tags=["payments"], metadata={"orderId": "A-1029"}, dedupe_key="stripe-sync")

    raven.send_async("warning", "Disk 85%", "db-1 /var at 85%")  # fire and forget
"""

from __future__ import annotations

import base64
import json
import logging
import mimetypes
import os
import socket
import threading
import urllib.error
import urllib.request
import uuid
from dataclasses import dataclass, field
from typing import Any, Dict, List, Optional

__all__ = ["Raven", "Result", "RavenError", "RavenRequestError", "attach_file", "attach_bytes", "attach_url"]
__version__ = "0.1.0"

log = logging.getLogger("raven_alerts")

# A private table: the module-level mimetypes functions read the Windows registry,
# which maps .csv to Excel and varies between machines.
_types = mimetypes.MimeTypes()


@dataclass
class RavenError:
    code: str
    message: str
    status: Optional[int] = None
    retry_after: Optional[float] = None


@dataclass
class Result:
    ok: bool
    alert_id: Optional[str] = None
    deduplicated: bool = False
    count: Optional[int] = None
    deliveries: List[Dict[str, Any]] = field(default_factory=list)
    error: Optional[RavenError] = None

    def __bool__(self) -> bool:
        return self.ok


class RavenRequestError(Exception):
    """Raised only when the client was created with ``raise_on_error=True``."""

    def __init__(self, error: RavenError):
        super().__init__(f"raven: {error.status or 'network'} {error.code}: {error.message}")
        self.error = error


def attach_bytes(filename: str, data: bytes, content_type: Optional[str] = None) -> Dict[str, str]:
    return {
        "filename": filename,
        "contentType": content_type or _types.guess_type(filename)[0] or "application/octet-stream",
        "contentBase64": base64.b64encode(data).decode("ascii"),
    }


def attach_file(path: str, filename: Optional[str] = None, content_type: Optional[str] = None) -> Dict[str, str]:
    with open(path, "rb") as f:
        return attach_bytes(filename or os.path.basename(path), f.read(), content_type)


def attach_url(url: str, filename: Optional[str] = None) -> Dict[str, str]:
    """A file Raven downloads itself."""
    a = {"url": url}
    if filename:
        a["filename"] = filename
    return a


class Raven:
    def __init__(
        self,
        url: str,
        key: str,
        *,
        timeout: float = 3.0,
        raise_on_error: bool = False,
        logger: Optional[logging.Logger] = None,
    ):
        self.url = url.rstrip("/")
        self.key = key
        self.timeout = timeout
        self.raise_on_error = raise_on_error
        self.log = logger or log

    # --- sending ----------------------------------------------------------------

    def alert(
        self,
        message: str,
        *,
        level: str = "info",
        subject: Optional[str] = None,
        format: Optional[str] = None,
        tags: Optional[List[str]] = None,
        channels: Optional[List[str]] = None,
        destinations: Optional[List[str]] = None,
        attachments: Optional[List[Dict[str, str]]] = None,
        metadata: Optional[Dict[str, Any]] = None,
        dedupe_key: Optional[str] = None,
        expires_in: Optional[str] = None,
    ) -> Result:
        body: Dict[str, Any] = {"level": level, "message": message}
        for k, v in (
            ("subject", subject),
            ("format", format),
            ("tags", tags),
            ("channels", channels),
            ("destinations", destinations),
            ("attachments", attachments),
            ("metadata", metadata),
            ("dedupeKey", dedupe_key),
            ("expiresIn", expires_in),
        ):
            if v:
                body[k] = v

        idem = str(uuid.uuid4())
        err = RavenError("unknown", "not sent")
        for _ in range(2):
            data, err = self._request("POST", "/v1/alerts", body, idem)
            if err is None:
                return Result(
                    ok=True,
                    alert_id=data.get("alertId"),
                    deduplicated=bool(data.get("deduplicated")),
                    count=data.get("count"),
                    deliveries=data.get("deliveries") or [],
                )
            if err.status is not None:
                break  # HTTP errors aren't retried; network errors are, once
        return self._fail(err)

    def info(self, subject: str, message: str, **kw: Any) -> Result:
        return self.alert(message, level="info", subject=subject, **kw)

    def warning(self, subject: str, message: str, **kw: Any) -> Result:
        return self.alert(message, level="warning", subject=subject, **kw)

    def critical(self, subject: str, message: str, **kw: Any) -> Result:
        return self.alert(message, level="critical", subject=subject, **kw)

    def send_async(self, level: str, subject: str, message: str, **kw: Any) -> threading.Thread:
        """Send on a daemon thread; never blocks the caller."""
        t = threading.Thread(target=self.alert, args=(message,), kwargs={"level": level, "subject": subject, **kw}, daemon=True)
        t.start()
        return t

    # --- discovery --------------------------------------------------------------

    def destinations(self) -> List[Dict[str, Any]]:
        """Destinations and channels this key can use (empty list on failure)."""
        data, err = self._request("GET", "/v1/destinations")
        if err:
            self._fail(err)
            return []
        return data.get("destinations", [])

    def ping(self) -> bool:
        _, err = self._request("GET", "/v1/ping")
        return err is None

    # --- internals --------------------------------------------------------------

    def _fail(self, err: RavenError) -> Result:
        if self.raise_on_error:
            raise RavenRequestError(err)
        try:
            self.log.error("raven alert failed: %s: %s", err.code, err.message)
        except Exception:  # never let logging crash the host app
            pass
        return Result(ok=False, error=err)

    def _request(self, method: str, path: str, body: Any = None, idem: Optional[str] = None):
        headers = {"Authorization": f"Bearer {self.key}", "User-Agent": f"raven-python/{__version__}"}
        payload = None
        if body is not None:
            payload = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"
        if idem:
            headers["Idempotency-Key"] = idem
        req = urllib.request.Request(self.url + path, data=payload, method=method, headers=headers)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as res:
                raw = res.read()
                return (json.loads(raw) if raw else {}), None
        except urllib.error.HTTPError as e:
            try:
                detail = json.loads(e.read() or b"{}")
            except ValueError:
                detail = {}
            ra = e.headers.get("Retry-After") if e.headers else None
            return None, RavenError(
                code=str(detail.get("code", "http_error")),
                message=str(detail.get("detail", e.reason)),
                status=e.code,
                retry_after=float(ra) if ra and ra.replace(".", "", 1).isdigit() else None,
            )
        except (socket.timeout, TimeoutError):
            return None, RavenError("timeout", f"no response within {self.timeout}s")
        except (urllib.error.URLError, OSError, ValueError) as e:
            return None, RavenError("network_error", str(getattr(e, "reason", e)))
