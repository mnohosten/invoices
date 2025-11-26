# Invoices

A Go CLI application for invoice management with OpenAI-powered PDF analysis and email integration.

## Features

- **PDF Invoice Processing** - Analyze PDF invoices using OpenAI Vision API
- **Email Integration** - Fetch invoices from IMAP email accounts
- **Contact Management** - Store and match invoice contacts
- **Deduplication** - Find and remove duplicate invoice files

## Requirements

- Go 1.21 or later
- OpenAI API key

## Installation

```bash
# Clone the repository
git clone git@github.com:mnohosten/invoices.git
cd invoices

# Install dependencies
go mod download

# Build the application
go build -o bin/invoices
```

## Configuration

Copy the example configuration and add your API key:

```bash
cp config.yaml.example config.yaml
```

Edit `config.yaml` and set your OpenAI API key:

```yaml
openai:
  api_key: "your-api-key-here"
```

## Usage

### List Commands

```bash
./bin/invoices --help
```

### Invoice Commands

```bash
# List all invoices
./bin/invoices list

# Create a new invoice
./bin/invoices create "Customer Name" --amount 150.00
```

### PDF Processing

```bash
# Process PDF files for invoice detection
./bin/invoices pdf:process /path/to/invoices/
```

### Email Integration

```bash
# Configure IMAP account
./bin/invoices email:config

# Fetch emails and download PDF attachments
./bin/invoices email:fetch
```

### Contact Management

```bash
# Add a new contact
./bin/invoices contact:add

# List all contacts
./bin/invoices contact:list
```

### Deduplication

```bash
# Find and remove duplicate invoice files
./bin/invoices deduplicate /path/to/invoices/
```

### Global Flags

- `--verbose, -v` - Enable verbose output
- `--env` - Set environment (dev, prod)
- `--help, -h` - Display help information

## Development

### Adding a New Command

1. Create a new file in `cmd/` directory (e.g., `cmd/mycommand.go`)
2. Define the command using `&cobra.Command{}`
3. Register it in the `init()` function with `rootCmd.AddCommand(myCmd)`
4. Rebuild: `go build -o bin/invoices`

### Project Structure

```
invoices/
├── main.go           # Application entry point
├── cmd/              # CLI commands
├── db/               # Database operations
├── services/         # Business logic (OpenAI, PDF processing)
├── config.yaml       # Configuration (not in git)
└── bin/              # Compiled binary (not in git)
```

### Build

```bash
go build -o bin/invoices
```
