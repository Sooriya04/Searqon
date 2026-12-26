import { Searqon, SearqonAPIError } from "../dist/esm/index.js";

async function main() {
  const client = new Searqon({
    baseUrl: process.env.SEARQON_URL ?? "http://localhost:7493",
    apiKey: process.env.SEARQON_API_KEY,
  });

  try {
    const health = await client.health();
    console.log("Server health:", health.status);

    const searchResp = await client.search("typescript fetch api", { limit: 3 });
    console.log(`Found ${searchResp.total} results`);

    for await (const evt of client.searchStream("bun runtime")) {
      console.log(`[${evt.event}]`, evt.data);
    }
  } catch (err) {
    if (err instanceof SearqonAPIError) {
      console.error(`API error ${err.statusCode}: ${err.message}`);
    } else {
      console.error(err);
    }
    process.exitCode = 1;
  }
}

main();
