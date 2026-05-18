# OpenCode Token Monitor

Track AI token usage and costs directly in OpenCode.

## Installation

```bash
# Via npm (once published)
npm install opencode-token-monitor

# Or local development
git clone <repo>
cd opencode-token-monitor
make build-all
```

## Configuration

Add to your `opencode.json`:

```json
{
  "pluginsConfig": {
    "tokenMonitor": {
      "notifications": {
        "enabled": true,
        "desktop": false,
        "level": "info"
      },
      "budget": {
        "daily_limit": 1.00,
        "monthly_limit": 20.00
      },
      "pricing": {
        "gpt-4o": {
          "input": 5.0,
          "output": 15.0,
          "output_cached": 7.5
        }
      },
      "data": {
        "prune_days": 90
      }
    }
  }
}
```

## Usage

```
/token-stats --today         Today's usage summary
/token-stats --week          Last 7 days trend
/token-stats --month         This month summary
/token-stats --all           All-time total
/token-stats --model <name>  Filter by model
/token-stats --budget        Show budget status
/token-stats --export csv    Export to CSV
/token-stats --prune-older 90  Delete records older than 90 days
/token-stats --update-prices   Update price table from remote
/token-stats --help          Show help
```

## Architecture

Hybrid architecture: TypeScript adapter layer + Go core engine.

- **TS adapter** (`ts/`): Plugin entry, event/command hooks, notification display
- **Go engine**: Token recording, cost calculation, SQLite persistence, statistics
- **Communication**: JSON over stdin/stdout
- **Database**: SQLite with WAL mode at `~/.config/opencode/plugins-data/token-monitor/`

## Development

```bash
make build        # Build Go engine (current platform) + TS
make test         # Run all tests
make lint         # Run linters
make build-all    # Cross-compile Go engine for all platforms
```
