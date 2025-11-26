package cmd

import (
	"fmt"
	"invoices/services"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

var deduplicateCmd = &cobra.Command{
	Use:   "deduplicate",
	Short: "Find and remove duplicate invoice files based on file hash or content similarity",
	Long: `Scan the storage directory for duplicate PDF files by calculating file hashes.
Identifies files that have identical content and optionally removes duplicates,
keeping the file in the most valuable location (invoices/ > rejected/ > root).

Supports two modes:
- Hash-based (default): Only finds byte-for-byte identical files
- Fuzzy matching (--fuzzy): Finds files with similar text content`,
	Example: `  # Preview duplicates without removing them
  invoices deduplicate --dry-run

  # Remove duplicates interactively
  invoices deduplicate

  # Remove duplicates without confirmation
  invoices deduplicate --force

  # Scan specific storage path
  invoices deduplicate --path ./storage/user@example.com

  # Use fuzzy matching to find similar content (slower)
  invoices deduplicate --fuzzy --similarity-threshold 0.95`,
	Run: runDeduplicate,
}

func init() {
	rootCmd.AddCommand(deduplicateCmd)

	deduplicateCmd.Flags().String("path", "./storage", "Base storage path to scan for duplicates")
	deduplicateCmd.Flags().Bool("dry-run", false, "Preview duplicates without removing them")
	deduplicateCmd.Flags().BoolP("force", "f", false, "Remove duplicates without confirmation")
	deduplicateCmd.Flags().Bool("fuzzy", false, "Enable fuzzy matching based on text content similarity")
	deduplicateCmd.Flags().Float64("similarity-threshold", 0.95, "Similarity threshold for fuzzy matching (0.0-1.0)")
}

// FileInfo holds information about a file for deduplication
type FileInfo struct {
	Path         string
	Hash         string
	Size         int64
	ModTime      time.Time
	LocationType string // "invoices", "rejected", or "root"
	TextContent  string // Extracted text content for fuzzy matching
}

func runDeduplicate(cmd *cobra.Command, args []string) {
	ctx, _ := SetupSignalHandler()

	basePath, _ := cmd.Flags().GetString("path")
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	force, _ := cmd.Flags().GetBool("force")
	fuzzy, _ := cmd.Flags().GetBool("fuzzy")
	similarityThreshold, _ := cmd.Flags().GetFloat64("similarity-threshold")

	if dryRun {
		fmt.Println("🔍 DRY RUN MODE - No files will be removed")
		fmt.Println()
	}

	fmt.Println("🔎 Invoice File Deduplication")
	if fuzzy {
		fmt.Printf("   Mode: Fuzzy matching (threshold: %.0f%%)\n", similarityThreshold*100)
	} else {
		fmt.Println("   Mode: Hash-based (exact matches only)")
	}
	fmt.Println()

	// Check if base path exists
	if _, err := os.Stat(basePath); os.IsNotExist(err) {
		CheckError(fmt.Errorf("storage path not found: %s", basePath))
	}

	fmt.Printf("📂 Scanning: %s\n", basePath)
	fmt.Println()

	// Scan all PDF files and calculate hashes
	filesByHash := make(map[string][]FileInfo)
	totalFiles := 0

	err := filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Check for cancellation
		select {
		case <-ctx.Done():
			return fmt.Errorf("operation cancelled by user")
		default:
		}

		// Only process PDF files
		if !info.IsDir() && strings.ToLower(filepath.Ext(path)) == ".pdf" {
			totalFiles++

			// Calculate file hash
			hash, err := services.CalculateFileHash(path)
			if err != nil {
				fmt.Printf("⚠️  Failed to hash %s: %v\n", filepath.Base(path), err)
				return nil
			}

			// Determine location type for priority
			locationType := "root"
			if strings.Contains(path, "/invoices/") {
				locationType = "invoices"
			} else if strings.Contains(path, "/rejected/") {
				locationType = "rejected"
			}

			fileInfo := FileInfo{
				Path:         path,
				Hash:         hash,
				Size:         info.Size(),
				ModTime:      info.ModTime(),
				LocationType: locationType,
			}

			// Extract text content for fuzzy matching
			if fuzzy {
				textContent, err := services.ExtractTextFromPDF(path)
				if err != nil {
					fmt.Printf("⚠️  Failed to extract text from %s: %v\n", filepath.Base(path), err)
					// Continue with empty text content
					textContent = ""
				}
				fileInfo.TextContent = normalizeText(textContent)
			}

			filesByHash[hash] = append(filesByHash[hash], fileInfo)
		}

		return nil
	})

	if err != nil {
		CheckError(fmt.Errorf("failed to scan directory: %w", err))
	}

	fmt.Printf("✅ Scanned %d PDF files\n", totalFiles)
	fmt.Println()

	// Find duplicates
	var duplicateGroups map[string][]FileInfo
	var duplicateCount int

	if fuzzy {
		// Fuzzy matching: compare text content similarity
		fmt.Println("🧠 Analyzing text similarity...")
		duplicateGroups, duplicateCount = findFuzzyDuplicates(filesByHash, similarityThreshold)
	} else {
		// Hash-based matching: exact file matches only
		duplicateGroups = make(map[string][]FileInfo)
		for hash, files := range filesByHash {
			if len(files) > 1 {
				duplicateGroups[hash] = files
				duplicateCount += len(files) - 1 // All files except one are duplicates
			}
		}
	}

	if len(duplicateGroups) == 0 {
		fmt.Println("✨ No duplicate files found!")
		return
	}

	fmt.Printf("🔍 Found %d duplicate file(s) in %d group(s)\n", duplicateCount, len(duplicateGroups))
	fmt.Println()

	// Display duplicates
	fmt.Println("═══════════════════════════════════════════════════")
	fmt.Println("📋 Duplicate Groups")
	fmt.Println("═══════════════════════════════════════════════════")

	groupNum := 0
	filesToDelete := []string{}

	for groupKey, files := range duplicateGroups {
		groupNum++
		if fuzzy {
			// For fuzzy matching, show similarity score instead of hash
			if len(files) > 1 {
				similarity := calculateSimilarity(files[0].TextContent, files[1].TextContent)
				fmt.Printf("\n📦 Group %d (Similarity: %.0f%%)\n", groupNum, similarity*100)
			} else {
				fmt.Printf("\n📦 Group %d\n", groupNum)
			}
		} else {
			// For hash matching, show hash
			fmt.Printf("\n📦 Group %d (Hash: %s...)\n", groupNum, groupKey[:16])
		}
		fmt.Printf("   Size: %.2f KB | Count: %d files\n", float64(files[0].Size)/1024, len(files))
		fmt.Println()

		// Sort files by priority: invoices > rejected > root, then by oldest modification time
		fileToKeep := selectFileToKeep(files)

		for i, file := range files {
			relPath := strings.TrimPrefix(file.Path, basePath)
			if relPath == file.Path {
				relPath = file.Path // Use full path if prefix removal didn't work
			}

			if file.Path == fileToKeep.Path {
				fmt.Printf("   ✅ KEEP:   %s\n", relPath)
				fmt.Printf("              Location: %s | Modified: %s\n",
					file.LocationType, file.ModTime.Format("2006-01-02 15:04:05"))
			} else {
				fmt.Printf("   ❌ DELETE: %s\n", relPath)
				fmt.Printf("              Location: %s | Modified: %s\n",
					file.LocationType, file.ModTime.Format("2006-01-02 15:04:05"))
				filesToDelete = append(filesToDelete, file.Path)
			}

			if i < len(files)-1 {
				fmt.Println()
			}
		}
	}

	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════")

	if dryRun {
		fmt.Printf("\n🔍 DRY RUN: Would delete %d file(s)\n", len(filesToDelete))
		return
	}

	// Confirm deletion
	if !force {
		fmt.Println()
		var proceed bool
		prompt := &survey.Confirm{
			Message: fmt.Sprintf("Delete %d duplicate file(s)?", len(filesToDelete)),
			Default: false,
		}
		err := survey.AskOne(prompt, &proceed)
		if err != nil {
			select {
			case <-ctx.Done():
				fmt.Println("\n⚠️  Operation cancelled")
				return
			default:
				CheckError(err)
			}
		}

		if !proceed {
			fmt.Println("❌ Deduplication cancelled")
			return
		}
	}

	// Delete duplicate files
	fmt.Println()
	fmt.Println("🗑️  Removing duplicate files...")
	deletedCount := 0
	failedCount := 0

	for _, filePath := range filesToDelete {
		err := os.Remove(filePath)
		if err != nil {
			fmt.Printf("   ⚠️  Failed to delete: %s (%v)\n", filepath.Base(filePath), err)
			failedCount++
		} else {
			deletedCount++
		}
	}

	// Print summary
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════")
	fmt.Println("📊 Deduplication Summary")
	fmt.Println("═══════════════════════════════════════════════════")
	fmt.Printf("   Total files scanned:   %d\n", totalFiles)
	fmt.Printf("   Duplicate groups:      %d\n", len(duplicateGroups))
	fmt.Printf("   Files deleted:         %d\n", deletedCount)
	if failedCount > 0 {
		fmt.Printf("   Failed deletions:      %d\n", failedCount)
	}
	fmt.Println("═══════════════════════════════════════════════════")
}

