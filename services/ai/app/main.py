import contextvars
import json
import logging
import time
import uuid
from contextlib import asynccontextmanager

from anthropic import AsyncAnthropic
from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from .advisor import Advisor, LlmError, LlmNotConfigured
from .catalog import CatalogClient, CatalogUnavailable
from .config import Settings
from .schemas import ChatReply, ChatRequest

request_id_var: contextvars.ContextVar[str] = contextvars.ContextVar("request_id", default="-")
_STD = set(logging.makeLogRecord({}).__dict__) | {"message"}


class JsonFormatter(logging.Formatter):
    def format(self, record: logging.LogRecord) -> str:
        out = {"ts": self.formatTime(record), "level": record.levelname, "logger": record.name,
               "msg": record.getMessage(), "requestId": request_id_var.get()}
        out.update({k: v for k, v in record.__dict__.items() if k not in _STD})
        return json.dumps(out, default=str)


def _setup_logging() -> None:
    h = logging.StreamHandler()
    h.setFormatter(JsonFormatter())
    logging.basicConfig(level=logging.INFO, handlers=[h], force=True)


def _err(status: int, code: str, message: str) -> JSONResponse:
    return JSONResponse({"error": {"code": code, "message": message}}, status_code=status)


def create_app(settings: Settings | None = None, catalog: CatalogClient | None = None,
               llm=None) -> FastAPI:
    """llm/catalog are injectable so tests run without network."""
    s = settings or Settings.from_env()
    catalog = catalog or CatalogClient(s.catalog_url, s.catalog_timeout_s, s.catalog_ttl_s)
    if llm is None and s.anthropic_api_key:
        llm = AsyncAnthropic(api_key=s.anthropic_api_key, timeout=s.llm_timeout_s, max_retries=1)
    advisor = Advisor(llm, s.model, s.max_tokens)
    log = logging.getLogger("api")

    @asynccontextmanager
    async def lifespan(_: FastAPI):
        _setup_logging()
        if not advisor.configured:
            log.warning("ANTHROPIC_API_KEY missing: /chat will return 503")
        yield
        await catalog.aclose()

    app = FastAPI(title="minipc-ai", lifespan=lifespan)

    @app.middleware("http")
    async def request_log(request: Request, call_next):
        rid = request.headers.get("x-request-id") or uuid.uuid4().hex
        request_id_var.set(rid)
        start = time.monotonic()
        response = await call_next(request)
        response.headers["x-request-id"] = rid
        log.info("request", extra={"method": request.method, "path": request.url.path,
                                   "status": response.status_code,
                                   "ms": round((time.monotonic() - start) * 1000)})
        return response

    @app.exception_handler(RequestValidationError)
    async def _invalid(_: Request, __: RequestValidationError):
        return _err(422, "invalid_request", "invalid request body")

    @app.exception_handler(Exception)
    async def _unexpected(_: Request, exc: Exception):
        log.exception("unhandled error")
        return _err(500, "internal_error", "internal error")

    @app.get("/healthz")
    async def healthz():
        return {"data": {"status": "ok"}}

    @app.post("/chat")
    async def chat(body: ChatRequest):
        if not advisor.configured:
            return _err(503, "llm_not_configured", "AI advisor is not configured")
        try:
            products = await catalog.products()
        except CatalogUnavailable as exc:
            log.error("catalog unavailable", extra={"cause": str(exc)})
            return _err(502, "catalog_unavailable", "product catalog is unavailable")
        try:
            result: ChatReply = await advisor.chat(body.message, body.history, products)
        except LlmNotConfigured:
            return _err(503, "llm_not_configured", "AI advisor is not configured")
        except LlmError as exc:
            log.error("llm error", extra={"cause": str(exc)})
            return _err(502, "llm_unavailable", "AI advisor failed, try again later")
        return {"data": result.model_dump()}

    return app


app = create_app()
