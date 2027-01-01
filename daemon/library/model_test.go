package library

import "testing"

func TestCategoryIcon(t *testing.T) {
	c := Category{Symbol: "folder.fill"}
	for _, emoji := range []string{"🚀", "❤️", "👩🏽‍💻", "🇯🇵", "🏴󠁧󠁢󠁥󠁮󠁧󠁿", "1️⃣", "ℹ️", "‼️", ""} {
		if err := c.SetEmoji(emoji); err != nil || c.Emoji != emoji || c.Symbol != "folder.fill" {
			t.Errorf("%q: %v %+v", emoji, err, c)
		}
	}
	_ = c.SetEmoji("🚀")
	for _, text := range []string{"a", "1", " ", "🚀 ", "Work🚀", "工作", "...", "🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀🚀"} {
		if c.SetEmoji(text) == nil || c.Emoji != "🚀" {
			t.Errorf("%q was taken: %+v", text, c)
		}
	}
	if c.SetSymbol("airplane"); c.Symbol != "airplane" || c.Emoji != "" {
		t.Errorf("%+v", c)
	}
}
