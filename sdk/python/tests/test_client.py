"""
Comprehensive unit tests for Searqon Python SDK.
"""

import pytest
import httpx
from unittest.mock import MagicMock, AsyncMock, patch

from searqon import (
    Searqon,
    AsyncSearqon,
    SearchResponse,
    ScrapeResult,
    PipelineResponse,
    MapResult,
    CrawlResult,
)
from searqon.exceptions import (
    SearqonAPIError,
    SearqonBlockedError,
    SearqonConnectionError,
    SearqonRateLimitError,
)


def test_client_init_and_context_manager():
    client = Searqon(base_url="http://localhost:7493/")
    assert client.base_url == "http://localhost:7493"
    with client:
        pass


def test_search_success():
    mock_payload = {
        "query": "artificial intelligence",
        "total": 1,
        "duration": 120,
        "provider": "multi",
        "results": [
            {
                "title": "AI Overview",
                "url": "https://example.com/ai",
                "snippet": "Intro to AI",
                "source": "searxng",
                "markdown": "# AI\nOverview of AI...",
                "scraped": True,
                "score": 0.95,
            }
        ],
    }

    mock_resp = httpx.Response(200, json=mock_payload)
    with patch.object(httpx.Client, "post", return_value=mock_resp) as mock_post:
        client = Searqon("http://localhost:7493")
        resp = client.search("artificial intelligence", limit=5, scrape=True)

        assert isinstance(resp, SearchResponse)
        assert resp.total == 1
        assert resp.query == "artificial intelligence"
        assert len(resp.results) == 1
        assert resp.results[0].title == "AI Overview"
        assert resp.results[0].scraped is True
        assert resp.results[0].score == 0.95

        # Check call payload
        call_kwargs = mock_post.call_args[1]
        assert call_kwargs["json"]["query"] == "artificial intelligence"
        assert call_kwargs["json"]["limit"] == 5
        assert call_kwargs["json"]["scrape"] is True


def test_scrape_success():
    mock_payload = {
        "title": "Hacker News",
        "url": "https://news.ycombinator.com",
        "content": "HN plain text",
        "markdown": "# Hacker News",
        "wordCount": 450,
        "canonicalUrl": "https://news.ycombinator.com",
        "domain": "ycombinator.com",
        "scraped": True,
        "render_method": "fast_http",
        "bot_detected": False,
    }

    mock_resp = httpx.Response(200, json=mock_payload)
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        res = client.scrape("https://news.ycombinator.com", max_words=500)

        assert isinstance(res, ScrapeResult)
        assert res.title == "Hacker News"
        assert res.word_count == 450
        assert res.canonical_url == "https://news.ycombinator.com"
        assert res.render_method == "fast_http"
        assert res.bot_detected is False


def test_pipeline_success():
    mock_payload = {
        "query": "rag pipelines",
        "fetched_at": "2026-11-26T12:00:00Z",
        "total_chunks": 3,
        "duration_ms": 350,
        "sources": [
            {
                "url": "https://example.com/rag",
                "title": "RAG Guide",
                "cached": False,
                "chunks": [
                    {
                        "index": 0,
                        "text": "RAG chunk 1",
                        "token_count": 25,
                        "word_count": 15,
                        "bm25_score": 3.8,
                        "metadata": {"chunk_index": 0, "source_title": "RAG Guide"},
                    }
                ],
            }
        ],
    }

    mock_resp = httpx.Response(200, json=mock_payload)
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        pipeline = client.pipeline("rag pipelines", max_sources=3)

        assert isinstance(pipeline, PipelineResponse)
        assert pipeline.total_chunks == 3
        assert len(pipeline.sources) == 1
        assert pipeline.sources[0].chunks[0].bm25_score == 3.8


def test_map_and_crawl():
    map_payload = {
        "sourceUrl": "https://example.com",
        "links": [{"url": "https://example.com/about", "title": "About"}],
        "count": 1,
        "duration": 50,
    }
    with patch.object(httpx.Client, "post", return_value=httpx.Response(200, json=map_payload)):
        client = Searqon()
        m = client.map("https://example.com")
        assert isinstance(m, MapResult)
        assert m.count == 1
        assert m.links[0].url == "https://example.com/about"


