# AI advisor

FastAPI chatbot recommending Mini PCs: catalog table goes into the system prompt, Claude must answer via a forced `recommend` tool, and returned product ids are validated against the catalog (unknown ids dropped).
Env: `ANTHROPIC_API_KEY` (missing -> `/chat` 503 `llm_not_configured`), `CATALOG_URL`, `MODEL` (default `claude-haiku-5-5`). Run tests: `pip install -r requirements.txt && pytest`.
Endpoints: `POST /chat`, `GET /healthz`; envelope `{"data":...}` / `{"error":{"code","message"}}`.

```mermaid
sequenceDiagram
  Client->>Gateway: POST /chat
  Gateway->>AI: POST /chat
  AI->>Catalog: GET /products?limit=100 (cached 60s)
  Catalog-->>AI: products
  AI->>Claude: system=catalog table, tool recommend
  Claude-->>AI: reply + product ids
  AI->>AI: drop ids not in catalog
  AI-->>Gateway: reply + products
  Gateway-->>Client: reply + products
```
