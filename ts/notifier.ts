import { TokenMonitorConfig } from "./config";
import { BudgetStatus } from "./engine";

type NoticeLevel = "info" | "warning" | "exceeded" | "error";

export class Notifier {
  private enabled: boolean;
  private level: NoticeLevel;

  constructor(config: TokenMonitorConfig) {
    this.enabled = config.notifications?.enabled ?? true;
    this.level = config.notifications?.level ?? "info";
  }

  info(model: string, input: number, output: number, outputCached: number, cost: number): void {
    if (!this.enabled || !this.shouldOutput("info")) return;

    const cachedPart = outputCached > 0
      ? ` (${formatNumber(outputCached)} cached)`
      : "";

    const msg = [
      `[TokenMonitor]`,
      `Model: ${model}`,
      `| Input: ${formatNumber(input)} tokens`,
      `| Output: ${formatNumber(output)}${cachedPart} tokens`,
      `| Cost: $${cost.toFixed(6)}`,
    ].join(" ");

    console.log(msg);
  }

  warning(budget: BudgetStatus): void {
    if (!this.enabled || !this.shouldOutput("warning")) return;

    if (budget.daily_warning) {
      const pct = Math.round((budget.daily_cost / budget.daily_limit) * 100);
      console.log(
        `[TokenMonitor] Daily budget at ${pct}%` +
        ` ($${budget.daily_cost.toFixed(2)}/$${budget.daily_limit.toFixed(2)})`
      );
    }
    if (budget.monthly_warning) {
      const pct = Math.round((budget.monthly_cost / budget.monthly_limit) * 100);
      console.log(
        `[TokenMonitor] Monthly budget at ${pct}%` +
        ` ($${budget.monthly_cost.toFixed(2)}/$${budget.monthly_limit.toFixed(2)})`
      );
    }
  }

  exceeded(budget: BudgetStatus): void {
    if (!this.enabled || !this.shouldOutput("exceeded")) return;

    if (budget.daily_exceeded) {
      console.log(
        `[TokenMonitor] Daily budget exceeded!` +
        ` ($${budget.daily_cost.toFixed(2)}/$${budget.daily_limit.toFixed(2)})`
      );
    }
    if (budget.monthly_exceeded) {
      console.log(
        `[TokenMonitor] Monthly budget exceeded!` +
        ` ($${budget.monthly_cost.toFixed(2)}/$${budget.monthly_limit.toFixed(2)})`
      );
    }
  }

  error(message: string): void {
    if (!this.enabled || !this.shouldOutput("error")) return;
    console.error(`[TokenMonitor] ${message}`);
  }

  private shouldOutput(level: NoticeLevel): boolean {
    const levels: NoticeLevel[] = ["info", "warning", "exceeded", "error"];
    const minIndex = levels.indexOf(this.level);
    const currentIndex = levels.indexOf(level);
    return currentIndex >= minIndex;
  }
}

export function formatNumber(n: number): string {
  return n.toLocaleString("en-US");
}

export async function notifyDesktop(message: string, ctx: any): Promise<void> {
  try {
    if (typeof process !== "undefined" && process.platform === "darwin") {
      const escaped = message.replace(/"/g, '\\"');
      await ctx.$`osascript -e 'display notification "${escaped}" with title "OpenCode Token Monitor"'`.quiet();
    } else if (typeof process !== "undefined" && process.platform === "linux") {
      await ctx.$`notify-send "OpenCode Token Monitor" "${message}"`.quiet();
    }
  } catch {
    // Desktop notification is best-effort; silently degrade to terminal output
  }
}