def test_rate_limit_error():
    mock_resp = httpx.Response(429, json={"error": "Too many requests", "retryable": True})
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        with pytest.raises(SearqonRateLimitError) as exc_info:
            client.search("rate limited query")
        assert exc_info.value.status_code == 429
        assert exc_info.value.retryable is True


def test_anti_bot_blocked_error():
    mock_resp = httpx.Response(403, json={"error": "CLOUDFLARE_BLOCKED", "message": "Access denied"})
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        with pytest.raises(SearqonBlockedError) as exc_info:
            client.scrape("https://protected.com")
        assert exc_info.value.status_code == 403


def test_connection_error():
    with patch.object(httpx.Client, "post", side_effect=httpx.ConnectError("Connection refused")):
        client = Searqon("http://localhost:9999")
        with pytest.raises(SearqonConnectionError):
            client.search("query")


@pytest.mark.asyncio
async def test_async_client_search_and_context():
    mock_payload = {
        "query": "async query",
        "total": 1,
        "duration": 80,
        "provider": "multi",
        "results": [{"title": "Async Title", "url": "https://async.org", "snippet": "Async..."}],
    }
    mock_resp = httpx.Response(200, json=mock_payload)

    with patch.object(httpx.AsyncClient, "post", return_value=mock_resp):
        async with AsyncSearqon("http://localhost:7493") as client:
            resp = await client.search("async query")
            assert isinstance(resp, SearchResponse)
            assert resp.query == "async query"
            assert resp.results[0].title == "Async Title"


def test_sync_client_unwraps_response_envelope():
    mock_inner_payload = {
        "query": "wrapped query",
        "total": 1,
        "duration": 50,
        "provider": "multi",
        "results": [
            {
                "title": "Wrapped Title",
                "url": "https://wrapped.org",
                "snippet": "Wrapped Snippet",
                "source": "searxng",
                "scraped": False,
            }
        ],
    }
    wrapped_resp = httpx.Response(200, json={"success": True, "data": mock_inner_payload})

    with patch.object(httpx.Client, "post", return_value=wrapped_resp):
        client = Searqon()
        resp = client.search("wrapped query")
        assert isinstance(resp, SearchResponse)
        assert resp.query == "wrapped query"
        assert resp.results[0].title == "Wrapped Title"


@pytest.mark.asyncio
async def test_async_client_unwraps_response_envelope():
    mock_inner_payload = {
        "title": "Async Scrape",
        "url": "https://async-wrapped.org",
        "content": "Async wrapped text",
        "markdown": "# Async wrapped",
        "wordCount": 100,
        "canonicalUrl": "https://async-wrapped.org",
        "domain": "async-wrapped.org",
        "scraped": True,
        "render_method": "go",
        "bot_detected": False,
    }
    wrapped_resp = httpx.Response(200, json={"success": True, "data": mock_inner_payload})

    with patch.object(httpx.AsyncClient, "post", return_value=wrapped_resp):
        async with AsyncSearqon() as client:
            res = await client.scrape("https://async-wrapped.org")
            assert isinstance(res, ScrapeResult)
            assert res.title == "Async Scrape"
            assert res.word_count == 100


def test_searxng_url_client_level():
    mock_payload = {
        "query": "searxng client test",
        "total": 1,
        "results": [{"title": "R1", "url": "https://example.com", "source": "searxng"}],
    }
    mock_resp = httpx.Response(200, json={"success": True, "data": mock_payload})
    with patch.object(httpx.Client, "post", return_value=mock_resp) as mock_post:
        client = Searqon("http://localhost:7493", searxng_url="http://custom-searxng:8080")
        assert client.searxng_url == "http://custom-searxng:8080"

        client.search("searxng client test")
        call_kwargs = mock_post.call_args[1]
        assert call_kwargs["json"]["searxng_url"] == "http://custom-searxng:8080"
        assert call_kwargs["headers"]["X-Searxng-URL"] == "http://custom-searxng:8080"


def test_searxng_url_method_override():
    mock_payload = {
        "query": "searxng override test",
        "total": 1,
        "results": [{"title": "R1", "url": "https://example.com", "source": "searxng"}],
    }
    mock_resp = httpx.Response(200, json={"success": True, "data": mock_payload})
    with patch.object(httpx.Client, "post", return_value=mock_resp) as mock_post:
        client = Searqon("http://localhost:7493", searxng_url="http://default-searxng:8080")
        client.search("searxng override test", searxng_url="http://override-searxng:9090")
        call_kwargs = mock_post.call_args[1]
        assert call_kwargs["json"]["searxng_url"] == "http://override-searxng:9090"
        assert call_kwargs["headers"]["X-Searxng-URL"] == "http://override-searxng:9090"


