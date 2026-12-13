package planning

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPlanningExcludesPromotionalPosts verifies CON-03: the planning module
// and its SQL queries never import publishing or query posts/promotions.
func TestPlanningExcludesPromotionalPosts(t *testing.T) {
	forbidden := []string{
		"post_moderation_events",
		"post_revision_images",
		"post_revisions",
		"modules/publishing",
	}
	roots := []string{
		".",
		filepath.Join("..", "..", "..", "db", "queries", "planning"),
	}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
				return err
			}
			if !strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, ".sql") {
				return nil
			}
			b, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			content := string(b)
			for _, term := range forbidden {
				if strings.Contains(content, term) {
					t.Errorf("%s references forbidden promotional/publishing identifier %q", path, term)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
}
