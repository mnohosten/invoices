# Invoice Console Application (Go)

A console application written in Go using the Cobra framework, structured similarly to Symfony Console applications in PHP.

## Structure Comparison

### Symfony Console (PHP) vs Cobra (Go)

| Symfony Console | Cobra (Go) | Description |
|----------------|------------|-------------|
| `bin/console` | `main.go` | Application entry point |
| `Application` class | `rootCmd` in `cmd/root.go` | Root command/application |
| `src/Command/` | `cmd/` | Directory for command files |
| `Command` class | `&cobra.Command{}` | Individual command definition |
| `configure()` | `init()` function | Configure command flags/options |
| `execute()` | `Run:` function | Command execution logic |
| `InputInterface` | `cmd.Flags()` | Access to options and arguments |
| `OutputInterface` | `fmt.Print*()` | Output handling |

## Project Structure

```
invoices/
├── main.go              # Entry point (like bin/console)
├── go.mod               # Go module file (like composer.json)
├── go.sum               # Dependency lock file (like composer.lock)
├── bin/                 # Built binaries
│   └── invoices        # Compiled executable
└── cmd/                 # Commands directory (like src/Command/)
    ├── root.go         # Root command (like Application class)
    ├── list.go         # List command
    └── create.go       # Create command
```

## Installation

1. Ensure Go is installed (1.21 or later)
2. Install dependencies:
   ```bash
   go mod download
   ```

3. Build the application:
   ```bash
   go build -o bin/invoices
   ```

## Usage

### List all commands
```bash
./bin/invoices --help
```

### List invoices
```bash
# Basic usage
./bin/invoices list

# With filters
./bin/invoices list --status paid
./bin/invoices list --customer "John Doe"
./bin/invoices list --limit 50

# With verbose output
./bin/invoices list --verbose
```

### Create an invoice
```bash
# Basic usage (amount is required)
./bin/invoices create "John Doe" --amount 150.00

# With all options
./bin/invoices create "Jane Smith" \
  --amount 275.50 \
  --description "Consulting services" \
  --due-date 2024-12-31 \
  --verbose
```

### Global Flags

Available for all commands:
- `--verbose, -v`: Enable verbose output
- `--env`: Set environment (dev, prod)
- `--help, -h`: Display help information

## Creating New Commands

To create a new command similar to Symfony Console:

### Symfony Console (PHP)

```php
<?php
namespace App\Command;

use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Input\InputInterface;
use Symfony\Component\Console\Output\OutputInterface;
use Symfony\Component\Console\Input\InputArgument;
use Symfony\Component\Console\Input\InputOption;

class MyCommand extends Command
{
    protected static $defaultName = 'my:command';

    protected function configure()
    {
        $this
            ->setDescription('My command description')
            ->addArgument('name', InputArgument::REQUIRED, 'The name')
            ->addOption('option', 'o', InputOption::VALUE_OPTIONAL, 'Some option');
    }

    protected function execute(InputInterface $input, OutputInterface $output): int
    {
        $name = $input->getArgument('name');
        $option = $input->getOption('option');

        $output->writeln('Hello ' . $name);

        return Command::SUCCESS;
    }
}
```

### Cobra (Go)

```go
package cmd

import (
    "fmt"
    "github.com/spf13/cobra"
)

var myCmd = &cobra.Command{
    Use:   "my:command [name]",
    Short: "My command description",
    Args:  cobra.MinimumNArgs(1),
    Run: func(cmd *cobra.Command, args []string) {
        name := args[0]
        option, _ := cmd.Flags().GetString("option")

        fmt.Printf("Hello %s\n", name)
    },
}

func init() {
    rootCmd.AddCommand(myCmd)

    myCmd.Flags().StringP("option", "o", "", "Some option")
}
```

## Key Features

### Arguments
- **Symfony**: `$input->getArgument('name')`
- **Cobra**: `args[0]` (accessed from function parameters)

### Options/Flags
- **Symfony**: `$input->getOption('option')`
- **Cobra**: `cmd.Flags().GetString("option")`

### Output
- **Symfony**: `$output->writeln('text')`
- **Cobra**: `fmt.Println("text")`

### Validation
- **Symfony**: Custom validation in `execute()`
- **Cobra**: `Args: cobra.MinimumNArgs(1)` or custom validation

### Required Options
- **Symfony**: `InputOption::VALUE_REQUIRED`
- **Cobra**: `cmd.MarkFlagRequired("flagname")`

## Development

### Adding a New Command

1. Create a new file in `cmd/` directory (e.g., `cmd/send.go`)
2. Define the command using `cobra.Command`
3. Register it in the `init()` function with `rootCmd.AddCommand(sendCmd)`
4. Rebuild the application: `go build -o bin/invoices`

### Testing Commands

Run the built binary with different options:
```bash
./bin/invoices [command] --help
./bin/invoices [command] [args] [flags]
```

## Benefits of Cobra

- Similar structure to Symfony Console
- Built-in help generation
- Auto-completion support
- Persistent flags (global flags)
- Sub-command support
- Aliases
- Pre/Post run hooks
- Extensive documentation

## Next Steps

1. Add database integration for actual invoice management
2. Implement input validation
3. Add more commands (update, delete, export, etc.)
4. Create unit tests
5. Add configuration file support
6. Implement logging
7. Add interactive prompts

## Resources

- [Cobra Documentation](https://cobra.dev/)
- [Symfony Console Documentation](https://symfony.com/doc/current/components/console.html)
- [Go Documentation](https://golang.org/doc/)