def test_pipeline_searxng_url():
    mock_payload = {
        "query": "pipeline searxng test",
        "sources": [],
        "chunks": [],
        "totalSources": 0,
        "totalChunks": 0,
        "duration": 50,
    }
    mock_resp = httpx.Response(200, json={"success": True, "data": mock_payload})
    with patch.object(httpx.Client, "post", return_value=mock_resp) as mock_post:
        client = Searqon("http://localhost:7493")
        client.pipeline("pipeline searxng test", searxng_url="http://pipe-searxng:8080")
        call_kwargs = mock_post.call_args[1]
        assert call_kwargs["json"]["searxng_url"] == "http://pipe-searxng:8080"
        assert call_kwargs["headers"]["X-Searxng-URL"] == "http://pipe-searxng:8080"


@pytest.mark.asyncio
async def test_async_searxng_url():
    mock_payload = {
        "query": "async searxng test",
        "total": 1,
        "results": [{"title": "R1", "url": "https://example.com", "source": "searxng"}],
    }
    mock_resp = httpx.Response(200, json={"success": True, "data": mock_payload})
    with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=mock_resp) as mock_post:
        client = AsyncSearqon(searxng_url="http://async-searxng:8080")
        await client.search("async searxng test")
        call_kwargs = mock_post.call_args[1]
        assert call_kwargs["json"]["searxng_url"] == "http://async-searxng:8080"
        assert call_kwargs["headers"]["X-Searxng-URL"] == "http://async-searxng:8080"


def test_health_unwraps_data_envelope():
    mock_payload = {
        "success": True,
        "data": {
            "status": "ok",
            "engine": "searqon",
            "endpoints": ["/search", "/scrape", "/pdf", "/health"],
        },
    }
    mock_resp = httpx.Response(200, json=mock_payload)
    with patch.object(httpx.Client, "get", return_value=mock_resp):
        client = Searqon()
        health = client.health()
        assert health["status"] == "ok"
        assert "success" not in health
        assert "/pdf" in health["endpoints"]


@pytest.mark.asyncio
async def test_async_health_unwraps_data_envelope():
    mock_payload = {
        "success": True,
        "data": {
            "status": "ok",
            "engine": "searqon",
            "endpoints": ["/search", "/scrape", "/pdf", "/health"],
        },
    }
    mock_resp = httpx.Response(200, json=mock_payload)
    with patch.object(httpx.AsyncClient, "get", new_callable=AsyncMock, return_value=mock_resp):
        client = AsyncSearqon()
        health = await client.health()
        assert health["status"] == "ok"
        assert "success" not in health
        assert "/pdf" in health["endpoints"]


def test_models_null_list_coercion():
    """Verify that Go's nil slices (serialized as null in JSON) are gracefully coerced to empty lists."""
    from searqon.models import (
        DocumentMetadata,
        SearchResult,
        SearchResponse,
        ScrapeResult,
        MapResult,
        CrawlResult,
        PipelineSource,
        PipelineResponse,
    )

    doc = DocumentMetadata.model_validate({"outbound_links": None})
    assert doc.outbound_links == []

    sr = SearchResult.model_validate({"title": "Test", "url": "https://example.com", "headings": None})
    assert sr.headings == []

    resp = SearchResponse.model_validate({"query": "q", "results": None})
    assert resp.results == []

    scr = ScrapeResult.model_validate({"url": "https://example.com", "outboundLinks": None, "images": None, "chunks": None, "headings": None})
    assert scr.outbound_links == []
    assert scr.images == []
    assert scr.chunks == []
    assert scr.headings == []

    mr = MapResult.model_validate({"sourceUrl": "https://example.com", "links": None})
    assert mr.links == []

    cr = CrawlResult.model_validate({"sourceUrl": "https://example.com", "pages": None})
    assert cr.pages == []

    ps = PipelineSource.model_validate({"url": "https://example.com", "chunks": None})
    assert ps.chunks == []

    pr = PipelineResponse.model_validate({"query": "q", "sources": None})
    assert pr.sources == []


