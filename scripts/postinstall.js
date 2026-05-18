#!/usr/bin/env node

/**
 * OpenCode Token Monitor — Postinstall Script
 *
 * Detects the current platform and architecture, then copies/linked
 * the correct pre-compiled Go engine binary to the package root.
 */

const fs = require("fs");
const path = require("path");

const platformMap = {
  linux: "linux",
  darwin: "darwin",
  win32: "win",
};

const archMap = {
  x64: "x64",
  arm64: "arm64",
};

const binName = (platform) => (platform === "win" ? "token-monitor-engine.exe" : "token-monitor-engine");

function getPlatformDir() {
  const os = process.platform;
  const arch = process.arch;

  const plat = platformMap[os];
  const a = archMap[arch];

  if (!plat) {
    throw new Error(`Unsupported platform: ${os}`);
  }
  if (!a) {
    throw new Error(`Unsupported architecture: ${arch}`);
  }

  return `${plat}-${a}`;
}

function main() {
  const packageRoot = path.resolve(__dirname, "..");

  try {
    const platformDir = getPlatformDir();
    const sourceDir = path.join(packageRoot, "bin", platformDir);
    const sourceBin = path.join(sourceDir, binName(process.platform === "win32" ? "win" : process.platform));
    const targetBin = path.join(packageRoot, binName(process.platform === "win32" ? "win" : process.platform));

    if (!fs.existsSync(sourceBin)) {
      console.warn(`[token-monitor] Pre-compiled binary not found: ${sourceBin}`);
      console.warn(`[token-monitor] Please build the Go engine manually: make build-go`);
      return;
    }

    // Copy binary to package root
    fs.copyFileSync(sourceBin, targetBin);
    fs.chmodSync(targetBin, 0o755);

    console.log(`[token-monitor] Installed engine binary for ${platformDir}`);
  } catch (err) {
    console.warn(`[token-monitor] Postinstall warning: ${err.message}`);
    console.warn(`[token-monitor] The plugin requires the Go engine binary. Run 'make build-go' to compile it.`);
  }
}

main();
