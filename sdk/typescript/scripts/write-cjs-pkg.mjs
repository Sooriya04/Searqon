import { writeFileSync } from "node:fs";
import { join } from "node:path";

const cjsPkgPath = join(process.cwd(), "dist", "cjs", "package.json");
writeFileSync(cjsPkgPath, JSON.stringify({ type: "commonjs" }, null, 2) + "\n", "utf8");