def test_batch_scrape_sync_and_async():
    mock_payload = {
        "success": True,
        "data": [
            {
                "url": "https://a.com",
                "title": "A",
                "content": "text a",
                "markdown": "# A",
                "wordCount": 10,
                "canonicalUrl": "https://a.com",
                "domain": "a.com",
            },
            {
                "url": "https://b.com",
                "title": "B",
                "content": "text b",
                "markdown": "# B",
                "wordCount": 20,
                "canonicalUrl": "https://b.com",
                "domain": "b.com",
            },
        ],
    }
    # Sync batch_scrape
    with patch.object(httpx.Client, "post", return_value=httpx.Response(200, json=mock_payload)):
        client = Searqon()
        results = client.batch_scrape(["https://a.com", "https://b.com"])
        assert len(results) == 2
        assert isinstance(results[0], ScrapeResult)
        assert results[0].url == "https://a.com"
        assert results[1].title == "B"

    # Async batch_scrape
    async def run_async():
        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=httpx.Response(200, json=mock_payload)):
            async with AsyncSearqon() as aclient:
                a_results = await aclient.batch_scrape(["https://a.com", "https://b.com"])
                assert len(a_results) == 2
                assert isinstance(a_results[0], ScrapeResult)

    import asyncio
    asyncio.run(run_async())


def test_extract_sync_and_async():
    mock_payload = {
        "success": True,
        "data": {
            "title": "Acme Product",
            "price": 29.99,
            "currency": "USD",
        },
    }
    schema = {"title": "string", "price": "number"}
    # Sync extract
    with patch.object(httpx.Client, "post", return_value=httpx.Response(200, json=mock_payload)):
        client = Searqon()
        res = client.extract("https://example.com/item", schema=schema)
        assert res["title"] == "Acme Product"
        assert res["price"] == 29.99

    # Async extract
    async def run_async():
        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=httpx.Response(200, json=mock_payload)):
            async with AsyncSearqon() as aclient:
                ares = await aclient.extract("https://example.com/item", schema=schema)
                assert ares["title"] == "Acme Product"

    import asyncio
    asyncio.run(run_async())


def test_scrape_chunked_sync_and_async():
    mock_payload = {
        "success": True,
        "data": {
            "url": "https://example.com/article",
            "title": "Article",
            "content": "chunked text",
            "markdown": "# Article",
            "wordCount": 2,
            "scraped": True,
            "chunks": [{"index": 0, "text": "chunked text", "token_count": 3, "word_count": 2}],
        },
    }
    mock_resp = httpx.Response(200, json=mock_payload)

    with patch.object(httpx.Client, "post", return_value=mock_resp) as mock_post:
        client = Searqon()
        res = client.scrape_chunked("https://example.com/article")
        assert isinstance(res, ScrapeResult)
        assert len(res.chunks) == 1
        assert mock_post.call_args[0][0] == "/scrape/chunked"
        assert mock_post.call_args[1]["json"]["chunk"] is True

    async def run_async():
        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=mock_resp) as mock_post:
            async with AsyncSearqon() as aclient:
                ares = await aclient.scrape_chunked("https://example.com/article")
                assert isinstance(ares, ScrapeResult)
                assert len(ares.chunks) == 1
                assert mock_post.call_args[0][0] == "/scrape/chunked"
                assert mock_post.call_args[1]["json"]["chunk"] is True

    import asyncio
    asyncio.run(run_async())


def test_pdf_and_screenshot_sync_and_async():
    pdf_bytes = b"%PDF-1.4 mock content"
    mock_resp = httpx.Response(200, content=pdf_bytes, headers={"Content-Type": "application/pdf"})

    # Sync
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        data = client.pdf("https://example.com")
        assert data.startswith(b"%PDF")
        data_shot = client.screenshot("https://example.com")
        assert data_shot == pdf_bytes

    # Async
    async def run_async():
        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=mock_resp):
            async with AsyncSearqon() as aclient:
                adata = await aclient.pdf("https://example.com")
                assert adata.startswith(b"%PDF")
                assert (await aclient.screenshot("https://example.com")) == pdf_bytes

    import asyncio
    asyncio.run(run_async())


