export interface RecordInput {
  session_id: string;
  model: string;
  input_tokens: number;
  output_tokens: number;
  output_tokens_cached?: number;
  project_dir?: string;
  timestamp: string;
  pricing?: Record<string, { input: number; output: number; output_cached?: number } | null>;
}

export interface RecordOutput {
  status: "ok" | "error";
  record_id?: number;
  cost?: number;
  budget?: BudgetStatus;
  error?: string;
}

export interface BudgetStatus {
  daily_cost: number;
  daily_limit: number;
  daily_warning: boolean;
  daily_exceeded: boolean;
  monthly_cost: number;
  monthly_limit: number;
  monthly_warning: boolean;
  monthly_exceeded: boolean;
}

export interface QueryOptions {
  today?: boolean;
  week?: boolean;
  month?: boolean;
  all?: boolean;
  budget?: boolean;
  model?: string;
  export?: string;
  format?: "text" | "json";
}

function buildQueryArgs(options: QueryOptions): string {
  const parts: string[] = [];
  if (options.today) parts.push("--today");
  if (options.week) parts.push("--week");
  if (options.month) parts.push("--month");
  if (options.all) parts.push("--all");
  if (options.budget) parts.push("--budget");
  if (options.model) parts.push(`--model ${options.model}`);
  if (options.export) parts.push(`--export ${options.export}`);
  if (options.format) parts.push(`--format ${options.format}`);
  return parts.join(" ");
}

async function execGo(cmd: string, ctx: any): Promise<{ stdout: string; stderr: string; exitCode: number }> {
  try {
    const result = await ctx.$`${cmd}`.quiet();
    return {
      stdout: typeof result.stdout === "string" ? result.stdout : "",
      stderr: typeof result.stderr === "string" ? result.stderr : "",
      exitCode: typeof result.exitCode === "number" ? result.exitCode : 0,
    };
  } catch (e: any) {
    return {
      stdout: "",
      stderr: e?.message ?? "Unknown error",
      exitCode: 1,
    };
  }
}

export async function engineRecord(input: RecordInput, ctx: any): Promise<RecordOutput> {
  const jsonInput = JSON.stringify(input);
  const cmd = `echo '${jsonInput.replace(/'/g, "'\\''")}' | token-monitor-engine record`;

  const { stdout, stderr, exitCode } = await execGo(cmd, ctx);

  if (exitCode !== 0) {
    return { status: "error", error: stderr || `Process exited with code ${exitCode}` };
  }

  try {
    return JSON.parse(stdout) as RecordOutput;
  } catch (e) {
    return { status: "error", error: `Failed to parse engine output: ${e}` };
  }
}

export async function engineQuery(options: QueryOptions, ctx: any): Promise<string> {
  const args = buildQueryArgs(options);
  const cmd = `token-monitor-engine query ${args}`;

  const { stdout, stderr, exitCode } = await execGo(cmd, ctx);

  if (exitCode !== 0) {
    return `Error: ${stderr || `Process exited with code ${exitCode}`}`;
  }

  return stdout.trim();
}

export async function enginePrune(days: number, ctx: any): Promise<string> {
  const cmd = `token-monitor-engine prune ${days}`;

  const { stdout, stderr, exitCode } = await execGo(cmd, ctx);

  if (exitCode !== 0) {
    return `Error: ${stderr || `Process exited with code ${exitCode}`}`;
  }

  return stdout.trim();
}

export async function enginePriceUpdate(url: string | undefined, ctx: any): Promise<string> {
  const cmd = url
    ? `token-monitor-engine price-update '${url.replace(/'/g, "'\\''")}'`
    : `token-monitor-engine price-update`;

  const { stdout, stderr, exitCode } = await execGo(cmd, ctx);

  if (exitCode !== 0) {
    return `Error: ${stderr || `Process exited with code ${exitCode}`}`;
  }

  return stdout.trim();
}
