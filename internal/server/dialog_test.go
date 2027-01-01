package server

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// dialogButton matches the attribute of a button that opens a dialog. Group 1 is the id of the dialog.
var dialogButton = regexp.MustCompile(`data-dialog="([^"]+)"`)

// TestDialogButtons checks that each button with data-dialog has exactly one dialog with that id on its page, and that
// the page has no other dialogs. A button without a dialog does nothing, and the user gets no message.
func TestDialogButtons(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	startTestPlaythrough(t, server, "First run", "6")
	listID := createTestGameList(t, server, "RPGs")
	addToTestGameList(t, server, listID)
	addSignedInUser(t, server, "anna")

	tests := []struct {
		path string
		want []string // in the order of the page
	}{
		{"/admin/users", []string{"rename-user-1", "rename-user-2", "reset-password-2", "delete-user-2"}},
		{"/lists/1", []string{"edit-list", "delete-list", "remove-game-1942"}},
		{"/lists/1?select=true", []string{"edit-list", "delete-list", "remove-selected"}},
		{"/games/1942", []string{
			"remove-game", "remove-copy-6", "edit-playthrough-1", "delete-playthrough-1", "remove-from-list-1",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			body := getPage(t, server, tt.path).Body.String()

			var got []string
			for _, match := range dialogButton.FindAllStringSubmatch(body, -1) {
				got = append(got, match[1])
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("GET %s dialog buttons = %v, want %v", tt.path, got, tt.want)
			}
			if count := strings.Count(body, "<dialog "); count != len(tt.want) {
				t.Errorf("GET %s dialogs = %d, want %d", tt.path, count, len(tt.want))
			}
			for _, id := range got {
				if count := strings.Count(body, `<dialog class="dialog" id="`+id+`"`); count != 1 {
					t.Errorf("GET %s dialogs with id %q = %d, want 1", tt.path, id, count)
				}
			}
		})
	}
}