@pytest.mark.asyncio
async def test_async_map_and_crawl():
    map_payload = {
        "success": True,
        "data": {
            "sourceUrl": "https://example.com",
            "links": [{"url": "https://example.com/1", "title": "1"}],
            "count": 1,
            "duration": 40,
        },
    }
    crawl_payload = {
        "success": True,
        "data": {
            "sourceUrl": "https://example.com",
            "total": 1,
            "duration": 120,
            "pages": [],
        },
    }
    async with AsyncSearqon() as client:
        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=httpx.Response(200, json=map_payload)):
            m = await client.map("https://example.com")
            assert isinstance(m, MapResult)
            assert m.count == 1

        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=httpx.Response(200, json=crawl_payload)):
            c = await client.crawl("https://example.com")
            assert isinstance(c, CrawlResult)
            assert c.total == 1


def test_malformed_json_response_raises_api_error():
    mock_resp = httpx.Response(200, content=b"Non-json 200 response HTML or broken string", headers={"Content-Type": "text/html"})
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        with pytest.raises(SearqonAPIError) as exc_info:
            client.search("test")
        assert "Invalid JSON response from server" in str(exc_info.value)
        assert exc_info.value.status_code == 200


def test_nested_dict_error_payload():
    mock_resp = httpx.Response(400, json={"error": {"code": "INVALID_QUERY", "message": "query is too short"}})
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        with pytest.raises(SearqonAPIError) as exc_info:
            client.search("a")
        assert "query is too short" in str(exc_info.value)
        assert exc_info.value.status_code == 400


def test_large_html_error_payload_truncated():
    huge_html = "<html><body>" + ("Critical Error Occurred! " * 200) + "</body></html>"
    mock_resp = httpx.Response(502, content=huge_html.encode("utf-8"), headers={"Content-Type": "text/html"})
    with patch.object(httpx.Client, "post", return_value=mock_resp):
        client = Searqon()
        with pytest.raises(SearqonAPIError) as exc_info:
            client.search("test")
        assert exc_info.value.status_code == 502
        assert len(str(exc_info.value)) <= 1200  # verified truncated to 1000 + prefix/suffix


def test_timeout_raises_connection_error():
    with patch.object(httpx.Client, "post", side_effect=httpx.TimeoutException("Read timeout")):
        client = Searqon()
        with pytest.raises(SearqonConnectionError) as exc_info:
            client.search("test")
        assert "timed out" in str(exc_info.value)


def test_custom_sync_client_preserves_api_key_across_endpoints():
    seen_auth = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen_auth.append((request.url.path, request.headers.get("Authorization")))
        if request.url.path == "/health":
            return httpx.Response(200, json={"status": "ok"})
        if request.url.path == "/pdf":
            return httpx.Response(200, content=b"%PDF-1.4")
        return httpx.Response(200, json={"query": "q", "results": [], "total": 0})

    custom = httpx.Client(base_url="http://testserver", transport=httpx.MockTransport(handler))
    sdk = Searqon(base_url="http://testserver", api_key="secret-123", client=custom)
    sdk.search("q")
    sdk.health()
    sdk.pdf("https://example.com")
    custom.close()

    assert seen_auth == [
        ("/search", "Bearer secret-123"),
        ("/health", "Bearer secret-123"),
        ("/pdf", "Bearer secret-123"),
    ]


@pytest.mark.asyncio
async def test_custom_async_client_preserves_api_key_across_endpoints():
    seen_auth = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen_auth.append((request.url.path, request.headers.get("Authorization")))
        if request.url.path == "/health":
            return httpx.Response(200, json={"status": "ok"})
        if request.url.path == "/pdf":
            return httpx.Response(200, content=b"%PDF-1.4")
        return httpx.Response(200, json={"query": "q", "results": [], "total": 0})

    custom = httpx.AsyncClient(base_url="http://testserver", transport=httpx.MockTransport(handler))
    sdk = AsyncSearqon(base_url="http://testserver", api_key="async-secret", client=custom)
    await sdk.search("q")
    await sdk.health()
    await sdk.pdf("https://example.com")
    await custom.aclose()

    assert seen_auth == [
        ("/search", "Bearer async-secret"),
        ("/health", "Bearer async-secret"),
        ("/pdf", "Bearer async-secret"),
    ]


