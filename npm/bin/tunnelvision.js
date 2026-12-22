#!/usr/bin/env node
// Starts the native program for this computer. All of them are in the package:
// nothing is downloaded and no install script runs.
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

const systems = { darwin: "macos", linux: "linux", win32: "windows" };
const processors = { arm64: "arm64", x64: "amd64" };
const system = systems[process.platform];
const processor = processors[process.arch];
if (!system || !processor) {
  console.error(`tunnelvision does not run on ${process.platform}/${process.arch}.`);
  process.exit(1);
}

const file = `tunnelvision-cli-${system}-${processor}${system === "windows" ? ".exe" : ""}`;
const child = spawn(fileURLToPath(new URL(file, import.meta.url)), process.argv.slice(2), { stdio: "inherit" });

// Ctrl+C reaches the program directly; stay alive until it has finished cleanly.
process.on("SIGINT", () => {});
process.on("SIGTERM", () => child.kill("SIGTERM"));
child.on("error", (error) => {
  console.error(`tunnelvision could not start: ${error.message}`);
  process.exit(1);
});
child.on("exit", (code) => process.exit(code ?? 1));
