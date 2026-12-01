import time

import httpx

from .schemas import ProductRef


class CatalogUnavailable(Exception):
    pass


class Product(ProductRef):
    sku: str = ""
    specs: dict = {}


class CatalogClient:
    """Fetches the product list; caches it in memory for `ttl_s` seconds."""

    def __init__(self, base_url: str, timeout_s: float = 2.0, ttl_s: float = 60.0,
                 transport: httpx.AsyncBaseTransport | None = None):
        self._http = httpx.AsyncClient(base_url=base_url, timeout=timeout_s, transport=transport)
        self._ttl_s = ttl_s
        self._cache: list[Product] = []
        self._expires = 0.0

    async def products(self) -> list[Product]:
        if time.monotonic() < self._expires:
            return self._cache
        try:
            resp = await self._http.get("/products", params={"limit": 100})
            resp.raise_for_status()
            items = [Product(**{**p, "id": str(p["id"])}) for p in resp.json()["data"]]
        except (httpx.HTTPError, KeyError, TypeError, ValueError) as exc:
            # Stale data is not served: prices must come from a live catalog.
            raise CatalogUnavailable(repr(exc)) from exc
        self._cache, self._expires = items, time.monotonic() + self._ttl_s
        return items

    async def aclose(self) -> None:
        await self._http.aclose()
