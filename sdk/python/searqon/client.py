"""
High-speed HTTP client for Searqon (Sync and Async).
"""

from typing import Any, Dict, List, Optional
import httpx

from .exceptions import (
    SearqonAPIError,
    SearqonBlockedError,
    SearqonConnectionError,
    SearqonError,
    SearqonRateLimitError,
)
from .models import (
    CrawlResult,
    MapResult,
    PipelineResponse,
    ScrapeResult,
    SearchResponse,
)


def _handle_response_error(response: httpx.Response, *, force: bool = False) -> None:
    """Translate HTTP status codes and API payloads into typed exceptions."""
    if response.is_success and not force:
        return

    status_code = response.status_code
    error_msg = f"HTTP {status_code}"
    error_type: Optional[str] = None
    retryable = False
    details: Any = None

    try:
        body = response.json()
        if isinstance(body, dict):
            details = body
            retryable_set = False
            raw_err = body.get("message") or body.get("error")
            if isinstance(raw_err, dict):
                error_msg = str(raw_err.get("message") or raw_err.get("details") or raw_err)
                error_type = (
                    raw_err.get("code")
                    or raw_err.get("error_code")
                    or raw_err.get("error_type")
                )
                if "retryable" in raw_err:
                    retryable = bool(raw_err.get("retryable"))
                    retryable_set = True
            elif raw_err is not None:
                error_msg = str(raw_err)
            error_type = (
                error_type
                or body.get("error_code")
                or body.get("error_type")
                or body.get("type")
            )
            if not error_type and isinstance(body.get("error"), str):
                error_type = body["error"]
            if "retryable" in body:
                retryable = bool(body.get("retryable"))
                retryable_set = True
            if not retryable_set and status_code in (429, 503, 504):
                retryable = True
    except Exception:
        error_msg = response.text or error_msg
        if status_code in (429, 503, 504):
            retryable = True

    if len(error_msg) > 1000:
        error_msg = error_msg[:1000] + "... [truncated]"

    if status_code == 429:
        raise SearqonRateLimitError(
            message=error_msg,
            status_code=status_code,
            error_type=error_type or "RATE_LIMITED",
            retryable=True,
            details=details,
        )
    upper_type = str(error_type).upper() if error_type else ""
    if status_code in (401, 403) or (
        "BLOCKED" in upper_type or "BOT_DETECTED" in upper_type or "CAPTCHA" in upper_type
    ):
        raise SearqonBlockedError(
            message=error_msg,
            status_code=status_code,
            error_type=error_type,
            retryable=retryable,
            details=details,
        )

    raise SearqonAPIError(
        message=error_msg,
        status_code=status_code,
        error_type=error_type,
        retryable=retryable,
        details=details,
    )


def _parse_json_body(resp: httpx.Response) -> Any:
    try:
        return resp.json()
    except Exception as err:
        raise SearqonAPIError(
            message=f"Invalid JSON response from server: {resp.text[:300]}",
            status_code=resp.status_code,
            details=resp.text,
        ) from err


def _validate_pdf_response(resp: httpx.Response) -> bytes:
    content = resp.content
    ct = resp.headers.get("content-type", "").lower()
    if not content or ("application/pdf" not in ct and not content.startswith(b"%PDF-")):
        raise SearqonAPIError(
            message=f"Expected PDF response, got {ct or 'unknown'}: {resp.text[:300]}",
            status_code=resp.status_code,
            error_type="INVALID_PDF",
            details=resp.text,
        )
    return content


def _merge_headers(
    base: Dict[str, str], extra: Optional[Dict[str, str]] = None
) -> Optional[Dict[str, str]]:
    if not base and not extra:
        return None
    merged = dict(base)
    if extra:
        merged.update(extra)
    return merged