def test_http_200_success_false_raises_api_error_sync_and_async():
    err_payload = {
        "success": False,
        "error": {"code": "SCRAPE_FAILED", "message": "blocked"},
    }

    with patch.object(httpx.Client, "post", return_value=httpx.Response(200, json=err_payload)):
        client = Searqon()
        with pytest.raises(SearqonAPIError) as exc_info:
            client.extract("https://example.com")
        assert "blocked" in str(exc_info.value)

    with patch.object(httpx.Client, "get", return_value=httpx.Response(200, json=err_payload)):
        client = Searqon()
        with pytest.raises(SearqonAPIError):
            client.health()

    async def run_async():
        with patch.object(
            httpx.AsyncClient,
            "post",
            new_callable=AsyncMock,
            return_value=httpx.Response(200, json=err_payload),
        ):
            async with AsyncSearqon() as aclient:
                with pytest.raises(SearqonAPIError):
                    await aclient.extract("https://example.com")

        with patch.object(
            httpx.AsyncClient,
            "get",
            new_callable=AsyncMock,
            return_value=httpx.Response(200, json=err_payload),
        ):
            async with AsyncSearqon() as aclient:
                with pytest.raises(SearqonAPIError):
                    await aclient.health()

    import asyncio
    asyncio.run(run_async())


def test_health_non_json_raises_api_error_sync_and_async():
    text_resp = httpx.Response(200, text="OK")
    with patch.object(httpx.Client, "get", return_value=text_resp):
        client = Searqon()
        with pytest.raises(SearqonAPIError):
            client.health()

    async def run_async():
        with patch.object(httpx.AsyncClient, "get", new_callable=AsyncMock, return_value=text_resp):
            async with AsyncSearqon() as aclient:
                with pytest.raises(SearqonAPIError):
                    await aclient.health()

    import asyncio
    asyncio.run(run_async())


def test_pdf_rejects_json_or_empty_body_sync_and_async():
    bad_resp = httpx.Response(
        200,
        content=b'{"success":false,"error":"boom"}',
        headers={"Content-Type": "application/json"},
    )
    with patch.object(httpx.Client, "post", return_value=bad_resp):
        client = Searqon()
        with pytest.raises(SearqonAPIError):
            client.pdf("https://example.com")

    async def run_async():
        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=bad_resp):
            async with AsyncSearqon() as aclient:
                with pytest.raises(SearqonAPIError):
                    await aclient.pdf("https://example.com")

    import asyncio
    asyncio.run(run_async())
def test_nested_error_type_and_retryable_parsing():
    resp_502 = httpx.Response(
        502,
        json={
            "success": False,
            "error": {"error_type": "UPSTREAM_ERR", "message": "upstream failed", "retryable": True},
        },
    )
    with patch.object(httpx.Client, "post", return_value=resp_502):
        client = Searqon()
        with pytest.raises(SearqonAPIError) as exc_info:
            client.search("test")
        assert exc_info.value.error_type == "UPSTREAM_ERR"
        assert exc_info.value.retryable is True

    resp_503 = httpx.Response(503, json={"error": "service unavailable"})
    with patch.object(httpx.Client, "post", return_value=resp_503):
        client = Searqon()
        with pytest.raises(SearqonAPIError) as exc_info:
            client.search("test")
        assert exc_info.value.retryable is True
def test_crawl_omits_depth_when_none_sync_and_async():
    mock_resp = httpx.Response(
        200,
        json={"success": True, "data": {"base_url": "https://a.com", "pages": [], "total_crawled": 0, "duration": 1}},
    )
    with patch.object(httpx.Client, "post", return_value=mock_resp) as mock_post:
        client = Searqon()
        client.crawl("https://a.com", max_depth=3)
        assert mock_post.call_args[1]["json"] == {
            "url": "https://a.com",
            "limit": 10,
            "max_depth": 3,
        }

    async def run_async():
        with patch.object(httpx.AsyncClient, "post", new_callable=AsyncMock, return_value=mock_resp) as mock_post:
            async with AsyncSearqon() as aclient:
                await aclient.crawl("https://a.com", depth=2, max_depth=3)
                assert mock_post.call_args[1]["json"] == {
                    "url": "https://a.com",
                    "limit": 10,
                    "depth": 2,
                    "max_depth": 3,
                }

    import asyncio
    asyncio.run(run_async())

