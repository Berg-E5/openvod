package collector

import "testing"

func TestNormalizeTitle(t *testing.T) {
	got := NormalizeTitle("流浪地球2 (HD中字) 1080P")
	want := "流浪地球2"
	if got != want {
		t.Fatalf("NormalizeTitle mismatch: got=%q want=%q", got, want)
	}
}

func TestParseMacCMSPlaylist(t *testing.T) {
	from := "ffm3u8$$$lzm3u8"
	urls := "第01集$https://a.example/1.m3u8#第02集$https://a.example/2.m3u8$$$HD$https://b.example/1.m3u8"
	lines := ParseMacCMSPlaylist(from, urls)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].SourceCode != "ffm3u8" || len(lines[0].Episodes) != 2 {
		t.Fatalf("unexpected first line: %+v", lines[0])
	}
	if lines[1].SourceCode != "lzm3u8" || len(lines[1].Episodes) != 1 {
		t.Fatalf("unexpected second line: %+v", lines[1])
	}
}