class Searqon:
    """
    Synchronous client for the Searqon Web Intelligence Engine.

    Example:
        >>> from searqon import Searqon
        >>> client = Searqon("http://localhost:7493")
        >>> resp = client.search("latest ai agents", limit=5)
        >>> print(resp.results[0].title)
    """

    def __init__(
        self,
        base_url: str = "http://localhost:7493",
        api_key: Optional[str] = None,
        searxng_url: Optional[str] = None,
        timeout: float = 30.0,
        client: Optional[httpx.Client] = None,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.searxng_url = searxng_url.rstrip("/") if searxng_url else None
        self._auth_headers: Dict[str, str] = {}
        if api_key:
            self._auth_headers["Authorization"] = f"Bearer {api_key}"
        if self.searxng_url:
            self._auth_headers["X-Searxng-URL"] = self.searxng_url

        headers = {
            "Content-Type": "application/json",
            "User-Agent": "Searqon-Python-SDK/0.1.0",
            **self._auth_headers,
        }

        self._client = client or httpx.Client(
            base_url=self.base_url,
            headers=headers,
            timeout=timeout,
        )
        self._owns_client = client is None

    def __enter__(self) -> "Searqon":
        return self

    def __exit__(self, exc_type: Any, exc_val: Any, exc_tb: Any) -> None:
        self.close()

    def close(self) -> None:
        """Close the underlying HTTP client session."""
        if self._owns_client:
            self._client.close()

    def _post(
        self,
        endpoint: str,
        json_data: Dict[str, Any],
        headers: Optional[Dict[str, str]] = None,
    ) -> Any:
        try:
            resp = self._client.post(
                endpoint,
                json=json_data,
                headers=_merge_headers(self._auth_headers, headers),
            )
        except (httpx.ConnectError, httpx.ConnectTimeout, httpx.NetworkError) as err:
            raise SearqonConnectionError(f"Failed to connect to Searqon at {self.base_url}: {err}") from err
        except httpx.TimeoutException as err:
            raise SearqonConnectionError(f"Request to {endpoint} timed out: {err}") from err

        _handle_response_error(resp)
        try:
            body = resp.json()
        except Exception as err:
            raise SearqonAPIError(
                message=f"Invalid JSON response from server: {resp.text[:300]}",
                status_code=resp.status_code,
                details=resp.text,
            ) from err

        if isinstance(body, dict):
            if body.get("success") is False:
                _handle_response_error(resp, force=True)
            if "data" in body and body.get("success") is True:
                return body["data"]
        return body

    def search(
        self,
        query: str,
        limit: int = 5,
        scrape: bool = True,
        bypass_cache: bool = False,
        max_words: int = 0,
        max_tokens: int = 0,
        summarize: bool = False,
        extract_schema: Optional[str] = None,
        searxng_url: Optional[str] = None,
    ) -> SearchResponse:
        """
        Execute multi-source search query with optional inline scraping.

        Args:
            query: The search query string.
            limit: Maximum search results to return (clamped 1-50 on server).
            scrape: Whether to fetch and extract full page content.
            bypass_cache: If True, bypass cache and fetch fresh results.
            max_words: Truncate scraped content to this word count (0 for full).
            max_tokens: Truncate content to token budget.
            summarize: If True, generate an AI summary across ranked results.
            extract_schema: Optional structured schema prompt.
            searxng_url: Optional custom SearXNG instance URL to query.
        """
        payload: Dict[str, Any] = {
            "query": query,
            "limit": limit,
            "scrape": scrape,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "max_tokens": max_tokens,
            "summarize": summarize,
        }
        if extract_schema:
            payload["extract_schema"] = extract_schema

        target_searxng = searxng_url or self.searxng_url
        req_headers = None
        if target_searxng:
            payload["searxng_url"] = target_searxng
            req_headers = {"X-Searxng-URL": target_searxng}

        data = self._post("/search", payload, headers=req_headers)
        return SearchResponse.model_validate(data)

    def scrape(
        self,
        url: str,
        format: str = "markdown",
        bypass_cache: bool = False,
        max_words: int = 0,
        max_tokens: int = 0,
        chunk: bool = False,
        extract_schema: Optional[str] = None,
        stealth_level: str = "auto",
    ) -> ScrapeResult:
        """
        Scrape a single URL with 4-tier anti-bot escalation.

        Args:
            url: Target web page URL.
            format: Output format ('markdown', 'text', 'html').
            bypass_cache: If True, force re-fetching page.
            max_words: Truncate content word limit.
            max_tokens: Token count limit for content.
            chunk: If True, return pre-chunked semantic passages.
            extract_schema: Optional schema prompt for extraction.
            stealth_level: 'auto', 'fast_http', 'spoofed_headers', 'headless', 'proxy'.
        """
        payload: Dict[str, Any] = {
            "url": url,
            "format": format,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "max_tokens": max_tokens,
            "chunk": chunk,
            "stealth_level": stealth_level,
        }
        if extract_schema:
            payload["extract_schema"] = extract_schema

        data = self._post("/scrape", payload)
        return ScrapeResult.model_validate(data)

    def scrape_chunked(
        self,
        url: str,
        format: str = "markdown",
        bypass_cache: bool = False,
        max_words: int = 0,
        max_tokens: int = 0,
        extract_schema: Optional[str] = None,
        stealth_level: str = "auto",
    ) -> ScrapeResult:
        """Scrape a single URL and return pre-computed semantic chunks."""
        payload: Dict[str, Any] = {
            "url": url,
            "format": format,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "max_tokens": max_tokens,
            "chunk": True,
            "stealth_level": stealth_level,
        }
        if extract_schema:
            payload["extract_schema"] = extract_schema

        data = self._post("/scrape/chunked", payload)
        return ScrapeResult.model_validate(data)

    def batch_scrape(
        self,
        urls: List[str],
        format: str = "markdown",
        bypass_cache: bool = False,
        max_words: int = 0,
        stealth_level: str = "auto",
    ) -> List[ScrapeResult]:
        """Scrape multiple URLs in parallel."""
        payload = {
            "urls": urls,
            "format": format,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "stealth_level": stealth_level,
        }
        data = self._post("/scrape/batch", payload)
        results = data.get("results", data) if isinstance(data, dict) else (data or [])
        return [ScrapeResult.model_validate(item) for item in results]

    def pipeline(
        self,
        query: str,
        max_sources: int = 5,
        bypass_cache: bool = False,
        searxng_url: Optional[str] = None,
    ) -> PipelineResponse:
        """
        Execute one-shot RAG pipeline: Search -> Scrape -> BM25 Chunking.

        Args:
            query: User search query or question.
            max_sources: Max sources to discover and scrape (1-10).
            bypass_cache: If True, bypass cache.
            searxng_url: Optional custom SearXNG instance URL to query.
        """
        payload: Dict[str, Any] = {
            "query": query,
            "max_sources": max_sources,
            "bypass_cache": bypass_cache,
        }
        target_searxng = searxng_url or self.searxng_url
        req_headers = None
        if target_searxng:
            payload["searxng_url"] = target_searxng
            req_headers = {"X-Searxng-URL": target_searxng}

        data = self._post("/pipeline", payload, headers=req_headers)
        return PipelineResponse.model_validate(data)

    def map(self, url: str, limit: int = 50) -> MapResult:
        """Discover outbound links and URL hierarchy on a domain."""
        payload = {"url": url, "limit": limit}
        data = self._post("/map", payload)
        return MapResult.model_validate(data)

    def crawl(
        self,
        url: str,
        limit: int = 10,
        depth: Optional[int] = None,
        max_depth: int = 2,
    ) -> CrawlResult:
        """Crawl a website up to a specified depth limit."""
        payload: Dict[str, Any] = {
            "url": url,
            "limit": limit,
            "max_depth": max_depth,
        }
        if depth is not None:
            payload["depth"] = depth
        data = self._post("/crawl", payload)
        return CrawlResult.model_validate(data)

    def extract(
        self,
        url: str,
        selectors: Optional[Dict[str, str]] = None,
        schema: Optional[str] = None,
        bypass_cache: bool = False,
    ) -> Dict[str, Any]:
        """Extract structured data using CSS selectors or schema."""
        payload: Dict[str, Any] = {
            "url": url,
            "bypass_cache": bypass_cache,
            "selectors": selectors or {},
        }
        if schema:
            payload["schema"] = schema
        return self._post("/extract", payload)

    def health(self) -> Dict[str, Any]:
        """Check Searqon server health status."""
        try:
            resp = self._client.get("/health", headers=self._auth_headers or None)
        except Exception as err:
            raise SearqonConnectionError(f"Health check failed: {err}") from err
        _handle_response_error(resp)
        body = _parse_json_body(resp)
        if isinstance(body, dict):
            if body.get("success") is False:
                _handle_response_error(resp, force=True)
            return body.get("data", body)
        return body

    def pdf(self, url: str) -> bytes:
        """Render target page as a PDF document and return raw binary bytes."""
        try:
            resp = self._client.post(
                "/pdf",
                json={"url": url, "format": "pdf"},
                headers=self._auth_headers or None,
            )
        except (httpx.ConnectError, httpx.ConnectTimeout, httpx.NetworkError) as err:
            raise SearqonConnectionError(f"Failed to connect to Searqon at {self.base_url}: {err}") from err
        except httpx.TimeoutException as err:
            raise SearqonConnectionError(f"Request to /pdf timed out: {err}") from err

        _handle_response_error(resp)
        return _validate_pdf_response(resp)

    screenshot = pdf


class AsyncSearqon:
    """
    Asynchronous client for the Searqon Web Intelligence Engine.

    Example:
        >>> import asyncio
        >>> from searqon import AsyncSearqon
        >>> async def main():
        ...     async with AsyncSearqon("http://localhost:7493") as client:
        ...         resp = await client.search("gemini flash", limit=3)
        ...         print(resp.total)
        >>> asyncio.run(main())
    """

    def __init__(
        self,
        base_url: str = "http://localhost:7493",
        api_key: Optional[str] = None,
        searxng_url: Optional[str] = None,
        timeout: float = 30.0,
        client: Optional[httpx.AsyncClient] = None,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.searxng_url = searxng_url.rstrip("/") if searxng_url else None
        self._auth_headers: Dict[str, str] = {}
        if api_key:
            self._auth_headers["Authorization"] = f"Bearer {api_key}"
        if self.searxng_url:
            self._auth_headers["X-Searxng-URL"] = self.searxng_url

        headers = {
            "Content-Type": "application/json",
            "User-Agent": "Searqon-Python-SDK/0.1.0",
            **self._auth_headers,
        }

        self._client = client or httpx.AsyncClient(
            base_url=self.base_url,
            headers=headers,
            timeout=timeout,
        )
        self._owns_client = client is None

    async def __aenter__(self) -> "AsyncSearqon":
        return self

    async def __aexit__(self, exc_type: Any, exc_val: Any, exc_tb: Any) -> None:
        await self.aclose()

    async def aclose(self) -> None:
        """Close the underlying async HTTP client session."""
        if self._owns_client:
            await self._client.aclose()

    async def _post(
        self,
        endpoint: str,
        json_data: Dict[str, Any],
        headers: Optional[Dict[str, str]] = None,
    ) -> Any:
        try:
            resp = await self._client.post(
                endpoint,
                json=json_data,
                headers=_merge_headers(self._auth_headers, headers),
            )
        except (httpx.ConnectError, httpx.ConnectTimeout, httpx.NetworkError) as err:
            raise SearqonConnectionError(f"Failed to connect to Searqon at {self.base_url}: {err}") from err
        except httpx.TimeoutException as err:
            raise SearqonConnectionError(f"Request to {endpoint} timed out: {err}") from err

        _handle_response_error(resp)
        try:
            body = resp.json()
        except Exception as err:
            raise SearqonAPIError(
                message=f"Invalid JSON response from server: {resp.text[:300]}",
                status_code=resp.status_code,
                details=resp.text,
            ) from err

        if isinstance(body, dict):
            if body.get("success") is False:
                _handle_response_error(resp, force=True)
            if "data" in body and body.get("success") is True:
                return body["data"]
        return body

    async def search(
        self,
        query: str,
        limit: int = 5,
        scrape: bool = True,
        bypass_cache: bool = False,
        max_words: int = 0,
        max_tokens: int = 0,
        summarize: bool = False,
        extract_schema: Optional[str] = None,
        searxng_url: Optional[str] = None,
    ) -> SearchResponse:
        """Execute async search query with optional inline scraping."""
        payload: Dict[str, Any] = {
            "query": query,
            "limit": limit,
            "scrape": scrape,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "max_tokens": max_tokens,
            "summarize": summarize,
        }
        if extract_schema:
            payload["extract_schema"] = extract_schema

        target_searxng = searxng_url or self.searxng_url
        req_headers = None
        if target_searxng:
            payload["searxng_url"] = target_searxng
            req_headers = {"X-Searxng-URL": target_searxng}

        data = await self._post("/search", payload, headers=req_headers)
        return SearchResponse.model_validate(data)

    async def scrape(
        self,
        url: str,
        format: str = "markdown",
        bypass_cache: bool = False,
        max_words: int = 0,
        max_tokens: int = 0,
        chunk: bool = False,
        extract_schema: Optional[str] = None,
        stealth_level: str = "auto",
    ) -> ScrapeResult:
        """Scrape a single URL asynchronously."""
        payload: Dict[str, Any] = {
            "url": url,
            "format": format,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "max_tokens": max_tokens,
            "chunk": chunk,
            "stealth_level": stealth_level,
        }
        if extract_schema:
            payload["extract_schema"] = extract_schema

        data = await self._post("/scrape", payload)
        return ScrapeResult.model_validate(data)

    async def scrape_chunked(
        self,
        url: str,
        format: str = "markdown",
        bypass_cache: bool = False,
        max_words: int = 0,
        max_tokens: int = 0,
        extract_schema: Optional[str] = None,
        stealth_level: str = "auto",
    ) -> ScrapeResult:
        """Scrape a single URL asynchronously and return pre-computed semantic chunks."""
        payload: Dict[str, Any] = {
            "url": url,
            "format": format,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "max_tokens": max_tokens,
            "chunk": True,
            "stealth_level": stealth_level,
        }
        if extract_schema:
            payload["extract_schema"] = extract_schema

        data = await self._post("/scrape/chunked", payload)
        return ScrapeResult.model_validate(data)

    async def batch_scrape(
        self,
        urls: List[str],
        format: str = "markdown",
        bypass_cache: bool = False,
        max_words: int = 0,
        stealth_level: str = "auto",
    ) -> List[ScrapeResult]:
        """Scrape multiple URLs in parallel asynchronously."""
        payload = {
            "urls": urls,
            "format": format,
            "bypass_cache": bypass_cache,
            "max_words": max_words,
            "stealth_level": stealth_level,
        }
        data = await self._post("/scrape/batch", payload)
        results = data.get("results", data) if isinstance(data, dict) else (data or [])
        return [ScrapeResult.model_validate(item) for item in results]

    async def pipeline(
        self,
        query: str,
        max_sources: int = 5,
        bypass_cache: bool = False,
        searxng_url: Optional[str] = None,
    ) -> PipelineResponse:
        """Execute async one-shot RAG pipeline."""
        payload: Dict[str, Any] = {
            "query": query,
            "max_sources": max_sources,
            "bypass_cache": bypass_cache,
        }
        target_searxng = searxng_url or self.searxng_url
        req_headers = None
        if target_searxng:
            payload["searxng_url"] = target_searxng
            req_headers = {"X-Searxng-URL": target_searxng}

        data = await self._post("/pipeline", payload, headers=req_headers)
        return PipelineResponse.model_validate(data)

    async def map(self, url: str, limit: int = 50) -> MapResult:
        """Discover links and URL hierarchy asynchronously."""
        payload = {"url": url, "limit": limit}
        data = await self._post("/map", payload)
        return MapResult.model_validate(data)

    async def crawl(
        self,
        url: str,
        limit: int = 10,
        depth: Optional[int] = None,
        max_depth: int = 2,
    ) -> CrawlResult:
        """Crawl website asynchronously."""
        payload: Dict[str, Any] = {
            "url": url,
            "limit": limit,
            "max_depth": max_depth,
        }
        if depth is not None:
            payload["depth"] = depth
        data = await self._post("/crawl", payload)
        return CrawlResult.model_validate(data)

    async def extract(
        self,
        url: str,
        selectors: Optional[Dict[str, str]] = None,
        schema: Optional[str] = None,
        bypass_cache: bool = False,
    ) -> Dict[str, Any]:
        """Extract structured data asynchronously."""
        payload: Dict[str, Any] = {
            "url": url,
            "bypass_cache": bypass_cache,
            "selectors": selectors or {},
        }
        if schema:
            payload["schema"] = schema
        return await self._post("/extract", payload)

    async def health(self) -> Dict[str, Any]:
        """Check server health asynchronously."""
        try:
            resp = await self._client.get("/health", headers=self._auth_headers or None)
        except Exception as err:
            raise SearqonConnectionError(f"Health check failed: {err}") from err
        _handle_response_error(resp)
        body = _parse_json_body(resp)
        if isinstance(body, dict):
            if body.get("success") is False:
                _handle_response_error(resp, force=True)
            return body.get("data", body)
        return body

    async def pdf(self, url: str) -> bytes:
        """Render target page as a PDF document asynchronously and return raw binary bytes."""
        try:
            resp = await self._client.post(
                "/pdf",
                json={"url": url, "format": "pdf"},
                headers=self._auth_headers or None,
            )
        except (httpx.ConnectError, httpx.ConnectTimeout, httpx.NetworkError) as err:
            raise SearqonConnectionError(f"Failed to connect to Searqon at {self.base_url}: {err}") from err
        except httpx.TimeoutException as err:
            raise SearqonConnectionError(f"Request to /pdf timed out: {err}") from err

        _handle_response_error(resp)
        return _validate_pdf_response(resp)

    screenshot = pdf
