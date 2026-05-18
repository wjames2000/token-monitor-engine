import { initConfig, TokenMonitorConfig } from "./config";
import { engineRecord, engineQuery, enginePrune, enginePriceUpdate } from "./engine";
import { Notifier, notifyDesktop } from "./notifier";

interface PluginInput {
  ctx: {
    $: any;
    directory: string;
  };
  opencodeConfig: {
    pluginsConfig?: {
      tokenMonitor?: any;
    };
  };
}

interface PluginEvent {
  type: string;
  payload: any;
}

interface CommandPayload {
  command: string;
  args?: string[];
}

interface Hooks {
  event?: (event: PluginEvent) => Promise<void>;
  command?: (payload: CommandPayload) => Promise<string | void>;
}

let config: TokenMonitorConfig;
let notifier: Notifier;
let dailyCost = 0;
let monthlyCost = 0;
let lastDate = "";
let lastMonth = "";

export function tokenMonitor(input: PluginInput): Hooks {
  config = initConfig(input);
  notifier = new Notifier(config);
  dailyCost = 0;
  monthlyCost = 0;
  lastDate = new Date().toISOString().slice(0, 10);
  lastMonth = new Date().toISOString().slice(0, 7);

  return {
    event: async (event: PluginEvent) => {
      if (event.type === "session.idle") {
        await handleSessionIdle(event.payload, input.ctx);
      }
    },

    command: async (payload: CommandPayload) => {
      return handleCommand(payload, input.ctx);
    },
  };
}

function checkDateChange(): void {
  const now = new Date();
  const todayStr = now.toISOString().slice(0, 10);
  const monthStr = now.toISOString().slice(0, 7);

  if (todayStr !== lastDate) {
    dailyCost = 0;
    lastDate = todayStr;
  }

  if (monthStr !== lastMonth) {
    monthlyCost = 0;
    lastMonth = monthStr;
    engineQuery({ budget: true, format: "json" }, { $: undefined })
      .then(() => {})
      .catch(() => {});
  }
}

async function handleSessionIdle(payload: any, ctx: any): Promise<void> {
  try {
    const summary = payload?.summary;
    if (!summary || !summary.usage) {
      console.warn(`[TokenMonitor] Missing summary or usage for session ${payload?.id}`);
      return;
    }

    const sessionId = payload.id;
    const modelName = summary.model || "unknown";
    const inputTokens = summary.usage.input_tokens ?? 0;
    const outputTokens = summary.usage.output_tokens ?? 0;
    const outputTokensCached = summary.usage.output_tokens_cached ?? 0;
    const timestamp = new Date().toISOString();

    checkDateChange();

    const result = await engineRecord(
      {
        session_id: sessionId,
        model: modelName,
        input_tokens: inputTokens,
        output_tokens: outputTokens,
        output_tokens_cached: outputTokensCached,
        project_dir: ctx?.directory ?? undefined,
        timestamp,
        pricing: config.pricing,
      },
      ctx
    );

    if (result.status === "ok" && result.cost !== undefined) {
      dailyCost += result.cost;
      monthlyCost += result.cost;

      notifier.info(modelName, inputTokens, outputTokens, outputTokensCached, result.cost);

      if (result.budget) {
        if (result.budget.daily_warning || result.budget.monthly_warning) {
          notifier.warning(result.budget);
        }
        if (result.budget.daily_exceeded || result.budget.monthly_exceeded) {
          notifier.exceeded(result.budget);
          if (config.notifications.desktop) {
            notifyDesktop(
              `Budget exceeded: Daily $${result.budget.daily_cost.toFixed(2)}`,
              ctx
            );
          }
        }
      }
    } else {
      notifier.error(result.error || "Unknown error recording token usage");
    }
  } catch (e: any) {
    notifier.error(`Unexpected error in session handler: ${e?.message ?? e}`);
  }
}

function parseArgs(input: string): { flags: Map<string, string | boolean>; positional: string[] } {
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

function showHelp(): string {
  return [
    "Token Monitor",
    "Usage: /token-stats [options]",
    "",
    "Statistics:",
    "  -t, --today              Today's usage summary",
    "  -w, --week               Last 7 days trend",
    "      --month              This month summary",
    "  -a, --all                All-time total",
    "  -m, --model <name>       Filter by model name",
    "",
    "Actions:",
    "  -b, --budget             Show budget status",
    "  -e, --export csv [file]  Export to CSV",
    "      --prune-older <days> Delete records older than N days",
    "      --update-prices [url] Update price table from remote",
    "",
    "Other:",
    "  -h, --help               Show this help message",
  ].join("\n");
}

async function handleCommand(payload: CommandPayload, ctx: any): Promise<string | void> {
  const input = payload.command.trim();

  if (!input.startsWith("/token-stats")) {
    return;
  }

  const args = input.slice("/token-stats".length).trim();
  const parsed = parseArgs(args);

  if (parsed.flags.has("help") || parsed.flags.has("h") || args === "") {
    return showHelp();
  }

  if (parsed.flags.has("budget") || parsed.flags.has("b")) {
    return await engineQuery({ budget: true }, ctx);
  }

  if (parsed.flags.has("update-prices")) {
    const url = parsed.flags.get("update-prices");
    return await enginePriceUpdate(typeof url === "string" ? url : undefined, ctx);
  }

  if (parsed.flags.has("prune-older")) {
    const daysStr = parsed.flags.get("prune-older");
    const days = parseInt(typeof daysStr === "string" ? daysStr : "90", 10);
    if (isNaN(days) || days <= 0) {
      return "Error: --prune-older requires a positive integer.";
    }
    if (parsed.flags.has("confirm")) {
      return await enginePrune(days, ctx);
    }
    return (
      `Warning: This will delete all records older than ${days} days.\n` +
      `Type '/token-stats --prune-older ${days} --confirm' to proceed.`
    );
  }

  if (parsed.flags.has("export") || parsed.flags.has("e")) {
    const exportVal = parsed.flags.get("export") || parsed.flags.get("e") || "auto";
    return await engineQuery(
      {
        today: parsed.flags.has("today") || parsed.flags.has("t"),
        week: parsed.flags.has("week") || parsed.flags.has("w"),
        month: parsed.flags.has("month"),
        all: parsed.flags.has("all") || parsed.flags.has("a"),
        model: typeof parsed.flags.get("model") === "string" ? (parsed.flags.get("model") as string) : undefined,
        export: typeof exportVal === "string" ? exportVal : "auto",
      },
      ctx
    );
  }

  return await engineQuery(
    {
      today: parsed.flags.has("today") || parsed.flags.has("t"),
      week: parsed.flags.has("week") || parsed.flags.has("w"),
      month: parsed.flags.has("month"),
      all: parsed.flags.has("all") || parsed.flags.has("a"),
      model: typeof parsed.flags.get("model") === "string" ? (parsed.flags.get("model") as string) : undefined,
    },
    ctx
  );
}
