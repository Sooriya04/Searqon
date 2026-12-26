export type ScrapeFormat = "markdown" | "text" | "html";
export type StealthLevel = "auto" | "fast_http" | "spoofed_headers" | "headless" | "browser" | "proxy";

export type FetchLike = (input: string | URL | Request, init?: RequestInit) => Promise<Response>;

export interface SearqonClientOptions {
  baseUrl?: string;
  apiKey?: string;
  searxngUrl?: string;
  timeoutMs?: number;
  userAgent?: string;
  fetch?: FetchLike;
}

export interface Heading {
  level: number;
  text: string;
  anchor: string;
}

export interface DocumentMetadata {
  title?: string | null;
  canonical_url?: string | null;
  description?: string | null;
  author?: string | null;
  published_at?: string | null;
  language?: string | null;
  outbound_links?: string[];
  structured?: unknown;
}

export interface SearchResult {
  title: string;
  url: string;
  snippet: string;
  source: string;
  content?: string | null;
  markdown?: string | null;
  scraped: boolean;
  scrape_error?: string | null;
  score: number;
  metadata?: DocumentMetadata | null;
  token_estimate: number;
  headings?: Heading[];
  outline?: string | null;
  is_truncated: boolean;
  content_hash?: string | null;
  fetched_at?: string | null;
}

export interface SearchResponse {
  query: string;
  results: SearchResult[];
  total: number;
  duration: number;
  provider: string;
  summary?: string | null;
}

export interface ScrapedImage {
  url: string;
  alt?: string | null;
}

export interface ChunkMetadata {
  source_url?: string | null;
  source_title?: string | null;
  chunk_index: number;
  scraped_at?: string | null;
}

export interface Chunk {
  index: number;
  text: string;
  token_count: number;
  word_count: number;
  bm25_score?: number | null;
  metadata?: ChunkMetadata | null;
}

export interface ScrapeResult {
  title: string;
  content: string;
  markdown?: string | null;
  url: string;
  word_count?: number;
  wordCount?: number;
  start_time?: string | null;
  startTime?: string | null;
  end_time?: string | null;
  endTime?: string | null;
  duration: number;
  error?: string | null;
  canonical_url?: string | null;
  canonicalUrl?: string | null;
  domain: string;
  description?: string | null;
  author?: string | null;
  published_at?: string | null;
  publishedAt?: string | null;
  language?: string | null;
  outbound_links?: string[];
  outboundLinks?: string[];
  status_code?: number | null;
  statusCode?: number | null;
  content_type?: string | null;
  contentType?: string | null;
  scraped: boolean;
  extraction_method?: string | null;
  extractionMethod?: string | null;
  fetch_duration_ms?: number | null;
  fetchDurationMs?: number | null;
  images?: ScrapedImage[];
  chunks?: Chunk[];
  render_method?: string | null;
  escalation_tier?: string | null;
  bot_detected?: boolean;
  scraped_at?: string | null;
  cached?: boolean;
  content_hash?: string | null;
  content_changed?: boolean;
  metadata?: DocumentMetadata | null;
  structured_data?: unknown;
  token_estimate?: number;
  headings?: Heading[];
  outline?: string | null;
  is_truncated?: boolean;
}

export interface MapLink {
  url: string;
  title?: string | null;
}

export interface MapResult {
  source_url?: string;
  sourceUrl?: string;
  links: MapLink[];
  count: number;
  duration: number;
  error?: string | null;
}

export interface CrawlResult {
  source_url?: string;
  sourceUrl?: string;
  pages: ScrapeResult[];
  total: number;
  duration: number;
  error?: string | null;
}

export interface PipelineSource {
  url: string;
  title: string;
  render_method?: string | null;
  cached: boolean;
  chunks: Chunk[];
}

export interface PipelineResponse {
  query: string;
  fetched_at: string;
  sources: PipelineSource[];
  total_chunks: number;
  duration_ms: number;
  context?: string | null;
}

export interface HealthResponse {
  status: string;
  engine?: string;
  endpoints?: string[];
  [key: string]: unknown;
}

export interface SearchOptions {
  limit?: number;
  scrape?: boolean;
  bypassCache?: boolean;
  maxWords?: number;
  maxTokens?: number;
  summarize?: boolean;
  extractSchema?: string;
  searxngUrl?: string;
  signal?: AbortSignal;
}

export interface ScrapeOptions {
  format?: ScrapeFormat;
  bypassCache?: boolean;
  extractSchema?: string;
  stealthLevel?: StealthLevel;
  maxTokens?: number;
  maxWords?: number;
  chunk?: boolean;
  signal?: AbortSignal;
}

export interface PipelineOptions {
  maxSources?: number;
  maxChunks?: number;
  bypassCache?: boolean;
  searxngUrl?: string;
  signal?: AbortSignal;
}

export interface MapOptions {
  limit?: number;
  signal?: AbortSignal;
}

export interface CrawlOptions {
  limit?: number;
  depth?: number;
  format?: ScrapeFormat;
  signal?: AbortSignal;
}

export interface ExtractOptions {
  selectors?: Record<string, string>;
  schema?: string;
  bypassCache?: boolean;
  signal?: AbortSignal;
}

export interface SearchStreamEvent {
  event: string;
  data: Record<string, unknown>;
}

export interface CrawlStreamEvent {
  event: string;
  data: ScrapeResult | Record<string, unknown>;
}
