// Formats the queries and the migrations with sql-formatter. With --check, the
// script changes no file, prints each file that needs formatting, and exits
// with 1 if there is one. With --stdin <path>, it formats the standard input
// to the standard output, and path is the file that the text comes from.
import fs from "node:fs";
import path from "node:path";
import { text } from "node:stream/consumers";

import { format } from "sql-formatter";

const directories = [
  "internal/database/migrations",
  "internal/database/queries",
];

// frozenMigrations holds the migrations that the script skips. They are older
// than the SQL formatting, and a migration on main never changes.
const frozenMigrations = new Set([
  "00001_initial_schema.sql",
  "00002_user_accounts.sql",
  "00003_user_time_zone.sql",
  "00004_user_theme.sql",
  "00005_game_lists.sql",
  "00006_task_runs.sql",
]);

// options sets the layout. The custom parameter type matches the calls of
// sqlc, such as sqlc.arg(name). The formatter then puts no space before the
// parenthesis, because sqlc does not recognize a call with a space.
const options = {
  language: "sqlite",
  keywordCase: "upper",
  dataTypeCase: "upper",
  functionCase: "upper",
  identifierCase: "lower",
  logicalOperatorNewline: "before",
  paramTypes: {
    positional: true,
    named: [":", "@", "$"],
    custom: [{ regex: String.raw`sqlc\.[a-z]+\([^)]*\)` }],
  },
};

const [mode, stdinPath] = process.argv.slice(2);

// sqlFiles returns the path of each query file and each migration.
function sqlFiles() {
  const files = [];
  for (const dir of directories) {
    const dirFiles = fs.readdirSync(dir);
    for (const file of dirFiles) {
      if (file.endsWith(".sql")) {
        files.push(path.join(dir, file));
      }
    }
  }
  return files;
}

// formatFile returns source in the layout of options, with a newline at the
// end. It returns the source of a frozen migration without a change. It
// throws an error with path if source is not valid SQL.
function formatFile(filePath, source) {
  if (frozenMigrations.has(path.basename(filePath))) {
    return source;
  }

  try {
    return format(source, options) + "\n";
  } catch (err) {
    throw new Error(`${filePath}: ${err.message}`, { cause: err });
  }
}

if (mode == "--stdin") {
  const source = await text(process.stdin);
  process.stdout.write(formatFile(stdinPath, source));
} else {
  for (const file of sqlFiles()) {
    const source = fs.readFileSync(file, "utf-8");
    const formatted = formatFile(file, source);
    if (formatted === source) {
      continue;
    }
    if (mode == "--check") {
      console.error(`File not formatted: ${file}`);
      process.exitCode = 1;
    } else {
      fs.writeFileSync(file, formatted);
      console.log(`Formatted file: ${file}`);
    }
  }
}
