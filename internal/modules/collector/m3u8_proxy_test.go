package collector

import (
	"strings"
	"testing"
)

func TestParseMacCMSXML(t *testing.T) {
	sample := `<?xml version="1.0" encoding="utf-8"?>
<rss version="5.1">
  <class><ty id="1">电影</ty><ty id="2">电视剧</ty></class>
  <list page="1" pagecount="3" recordcount="50">
    <video>
      <id>888</id><tid>1</tid><name><![CDATA[盗梦空间]]></name>
      <pic>https://img.test/inc.jpg</pic><year>2010</year><area>美国</area><note>BD1080P</note>
      <dl><dd flag="xmlm3u8"><![CDATA[正片$https://cdn.test/inc.m3u8]]></dd></dl>
    </video>
  </list>
</rss>`

	cats, err := ParseMacCMSXMLCategories([]byte(sample))
	if err != nil || len(cats) != 2 || cats[0].TypeName != "电影" {
		t.Fatalf("xml categories failed: %+v err=%v", cats, err)
	}
	detail, err := ParseMacCMSXMLDetail([]byte(sample))
	if err != nil || len(detail.List) != 1 || detail.List[0].VodName != "盗梦空间" || detail.List[0].VodPlayFrom != "xmlm3u8" {
		t.Fatalf("xml detail failed: %+v err=%v", detail, err)
	}
}

func TestCleanM3U8StripsInjectedAdDiscontinuity(t *testing.T) {
	dirty := `#EXTM3U
#EXT-X-VERSION:3
#EXT-X-TARGETDURATION:6
#EXTINF:6.0,
seg001.ts
#EXTINF:6.0,
seg002.ts
#EXTINF:6.0,
seg003.ts
#EXT-X-DISCONTINUITY
#EXTINF:5.0,
https://ads.evil.test/promo/ad1.ts
#EXTINF:5.0,
https://ads.evil.test/promo/ad2.ts
#EXT-X-DISCONTINUITY
#EXTINF:6.0,
seg004.ts
#EXT-X-ENDLIST`

	clean := CleanM3U8(dirty, "https://cdn.movie.test/hls/123/index.m3u8")
	if strings.Contains(clean, "ads.evil.test") {
		t.Fatalf("expected ad block to be stripped, got:\n%s", clean)
	}
	if !strings.Contains(clean, "https://cdn.movie.test/hls/123/seg001.ts") ||
		!strings.Contains(clean, "https://cdn.movie.test/hls/123/seg004.ts") {
		t.Fatalf("expected absolute movie segments preserved, got:\n%s", clean)
	}
}
