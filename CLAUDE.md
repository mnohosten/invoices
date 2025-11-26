# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a Go-based console application for invoice management, built using the Cobra framework. The project is intentionally structured to mirror Symfony Console applications from PHP, making it familiar to developers transitioning from PHP to Go.

## Build and Run Commands

```bash
# Install dependencies
go mod download

# Build the application
go build -o bin/invoices

# Run commands
./bin/invoices --help
./bin/invoices list
./bin/invoices create "Customer Name" --amount 150.00
```

## Architecture

### Entry Point and Command Registration

- **main.go**: Application entry point that delegates to `cmd.Execute()`
- **cmd/root.go**: Defines the root Cobra command and global flags (`--verbose`, `--env`)
  - Contains `Execute()` function called by main
  - Contains `CheckError()` helper for error handling
  - All subcommands are registered to `rootCmd` via their `init()` functions

### Command Structure

Commands follow a consistent pattern modeled after Symfony Console:

1. Each command is a separate file in `cmd/` directory
2. Command definition uses `&cobra.Command{}` struct with:
   - `Use`: Command syntax with arguments
   - `Short`/`Long`: Help text
   - `Example`: Usage examples
   - `Args`: Argument validation (e.g., `cobra.MinimumNArgs(1)`)
   - `Run`: Main execution function with signature `func(cmd *cobra.Command, args []string)`
3. Command-specific flags are defined in the command's `init()` function
4. Required flags are marked using `cmd.MarkFlagRequired("flagname")`
5. Command registration happens in `init()`: `rootCmd.AddCommand(commandCmd)`

### Accessing Data in Commands

- **Arguments**: Use `args[0]`, `args[1]`, etc. from the Run function parameters
- **Flags**: Use `cmd.Flags().GetString("flagname")`, `cmd.Flags().GetFloat64("amount")`, etc.
- **Global flags**: Access persistent flags the same way as local flags

### Symfony Console to Cobra Mapping

This project deliberately mirrors Symfony Console patterns:
- `bin/console` → `main.go`
- `Application` class → `rootCmd` in cmd/root.go
- `src/Command/` → `cmd/` directory
- `configure()` → `init()` function
- `execute()` → `Run:` function
- `$input->getArgument()` → `args[index]`
- `$input->getOption()` → `cmd.Flags().GetType()`
- `$output->writeln()` → `fmt.Println()`

## Adding New Commands

1. Create new file in `cmd/` (e.g., `cmd/send.go`)
2. Define the command variable (e.g., `var sendCmd = &cobra.Command{...}`)
3. Implement the `Run` function with command logic
4. Create an `init()` function that:
   - Registers command: `rootCmd.AddCommand(sendCmd)`
   - Defines flags: `sendCmd.Flags().StringP("flag", "f", "default", "description")`
   - Marks required flags: `sendCmd.MarkFlagRequired("flag")`
5. Rebuild: `go build -o bin/invoices`

## Module Configuration

- Module name: `invoices`
- Go version: 1.25.3
- Primary dependency: `github.com/spf13/cobra v1.10.1`
