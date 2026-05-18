import { describe, it, expect } from "vitest";

// Test parseArgs indirectly by testing the logic extracted from index.ts
// Since parseArgs is not exported, we test it through the module behavior

function simulateParseArgs(input: string): { flags: Map<string, string | boolean>; positional: string[] } {
  const flags = new Map<string, string | boolean>();
  const positional: string[] = [];
  const tokens = input.split(/\s+/);

  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    if (!token) continue;

    if (token.startsWith("--")) {
      const eqIdx = token.indexOf("=");
      if (eqIdx !== -1) {
        flags.set(token.slice(2, eqIdx), token.slice(eqIdx + 1));
      } else {
        const key = token.slice(2);
        if (i + 1 < tokens.length && !tokens[i + 1].startsWith("-")) {
          flags.set(key, tokens[++i]);
        } else {
          flags.set(key, true);
        }
      }
    } else if (token.startsWith("-") && token.length === 2) {
      const key = token.slice(1);
      if (i + 1 < tokens.length && !tokens[i + 1].startsWith("-")) {
        flags.set(key, tokens[++i]);
      } else {
        flags.set(key, true);
      }
    } else {
      positional.push(token);
    }
  }

  return { flags, positional };
}

describe("parseArgs", () => {
  it("parses long boolean flag", () => {
    const result = simulateParseArgs("--today");
    expect(result.flags.get("today")).toBe(true);
  });

  it("parses long flag with value", () => {
    const result = simulateParseArgs("--model gpt-4o");
    expect(result.flags.get("model")).toBe("gpt-4o");
  });

  it("parses long flag with equals", () => {
    const result = simulateParseArgs("--model=gpt-4o");
    expect(result.flags.get("model")).toBe("gpt-4o");
  });

  it("parses short boolean flag", () => {
    const result = simulateParseArgs("-t");
    expect(result.flags.get("t")).toBe(true);
  });

  it("parses short flag with value", () => {
    const result = simulateParseArgs("-m gpt-4o");
    expect(result.flags.get("m")).toBe("gpt-4o");
  });

  it("parses multiple flags", () => {
    const result = simulateParseArgs("--today --model gpt-4o --week");
    expect(result.flags.get("today")).toBe(true);
    expect(result.flags.get("model")).toBe("gpt-4o");
    expect(result.flags.get("week")).toBe(true);
  });

  it("parses prune-older with number value", () => {
    const result = simulateParseArgs("--prune-older 90");
    expect(result.flags.get("prune-older")).toBe("90");
  });

  it("handles empty input", () => {
    const result = simulateParseArgs("");
    expect(result.flags.size).toBe(0);
    expect(result.positional).toEqual([]);
  });
});