// selectFileToKeep determines which file to keep from a group of duplicates
// Priority: invoices > rejected > root, then oldest modification time
func selectFileToKeep(files []FileInfo) FileInfo {
	if len(files) == 0 {
		return FileInfo{}
	}

	// Priority map
	priority := map[string]int{
		"invoices": 3,
		"rejected": 2,
		"root":     1,
	}

	best := files[0]
	for _, file := range files[1:] {
		// Higher priority location wins
		if priority[file.LocationType] > priority[best.LocationType] {
			best = file
			continue
		}

		// Same priority, keep older file (earlier modification time)
		if priority[file.LocationType] == priority[best.LocationType] && file.ModTime.Before(best.ModTime) {
			best = file
		}
	}

	return best
}

// normalizeText cleans and normalizes text for comparison
func normalizeText(text string) string {
	// Convert to lowercase
	text = strings.ToLower(text)
	// Remove extra whitespace
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimSpace(text)
}

// calculateSimilarity computes text similarity using Jaccard similarity on word sets
// Returns a value between 0.0 (completely different) and 1.0 (identical)
func calculateSimilarity(text1, text2 string) float64 {
	if text1 == "" && text2 == "" {
		return 1.0
	}
	if text1 == "" || text2 == "" {
		return 0.0
	}

	// Split into words
	words1 := strings.Fields(text1)
	words2 := strings.Fields(text2)

	// Create word sets
	set1 := make(map[string]bool)
	set2 := make(map[string]bool)

	for _, word := range words1 {
		set1[word] = true
	}
	for _, word := range words2 {
		set2[word] = true
	}

	// Calculate intersection
	intersection := 0
	for word := range set1 {
		if set2[word] {
			intersection++
		}
	}

	// Calculate union
	union := len(set1) + len(set2) - intersection

	if union == 0 {
		return 0.0
	}

	// Jaccard similarity
	return float64(intersection) / float64(union)
}

