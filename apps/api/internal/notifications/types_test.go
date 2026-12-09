package notifications

import "testing"

// A birthday wish is a kind of ping: members who mute pings mute wishes
// too, and each wish shows up on its own.
func TestBirthdayWishIsAnUnmergedPing(t *testing.T) {
	if got := settingTypeFor[TypeBirthdayWish]; got != SettingPing {
		t.Errorf("setting for BIRTHDAY_WISH: got %q, want %q", got, SettingPing)
	}
	merge, ok := shouldMergeNotifications[TypeBirthdayWish]
	if !ok || merge {
		t.Errorf("merge BIRTHDAY_WISH: got %v (listed %v), want false", merge, ok)
	}
}
