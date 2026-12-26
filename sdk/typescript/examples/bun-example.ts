import { Searqon } from "../dist/esm/index.js";

const client = new Searqon(Bun.env.SEARQON_URL ?? "http://localhost:7493", {
  apiKey: Bun.env.SEARQON_API_KEY,
});

const scraped = await client.scrape("https://example.com", {
  format: "markdown",
  chunk: true,
});
console.log("Title:", scraped.title);

for await (const evt of client.crawlStream("https://example.com", { limit: 3, depth: 1 })) {
  console.log(evt.event, evt.data);
}