// findFuzzyDuplicates groups files by text content similarity
func findFuzzyDuplicates(filesByHash map[string][]FileInfo, threshold float64) (map[string][]FileInfo, int) {
	// Flatten all files into a single slice
	var allFiles []FileInfo
	for _, files := range filesByHash {
		allFiles = append(allFiles, files...)
	}

	// Track which files have been assigned to a group
	assigned := make(map[string]bool)
	duplicateGroups := make(map[string][]FileInfo)
	groupID := 0
	duplicateCount := 0

	// Compare each file with every other file
	for i := 0; i < len(allFiles); i++ {
		if assigned[allFiles[i].Path] {
			continue
		}

		// Start a new group with this file
		group := []FileInfo{allFiles[i]}
		assigned[allFiles[i].Path] = true

		// Find similar files
		for j := i + 1; j < len(allFiles); j++ {
			if assigned[allFiles[j].Path] {
				continue
			}

			similarity := calculateSimilarity(allFiles[i].TextContent, allFiles[j].TextContent)
			if similarity >= threshold {
				group = append(group, allFiles[j])
				assigned[allFiles[j].Path] = true
			}
		}

		// Only add groups with duplicates
		if len(group) > 1 {
			groupID++
			duplicateGroups[fmt.Sprintf("group_%d", groupID)] = group
			duplicateCount += len(group) - 1
		}
	}

	return duplicateGroups, duplicateCount
}
