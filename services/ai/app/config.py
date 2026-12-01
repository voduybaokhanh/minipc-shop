import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Settings:
    catalog_url: str
    anthropic_api_key: str
    model: str
    max_tokens: int = 600
    catalog_timeout_s: float = 2.0
    catalog_ttl_s: float = 60.0
    llm_timeout_s: float = 20.0

    @classmethod
    def from_env(cls) -> "Settings":
        return cls(
            catalog_url=os.getenv("CATALOG_URL", "http://localhost:8080").rstrip("/"),
            anthropic_api_key=os.getenv("ANTHROPIC_API_KEY", ""),
            model=os.getenv("MODEL", "claude-haiku-5-5"),
        )
