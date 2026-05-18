export interface TokenMonitorConfig {
  notifications: {
    enabled: boolean;
    desktop: boolean;
    level: "info" | "warning" | "error";
  };
  budget: {
    daily_limit: number;
    monthly_limit: number;
  };
  pricing: Record<string, { input: number; output: number; output_cached?: number } | null>;
  data: {
    prune_days: number;
  };
  updates: {
    price_url: string;
  };
}

export const DEFAULT_CONFIG: TokenMonitorConfig = {
  notifications: {
    enabled: true,
    desktop: false,
    level: "info",
  },
  budget: {
    daily_limit: 1.0,
    monthly_limit: 20.0,
  },
  pricing: {},
  data: {
    prune_days: 90,
  },
  updates: {
    price_url: "https://raw.githubusercontent.com/community/token-monitor-prices/main/prices.json",
  },
};

function deepMerge<T extends Record<string, any>>(base: T, override: Partial<T>): T {
  const result = { ...base };
  for (const key of Object.keys(override)) {
    const baseVal = base[key];
    const overrideVal = override[key];
    if (
      typeof baseVal === "object" && baseVal !== null &&
      typeof overrideVal === "object" && overrideVal !== null &&
      !Array.isArray(baseVal) && !Array.isArray(overrideVal)
    ) {
      result[key] = { ...baseVal, ...overrideVal } as T[Extract<keyof T, string>];
    } else if (overrideVal !== undefined) {
      result[key] = overrideVal as T[Extract<keyof T, string>];
    }
  }
  return result;
}

export function initConfig(input: any): TokenMonitorConfig {
  const userConfig = input?.opencodeConfig?.pluginsConfig?.tokenMonitor ?? {};

  const config = deepMerge(DEFAULT_CONFIG, userConfig);

  if (config.budget.daily_limit <= 0) {
    console.warn("[TokenMonitor] Invalid daily_limit, using default $1.00");
    config.budget.daily_limit = DEFAULT_CONFIG.budget.daily_limit;
  }
  if (config.budget.monthly_limit <= 0) {
    console.warn("[TokenMonitor] Invalid monthly_limit, using default $20.00");
    config.budget.monthly_limit = DEFAULT_CONFIG.budget.monthly_limit;
  }
  if (config.data.prune_days <= 0) {
    console.warn("[TokenMonitor] Invalid prune_days, using default 90");
    config.data.prune_days = DEFAULT_CONFIG.data.prune_days;
  }

  return config;
}
